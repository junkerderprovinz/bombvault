package rescue

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/diskimage"
	"github.com/junkerderprovinz/bombvault/internal/paths"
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
	ErrNoFolder  = errors.New("this folder isn't in the image")
	ErrNotStick  = errors.New("files go into a folder on a stick or disk plugged in for them")
)

// listCap is the most entries one listing returns; a bigger folder comes in
// pages.
const listCap = 1000

// mountAs is how the kernel mounts each file system the stick can browse:
// read only, and without replaying a journal, which the read-only device
// could not take.
var mountAs = map[string][2]string{
	"ext2":  {"ext4", "ro,noload"},
	"ext3":  {"ext4", "ro,noload"},
	"ext4":  {"ext4", "ro,noload"},
	"xfs":   {"xfs", "ro,norecovery"},
	"btrfs": {"btrfs", "ro,rescue=nologreplay"},
	"ntfs":  {"ntfs3", "ro"},
	"vfat":  {"vfat", "ro"},
	"exfat": {"exfat", "ro"},
}

// fileSystemOf names the file system at the start of r by its signature, ""
// when it is none the stick can browse, such as BitLocker, LUKS or LVM.
func fileSystemOf(r io.ReaderAt) string {
	at := func(off int64, sig string) bool {
		b := make([]byte, len(sig))
		_, err := r.ReadAt(b, off)
		return err == nil && string(b) == sig
	}
	switch {
	case at(3, "NTFS    "):
		return "ntfs"
	case at(3, "EXFAT   "):
		return "exfat"
	case at(82, "FAT32   "), at(54, "FAT16   "), at(54, "FAT12   "):
		return "vfat"
	case at(0, "XFSB"):
		return "xfs"
	case at(0x10040, "_BHRfS_M"):
		return "btrfs"
	case at(1024+56, "\x53\xef"):
		return "ext4"
	}
	return ""
}

// browse is an image whose partitions the kernel has mounted through NBD.
type browse struct {
	id      string
	server  *nbdServer
	devices []string
	mounts  []string
	vols    []volume
	stop    context.CancelFunc
}

// volume is a mounted file system of an image, named the way its paths
// begin.
type volume struct {
	name string
	dir  string
}

// openImage mounts the partitions of the found image id read only, unless
// they are mounted already. One image is open at a time: the kernel has a
// handful of NBD devices. The caller holds imageMu.
func (s *Service) openImage(ctx context.Context, id string) (*browse, error) {
	s.mu.Lock()
	img, ok := s.images[id]
	open := s.browsing
	s.mu.Unlock()
	if !ok {
		return nil, ErrNoImage
	}
	if open != nil && open.id == id {
		return open, nil
	}
	if err := s.closeImage(ctx); err != nil {
		log.Printf("rescue: letting the last image go: %v", err)
	}

	// The image stays open across requests, so it reads under a context of
	// its own.
	bctx, stop := context.WithCancel(context.Background())
	b := &browse{id: id, stop: stop}
	exports := map[string]*io.SectionReader{}
	var order []string
	names := map[string]string{}
	taken := map[string]bool{}
	for i, l := range img.Disks {
		rd, err := s.Catalog.Open(bctx, img, i)
		if err != nil {
			stop()
			return nil, err
		}
		for _, p := range l.Partitions {
			sr := io.NewSectionReader(rd, p.Start, p.Size)
			fsys := p.FS
			if _, ok := mountAs[fsys]; !ok {
				fsys = fileSystemOf(sr)
			}
			if fsys == "" {
				continue
			}
			export := fmt.Sprintf("d%dp%d", i, p.Index)
			name := cmp.Or(p.Label, p.Name, fmt.Sprintf("Partition %d", p.Index))
			if len(img.Disks) > 1 {
				name = cmp.Or(l.Identity.Model, l.Identity.Serial) + " " + name
			}
			name = strings.NewReplacer("/", "-", "\\", "-").Replace(name)
			for base, n := name, 2; taken[name]; n++ {
				name = fmt.Sprintf("%s (%d)", base, n)
			}
			taken[name] = true
			exports[export], names[export] = sr, name+"\x00"+fsys
			order = append(order, export)
		}
	}
	if len(order) == 0 {
		stop()
		return nil, ErrNoVolumes
	}
	srv, err := serveNBD(exports)
	if err != nil {
		stop()
		return nil, err
	}
	b.server = srv
	host, port, _ := net.SplitHostPort(srv.Addr())
	if _, err := s.Run.Run(ctx, "modprobe", "nbd"); err != nil {
		log.Printf("rescue: loading nbd: %v", err)
	}
	for _, export := range order {
		name, fsys, _ := strings.Cut(names[export], "\x00")
		dev := s.freeNBD(b.devices)
		if dev == "" {
			break
		}
		if err := s.connectNBD(ctx, export, host, port, dev); err != nil {
			log.Printf("rescue: connecting %s: %v", export, err)
			continue
		}
		b.devices = append(b.devices, dev)
		dir := filepath.Join(s.Work, "image", name)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			continue
		}
		as := mountAs[fsys]
		if _, err := s.Run.Run(ctx, "mount", "-t", as[0], "-o", as[1], dev, dir); err != nil {
			log.Printf("rescue: mounting %s of the image: %v", name, err)
			continue
		}
		b.mounts = append(b.mounts, dir)
		b.vols = append(b.vols, volume{name: name, dir: dir})
	}
	s.mu.Lock()
	s.browsing = b
	s.mu.Unlock()
	if len(b.vols) == 0 {
		return nil, ErrNoVolumes
	}
	return b, nil
}

