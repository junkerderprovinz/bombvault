package diskimage

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
)

// BootOptions are what a restore readies the Windows on its target for.
// NoTPM lets it start and update on a computer without TPM 2.0 and keeps
// device encryption from starting, Drivers starts Windows' own storage
// drivers at boot for other hardware, MovedRecovery has Windows find its
// recovery partition again, and IDs is the change FreshIDs made.
type BootOptions struct {
	NoTPM         bool      `json:"noTpm"`
	Drivers       bool      `json:"drivers"`
	MovedRecovery bool      `json:"movedRecovery"`
	IDs           *IDChange `json:"ids,omitempty"`
}

// BootResult says whether PrepareBoot changed the Windows on the disk, and
// if not, why: SkipTwin or SkipNoWindows.
type BootResult struct {
	Prepared bool   `json:"prepared"`
	Skipped  string `json:"skipped,omitempty"`
}

// Why PrepareBoot left a disk alone.
const (
	// SkipTwin means the disk it was imaged from is connected, so the copy
	// stays offline and nothing on it can be reached.
	SkipTwin = "original-attached"
	// SkipNoWindows means no partition of the disk holds a Windows.
	SkipNoWindows = "no-windows"
)

// BootPreparer is a Target that can ready the Windows it received for its
// first start. A restore calls it after Sync and before Close.
type BootPreparer interface {
	PrepareBoot(ctx context.Context, o BootOptions) (BootResult, error)
}

// inboxStorageDrivers are storage drivers every Windows 10 and 11 carries.
// Windows starts only the one its own controller needs at boot, so on other
// hardware it stops with INACCESSIBLE_BOOT_DEVICE unless they all start.
var inboxStorageDrivers = []string{
	"storahci", "stornvme", "pciide", "intelide", "atapi", "iaStorAVC", "iaStorV", "storvsc",
	"LSI_SAS", "LSI_SAS2i", "LSI_SAS3i", "megasas", "megasas2i", "megasas35i", "percsas2i", "percsas3i",
}

// hive is a registry hive loaded from a restored disk, with key paths
// relative to its root.
type hive interface {
	DWord(key, name string) (uint32, bool, error)
	SetDWord(key, name string, v uint32) error
	SetString(key, name, v string) error
	HasKey(key string) (bool, error)
	DeleteKey(key string) error
	SubKeys(key string) ([]string, error)
	Binaries(key string) (map[string][]byte, error)
	SetBinary(key, name string, v []byte) error
}

