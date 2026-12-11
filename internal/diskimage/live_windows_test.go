package diskimage_test

import (
	"archive/tar"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/backup"
	"github.com/junkerderprovinz/bombvault/internal/diskimage"
	"github.com/junkerderprovinz/bombvault/internal/ipc"
	"golang.org/x/sys/windows"
)

// TestTheRunningSystemDiskRestoresOntoAnEmptyDisk images the disk Windows
// runs from and writes it onto disk BOMBVAULT_LIVE_TARGET, staging in
// BOMBVAULT_LIVE_WORK on a third disk. With BOMBVAULT_LIVE_PIPE set it reads
// through the imager service at that pipe. It belongs in a throwaway VM.
func TestTheRunningSystemDiskRestoresOntoAnEmptyDisk(t *testing.T) {
	target, work := os.Getenv("BOMBVAULT_LIVE_TARGET"), os.Getenv("BOMBVAULT_LIVE_WORK")
	if target == "" || work == "" {
		t.Skip("set BOMBVAULT_LIVE_TARGET and BOMBVAULT_LIVE_WORK inside a test VM")
	}
	n, err := strconv.Atoi(target)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	local := diskimage.NewSource(filepath.Join(work, "vss"))
	src := liveSource(filepath.Join(work, "vss"))
	sys, err := diskimage.SystemDiskForTest()
	if err != nil {
		t.Fatal(err)
	}
	// Once the copy carries the same IDs, the original can no longer be
	// found by them.
	want, err := local.(diskimage.Describer).Describe(ctx, sys)
	if err != nil {
		t.Fatal(err)
	}
	repo := &dirRepo{root: filepath.Join(work, "repo")}
	start := time.Now()
	res, err := diskimage.Backup(ctx, diskimage.BackupOptions{
		SetID:    "live",
		Source:   src,
		Disks:    []diskimage.Identity{sys},
		Repo:     repo,
		StageDir: filepath.Join(work, "stage"),
		CacheDir: filepath.Join(work, "cache"),
		Budget:   1 << 50,
		Now:      time.Now,
	})
	if err != nil {
		t.Fatal(err)
	}
	d := res.Disks[0]
	t.Logf("backup of %s (%d bytes) in %s: mode %s, used %d, stored %d", sys.Model, sys.Size, time.Since(start).Round(time.Second), d.Mode, d.Used, d.Stored)

	tid, err := diskimage.IdentifyForTest(n)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := diskimage.PlanRestore(ctx, repo, res.Summary.SnapshotID, d.Key, tid, "")
	if err != nil {
		t.Fatal(err)
	}
	tgt, err := local.(targetOpener).OpenTarget(ctx, tid)
	if err != nil {
		t.Fatal(err)
	}
	start = time.Now()
	r, err := diskimage.Restore(ctx, diskimage.RestoreOptions{Repo: repo, Plan: plan, Target: tgt})
	if cerr := tgt.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("restore onto disk %d in %s: wrote %d bytes", n, time.Since(start).Round(time.Second), r.Written)

	// The boot entries find Windows by these IDs, so the copy has to keep
	// them even with the original still attached.
	f, err := os.Open(fmt.Sprintf(`\\.\PhysicalDrive%d`, n))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close() //nolint:errcheck // read-only
	got, err := diskimage.ReadLayout(f, tid)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.EqualFold(got.Identity.GUID, want.Identity.GUID) {
		t.Errorf("the copy has disk ID %s, the original %s", got.Identity.GUID, want.Identity.GUID)
	}
	for i, p := range want.Partitions {
		if i >= len(got.Partitions) || !strings.EqualFold(got.Partitions[i].GUID, p.GUID) {
			t.Errorf("partition %d of the copy lost its ID %s", p.Index, p.GUID)
		}
	}
}

// liveSource reads through the imager service at BOMBVAULT_LIVE_PIPE when it
// is set, so a test run in a test VM takes the way the app takes.
func liveSource(state string) diskimage.Source {
	if pipe := os.Getenv("BOMBVAULT_LIVE_PIPE"); pipe != "" {
		return diskimage.Remote(func(ctx context.Context) (net.Conn, error) { return ipc.Dial(ctx, ipc.At(pipe)) })
	}
	return diskimage.NewSource(state)
}

type targetOpener interface {
	OpenTarget(context.Context, diskimage.Identity) (diskimage.Target, error)
}

// dirRepo keeps each snapshot as a folder with a copy of the staged files.
// It takes no parent, which a first run in one restic call never has. The
// core turns staged files into placeholders after a run, so links would not
// do.
type dirRepo struct {
	root string
	next int
}

func (r *dirRepo) Backup(_ context.Context, dir, parent string, tags []string) (backup.BlockBackup, error) {
	if parent != "" {
		return backup.BlockBackup{}, errors.New("dirRepo takes no parent")
	}
	r.next++
	id := fmt.Sprintf("%064x", r.next)
	dst := filepath.Join(r.root, id)
	if err := os.MkdirAll(r.root, 0o700); err != nil {
		return backup.BlockBackup{}, err
	}
	var out backup.BlockBackup
	err := filepath.WalkDir(dir, func(p string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		if e.IsDir() {
			return os.MkdirAll(filepath.Join(dst, "data", rel), 0o700)
		}
		fi, err := e.Info()
		if err != nil {
			return err
		}
		out.New++
		out.Summary.Bytes += fi.Size()
		return copyFile(p, filepath.Join(dst, "data", rel))
	})
	if err != nil {
		return backup.BlockBackup{}, err
	}
	meta := fmt.Sprintf("%s\n%s\n", time.Now().Format(time.RFC3339Nano), strings.Join(tags, ","))
	if err := os.WriteFile(filepath.Join(dst, "meta"), []byte(meta), 0o600); err != nil {
		return backup.BlockBackup{}, err
	}
	out.Summary.SnapshotID = id
	return out, nil
}

