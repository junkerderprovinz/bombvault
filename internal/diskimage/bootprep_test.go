package diskimage

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"slices"
	"strings"
	"testing"
)

// mapHive is a registry hive in memory: values by key path and name, and the
// keys that exist without values.
type mapHive struct {
	keys   map[string]bool
	dwords map[string]uint32
	bins   map[string][]byte
	strs   map[string]string
}

func newMapHive(keys ...string) *mapHive {
	h := &mapHive{keys: map[string]bool{}, dwords: map[string]uint32{}, bins: map[string][]byte{}, strs: map[string]string{}}
	for _, k := range keys {
		h.addKey(k)
	}
	return h
}

func (h *mapHive) addKey(k string) {
	for i := range k {
		if k[i] == '\\' {
			h.keys[strings.ToLower(k[:i])] = true
		}
	}
	h.keys[strings.ToLower(k)] = true
}

func vname(key, name string) string { return strings.ToLower(key) + "|" + name }

func (h *mapHive) DWord(key, name string) (uint32, bool, error) {
	v, ok := h.dwords[vname(key, name)]
	return v, ok, nil
}

func (h *mapHive) SetDWord(key, name string, v uint32) error {
	h.addKey(key)
	h.dwords[vname(key, name)] = v
	return nil
}

func (h *mapHive) SetString(key, name, v string) error {
	h.addKey(key)
	h.strs[vname(key, name)] = v
	return nil
}

func (h *mapHive) HasKey(key string) (bool, error) { return h.keys[strings.ToLower(key)], nil }

func (h *mapHive) DeleteKey(key string) error {
	if !h.keys[strings.ToLower(key)] {
		return errors.New("no such key")
	}
	delete(h.keys, strings.ToLower(key))
	return nil
}

