package rescue

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/junkerderprovinz/bombvault/internal/diskimage"
)

// FileView is a file or folder of an image as the files page lists it.
type FileView struct {
	Path string `json:"path"`
	Type string `json:"type"`
	Size int64  `json:"size,omitempty"`
}

var (
	ErrNoVolumes = errors.New("this image holds no partition the stick can read files from")
	ErrNoFiles   = errors.New("pick the files to copy out")
	ErrNotStick  = errors.New("files go into a folder on a stick or disk plugged in for them")
)

// volume is a file system of an image, named the way its paths begin.
type volume struct {
	name string
	vol  *diskimage.Volume
}

// volumes opens every NTFS volume of the found image id. A volume is named
// after its label, with the disk's model in front when the image holds
// several.
func (s *Service) volumes(ctx context.Context, id string) ([]volume, error) {
	s.mu.Lock()
	img, ok := s.images[id]
	s.mu.Unlock()
	if !ok {
		return nil, ErrNoImage
	}
	var out []volume
	taken := map[string]bool{}
	for i, l := range img.Disks {
		rd, err := s.Catalog.Open(ctx, img, i)
		if err != nil {
			return nil, err
		}
		for _, p := range l.Partitions {
			vol, err := diskimage.OpenVolume(rd, p.Start, p.Size)
			if err != nil {
				if !errors.Is(err, diskimage.ErrNoFileSystem) {
					log.Printf("rescue: partition %d of %s: %v", p.Index, l.Identity.Model, err) //nolint:gosec // G706: a model from the image
				}
				continue
			}
			name := cmp.Or(p.Label, p.Name, fmt.Sprintf("Partition %d", p.Index))
			if len(img.Disks) > 1 {
				name = cmp.Or(l.Identity.Model, l.Identity.Serial) + " " + name
			}
			name = strings.NewReplacer("/", "-", "\\", "-").Replace(name)
			for base, n := name, 2; taken[name]; n++ {
				name = fmt.Sprintf("%s (%d)", base, n)
			}
			taken[name] = true
			out = append(out, volume{name: name, vol: vol})
		}
	}
	if len(out) == 0 {
		return nil, ErrNoVolumes
	}
	return out, nil
}

// Files lists every file and folder of the found image id, each path
// starting with the name of its volume.
func (s *Service) Files(ctx context.Context, id string) ([]FileView, error) {
	vols, err := s.volumes(ctx, id)
	if err != nil {
		return nil, err
	}
	var out []FileView
	for _, v := range vols {
		out = append(out, FileView{Path: "/" + v.name, Type: "dir"})
		err := v.vol.Walk(func(e diskimage.Entry) error {
			f := FileView{Path: "/" + v.name + "/" + e.Path, Type: "file", Size: e.Size}
			if e.Dir {
				f.Type, f.Size = "dir", 0
			}
			out = append(out, f)
			return ctx.Err()
		})
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

// Extract copies the picked files and folders of the found image id into
// target, keeping their paths, and returns how many files it wrote. target
// is a folder as the folder browser names it from the root, and lies on a
// stick or disk mountSticks made writable: anything else is the stick's
// memory or a disk of the computer.
func (s *Service) Extract(ctx context.Context, id string, picked []string, target string) (int, error) {
	if len(picked) == 0 {
		return 0, ErrNoFiles
	}
	vols, err := s.volumes(ctx, id)
	if err != nil {
		return 0, err
	}
	if err := s.mountSticks(ctx); err != nil {
		return 0, err
	}
	dst, err := s.stickFolder(target)
	if err != nil {
		return 0, err
	}
	defer dst.Close() //nolint:errcheck // closing the folder of a finished copy reports nothing new

	count := 0
	for _, v := range vols {
		var inVol []string
		for _, p := range picked {
			p = path.Clean("/" + p)
			if rel, ok := strings.CutPrefix(p, "/"+v.name); ok && (rel == "" || rel[0] == '/') {
				inVol = append(inVol, strings.TrimPrefix(rel, "/"))
			}
		}
		if len(inVol) == 0 {
			continue
		}
		err := v.vol.Walk(func(e diskimage.Entry) error {
			if err := ctx.Err(); err != nil {
				return err
			}
			if !under(e.Path, inVol) {
				return nil
			}
			to := path.Join(v.name, e.Path)
			if e.Dir {
				return dst.MkdirAll(to, 0o755)
			}
			if err := copyOut(dst, v.vol, e.Path, to); err != nil {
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

// stickFolder opens target, creating it, once it lies inside a partition
// the stick mounted writable.
func (s *Service) stickFolder(target string) (*os.Root, error) {
	rel, ok := strings.CutPrefix(path.Clean("/"+filepath.ToSlash(target)), "/media/")
	part, _, _ := strings.Cut(rel, "/")
	if !ok || !s.writable(part) {
		return nil, ErrNotStick
	}
	media, err := os.OpenRoot(s.media())
	if err != nil {
		return nil, err
	}
	defer media.Close() //nolint:errcheck // only opens the folder below
	if err := media.MkdirAll(rel, 0o755); err != nil {
		return nil, err
	}
	return media.OpenRoot(rel)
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

func copyOut(root *os.Root, vol *diskimage.Volume, src, dst string) error {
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