func (r *dirRepo) Snapshots(_ context.Context, tag string) ([]diskimage.Snapshot, error) {
	entries, err := os.ReadDir(r.root)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []diskimage.Snapshot
	for _, e := range entries {
		b, err := os.ReadFile(filepath.Join(r.root, e.Name(), "meta"))
		if err != nil {
			continue
		}
		lines := strings.Split(string(b), "\n")
		at, _ := time.Parse(time.RFC3339Nano, lines[0])
		tags := strings.Split(lines[1], ",")
		if slices.Contains(tags, tag) {
			out = append(out, diskimage.Snapshot{ID: e.Name(), Time: at, Tags: tags})
		}
	}
	return out, nil
}

func (r *dirRepo) path(id, p string) string {
	return filepath.Join(r.root, id, "data", filepath.FromSlash(strings.TrimPrefix(p, "/")))
}

func (r *dirRepo) Files(_ context.Context, id, dir string) ([]backup.BlockNode, error) {
	base := r.path(id, dir)
	var out []backup.BlockNode
	err := filepath.WalkDir(base, func(p string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		fi, err := e.Info()
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(base, p)
		out = append(out, backup.BlockNode{Name: filepath.ToSlash(rel), Size: fi.Size(), Mtime: fi.ModTime()})
		return nil
	})
	return out, err
}

func (r *dirRepo) Dump(_ context.Context, id, p string, w io.Writer) error {
	full := r.path(id, p)
	fi, err := os.Stat(full)
	if err != nil {
		return err
	}
	if !fi.IsDir() {
		f, err := os.Open(full) //nolint:gosec // a file of the test's own repository
		if err != nil {
			return err
		}
		defer f.Close() //nolint:errcheck // read only
		_, err = io.Copy(w, f)
		return err
	}
	tw := tar.NewWriter(w)
	base := path.Clean(strings.TrimPrefix(p, "/"))
	err = filepath.WalkDir(full, func(fp string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		fi, err := e.Info()
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(full, fp)
		if err := tw.WriteHeader(&tar.Header{Name: path.Join(base, filepath.ToSlash(rel)), Mode: 0o600, Size: fi.Size(), Typeflag: tar.TypeReg}); err != nil {
			return err
		}
		f, err := os.Open(fp) //nolint:gosec // a file of the test's own repository
		if err != nil {
			return err
		}
		defer f.Close() //nolint:errcheck // read only
		_, err = io.Copy(tw, f)
		return err
	})
	if err != nil {
		return err
	}
	return tw.Close()
}

func (r *dirRepo) Forget(_ context.Context, ids []string) error {
	for _, id := range ids {
		if err := os.RemoveAll(filepath.Join(r.root, id)); err != nil {
			return err
		}
	}
	return nil
}

// copyFile copies a staged segment into a sparse file, skipping the runs of
// zeros most segments of a disk are.
func copyFile(from, to string) error {
	in, err := os.Open(from) //nolint:gosec // a staged file of the test
	if err != nil {
		return err
	}
	defer in.Close()          //nolint:errcheck // read only
	out, err := os.Create(to) //nolint:gosec // inside the test's own repository
	if err != nil {
		return err
	}
	var ret uint32
	if err := windows.DeviceIoControl(windows.Handle(out.Fd()), windows.FSCTL_SET_SPARSE, nil, 0, nil, 0, &ret, nil); err != nil {
		_ = out.Close()
		return err
	}
	buf := make([]byte, 1<<20)
	var off int64
	for {
		n, err := io.ReadFull(in, buf)
		if n > 0 && slices.ContainsFunc(buf[:n], func(b byte) bool { return b != 0 }) {
			if _, werr := out.WriteAt(buf[:n], off); werr != nil {
				_ = out.Close()
				return werr
			}
		}
		off += int64(n)
		if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
			break
		}
		if err != nil {
			_ = out.Close()
			return err
		}
	}
	if err := out.Truncate(off); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}

// TestTheImagerAnswersOnlyAdministrators asks the imager service at
// BOMBVAULT_LIVE_PIPE for the disks and expects what BOMBVAULT_LIVE_EXPECT
// says the user running the test gets: "disks" or "refused". It belongs in a
// test VM, run once as a standard user and once as an administrator who has
// not elevated.
func TestTheImagerAnswersOnlyAdministrators(t *testing.T) {
	pipe, expect := os.Getenv("BOMBVAULT_LIVE_PIPE"), os.Getenv("BOMBVAULT_LIVE_EXPECT")
	if pipe == "" || expect == "" {
		t.Skip("set BOMBVAULT_LIVE_PIPE and BOMBVAULT_LIVE_EXPECT inside a test VM")
	}
	src := diskimage.Remote(func(ctx context.Context) (net.Conn, error) { return ipc.Dial(ctx, ipc.At(pipe)) })
	ids, err := src.List(context.Background())
	switch expect {
	case "refused":
		if !errors.Is(err, diskimage.ErrNotAllowed) {
			t.Fatalf("got %d disks and %v, want ErrNotAllowed", len(ids), err)
		}
	case "disks":
		if err != nil || len(ids) == 0 {
			t.Fatalf("got %d disks and %v", len(ids), err)
		}
	default:
		t.Fatalf("BOMBVAULT_LIVE_EXPECT %q is neither disks nor refused", expect)
	}
	t.Logf("%s: %d disks, %v", expect, len(ids), err)
}
