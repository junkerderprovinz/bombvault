package diskimage

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"golang.org/x/sys/windows"
	ntfs "www.velocidex.com/golang/go-ntfs/parser"
)

// unusedFiles hold nothing a restored Windows needs: it makes them anew at
// boot, so their clusters count as free.
var unusedFiles = []string{"pagefile.sys", "hiberfil.sys", "swapfile.sys"}

// shadowStoreSuffix ends the names of the files in System Volume
// Information that hold shadow copies, the run's own and older restore
// points. They are left out like the page file: they move with every run,
// and VSS discards a store it finds empty.
const shadowStoreSuffix = "{3808876b-c176-4e48-b7ae-04046e6cc752}"

// skippedFiles lists the files under root whose clusters an image leaves
// out.
func skippedFiles(root string) []string {
	files := make([]string, 0, len(unusedFiles))
	for _, name := range unusedFiles {
		files = append(files, root+`\`+name)
	}
	svi := root + `\System Volume Information`
	entries, _ := os.ReadDir(svi)
	for _, e := range entries {
		if strings.HasSuffix(strings.ToLower(e.Name()), shadowStoreSuffix) {
			files = append(files, svi+`\`+e.Name())
		}
	}
	return files
}

// ntfsGeometry is what the cluster bitmap needs of an NTFS volume.
type ntfsGeometry struct {
	cluster  int64
	clusters int64
}

// ntfsUsed lists the byte ranges of the disk an NTFS volume uses, read from
// its shadow copy at root. The volume starts at base on the disk and fills
// size bytes; what lies past the last cluster, the spare boot sector, counts
// as used.
func ntfsUsed(r *sectorReader, root string, base, size int64) ([]Range, error) {
	geo, clusters, err := volumeBitmap(r.handle())
	if err != nil {
		// The bitmap through the file system failed; read $Bitmap off the
		// raw shadow copy instead.
		geo, clusters, err = bitmapFile(r)
		if err != nil {
			return nil, err
		}
	}
	used := toBytes(clusters, geo.cluster, base)
	if end := geo.clusters * geo.cluster; end < size {
		used = append(used, Range{Off: base + end, Len: size - end})
	}
	used = normalize(used)
	var skip []Range
	for _, name := range skippedFiles(root) {
		runs, err := fileClusters(name)
		if err != nil {
			continue
		}
		skip = append(skip, toBytes(runs, geo.cluster, base)...)
	}
	return subtract(used, normalize(skip)), nil
}

// volumeBitmap asks the file system for its cluster bitmap.
func volumeBitmap(h windows.Handle) (ntfsGeometry, []Range, error) {
	data, err := ioctl(h, fsctlGetNTFSVolumeData, nil, 128)
	if err != nil {
		return ntfsGeometry{}, nil, fmt.Errorf("ntfs volume data: %w", err)
	}
	geo := ntfsGeometry{clusters: i64(data[16:24]), cluster: int64(le.Uint32(data[44:48]))}
	if geo.cluster == 0 {
		return ntfsGeometry{}, nil, errors.New("ntfs volume data without a cluster size")
	}
	const outLen = 16 + 8<<20
	out := make([]byte, outLen)
	in := make([]byte, 8)
	var runs []Range
	next := int64(0)
	for next < geo.clusters {
		putI64(in, next)
		var n uint32
		err := windows.DeviceIoControl(h, fsctlGetVolumeBitmap, &in[0], 8, &out[0], outLen, &n, nil)
		if err != nil && !errors.Is(err, windows.ERROR_MORE_DATA) {
			return ntfsGeometry{}, nil, fmt.Errorf("volume bitmap: %w", err)
		}
		if n < 16 {
			return ntfsGeometry{}, nil, errors.New("volume bitmap came back empty")
		}
		start := i64(out[0:8])
		count := min(i64(out[8:16]), int64(n-16)*8)
		runs = append(runs, bitmapRuns(out[16:n], start, count)...)
		next = start + count
		if err == nil {
			break
		}
	}
	return geo, normalize(runs), nil
}

// bitmapFile reads the cluster bitmap from the $Bitmap file of the NTFS
// volume r holds.
func bitmapFile(r io.ReaderAt) (ntfsGeometry, []Range, error) {
	boot := make([]byte, 512)
	if _, err := r.ReadAt(boot, 0); err != nil {
		return ntfsGeometry{}, nil, err
	}
	if string(boot[3:11]) != "NTFS    " {
		return ntfsGeometry{}, nil, errors.New("no NTFS boot sector")
	}
	sector := int64(le.Uint16(boot[0x0b:0x0d]))
	perCluster := int64(boot[0x0d])
	if perCluster > 0x80 {
		// Large clusters are stored as a negative power of two.
		perCluster = 1 << (256 - perCluster)
	}
	geo := ntfsGeometry{cluster: sector * perCluster}
	geo.clusters = i64(boot[0x28:0x30]) * sector / geo.cluster
	ctx, err := ntfs.GetNTFSContext(r, 0)
	if err != nil {
		return ntfsGeometry{}, nil, fmt.Errorf("read NTFS: %w", err)
	}
	defer ctx.Close()
	data, err := ntfs.GetDataForPath(ctx, "$Bitmap")
	if err != nil {
		return ntfsGeometry{}, nil, fmt.Errorf("read $Bitmap: %w", err)
	}
	bm := make([]byte, (geo.clusters+7)/8)
	if n, err := data.ReadAt(bm, 0); n < len(bm) && err != nil {
		return ntfsGeometry{}, nil, fmt.Errorf("read $Bitmap: %w", err)
	}
	return geo, bitmapRuns(bm, 0, geo.clusters), nil
}

// fileClusters lists the clusters a file occupies on its volume.
func fileClusters(path string) ([]Range, error) {
	h, err := openDevice(path, windows.FILE_READ_ATTRIBUTES, windows.FILE_FLAG_BACKUP_SEMANTICS)
	if err != nil {
		return nil, err
	}
	defer windows.CloseHandle(h) //nolint:errcheck // read-only query handle
	const outLen = 64 << 10
	in := make([]byte, 8)
	out := make([]byte, outLen)
	var runs []Range
	for {
		var n uint32
		err := windows.DeviceIoControl(h, fsctlGetRetrievalPointers, &in[0], 8, &out[0], outLen, &n, nil)
		if errors.Is(err, windows.ERROR_HANDLE_EOF) {
			return runs, nil
		}
		if err != nil && !errors.Is(err, windows.ERROR_MORE_DATA) {
			return nil, err
		}
		extents, next := retrievalRuns(out[:n])
		runs = append(runs, extents...)
		if err == nil {
			return runs, nil
		}
		putI64(in, next)
	}
}

// retrievalRuns reads a RETRIEVAL_POINTERS_BUFFER into cluster ranges and
// returns the VCN the next call starts at. Extents without clusters, holes in
// sparse or compressed files, are left out.
func retrievalRuns(b []byte) (runs []Range, next int64) {
	if len(b) < 16 {
		return nil, 0
	}
	count := int(le.Uint32(b[0:4]))
	vcn := i64(b[8:16])
	for i := 0; i < count && 16+(i+1)*16 <= len(b); i++ {
		e := b[16+i*16:]
		nextVcn := i64(e[0:8])
		lcn := i64(e[8:16])
		if lcn >= 0 {
			runs = append(runs, Range{Off: lcn, Len: nextVcn - vcn})
		}
		vcn = nextVcn
	}
	return runs, vcn
}
