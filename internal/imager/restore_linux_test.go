package imager

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/diskimage/linuxdisk"
)

func TestARestoreGoesOnlyOntoADiskTheSystemNeitherRunsFromNorUses(t *testing.T) {
	disk := func(name string, kids ...linuxdisk.Device) linuxdisk.Stack {
		st := linuxdisk.Stack{Devices: []linuxdisk.Device{{Name: name, Path: "/dev/" + name, Kind: linuxdisk.KindDisk}}}
		for _, k := range kids {
			k.Parents = []string{name}
			st.Devices = append(st.Devices, k)
		}
		return st
	}
	cases := []struct {
		name string
		st   linuxdisk.Stack
		dev  string
		code string
	}{
		{"idle", disk("sdb"), "sdb", ""},
		{"system", disk("sda", linuxdisk.Device{Name: "sda2", Kind: linuxdisk.KindPart, Mounts: []linuxdisk.Mount{{Target: "/home"}, {Target: "/"}}}), "sda", CodeDenied},
		{"mounted", disk("sdc", linuxdisk.Device{Name: "sdc1", Kind: linuxdisk.KindPart, Mounts: []linuxdisk.Mount{{Target: "/media/usb"}}}), "sdc", CodeBusy},
		{"swap", disk("sdd", linuxdisk.Device{Name: "sdd1", Kind: linuxdisk.KindPart, Swap: true}), "sdd", CodeBusy},
		{"partition", disk("sde", linuxdisk.Device{Name: "sde1", Kind: linuxdisk.KindPart}), "sde1", CodeInvalid},
		{"loop", disk("loop3"), "loop3", CodeInvalid},
	}
	for _, c := range cases {
		path, err := restoreTarget(c.st, c.dev, false)
		var e *Error
		switch {
		case c.code == "" && (err != nil || path != "/dev/"+c.dev):
			t.Errorf("%s: %q, %v", c.name, path, err)
		case c.code != "" && (!errors.As(err, &e) || e.Code != c.code):
			t.Errorf("%s: %v, want %s", c.name, err, c.code)
		}
	}
}

func TestABlockImageIsRefusedForASetThatHasToGoInAsFiles(t *testing.T) {
	files := linuxdisk.Plan{Mode: linuxdisk.ModeFiles, Reason: linuxdisk.ReasonNoFreeExtents}
	if err := blockRefusal(files, linuxdisk.ModeFiles); err != nil {
		t.Errorf("file mode refused: %v", err)
	}
	if err := blockRefusal(linuxdisk.Plan{Mode: linuxdisk.ModeBlock}, linuxdisk.ModeBlock); err != nil {
		t.Errorf("a set with room for snapshots refused: %v", err)
	}
	err := blockRefusal(files, linuxdisk.ModeBlock)
	var e *Error
	if !errors.As(err, &e) || !strings.Contains(e.Msg, "free room") || !strings.Contains(e.Msg, "layout and files") {
		t.Errorf("err = %v", err)
	}
}

func TestAFileSetBackupFailsWhenResticCouldNotReadAFile(t *testing.T) {
	read := func(lines ...string) backupOutcome {
		var o backupOutcome
		for _, l := range lines {
			o.read(l)
		}
		return o
	}
	summary := `{"message_type":"summary","snapshot_id":"5f2c9d1e","total_bytes_processed":4096}`
	gone := `{"message_type":"error","error":{"message":"lstat /home/a/.cache/x: no such file or directory"},"during":"archival","item":"/home/a/.cache/x"}`
	unread := `{"message_type":"error","error":{"message":"read /var/db: input/output error"},"during":"archival","item":"/var/db"}`

	snap, err := read(summary).snapshot("/", "/", 0, nil)
	if err != nil || snap != (linuxdisk.FileSnapshot{ID: "5f2c9d1e", Path: "/", Bytes: 4096}) {
		t.Errorf("a clean run: %+v, %v", snap, err)
	}
	if _, err := read(gone, summary).snapshot("/", "/", 3, errors.New("restic exited with 3")); err != nil {
		t.Errorf("a file that went away failed the run: %v", err)
	}
	if _, err := read(unread, summary).snapshot("/var", "/var", 3, errors.New("restic exited with 3")); err == nil || !strings.Contains(err.Error(), "/var/db") {
		t.Errorf("an unreadable file let the run pass: %v", err)
	}
	if _, err := read().snapshot("/", "/", 1, errors.New("restic exited with 1")); err == nil {
		t.Error("a run restic broke off passed")
	}
	if _, err := read().snapshot("/", "/", 0, nil); err == nil {
		t.Error("a run without a snapshot passed")
	}
}