// connectNBD attaches export to dev, trying again for a few seconds: udev
// holds each device modprobe made or a disconnect freed open while it probes
// it, and the kernel refuses to connect a device anyone has open.
func (s *Service) connectNBD(ctx context.Context, export, host, port, dev string) error {
	_, err := s.Run.Run(ctx, "nbd-client", "-N", export, "-readonly", host, port, dev)
	for range 10 {
		if err == nil {
			return nil
		}
		select {
		case <-ctx.Done():
			return err
		case <-time.After(300 * time.Millisecond):
		}
		_, err = s.Run.Run(ctx, "nbd-client", "-N", export, "-readonly", host, port, dev)
	}
	return err
}

// freeNBD is the first NBD device no client holds and taken does not name,
// "" when all are in use.
func (s *Service) freeNBD(taken []string) string {
	for n := range 16 {
		dev := fmt.Sprintf("/dev/nbd%d", n)
		if slices.Contains(taken, dev) {
			continue
		}
		if _, err := os.Stat(filepath.Join(s.Root, "sys", "block", fmt.Sprintf("nbd%d", n), "pid")); err != nil {
			return dev
		}
	}
	return ""
}

// closeImage unmounts the open image and lets its NBD devices go. The
// caller holds imageMu.
func (s *Service) closeImage(ctx context.Context) error {
	s.mu.Lock()
	b := s.browsing
	s.browsing = nil
	s.mu.Unlock()
	if b == nil {
		return nil
	}
	var errs []error
	for _, dir := range slices.Backward(b.mounts) {
		if _, err := s.Run.Run(ctx, "umount", dir); err != nil {
			errs = append(errs, err)
		}
	}
	for _, dev := range b.devices {
		if _, err := s.Run.Run(ctx, "nbd-client", "-d", dev); err != nil {
			errs = append(errs, err)
		}
	}
	if b.server != nil {
		errs = append(errs, b.server.Close())
	}
	b.stop()
	return errors.Join(errs...)
}

