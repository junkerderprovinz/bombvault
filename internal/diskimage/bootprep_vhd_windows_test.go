package diskimage_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"unicode/utf16"

	"golang.org/x/sys/windows/registry"

	"github.com/junkerderprovinz/bombvault/internal/diskimage"
	"github.com/junkerderprovinz/bombvault/internal/diskimage/diskimagetest"
)

func sys32(name string) string { return filepath.Join(os.Getenv("SystemRoot"), "System32", name) }

func command(t *testing.T, name string, args ...string) string {
	t.Helper()
	out, err := exec.Command(name, args...).CombinedOutput() //nolint:gosec // G204: the test's own tools and arguments
	if err != nil {
		t.Fatalf("%s %q: %v\n%s", filepath.Base(name), args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func ps(t *testing.T, script string) string {
	t.Helper()
	return command(t, "powershell", "-NoProfile", "-NonInteractive", "-Command", "$ErrorActionPreference='Stop'; "+script)
}

// accessPath mounts partition part of disk on a folder of its own, or gives
// it a drive letter when folder is empty, and returns the path with a
// trailing backslash.
func accessPath(t *testing.T, disk, part int, folder string) string {
	t.Helper()
	if folder == "" {
		letter := ps(t, fmt.Sprintf("$p = Get-Partition -DiskNumber %[1]d -PartitionNumber %[2]d; if (-not [char]::IsLetter($p.DriveLetter)) { Add-PartitionAccessPath -DiskNumber %[1]d -PartitionNumber %[2]d -AssignDriveLetter; $p = Get-Partition -DiskNumber %[1]d -PartitionNumber %[2]d }; $p.DriveLetter", disk, part))
		path := letter + `:\`
		t.Cleanup(func() {
			_ = exec.Command("powershell", "-NoProfile", "-Command", fmt.Sprintf("Remove-PartitionAccessPath -DiskNumber %d -PartitionNumber %d -AccessPath '%s'", disk, part, path)).Run() //nolint:gosec // G204: as above
		})
		return path
	}
	if err := os.MkdirAll(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	path := folder + `\`
	ps(t, fmt.Sprintf("Add-PartitionAccessPath -DiskNumber %d -PartitionNumber %d -AccessPath '%s'", disk, part, path))
	t.Cleanup(func() {
		_ = exec.Command("powershell", "-NoProfile", "-Command", fmt.Sprintf("Remove-PartitionAccessPath -DiskNumber %d -PartitionNumber %d -AccessPath '%s'", disk, part, path)).Run() //nolint:gosec // G204: as above
	})
	return path
}

// makeHive saves a hive file at file with the values in lines, each a key
// below the root, a value name, a type and data as reg.exe takes them.
func makeHive(t *testing.T, file string, lines [][4]string) {
	t.Helper()
	root := fmt.Sprintf(`HKCU\Software\BombVaultHive%d`, os.Getpid())
	for _, l := range lines {
		command(t, sys32("reg.exe"), "add", root+`\`+l[0], "/v", l[1], "/t", l[2], "/d", l[3], "/f")
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		t.Fatal(err)
	}
	command(t, sys32("reg.exe"), "save", root, file, "/y")
	command(t, sys32("reg.exe"), "delete", root, "/f")
}

// loaded loads the hive at file for the rest of the test.
func loaded(t *testing.T, file, name string) string {
	t.Helper()
	command(t, sys32("reg.exe"), "load", `HKLM\`+name, file)
	t.Cleanup(func() { _ = exec.Command(sys32("reg.exe"), "unload", `HKLM\`+name).Run() }) //nolint:gosec // G204: as above
	return name
}

func regDWord(t *testing.T, key, name string) uint64 {
	t.Helper()
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, key, registry.QUERY_VALUE)
	if err != nil {
		t.Fatalf("open %s: %v", key, err)
	}
	defer k.Close() //nolint:errcheck // a key handle
	v, _, err := k.GetIntegerValue(name)
	if err != nil {
		t.Fatalf(`%s\%s: %v`, key, name, err)
	}
	return v
}

func regBinary(t *testing.T, key, name string) []byte {
	t.Helper()
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, key, registry.QUERY_VALUE)
	if err != nil {
		t.Fatalf("open %s: %v", key, err)
	}
	defer k.Close() //nolint:errcheck // a key handle
	v, _, err := k.GetBinaryValue(name)
	if err != nil {
		t.Fatalf(`%s\%s: %v`, key, name, err)
	}
	return v
}

var entryID = regexp.MustCompile(`\{[0-9a-fA-F-]{36}\}`)

// bootEntry makes a store at store, when there is none, with a Windows
// loader whose osdevice is the partition at drive, and returns the entry.
func bootEntry(t *testing.T, store, drive string) string {
	t.Helper()
	bcd := sys32("bcdedit.exe")
	if _, err := os.Stat(store); err != nil {
		if err := os.MkdirAll(filepath.Dir(store), 0o700); err != nil {
			t.Fatal(err)
		}
		command(t, bcd, "/createstore", store)
	}
	id := entryID.FindString(command(t, bcd, "/store", store, "/create", "/d", "BombVault test", "/application", "osloader"))
	if id == "" {
		t.Fatal("bcdedit named no new entry")
	}
	command(t, bcd, "/store", store, "/set", id, "osdevice", "partition="+strings.TrimSuffix(drive, `\`))
	return id
}

// osDevice reads the osdevice element of entry id from the store at store.
func osDevice(t *testing.T, store, id string) []byte {
	t.Helper()
	name := loaded(t, store, fmt.Sprintf("BombVaultBCD%d%d", os.Getpid(), len(t.Name())+len(store)))
	v := regBinary(t, name+`\Objects\`+id+`\Elements\21000001`, "Element")
	command(t, sys32("reg.exe"), "unload", `HKLM\`+name)
	return v
}

func TestARestoredCopyWithFreshIDsStartsFromThemOnAComputerWithoutTPM(t *testing.T) {
	needVHD(t)
	for _, style := range []string{"gpt", "mbr"} {
		t.Run(style, func(t *testing.T) { freshIDsBoot(t, style) })
	}
}

func freshIDsBoot(t *testing.T, style string) {
	ctx := context.Background()
	dir := t.TempDir()
	a := &vhd{path: filepath.Join(dir, "a.vhdx")}
	winPart, bcdRel := 3, `EFI\Microsoft\Boot\BCD`
	layout := "convert gpt\ncreate partition efi size=100\nformat quick fs=fat32 label=\"SYSTEM\"\ncreate partition primary\nformat quick fs=ntfs label=\"Windows\"\n"
	if style == "mbr" {
		winPart, bcdRel = 1, `Boot\BCD`
		layout = "convert mbr\ncreate partition primary\nformat quick fs=ntfs label=\"Windows\"\nactive\n"
	}
	diskpart(t, fmt.Sprintf("create vdisk file=\"%s\" maximum=1024 type=expandable\nselect vdisk file=\"%s\"\nattach vdisk\n%s", a.path, a.path, layout))
	a.disk = diskNumber(t, a.path)
	t.Cleanup(func() { a.detach(t) })

	win := accessPath(t, a.disk, winPart, filepath.Join(dir, "a-win"))
	mounted := mountedDevice(t, a.disk, winPart)
	makeHive(t, win+`Windows\System32\config\SYSTEM`, [][4]string{
		{`Select`, "Current", "REG_DWORD", "1"},
		{`ControlSet001\Control`, "SystemStartOptions", "REG_SZ", ""},
		{`ControlSet001\Services\storahci`, "Start", "REG_DWORD", "3"},
		{`ControlSet001\Services\storahci\StartOverride`, "0", "REG_DWORD", "3"},
		{`MountedDevices`, `\DosDevices\C:`, "REG_BINARY", mounted},
	})
	boot := win
	if style == "gpt" {
		boot = accessPath(t, a.disk, 2, filepath.Join(dir, "a-esp"))
	}
	id := bootEntry(t, boot+bcdRel, accessPath(t, a.disk, winPart, ""))

	repo := diskimagetest.NewRepo()
	src := liveSource(filepath.Join(dir, "state"))
	res, err := diskimage.Backup(ctx, diskimage.BackupOptions{
		SetID: "boot", Source: src, Disks: []diskimage.Identity{identity(t, a.disk)}, Repo: repo,
		StageDir: filepath.Join(dir, "stage"), CacheDir: filepath.Join(dir, "cache"),
	})
	if err != nil {
		t.Fatal(err)
	}
	b := newBlankVHD(t, dir, "b", 1024)
	plan, err := diskimage.PlanRestore(ctx, repo, res.Summary.SnapshotID, res.Disks[0].Key, identity(t, b.disk), "")
	if err != nil {
		t.Fatal(err)
	}
	change, err := plan.FreshIDs()
	if err != nil {
		t.Fatal(err)
	}
	tgt, err := src.(targetOpener).OpenTarget(ctx, identity(t, b.disk))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := diskimage.Restore(ctx, diskimage.RestoreOptions{Repo: repo, Plan: plan, Target: tgt}); err != nil {
		t.Fatal(err)
	}
	prep, err := tgt.(diskimage.BootPreparer).PrepareBoot(ctx, diskimage.BootOptions{NoTPM: true, Drivers: true, IDs: &change})
	if cerr := tgt.Close(); err == nil {
		err = cerr
	}
	if err != nil || !prep.Prepared {
		t.Fatalf("prepare gave %+v, %v", prep, err)
	}
	if diskOffline(t, b.disk) {
		t.Fatal("the copy with fresh IDs stayed offline")
	}

	bwin := accessPath(t, b.disk, winPart, filepath.Join(dir, "b-win"))
	sysHive := loaded(t, bwin+`Windows\System32\config\SYSTEM`, fmt.Sprintf("BombVaultSys%d", os.Getpid()))
	if regDWord(t, sysHive+`\Setup\LabConfig`, "BypassTPMCheck") != 1 || regDWord(t, sysHive+`\ControlSet001\Control\BitLocker`, "PreventDeviceEncryption") != 1 {
		t.Error("the TPM checks are not bypassed")
	}
	if regDWord(t, sysHive+`\ControlSet001\Services\storahci`, "Start") != 0 {
		t.Error("storahci does not start at boot")
	}
	wantMounted := mountedDevice(t, b.disk, winPart)
	got := hex.EncodeToString(regBinary(t, sysHive+`\MountedDevices`, `\DosDevices\C:`))
	if got != wantMounted {
		t.Errorf("C: points at %s, want %s", got, wantMounted)
	}
	command(t, sys32("reg.exe"), "unload", `HKLM\`+sysHive)

	bboot := bwin
	if style == "gpt" {
		bboot = accessPath(t, b.disk, 2, filepath.Join(dir, "b-esp"))
	}
	patched := osDevice(t, bboot+bcdRel, id)
	scratch := filepath.Join(dir, "scratch", "BCD")
	fresh := osDevice(t, scratch, bootEntry(t, scratch, accessPath(t, b.disk, winPart, "")))
	// A partition on a VHD is named together with the VHD's file, which is
	// the one thing the two entries may differ in.
	patched = bytes.ReplaceAll(patched, utf16Bytes(`\`+filepath.Base(a.path)), utf16Bytes(`\`+filepath.Base(b.path)))
	if !bytes.Equal(patched, fresh) {
		t.Fatalf("the copy's boot entry names\n%x\nwhere bcdedit writes\n%x", patched, fresh)
	}
}

// mountedDevice is the MountedDevices value, in hex, that names partition
// part of disk: its GUID on a GPT disk, the disk signature and the
// partition's offset on an MBR disk.
func mountedDevice(t *testing.T, disk, part int) string {
	t.Helper()
	out := ps(t, fmt.Sprintf("$p = Get-Partition -DiskNumber %d -PartitionNumber %d; $d = Get-Disk -Number %d; if ($d.PartitionStyle -eq 'MBR') { ([BitConverter]::GetBytes([uint32]$d.Signature) + [BitConverter]::GetBytes([uint64]$p.Offset) | ForEach-Object { $_.ToString('x2') }) -join '' } else { $p.Guid }", disk, part, disk))
	if strings.HasPrefix(out, "{") {
		return hex.EncodeToString([]byte("DMIO:ID:")) + hex.EncodeToString(mustGUIDBytes(t, out))
	}
	return out
}

func utf16Bytes(s string) []byte {
	var b []byte
	for _, r := range utf16.Encode([]rune(s)) {
		b = binary.LittleEndian.AppendUint16(b, r)
	}
	return b
}

func mustGUIDBytes(t *testing.T, s string) []byte {
	t.Helper()
	b, err := diskimage.GUIDBytesForTest(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
