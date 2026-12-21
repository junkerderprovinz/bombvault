package locstate_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/locstate"
)

const gib = int64(1) << 30

func roomOf(free, total int64) locstate.RoomFunc {
	return func(context.Context, locstate.Location) (locstate.Room, error) {
		return locstate.Room{Free: free, Total: total}, nil
	}
}

func noRoom(context.Context, locstate.Location) (locstate.Room, error) {
	return locstate.Room{}, locstate.ErrNoRoom
}

func local(dir string) locstate.Location {
	return locstate.Location{ID: "path:x", Kind: locstate.KindLocal, Where: dir}
}

func TestAFolderThatIsThereWithRoomAnswers(t *testing.T) {
	p := locstate.Local{Room: roomOf(100*gib, 1000*gib)}
	if err := p.Probe(context.Background(), local(t.TempDir())); err != nil {
		t.Fatal(err)
	}
}

func TestAFolderThatTheFirstBackupCreatesAnswersThroughItsParent(t *testing.T) {
	p := locstate.Local{Room: roomOf(100*gib, 1000*gib)}
	dir := filepath.Join(t.TempDir(), "containers")
	if err := p.Probe(context.Background(), local(dir)); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); err == nil {
		t.Fatal("the probe created the folder")
	}
}

func TestAFolderWhoseParentIsGoneIsUnreachable(t *testing.T) {
	p := locstate.Local{Room: roomOf(100*gib, 1000*gib)}
	err := p.Probe(context.Background(), local(filepath.Join(t.TempDir(), "usb", "bombvault")))
	if !errors.Is(err, locstate.ErrNoFolder) {
		t.Fatalf("got %v, want ErrNoFolder", err)
	}
}

func TestAFileInPlaceOfTheFolderIsRefused(t *testing.T) {
	file := filepath.Join(t.TempDir(), "backups")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	p := locstate.Local{Room: roomOf(100*gib, 1000*gib)}
	if err := p.Probe(context.Background(), local(file)); !errors.Is(err, locstate.ErrNoFolder) {
		t.Fatalf("got %v, want ErrNoFolder", err)
	}
}

func TestAReadOnlyFolderIsRefused(t *testing.T) {
	if runtime.GOOS != "windows" && os.Geteuid() == 0 {
		t.Skip("root writes into a read-only folder")
	}
	dir := t.TempDir()
	if err := os.Chmod(dir, 0o500); err != nil { //nolint:gosec // G302: the case under test
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) }) //nolint:gosec // G302: hands the folder back so TempDir can remove it
	p := locstate.Local{Room: roomOf(100*gib, 1000*gib)}
	if err := p.Probe(context.Background(), local(dir)); err == nil {
		t.Fatal("a read-only folder answered")
	}
}

func TestAFolderOnNoMountIsUnreachable(t *testing.T) {
	p := locstate.Local{Room: roomOf(100*gib, 1000*gib), Unmounted: func(string) bool { return true }}
	if err := p.Probe(context.Background(), local(t.TempDir())); !errors.Is(err, locstate.ErrNotMounted) {
		t.Fatalf("got %v, want ErrNotMounted", err)
	}
}

func TestAFolderOnAFullDiskIsFull(t *testing.T) {
	p := locstate.Local{Room: roomOf(gib/2, 1000*gib)}
	if err := p.Probe(context.Background(), local(t.TempDir())); !errors.Is(err, locstate.ErrFull) {
		t.Fatalf("got %v, want ErrFull", err)
	}
}

func TestASmallDiskCountsFullByItsShare(t *testing.T) {
	p := locstate.Local{Room: roomOf(500<<20, 8*gib)}
	if err := p.Probe(context.Background(), local(t.TempDir())); err != nil {
		t.Fatalf("an 8 GiB stick with 500 MiB left counted as full: %v", err)
	}
	p = locstate.Local{Room: roomOf(50<<20, 8*gib)}
	if err := p.Probe(context.Background(), local(t.TempDir())); !errors.Is(err, locstate.ErrFull) {
		t.Fatalf("got %v, want ErrFull", err)
	}
}

func TestAFolderWhoseRoomCannotBeMeasuredStillAnswers(t *testing.T) {
	p := locstate.Local{Room: noRoom}
	if err := p.Probe(context.Background(), local(t.TempDir())); err != nil {
		t.Fatal(err)
	}
}

