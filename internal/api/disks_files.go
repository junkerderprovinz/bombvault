package api

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/diskimage"
	"github.com/junkerderprovinz/bombvault/internal/hostfs"
	"github.com/junkerderprovinz/bombvault/internal/paths"
)

// imageFileView is a file or folder of an image as the Restore page lists it.
type imageFileView struct {
	Path string `json:"path"`
	Type string `json:"type"`
	Size int64  `json:"size,omitempty"`
}

// imageVolume is a file system of an image the page can browse, named the
// way its paths begin.
type imageVolume struct {
	name string
	vol  diskimage.FileSystem
}

// imageCacheBytes bounds the segments one open image keeps in memory.
const imageCacheBytes = 128 << 20

// An image stays open between the requests of one browse, so opening a folder
// does not read the volume's start again. Two at most, to compare two states,
// and none past a few idle minutes.
const (
	imagesOpen = 2
	imageIdle  = 10 * time.Minute
)

// imageListCap is the most entries one listing returns; a bigger folder comes
// in pages.
var imageListCap = 1000

var (
	errImageNoVolumes = errors.New("this image holds no partition BombVault can read files from")
	errImageNoFiles   = errors.New("pick the files to copy out")
	errImageNoFolder  = errors.New("this folder isn't in the image")
)

// openImage is an image whose volumes stay open between requests.
type openImage struct {
	mu   sync.Mutex // the NTFS parser and the readers' caches keep state that two requests must not share
	vols []imageVolume
	used time.Time
}

// browseImage returns the open volumes of an image, opening them on first use.
func (s *Service) browseImage(ctx context.Context, snapID string) (*openImage, error) {
	s.disks.mu.Lock()
	img, ok := s.disks.browsing[snapID]
	if ok {
		img.used = time.Now()
	}
	s.disks.mu.Unlock()
	if ok {
		return img, nil
	}
	vols, err := s.imageVolumes(ctx, snapID)
	if err != nil {
		return nil, err
	}
	img = &openImage{vols: vols, used: time.Now()}
	s.disks.mu.Lock()
	defer s.disks.mu.Unlock()
	if s.disks.browsing == nil {
		s.disks.browsing = map[string]*openImage{}
	}
	for id, o := range s.disks.browsing {
		if time.Since(o.used) > imageIdle {
			delete(s.disks.browsing, id)
		}
	}
	for len(s.disks.browsing) >= imagesOpen {
		oldest := ""
		for id, o := range s.disks.browsing {
			if oldest == "" || o.used.Before(s.disks.browsing[oldest].used) {
				oldest = id
			}
		}
		delete(s.disks.browsing, oldest)
	}
	s.disks.browsing[snapID] = img
	return img, nil
}

// imageVolumes opens every NTFS volume of an image. A volume is named after
// its label, with the disk's model in front when the image holds several.
func (s *Service) imageVolumes(ctx context.Context, snapID string) ([]imageVolume, error) {
	ref, err := s.findDiskImage(ctx, snapID)
	if err != nil {
		return nil, err
	}
	repoPath, mode, eng, err := s.diskHome(ctx, ref.set)
	if err != nil {
		return nil, err
	}
	repo := s.diskRepo(eng, repoPath, mode)
	var out []imageVolume
	taken := map[string]bool{}
	for _, d := range ref.disks {
		// The reader outlives this request, so it fetches under the service's
		// own context rather than the request's.
		rd, err := diskimage.OpenReader(s.StopContext(), repo, snapID, d.Manifest.Key, max(2, int(imageCacheBytes/d.Manifest.Segment)))
		if err != nil {
			return nil, err
		}
		for _, p := range d.Layout.Partitions {
			vol, err := diskimage.OpenFileSystem(rd, p.Start, p.Size)
			if err != nil {
				if !errors.Is(err, diskimage.ErrNoFileSystem) {
					log.Printf("api: disks: partition %d of %s: %v", p.Index, d.Manifest.Key, err) //nolint:gosec // G706: a disk key from the image
				}
				continue
			}
			name := cmp.Or(p.Label, p.Name, fmt.Sprintf("Partition %d", p.Index))
			if len(ref.disks) > 1 {
				name = cmp.Or(d.Manifest.Identity.Model, d.Manifest.Key) + " " + name
			}
			name = strings.NewReplacer("/", "-", "\\", "-").Replace(name)
			for base, i := name, 2; taken[name]; i++ {
				name = fmt.Sprintf("%s (%d)", base, i)
			}
			taken[name] = true
			out = append(out, imageVolume{name: name, vol: vol})
		}
	}
	if len(out) == 0 {
		return nil, errImageNoVolumes
	}
	return out, nil
}

