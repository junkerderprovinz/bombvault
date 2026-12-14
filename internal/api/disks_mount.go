package api

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"mime"
	"net/http"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/junkerderprovinz/bombvault/internal/diskimage"
)

// ImageMounter shows an image as a drive or a folder of this computer, which
// the system's own file manager can open.
type ImageMounter interface {
	// Available reports whether mounting works here, and when it does not,
	// what is missing.
	Available() (ok bool, missing string)
	// Mount shows tree under label and returns the mount.
	Mount(label string, tree *diskimage.Tree) (MountedImage, error)
}

// MountedImage is an image shown as a drive or a folder.
type MountedImage interface {
	// Point is the drive letter or the folder the image shows up at.
	Point() string
	Unmount() error
}

var (
	errMountUnavailable = errors.New("this computer has nothing to mount an image with")
	errNotMounted       = errors.New("this image is not mounted")
	errImageNoFile      = errors.New("this is not a file of the image, so there is nothing to download")
)

// SetImageMounter gives the service what mounts an image on this computer.
func (s *Service) SetImageMounter(m ImageMounter) {
	s.disks.mu.Lock()
	defer s.disks.mu.Unlock()
	s.disks.mounter = m
}

// mountView is a mounted image as the Restore page lists it.
type mountView struct {
	Image string `json:"image"`
	Point string `json:"point"`
}

// MountState tells whether this computer has a way to mount images, whether
// it works right now and what is mounted.
func (s *Service) MountState() (supported, ok bool, missing string, mounts []mountView) {
	s.disks.mu.Lock()
	defer s.disks.mu.Unlock()
	mounts = []mountView{}
	for id, m := range s.disks.mounts {
		mounts = append(mounts, mountView{Image: id, Point: m.Point()})
	}
	slices.SortFunc(mounts, func(a, b mountView) int { return strings.Compare(a.Image, b.Image) })
	if s.disks.mounter == nil {
		return false, false, "", mounts
	}
	ok, missing = s.disks.mounter.Available()
	return true, ok, missing, mounts
}

// MountImage shows the file systems of an image as a drive or a folder, or
// returns the mount the image has already.
func (s *Service) MountImage(ctx context.Context, snapID string) (string, error) {
	s.disks.mu.Lock()
	m, mounted := s.disks.mounts[snapID]
	mounter := s.disks.mounter
	s.disks.mu.Unlock()
	if mounted {
		return m.Point(), nil
	}
	if mounter == nil {
		return "", errMountUnavailable
	}
	if ok, missing := mounter.Available(); !ok {
		return "", fmt.Errorf("%w: %s", errMountUnavailable, missing)
	}
	// The mount outlives this request, so it gets volumes of its own.
	vols, err := s.imageVolumes(ctx, snapID)
	if err != nil {
		return "", err
	}
	named := make([]diskimage.NamedFileSystem, len(vols))
	for i, v := range vols {
		named[i] = diskimage.NamedFileSystem{Name: v.name, FS: v.vol}
	}
	m, err = mounter.Mount("BombVault image", diskimage.NewTree(named))
	if err != nil {
		return "", err
	}
	s.disks.mu.Lock()
	defer s.disks.mu.Unlock()
	if s.disks.mounts == nil {
		s.disks.mounts = map[string]MountedImage{}
	}
	s.disks.mounts[snapID] = m
	return m.Point(), nil
}

// UnmountImage lets go of the drive or folder of an image.
func (s *Service) UnmountImage(snapID string) error {
	s.disks.mu.Lock()
	m, ok := s.disks.mounts[snapID]
	delete(s.disks.mounts, snapID)
	s.disks.mu.Unlock()
	if !ok {
		return errNotMounted
	}
	return m.Unmount()
}

// UnmountImages lets go of every mounted image, as the app closes.
func (s *Service) UnmountImages() {
	s.disks.mu.Lock()
	mounts := s.disks.mounts
	s.disks.mounts = nil
	s.disks.mu.Unlock()
	for id, m := range mounts {
		if err := m.Unmount(); err != nil {
			log.Printf("api: disks: unmount %s: %v", id, err) //nolint:gosec // G706: a snapshot ID
		}
	}
}

// DownloadDiskImageFile copies the file at p of an image to w, once the
// header callback has been told its name and size. With check it stops
// there, which tells a download would work without sending the file.
func (s *Service) DownloadDiskImageFile(ctx context.Context, snapID, p string, check bool, header func(name string, size int64), w io.Writer) error {
	img, err := s.browseImage(ctx, snapID)
	if err != nil {
		return err
	}
	name, rel, _ := strings.Cut(strings.Trim(path.Clean("/"+p), "/"), "/")
	i := slices.IndexFunc(img.vols, func(v imageVolume) bool { return v.name == name })
	if i < 0 || rel == "" {
		return errImageNoFile
	}
	img.mu.Lock()
	defer img.mu.Unlock()
	r, size, err := img.vols[i].vol.Open(rel)
	if err != nil {
		log.Printf("api: disks: open %q of %s: %v", p, snapID, err) //nolint:gosec // G706: the path is %q-quoted
		return errImageNoFile
	}
	if c, ok := r.(io.Closer); ok {
		defer c.Close() //nolint:errcheck // a read-only stream
	}
	header(path.Base(rel), size)
	if check {
		return nil
	}
	_, err = io.Copy(w, r)
	return err
}

func (h *Handler) handleDownloadDiskImageFile(w http.ResponseWriter, r *http.Request) {
	check := r.URL.Query().Get("check") == "1"
	started := false
	err := h.svc.DownloadDiskImageFile(r.Context(), r.PathValue("id"), r.URL.Query().Get("path"), check, func(name string, size int64) {
		if check {
			return
		}
		started = true
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
		w.Header().Set("Content-Length", strconv.FormatInt(size, 10))
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "no-store")
	}, w)
	switch {
	case err == nil && check:
		writeJSON(w, http.StatusOK, okEnvelope(nil))
	case err == nil:
	case !started:
		writeJSON(w, http.StatusConflict, diskFail(err))
	default:
		// A response that ends cleanly would be saved as a whole file.
		log.Printf("api: disks: download of %q from %s broke off: %v", r.URL.Query().Get("path"), r.PathValue("id"), err) //nolint:gosec // G706: the path is %q-quoted
		panic(http.ErrAbortHandler)
	}
}

func (h *Handler) handleMountState(w http.ResponseWriter, _ *http.Request) {
	supported, ok, missing, mounts := h.svc.MountState()
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"supported": supported, "available": ok, "reason": missing, "mounts": mounts}))
}

func (h *Handler) handleMountImage(w http.ResponseWriter, r *http.Request) {
	point, err := h.svc.MountImage(r.Context(), r.PathValue("id"))
	if err != nil {
		writeJSON(w, http.StatusConflict, diskFail(err))
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"point": point}))
}

func (h *Handler) handleUnmountImage(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.UnmountImage(r.PathValue("id")); err != nil {
		writeJSON(w, http.StatusConflict, diskFail(err))
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(nil))
}