// restoreServer runs a helper whose only disk is vdb, a file standing in
// for the target, and whose restore steps and restic only leave a trace.
func restoreServer(t *testing.T) (c *Client, disk string, steps *[]string, restic string) {
	t.Helper()
	dir := t.TempDir()
	disk = filepath.Join(dir, "vdb.img")
	if err := os.WriteFile(disk, make([]byte, 1<<20), 0o600); err != nil {
		t.Fatal(err)
	}
	restic = filepath.Join(dir, "restic.out")
	script := filepath.Join(dir, "restic")
	if err := os.WriteFile(script, []byte("#!/bin/sh\necho '{\"message_type\":\"status\",\"percent_done\":0.5}'\necho \"$@\" > \"$RESTIC_TEST_OUT\"\n"), 0o700); err != nil { //nolint:gosec // G306: a script the test runs
		t.Fatal(err)
	}
	// vda holds the root file system of the image, so the restored one gets
	// a new UUID and its boot is repaired.
	lsblk := fmt.Sprintf(`{"blockdevices":[
		{"name":"vda","path":"/dev/vda","type":"disk","size":%[2]d,"children":[{"name":"vda2","path":"/dev/vda2","type":"part","partn":2,"fstype":"ext4","uuid":"0f3c7d6e-3b8a-4e43-9a4c-2b1f6f0e7a11"}]},
		{"name":"vdb","path":%[1]q,"type":"disk","size":%[2]d,"log-sec":512}]}`, disk, 400<<20)
	var ran []string
	path := filepath.Join(dir, "s")
	ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	srv := &Server{
		UID: os.Getuid(), Version: "test", Root: fstest.MapFS{}, Restic: script, Rclone: "/nonexistent",
		WorkDir: dir, StateDir: dir,
		Run: func(_ context.Context, name string, _ ...string) ([]byte, error) {
			switch name {
			case "lsblk":
				return []byte(lsblk), nil
			case "findmnt":
				return []byte(`{"filesystems":[]}`), nil
			}
			return nil, errors.New("not in this test")
		},
		RunStep: func(_ context.Context, stdin []byte, name string, args ...string) error {
			ran = append(ran, name+" "+strings.Join(args, " "))
			if name == "cryptsetup" && slices.Contains(args, "-") && string(stdin) != "pw" {
				return errors.New("exit status 2")
			}
			return nil
		},
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- srv.Serve(ctx, ln) }()
	t.Cleanup(func() {
		cancel()
		select {
		case err := <-done:
			if err != nil {
				t.Error(err)
			}
		case <-time.After(5 * time.Second):
			t.Error("the helper did not stop")
		}
	})
	c, err = Dial(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c, disk, &ran, restic
}

func fileModeRecords(t *testing.T) map[string][]byte {
	t.Helper()
	return recordsOf(t, systemDisk())
}

// systemDisk is a disk with an ESP and the root file system.
func systemDisk() linuxdisk.Stack {
	return linuxdisk.Stack{
		System: map[string]string{"linux.bootloader": "grub", "linux.grub-efi": "x86_64-efi"},
		Devices: []linuxdisk.Device{
			{Name: "sda", Kind: linuxdisk.KindDisk, Size: 200 << 20, PTType: "gpt"},
			{Name: "sda1", Kind: linuxdisk.KindPart, Parents: []string{"sda"}, PartN: 1, Size: 1 << 20, PartType: linuxdisk.TypeESP, FSType: "vfat", Mounts: []linuxdisk.Mount{{Target: "/boot/efi", Root: "/"}}},
			{Name: "sda2", Kind: linuxdisk.KindPart, Parents: []string{"sda"}, PartN: 2, Size: 64 << 20, FSType: "ext4", UUID: "0f3c7d6e-3b8a-4e43-9a4c-2b1f6f0e7a11", Mounts: []linuxdisk.Mount{{Target: "/", Root: "/"}}},
		},
	}
}

func recordsOf(t *testing.T, st linuxdisk.Stack) map[string][]byte {
	t.Helper()
	recs := map[string][]byte{"sfdisk/sda.dump": []byte("label: gpt\ndevice: /dev/sda\n\n/dev/sda2 : start=4096, size=131072\n")}
	for name, v := range map[string]any{
		linuxdisk.RecordStack: st, linuxdisk.RecordPlan: linuxdisk.PlanSet(st),
		linuxdisk.RecordFiles: []linuxdisk.FileSnapshot{{ID: "5f2c9d1e", Path: "/"}},
	} {
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		recs[name] = b
	}
	return recs
}

func TestTheHelperRestoresTheFilesOfAnImageOntoTheDiskItOpenedForIt(t *testing.T) {
	c, disk, ran, out := restoreServer(t)
	ctx := context.Background()
	req := RestoreRequest{Devices: map[string]string{"sda": "vdb"}, Records: fileModeRecords(t), Repo: "/srv/repo", Env: map[string]string{"RESTIC_PASSWORD": "pw", "RESTIC_TEST_OUT": out}}
	if _, err := c.Restore(ctx, req, nil); err == nil || !strings.Contains(err.Error(), "not a disk this restore wrote") {
		t.Fatalf("a restore onto a disk the session did not open: %v", err)
	}
	f, err := c.Target(ctx, "vdb")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteAt([]byte("blocks"), 512); err != nil {
		t.Fatal(err)
	}
	if err := c.Sync(ctx, "vdb"); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
	var events []RestoreEvent
	notes, err := c.Restore(ctx, req, func(line string) {
		var ev RestoreEvent
		if err := json.Unmarshal([]byte(line), &ev); err != nil {
			t.Errorf("event %q: %v", line, err)
		}
		events = append(events, ev)
	})
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(disk); string(b[512:518]) != "blocks" { //nolint:gosec // G304: the test's own disk
		t.Error("the write through the descriptor did not reach the disk")
	}
	steps := strings.Join(*ran, "\n")
	if !strings.Contains(steps, "sfdisk --no-reread --no-tell-kernel --wipe never --wipe-partitions never "+disk) || !strings.Contains(steps, "mkfs.ext4") {
		t.Errorf("steps:\n%s", steps)
	}
	args, _ := os.ReadFile(out) //nolint:gosec // G304: the fake restic's trace
	if !strings.Contains(string(args), "restore --json --sparse --no-cache --repo=/srv/repo") || !strings.Contains(string(args), "-- 5f2c9d1e:/") {
		t.Errorf("restic ran with %s", args)
	}
	if len(events) == 0 || events[len(events)-1].Phase != "boot" || events[len(events)-1].Done != 1 {
		t.Errorf("events %+v", events)
	}
	if len(notes) == 0 || notes[0].Code != linuxdisk.NoteFirmwareFallback {
		t.Errorf("notes %+v", notes)
	}
}

func TestTheHelperTriesThePassphraseOfAnEncryptedImageAndRestoresWithIt(t *testing.T) {
	c, _, ran, out := restoreServer(t)
	ctx := context.Background()
	st := systemDisk()
	st.Devices[2].FSType, st.Devices[2].Mounts = "crypto_LUKS", nil
	st.Devices = append(st.Devices, linuxdisk.Device{Name: "dm-0", Kind: linuxdisk.KindCrypt, Parents: []string{"sda2"}, FSType: "ext4", UUID: "9d0e", Mounts: []linuxdisk.Mount{{Target: "/", Root: "/"}}})
	st.Crypts = []linuxdisk.Crypt{{Device: "sda2", Mapper: "root", UUID: "c7a1", Type: "luks2"}}
	recs := recordsOf(t, st)
	recs["luks/c7a1.img"] = []byte("header")

	err := c.CheckKeys(ctx, RestoreRequest{Records: recs, Keys: map[string][]byte{"c7a1": []byte("wrong")}})
	if e := (*Error)(nil); !errors.As(err, &e) || e.Code != CodeKey || !strings.Contains(err.Error(), "doesn't open") {
		t.Fatalf("a wrong passphrase: %v", err)
	}
	if err := c.CheckKeys(ctx, RestoreRequest{Records: recs, Keys: map[string][]byte{"c7a1": []byte("pw")}}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Target(ctx, "vdb"); err != nil {
		t.Fatal(err)
	}
	req := RestoreRequest{Devices: map[string]string{"sda": "vdb"}, Records: recs, Keys: map[string][]byte{"c7a1": []byte("pw")}, Repo: "/srv/repo", Env: map[string]string{"RESTIC_PASSWORD": "pw", "RESTIC_TEST_OUT": out}}
	if _, err := c.Restore(ctx, req, nil); err != nil {
		t.Fatal(err)
	}
	if steps := strings.Join(*ran, "\n"); !strings.Contains(steps, "cryptsetup open --key-file - ") {
		t.Errorf("steps:\n%s", steps)
	}
}