// Files lists what the folder at dir of the found image id holds, each path
// starting with the volume's name, or the volumes when dir is the root. A
// folder bigger than listCap comes in pages: next names the entry the
// following page starts after.
func (s *Service) Files(ctx context.Context, id, dir, after string) (files []FileView, next string, err error) {
	s.imageMu.Lock()
	defer s.imageMu.Unlock()
	b, err := s.openImage(ctx, id)
	if err != nil {
		return nil, "", err
	}
	dir = strings.Trim(path.Clean("/"+dir), "/")
	files = []FileView{}
	if dir == "" {
		for _, v := range b.vols {
			files = append(files, FileView{Path: "/" + v.name, Type: "dir"})
		}
		return files, "", nil
	}
	name, rel, _ := strings.Cut(dir, "/")
	i := slices.IndexFunc(b.vols, func(v volume) bool { return v.name == name })
	if i < 0 {
		return nil, "", ErrNoFolder
	}
	root, err := os.OpenRoot(b.vols[i].dir)
	if err != nil {
		return nil, "", err
	}
	defer root.Close() //nolint:errcheck // read only
	entries, err := fs.ReadDir(root.FS(), cmp.Or(rel, "."))
	if err != nil {
		return nil, "", ErrNoFolder
	}
	var all []diskimage.Entry
	for _, e := range entries {
		switch {
		case e.IsDir():
			all = append(all, diskimage.Entry{Path: path.Join("/", name, rel, e.Name()), Dir: true})
		case e.Type().IsRegular():
			if info, err := e.Info(); err == nil {
				all = append(all, diskimage.Entry{Path: path.Join("/", name, rel, e.Name()), Size: info.Size()})
			}
		}
	}
	page, more := diskimage.Page(all, after, listCap)
	for _, e := range page {
		f := FileView{Path: e.Path, Type: "file", Size: e.Size}
		if e.Dir {
			f.Type = "dir"
		}
		files = append(files, f)
	}
	if more {
		next = path.Base(page[len(page)-1].Path)
	}
	return files, next, nil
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
	s.imageMu.Lock()
	defer s.imageMu.Unlock()
	b, err := s.openImage(ctx, id)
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
	for _, p := range picked {
		name, rel, _ := strings.Cut(strings.Trim(path.Clean("/"+p), "/"), "/")
		i := slices.IndexFunc(b.vols, func(v volume) bool { return v.name == name })
		if i < 0 {
			continue
		}
		src, err := os.OpenRoot(b.vols[i].dir)
		if err != nil {
			return count, err
		}
		err = fs.WalkDir(src.FS(), cmp.Or(rel, "."), func(p string, e fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if err := ctx.Err(); err != nil {
				return err
			}
			to := path.Join(name, p)
			switch {
			case e.IsDir():
				return dst.MkdirAll(to, 0o755)
			case e.Type().IsRegular():
				if err := copyOut(src, dst, p, to); err != nil {
					return err
				}
				count++
			}
			return nil
		})
		_ = src.Close()
		if err != nil {
			return count, err
		}
	}
	if count == 0 {
		return 0, errors.New("none of the picked paths is in this image")
	}
	return count, nil
}

// LinkError refuses a target behind a link that leads off the stick, in the
// words a restore uses for the same case.
type LinkError struct {
	Folder string
}

func (e *LinkError) Error() string {
	return fmt.Sprintf("%s is behind a link, and BombVault doesn't read or write through links. Choose the folder the link points to instead", e.Folder)
}

// stickFolder opens target, creating it, once it lies inside a partition
// the stick mounted writable.
func (s *Service) stickFolder(target string) (*os.Root, error) {
	rel, ok := strings.CutPrefix(path.Clean("/"+filepath.ToSlash(target)), "/media/")
	part, _, _ := strings.Cut(rel, "/")
	if !ok || !s.writable(part) {
		return nil, ErrNotStick
	}
	if _, err := paths.ResolveForWrite(s.media(), rel); errors.Is(err, paths.ErrLinkEscape) {
		return nil, &LinkError{Folder: "/media/" + rel}
	} else if err != nil {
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

func copyOut(src, dst *os.Root, from, to string) error {
	if err := dst.MkdirAll(path.Dir(to), 0o755); err != nil {
		return err
	}
	r, err := src.Open(from)
	if err != nil {
		return err
	}
	defer r.Close() //nolint:errcheck // read only
	f, err := dst.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, r); err != nil {
		_ = f.Close()
		return fmt.Errorf("copy %s: %w", from, err)
	}
	return f.Close()
}
