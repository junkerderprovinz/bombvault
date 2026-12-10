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
	"strings"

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
	vol  *diskimage.Volume
}

// imageCacheBytes bounds the segments one browse keeps in memory.
const imageCacheBytes = 128 << 20

var (
	errImageNoVolumes = errors.New("this image holds no partition BombVault can read files from")
	errImageNoFiles   = errors.New("pick the files to copy out")
)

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
		rd, err := diskimage.OpenReader(ctx, repo, snapID, d.Manifest.Key, max(2, int(imageCacheBytes/d.Manifest.Segment)))
		if err != nil {
			return nil, err
		}
		for _, p := range d.Layout.Partitions {
			vol, err := diskimage.OpenVolume(rd, p.Start, p.Size)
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

// ListDiskImageFiles lists every file and folder of the volumes of an image,
// each path starting with the volume's name.
func (s *Service) ListDiskImageFiles(ctx context.Context, snapID string) ([]imageFileView, error) {
	vols, err := s.imageVolumes(ctx, snapID)
	if err != nil {
		return nil, err
	}
	var out []imageFileView
	for _, v := range vols {
		out = append(out, imageFileView{Path: "/" + v.name, Type: "dir"})
		err := v.vol.Walk(func(e diskimage.Entry) error {
			f := imageFileView{Path: "/" + v.name + "/" + e.Path, Type: "file", Size: e.Size}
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

// ExtractDiskImageFiles copies the picked files and folders of an image into
// target, a folder below the host mount, keeping their paths. It returns how
// many files it wrote.
func (s *Service) ExtractDiskImageFiles(ctx context.Context, snapID string, picked []string, target string) (int, error) {
	if len(picked) == 0 {
		return 0, errImageNoFiles
	}
	dir, err := paths.ResolveForWrite(s.cfg.HostMountRoot, strings.TrimSpace(target))
	if err != nil || strings.TrimSpace(target) == "" {
		return 0, errors.New("invalid target folder: must be a relative subpath under the host mount")
	}
	if err := s.guardRestoreFolder(dir); err != nil {
		return 0, err
	}
	vols, err := s.imageVolumes(ctx, snapID)
	if err != nil {
		return 0, err
	}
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

func copyImageFile(root *os.Root, vol *diskimage.Volume, src, dst string) error {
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
