package diskimage

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
)

// ImageFile is a raw disk image that stands in for a disk: in tests, in
// restore drills and for images read from a stick.
type ImageFile struct {
	Path     string
	Identity Identity
	// Used lists the ranges that hold data; nil means the whole image.
	Used []Range
}

// ImageSource is a Source over raw image files.
type ImageSource struct {
	Images []ImageFile
}

// List returns the identities of the images, with Size taken from the file.
func (s ImageSource) List(context.Context) ([]Identity, error) {
	out := make([]Identity, 0, len(s.Images))
	for _, img := range s.Images {
		id, err := imageIdentity(img)
		if err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, nil
}

// Open opens the images whose identity matches one of disks by serial and
// GUID, in the order of disks.
func (s ImageSource) Open(_ context.Context, disks []Identity) ([]Disk, error) {
	var out []Disk
	fail := func(err error) ([]Disk, error) {
		for _, d := range out {
			_ = d.Close()
		}
		return nil, err
	}
	for _, want := range disks {
		i := slices.IndexFunc(s.Images, func(img ImageFile) bool {
			return img.Identity.Serial == want.Serial && img.Identity.GUID == want.GUID
		})
		if i < 0 {
			return fail(fmt.Errorf("disk %s is not attached", want.Serial))
		}
		d, err := OpenImage(s.Images[i])
		if err != nil {
			return fail(err)
		}
		out = append(out, d)
	}
	return out, nil
}

func imageIdentity(img ImageFile) (Identity, error) {
	fi, err := os.Stat(img.Path)
	if err != nil {
		return Identity{}, err
	}
	id := img.Identity
	id.Size = fi.Size()
	if id.Sector == 0 {
		id.Sector = 512
	}
	return id, nil
}

// ImageDisk is a Disk over a raw image file.
type ImageDisk struct {
	*os.File
	layout Layout
	used   []Range
}

// OpenImage opens img for reading and reads its partition table.
func OpenImage(img ImageFile) (*ImageDisk, error) {
	id, err := imageIdentity(img)
	if err != nil {
		return nil, err
	}
	f, err := os.Open(img.Path)
	if err != nil {
		return nil, err
	}
	l, err := ReadLayout(f, id)
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	if img.Identity.GUID != "" {
		l.Identity.GUID = img.Identity.GUID
	}
	used := img.Used
	if used == nil {
		used = []Range{{Off: 0, Len: id.Size}}
	}
	return &ImageDisk{File: f, layout: l, used: normalizeRanges(used, id.Size)}, nil
}

// Layout returns the partition table read when the image was opened.
func (d *ImageDisk) Layout() Layout { return d.layout }

// Used returns the ranges the image was opened with.
func (d *ImageDisk) Used(context.Context) ([]Range, error) { return slices.Clone(d.used), nil }

// ImageTarget is a Target that writes a raw image file. It reads back too,
// which a two-way restore needs.
type ImageTarget struct {
	*os.File
	id Identity
}

// CreateImageTarget opens path as a disk of id.Size bytes, creating a sparse
// file when there is none.
func CreateImageTarget(path string, id Identity) (*ImageTarget, error) {
	if id.Size <= 0 {
		return nil, errors.New("target image needs a size")
	}
	if id.Sector == 0 {
		id.Sector = 512
	}
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600) //nolint:gosec // G304: the caller picks the image file
	if err != nil {
		return nil, err
	}
	fi, err := f.Stat()
	if err == nil && fi.Size() != id.Size {
		err = f.Truncate(id.Size)
	}
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	return &ImageTarget{File: f, id: id}, nil
}

// Identity returns the identity the target was created with.
func (t *ImageTarget) Identity() Identity { return t.id }