// ListDiskImageFiles lists what the folder at dir of an image holds, its path
// starting with the volume's name, or the volumes when dir is the root. A
// folder bigger than imageListCap comes in pages: next names the entry the
// following page starts after.
func (s *Service) ListDiskImageFiles(ctx context.Context, snapID, dir, after string) (files []imageFileView, next string, err error) {
	img, err := s.browseImage(ctx, snapID)
	if err != nil {
		return nil, "", err
	}
	dir = strings.Trim(path.Clean("/"+dir), "/")
	if dir == "" {
		files = []imageFileView{}
		for _, v := range img.vols {
			files = append(files, imageFileView{Path: "/" + v.name, Type: "dir"})
		}
		return files, "", nil
	}
	name, rel, _ := strings.Cut(dir, "/")
	i := slices.IndexFunc(img.vols, func(v imageVolume) bool { return v.name == name })
	if i < 0 {
		return nil, "", errImageNoFolder
	}
	img.mu.Lock()
	entries, more, err := img.vols[i].vol.List(rel, after, imageListCap)
	img.mu.Unlock()
	if err != nil {
		log.Printf("api: disks: list %q of %s: %v", dir, snapID, err) //nolint:gosec // G706: the folder is %q-quoted
		return nil, "", errImageNoFolder
	}
	files = make([]imageFileView, 0, len(entries))
	for _, e := range entries {
		f := imageFileView{Path: "/" + name + "/" + e.Path, Type: "file", Size: e.Size}
		if e.Dir {
			f.Type, f.Size = "dir", 0
		}
		files = append(files, f)
	}
	if more {
		next = path.Base(entries[len(entries)-1].Path)
	}
	return files, next, nil
}

// ExtractDiskImageFiles copies the picked files and folders of an image into
// target, a folder below the host mount, keeping their paths. It returns how
// many files it wrote.
func (s *Service) ExtractDiskImageFiles(ctx context.Context, snapID string, picked []string, target string) (int, error) {
	if len(picked) == 0 {
		return 0, errImageNoFiles
	}
	const refused = "invalid target folder: must be a relative subpath under the host mount"
	target = strings.TrimSpace(target)
	if target == "" {
		return 0, errors.New(refused)
	}
	dir, err := paths.ResolveForWrite(s.cfg.HostMountRoot, target)
	if err != nil {
		return 0, s.folderRefusal(target, err, refused)
	}
	if err := s.guardRestoreFolder(dir); err != nil {
		return 0, err
	}
	img, err := s.browseImage(ctx, snapID)
	if err != nil {
		return 0, err
	}
	img.mu.Lock()
	defer img.mu.Unlock()
	vols := img.vols
	if err := makeRestoreFolder(ctx, hostfs.Native(dir), paths.EnsureDirReadable); err != nil {
		return 0, fmt.Errorf("create target folder: %w", err)
	}
	root, err := os.OpenRoot(hostfs.Native(dir))
	if err != nil {
		return 0, err
	}
	defer root.Close() //nolint:errcheck // closing the root of a finished copy reports nothing new

	count := 0
	for _, v := range vols {
		var inVol []string
		for _, p := range picked {
			p = path.Clean("/" + p)
			if rel, ok := strings.CutPrefix(p, "/"+v.name); ok && (rel == "" || rel[0] == '/') {
				inVol = append(inVol, strings.TrimPrefix(rel, "/"))
			}
		}
		var folders []string
		for _, p := range inVol {
			if p != "" {
				if err := copyImageFile(root, v.vol, p, path.Join(v.name, p)); err == nil {
					count++
					continue
				}
			}
			folders = append(folders, p)
		}
		if len(folders) == 0 {
			continue
		}
		err := v.vol.Walk(func(e diskimage.Entry) error {
			if err := ctx.Err(); err != nil {
				return err
			}
			if !under(e.Path, folders) {
				return nil
			}
			dst := path.Join(v.name, e.Path)
			if e.Dir {
				return root.MkdirAll(dst, 0o755)
			}
			if err := copyImageFile(root, v.vol, e.Path, dst); err != nil {
				return err
			}
			count++
			return nil
		})
		if err != nil {
			return count, err
		}
	}
	if count == 0 {
		return 0, errors.New("none of the picked paths is in this image")
	}
	return count, nil
}

// under reports whether p is one of picks or lies inside one. An empty pick
// is the whole volume.
func under(p string, picks []string) bool {
	for _, pick := range picks {
		if pick == "" || p == pick || strings.HasPrefix(p, pick+"/") {
			return true
		}
	}
	return false
}

func copyImageFile(root *os.Root, vol diskimage.FileSystem, src, dst string) error {
	if err := root.MkdirAll(path.Dir(dst), 0o755); err != nil {
		return err
	}
	r, _, err := vol.Open(src)
	if err != nil {
		return err
	}
	f, err := root.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, r); err != nil {
		_ = f.Close()
		return fmt.Errorf("copy %s: %w", src, err)
	}
	return f.Close()
}