// editSystemHive writes what o asks for into the SYSTEM hive of a restored
// Windows.
func editSystemHive(h hive, o BootOptions) error {
	cur, ok, err := h.DWord(`Select`, "Current")
	if err != nil {
		return err
	}
	if !ok || cur == 0 || cur > 999 {
		return fmt.Errorf("the SYSTEM hive names no current control set")
	}
	set := fmt.Sprintf("ControlSet%03d", cur)
	if o.NoTPM {
		for _, v := range []struct{ key, name string }{
			{`Setup\MoSetup`, "AllowUpgradesWithUnsupportedTPMOrCPU"},
			{`Setup\LabConfig`, "BypassTPMCheck"},
			{`Setup\LabConfig`, "BypassSecureBootCheck"},
			{`Setup\LabConfig`, "BypassCPUCheck"},
			{set + `\Control\BitLocker`, "PreventDeviceEncryption"},
		} {
			if err := h.SetDWord(v.key, v.name, 1); err != nil {
				return err
			}
		}
	}
	if o.Drivers {
		for _, d := range inboxStorageDrivers {
			key := set + `\Services\` + d
			if ok, err := h.HasKey(key); err != nil || !ok {
				continue
			}
			if err := h.SetDWord(key, "Start", 0); err != nil {
				return err
			}
			if ok, _ := h.HasKey(key + `\StartOverride`); ok {
				if err := h.DeleteKey(key + `\StartOverride`); err != nil {
					return err
				}
			}
		}
	}
	if o.IDs != nil {
		vals, err := h.Binaries(`MountedDevices`)
		if err != nil {
			return err
		}
		for name, v := range vals {
			if nv, ok := patchIDs(v, *o.IDs, mountedDevice); ok {
				if err := h.SetBinary(`MountedDevices`, name, nv); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// editSoftwareHive writes what o asks for into the SOFTWARE hive.
func editSoftwareHive(h hive, o BootOptions) error {
	if !o.MovedRecovery {
		return nil
	}
	// reagentc looks for the recovery partition anew when it is turned off
	// and on again, which runs as the first administrator signs in.
	return h.SetString(`Microsoft\Windows\CurrentVersion\RunOnce`, "BombVaultRecovery", "cmd.exe /c reagentc /disable & reagentc /enable")
}

// editBCD points the devices of every boot entry at the IDs c gave the
// disk.
func editBCD(h hive, c IDChange) error {
	objects, err := h.SubKeys(`Objects`)
	if err != nil {
		return err
	}
	for _, o := range objects {
		elements, err := h.SubKeys(`Objects\` + o + `\Elements`)
		if err != nil {
			return err
		}
		for _, e := range elements {
			key := `Objects\` + o + `\Elements\` + e
			vals, err := h.Binaries(key)
			if err != nil {
				return err
			}
			if nv, ok := patchIDs(vals["Element"], c, bcdDevice); ok {
				if err := h.SetBinary(key, "Element", nv); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

type idForm int

const (
	mountedDevice idForm = iota
	bcdDevice
)

// patchIDs rewrites the disk and partition IDs in v, a MountedDevices value
// or a BCD element. GUIDs are random enough to replace wherever they turn
// up; an MBR signature is four bytes and is changed only where the format
// puts it.
func patchIDs(v []byte, c IDChange, form idForm) ([]byte, bool) {
	out := bytes.Clone(v)
	switch c.Scheme {
	case SchemeGPT:
		pairs := map[string]string{c.OldDisk: c.NewDisk}
		for o, n := range c.Partitions {
			pairs[o] = n
		}
		for o, n := range pairs {
			ob, err1 := guidBytes(o)
			nb, err2 := guidBytes(n)
			if err1 == nil && err2 == nil {
				out = bytes.ReplaceAll(out, ob, nb)
			}
		}
	case SchemeMBR:
		old, err1 := strconv.ParseUint(c.OldDisk, 16, 32)
		sig, err2 := strconv.ParseUint(c.NewDisk, 16, 32)
		if err1 != nil || err2 != nil {
			return v, false
		}
		if form == mountedDevice {
			if len(out) == 12 && binary.LittleEndian.Uint32(out) == uint32(old) {
				binary.LittleEndian.PutUint32(out, uint32(sig))
			}
			break
		}
		// A partition device names an MBR disk by the signature at 0x38 and
		// says so at 0x30; a device inside a file device sits further in.
		for i := 0; i+0x48 <= len(out); i += 4 {
			if binary.LittleEndian.Uint32(out[i+0x10:]) == 6 && binary.LittleEndian.Uint32(out[i+0x30:]) == 1 && binary.LittleEndian.Uint32(out[i+0x38:]) == uint32(old) {
				binary.LittleEndian.PutUint32(out[i+0x38:], uint32(sig))
			}
		}
	}
	return out, !bytes.Equal(out, v)
}

// guidBytes turns a GUID in its usual text form into the mixed-endian bytes
// GPT and the registry store.
func guidBytes(s string) ([]byte, error) {
	s = strings.Trim(s, "{}")
	raw, err := hex.DecodeString(strings.ReplaceAll(s, "-", ""))
	if err != nil || len(raw) != 16 || strings.Count(s, "-") != 4 {
		return nil, fmt.Errorf("%q is no GUID", s)
	}
	b := make([]byte, 16)
	binary.LittleEndian.PutUint32(b, binary.BigEndian.Uint32(raw))
	binary.LittleEndian.PutUint16(b[4:], binary.BigEndian.Uint16(raw[4:]))
	binary.LittleEndian.PutUint16(b[6:], binary.BigEndian.Uint16(raw[6:]))
	copy(b[8:], raw[8:])
	return b, nil
}