func (h *mapHive) SubKeys(key string) ([]string, error) {
	prefix := strings.ToLower(key) + `\`
	var out []string
	for k := range h.keys {
		if rest, ok := strings.CutPrefix(k, prefix); ok && !strings.Contains(rest, `\`) {
			out = append(out, rest)
		}
	}
	slices.Sort(out)
	return out, nil
}

func (h *mapHive) Binaries(key string) (map[string][]byte, error) {
	out := map[string][]byte{}
	for n, v := range h.bins {
		if k, name, _ := strings.Cut(n, "|"); k == strings.ToLower(key) {
			out[name] = v
		}
	}
	return out, nil
}

func (h *mapHive) SetBinary(key, name string, v []byte) error {
	h.addKey(key)
	h.bins[vname(key, name)] = v
	return nil
}

func TestTheSystemHiveOfACopyForAComputerWithoutTPMBypassesTheChecks(t *testing.T) {
	h := newMapHive(`ControlSet002\Control`)
	_ = h.SetDWord(`Select`, "Current", 2)
	if err := editSystemHive(h, BootOptions{NoTPM: true}); err != nil {
		t.Fatal(err)
	}
	for _, v := range []struct{ key, name string }{
		{`Setup\MoSetup`, "AllowUpgradesWithUnsupportedTPMOrCPU"},
		{`Setup\LabConfig`, "BypassTPMCheck"},
		{`Setup\LabConfig`, "BypassSecureBootCheck"},
		{`Setup\LabConfig`, "BypassCPUCheck"},
		{`ControlSet002\Control\BitLocker`, "PreventDeviceEncryption"},
	} {
		if got, ok, _ := h.DWord(v.key, v.name); !ok || got != 1 {
			t.Errorf(`%s\%s is %d, set %v; want 1`, v.key, v.name, got, ok)
		}
	}
}

func TestOtherHardwareStartsTheInboxStorageDriversAtBoot(t *testing.T) {
	h := newMapHive(`ControlSet001\Services\storahci\StartOverride`, `ControlSet001\Services\stornvme`, `ControlSet001\Services\Tcpip`)
	_ = h.SetDWord(`Select`, "Current", 1)
	_ = h.SetDWord(`ControlSet001\Services\storahci`, "Start", 3)
	_ = h.SetDWord(`ControlSet001\Services\storahci\StartOverride`, "0", 3)
	_ = h.SetDWord(`ControlSet001\Services\stornvme`, "Start", 3)
	_ = h.SetDWord(`ControlSet001\Services\Tcpip`, "Start", 1)
	if err := editSystemHive(h, BootOptions{Drivers: true}); err != nil {
		t.Fatal(err)
	}
	for _, svc := range []string{"storahci", "stornvme"} {
		if got, _, _ := h.DWord(`ControlSet001\Services\`+svc, "Start"); got != 0 {
			t.Errorf("%s starts with %d, want 0", svc, got)
		}
	}
	if ok, _ := h.HasKey(`ControlSet001\Services\storahci\StartOverride`); ok {
		t.Error("storahci keeps the override that holds it back")
	}
	if got, _, _ := h.DWord(`ControlSet001\Services\Tcpip`, "Start"); got != 1 {
		t.Errorf("Tcpip starts with %d, want it left at 1", got)
	}
	if ok, _ := h.HasKey(`ControlSet001\Services\megasas`); ok {
		t.Error("a driver this Windows lacks was created")
	}
}

func TestAHiveWithoutACurrentControlSetIsRefused(t *testing.T) {
	if err := editSystemHive(newMapHive(), BootOptions{Drivers: true}); err == nil {
		t.Fatal("no error for a SYSTEM hive without Select")
	}
}

func mustGUID(t *testing.T, s string) []byte {
	t.Helper()
	b, err := guidBytes(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestGUIDBytesUndoGUIDString(t *testing.T) {
	b, _ := hex.DecodeString("260058f0c671604e963e1ae8a9bb556f")
	if got := guidString(b); got != "F0580026-71C6-4E60-963E-1AE8A9BB556F" {
		t.Fatalf("guidString %s", got)
	}
	if got := mustGUID(t, "{f0580026-71c6-4e60-963e-1ae8a9bb556f}"); !bytes.Equal(got, b) {
		t.Fatalf("guidBytes %x", got)
	}
	if _, err := guidBytes("not a guid"); err == nil {
		t.Fatal("no error for a broken GUID")
	}
}

// gptDevice is a BCD partition device as bcdedit writes it for a GPT disk.
func gptDevice(t *testing.T, part, disk string) []byte {
	t.Helper()
	b := make([]byte, 88)
	binary.LittleEndian.PutUint32(b[0x10:], 6)
	binary.LittleEndian.PutUint32(b[0x18:], 0x48)
	copy(b[0x20:], mustGUID(t, part))
	copy(b[0x38:], mustGUID(t, disk))
	return b
}

func mbrDevice(offset int64, sig uint32) []byte {
	b := make([]byte, 88)
	binary.LittleEndian.PutUint32(b[0x10:], 6)
	binary.LittleEndian.PutUint32(b[0x18:], 0x48)
	binary.LittleEndian.PutUint64(b[0x20:], uint64(offset)) //nolint:gosec // G115: a test offset
	binary.LittleEndian.PutUint32(b[0x34:], 1)
	binary.LittleEndian.PutUint32(b[0x38:], sig)
	return b
}

const (
	oldDisk = "647A5E65-01F1-4640-AA28-7C4D871D4871"
	newDisk = "11111111-2222-4333-8444-555555555555"
	oldESP  = "F0580026-71C6-4E60-963E-1AE8A9BB556F"
	newESP  = "AAAAAAAA-BBBB-4CCC-8DDD-EEEEEEEEEEEE"
	oldSys  = "08F15721-0000-4000-8000-000000000001"
	newSys  = "08F15721-0000-4000-8000-000000000002"
)

func gptChange() IDChange {
	return IDChange{Scheme: SchemeGPT, OldDisk: oldDisk, NewDisk: newDisk, Partitions: map[string]string{oldESP: newESP, oldSys: newSys}}
}

func TestTheBootEntriesOfACopyNameItsFreshIDs(t *testing.T) {
	h := newMapHive()
	boot := `Objects\{9dea862c-5cdd-4e70-acc1-f32b344d4795}\Elements\11000001`
	osdev := `Objects\{d3163a85-f51d-11f1-8b88-c390da9970e9}\Elements\21000001`
	desc := `Objects\{d3163a85-f51d-11f1-8b88-c390da9970e9}\Elements\12000004`
	_ = h.SetBinary(boot, "Element", gptDevice(t, oldESP, oldDisk))
	_ = h.SetBinary(osdev, "Element", gptDevice(t, oldSys, oldDisk))
	_ = h.SetBinary(desc, "Element", []byte("W\x00i\x00n\x00"))
	if err := editBCD(h, gptChange()); err != nil {
		t.Fatal(err)
	}
	if got := h.bins[vname(boot, "Element")]; !bytes.Equal(got, gptDevice(t, newESP, newDisk)) {
		t.Errorf("boot manager device %x", got)
	}
	if got := h.bins[vname(osdev, "Element")]; !bytes.Equal(got, gptDevice(t, newSys, newDisk)) {
		t.Errorf("os device %x", got)
	}
	if got := h.bins[vname(desc, "Element")]; !bytes.Equal(got, []byte("W\x00i\x00n\x00")) {
		t.Errorf("an element without IDs changed to %x", got)
	}
}

func TestTheBootEntriesOfAnMBRCopyNameItsNewSignature(t *testing.T) {
	h := newMapHive()
	el := `Objects\{d3163a85-f51d-11f1-8b88-c390da9970e9}\Elements\21000001`
	other := `Objects\{d3163a85-f51d-11f1-8b88-c390da9970e9}\Elements\11000001`
	_ = h.SetBinary(el, "Element", mbrDevice(1<<20, 0x1234ABCD))
	_ = h.SetBinary(other, "Element", mbrDevice(1<<20, 0x0BADF00D))
	if err := editBCD(h, IDChange{Scheme: SchemeMBR, OldDisk: "1234ABCD", NewDisk: "CAFEBABE"}); err != nil {
		t.Fatal(err)
	}
	if got := h.bins[vname(el, "Element")]; !bytes.Equal(got, mbrDevice(1<<20, 0xCAFEBABE)) {
		t.Errorf("device %x", got)
	}
	if got := h.bins[vname(other, "Element")]; !bytes.Equal(got, mbrDevice(1<<20, 0x0BADF00D)) {
		t.Errorf("a device on another disk changed to %x", got)
	}
}

func TestTheDriveLettersOfACopyFollowItsFreshIDs(t *testing.T) {
	h := newMapHive(`Select`)
	_ = h.SetDWord(`Select`, "Current", 1)
	gpt := append([]byte("DMIO:ID:"), mustGUID(t, oldSys)...)
	other := append([]byte("DMIO:ID:"), mustGUID(t, "99999999-0000-4000-8000-000000000009")...)
	_ = h.SetBinary(`MountedDevices`, `\DosDevices\C:`, gpt)
	_ = h.SetBinary(`MountedDevices`, `\DosDevices\D:`, other)
	if err := editSystemHive(h, BootOptions{IDs: ptr(gptChange())}); err != nil {
		t.Fatal(err)
	}
	if got := h.bins[vname(`MountedDevices`, `\DosDevices\C:`)]; !bytes.Equal(got, append([]byte("DMIO:ID:"), mustGUID(t, newSys)...)) {
		t.Errorf("C: points at %x", got)
	}
	if got := h.bins[vname(`MountedDevices`, `\DosDevices\D:`)]; !bytes.Equal(got, other) {
		t.Errorf("D: on another disk changed to %x", got)
	}

	m := newMapHive(`Select`)
	_ = m.SetDWord(`Select`, "Current", 1)
	mbr := make([]byte, 12)
	binary.LittleEndian.PutUint32(mbr, 0x1234ABCD)
	binary.LittleEndian.PutUint64(mbr[4:], 1<<20)
	_ = m.SetBinary(`MountedDevices`, `\DosDevices\C:`, mbr)
	if err := editSystemHive(m, BootOptions{IDs: &IDChange{Scheme: SchemeMBR, OldDisk: "1234ABCD", NewDisk: "CAFEBABE"}}); err != nil {
		t.Fatal(err)
	}
	if got := m.bins[vname(`MountedDevices`, `\DosDevices\C:`)]; binary.LittleEndian.Uint32(got) != 0xCAFEBABE || binary.LittleEndian.Uint64(got[4:]) != 1<<20 {
		t.Errorf("C: points at %x", got)
	}
}

func TestAMovedRecoveryPartitionIsFoundAgainAtTheFirstSignIn(t *testing.T) {
	h := newMapHive()
	if err := editSoftwareHive(h, BootOptions{MovedRecovery: true}); err != nil {
		t.Fatal(err)
	}
	if got := h.strs[vname(`Microsoft\Windows\CurrentVersion\RunOnce`, "BombVaultRecovery")]; !strings.Contains(got, "reagentc /disable") || !strings.Contains(got, "reagentc /enable") {
		t.Fatalf("RunOnce holds %q", got)
	}
}

func ptr[T any](v T) *T { return &v }