func remote(where string) locstate.Location {
	return locstate.Location{ID: "destination:d", Kind: locstate.KindRepo, Where: where}
}

func TestARepositoryIsOpenedAndItsFailureComesBack(t *testing.T) {
	refused := errors.New("Fatal: wrong password or no key found")
	var opened string
	p := locstate.Repo{Open: func(_ context.Context, loc locstate.Location) error {
		opened = loc.Where
		return refused
	}}
	if err := p.Probe(context.Background(), remote("s3:host/bucket")); !errors.Is(err, refused) {
		t.Fatalf("got %v, want the open's failure", err)
	}
	if opened != "s3:host/bucket" {
		t.Fatalf("opened %q", opened)
	}
}

func TestARepositoryThatOpensIsFullWhenItsRoomSaysSo(t *testing.T) {
	p := locstate.Repo{Open: func(context.Context, locstate.Location) error { return nil }, Room: roomOf(gib/4, 2000*gib)}
	if err := p.Probe(context.Background(), remote("sftp:nas:/backups")); !errors.Is(err, locstate.ErrFull) {
		t.Fatalf("got %v, want ErrFull", err)
	}
}

func TestARepositoryWithoutARoomAnswerAnswers(t *testing.T) {
	p := locstate.Repo{Open: func(context.Context, locstate.Location) error { return nil }, Room: noRoom}
	if err := p.Probe(context.Background(), remote("s3:host/bucket")); err != nil {
		t.Fatal(err)
	}
	p = locstate.Repo{Open: func(context.Context, locstate.Location) error { return nil }}
	if err := p.Probe(context.Background(), remote("s3:host/bucket")); err != nil {
		t.Fatal(err)
	}
}

func rclone() locstate.Location {
	return locstate.Location{ID: "target:r", Kind: locstate.KindRclone, Where: "rclone:gdrive:backups"}
}

func TestAnRcloneRemoteThatReportsItsRoomIsNotOpened(t *testing.T) {
	p := locstate.Rclone{Room: roomOf(100*gib, 200*gib), Open: func(context.Context, locstate.Location) error {
		t.Fatal("the repository was opened although the remote answered")
		return nil
	}}
	if err := p.Probe(context.Background(), rclone()); err != nil {
		t.Fatal(err)
	}
}

func TestAnRcloneRemoteThatCannotReportItsRoomIsOpened(t *testing.T) {
	refused := errors.New("401 Unauthorized")
	p := locstate.Rclone{Room: noRoom, Open: func(context.Context, locstate.Location) error { return refused }}
	if err := p.Probe(context.Background(), rclone()); !errors.Is(err, refused) {
		t.Fatalf("got %v, want the open's failure", err)
	}
}

func TestAnRcloneRemoteThatFailsToAnswerIsNotOpened(t *testing.T) {
	gone := errors.New("couldn't fetch token: invalid_grant")
	p := locstate.Rclone{
		Room: func(context.Context, locstate.Location) (locstate.Room, error) { return locstate.Room{}, gone },
		Open: func(context.Context, locstate.Location) error {
			t.Fatal("the repository was opened after the remote failed")
			return nil
		},
	}
	if err := p.Probe(context.Background(), rclone()); !errors.Is(err, gone) {
		t.Fatalf("got %v, want the remote's failure", err)
	}
}

func TestAFullRcloneRemoteIsFull(t *testing.T) {
	p := locstate.Rclone{Room: roomOf(100<<20, 15*gib), Open: func(context.Context, locstate.Location) error { return nil }}
	if err := p.Probe(context.Background(), rclone()); !errors.Is(err, locstate.ErrFull) {
		t.Fatalf("got %v, want ErrFull", err)
	}
}

func TestARemoteThatOnlySaysWhatIsLeftIsFullBelowAGibibyte(t *testing.T) {
	p := locstate.Rclone{Room: roomOf(gib/2, 0), Open: func(context.Context, locstate.Location) error { return nil }}
	if err := p.Probe(context.Background(), rclone()); !errors.Is(err, locstate.ErrFull) {
		t.Fatalf("got %v, want ErrFull", err)
	}
}
