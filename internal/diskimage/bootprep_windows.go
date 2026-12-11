package diskimage

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"syscall"
	"time"
	"unsafe"

	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// PrepareBoot readies the Windows on the restored disk for its first start
// by editing its registry and boot configuration offline. A copy next to
// the disk it was imaged from stays offline and is left alone.
func (t *diskTarget) PrepareBoot(ctx context.Context, o BootOptions) (BootResult, error) {
	if t.hasTwin() {
		return BootResult{Skipped: SkipTwin}, nil
	}
	if err := t.bringOnline(); err != nil {
		return BootResult{}, err
	}
	win, vols, err := t.windowsVolume(ctx)
	if err != nil {
		return BootResult{}, err
	}
	if win == "" {
		return BootResult{Skipped: SkipNoWindows}, nil
	}
	config := win + `Windows\System32\config\`
	if err := withHive(config+"SYSTEM", func(h hive) error { return editSystemHive(h, o) }); err != nil {
		return BootResult{}, fmt.Errorf("edit the SYSTEM hive: %w", err)
	}
	if o.MovedRecovery {
		if err := withHive(config+"SOFTWARE", func(h hive) error { return editSoftwareHive(h, o) }); err != nil {
			return BootResult{}, fmt.Errorf("edit the SOFTWARE hive: %w", err)
		}
	}
	if o.IDs != nil {
		for _, v := range vols {
			for _, rel := range []string{`EFI\Microsoft\Boot\BCD`, `Boot\BCD`} {
				if _, err := os.Stat(v.path + rel); err != nil {
					continue
				}
				if err := withHive(v.path+rel, func(h hive) error { return editBCD(h, *o.IDs) }); err != nil {
					return BootResult{}, fmt.Errorf("edit the boot configuration: %w", err)
				}
			}
		}
	}
	return BootResult{Prepared: true}, nil
}

// windowsVolume waits for Windows to mount the volumes of the disk that just
// came online and returns the one that holds a Windows, with all of them.
func (t *diskTarget) windowsVolume(ctx context.Context) (string, []volume, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	for {
		vols, err := volumesOn(map[int]bool{t.number: true})
		if err != nil {
			return "", nil, err
		}
		for _, v := range vols {
			if _, err := os.Stat(v.path + `Windows\System32\config\SYSTEM`); err == nil {
				return v.path, vols, nil
			}
		}
		select {
		case <-ctx.Done():
			return "", vols, nil
		case <-time.After(time.Second):
		}
	}
}

var (
	procRegLoadKeyW     = windows.NewLazySystemDLL("advapi32.dll").NewProc("RegLoadKeyW")
	procRegUnLoadKeyW   = windows.NewLazySystemDLL("advapi32.dll").NewProc("RegUnLoadKeyW")
	procRegCreateKeyExW = windows.NewLazySystemDLL("advapi32.dll").NewProc("RegCreateKeyExW")
)

// regOptionBackupRestore opens a key with the access the backup and restore
// privileges give, whatever its ACL says: the keys of a BCD store keep
// administrators from writing.
const regOptionBackupRestore = 4

// withHive loads the hive file at path under HKEY_LOCAL_MACHINE for the
// length of fn.
func withHive(path string, fn func(hive) error) error {
	if err := winio.EnableProcessPrivileges([]string{"SeBackupPrivilege", "SeRestorePrivilege"}); err != nil {
		return err
	}
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	name := "BombVault-" + hex.EncodeToString(b)
	n, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return err
	}
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	if r, _, _ := procRegLoadKeyW.Call(uintptr(windows.HKEY_LOCAL_MACHINE), uintptr(unsafe.Pointer(n)), uintptr(unsafe.Pointer(p))); r != 0 { //nolint:gosec // G103: RegLoadKeyW takes string pointers
		return fmt.Errorf("load %s: %w", path, syscall.Errno(r))
	}
	ferr := fn(regHive{root: name})
	if r, _, _ := procRegUnLoadKeyW.Call(uintptr(windows.HKEY_LOCAL_MACHINE), uintptr(unsafe.Pointer(n))); r != 0 { //nolint:gosec // G103: as above
		return errors.Join(ferr, fmt.Errorf("unload %s: %w", path, syscall.Errno(r)))
	}
	return ferr
}

// regHive is a hive loaded under HKEY_LOCAL_MACHINE\root.
type regHive struct{ root string }

func (h regHive) path(key string) string {
	if key == "" {
		return h.root
	}
	return h.root + `\` + key
}

func (h regHive) open(key string) (registry.Key, error) {
	p, err := windows.UTF16PtrFromString(h.path(key))
	if err != nil {
		return 0, err
	}
	var k windows.Handle
	if err := windows.RegOpenKeyEx(windows.HKEY_LOCAL_MACHINE, p, regOptionBackupRestore, 0, &k); err != nil {
		return 0, err
	}
	return registry.Key(k), nil
}

func (h regHive) DWord(key, name string) (uint32, bool, error) {
	k, err := h.open(key)
	if errors.Is(err, registry.ErrNotExist) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	defer k.Close() //nolint:errcheck // a key handle
	v, _, err := k.GetIntegerValue(name)
	if errors.Is(err, registry.ErrNotExist) {
		return 0, false, nil
	}
	return uint32(v), err == nil, err //nolint:gosec // G115: a DWORD
}

func (h regHive) create(key string) (registry.Key, error) {
	p, err := windows.UTF16PtrFromString(h.path(key))
	if err != nil {
		return 0, err
	}
	var k windows.Handle
	if r, _, _ := procRegCreateKeyExW.Call(uintptr(windows.HKEY_LOCAL_MACHINE), uintptr(unsafe.Pointer(p)), 0, 0, regOptionBackupRestore, 0, 0, uintptr(unsafe.Pointer(&k)), 0); r != 0 { //nolint:gosec // G103: RegCreateKeyExW takes pointers
		return 0, syscall.Errno(r)
	}
	return registry.Key(k), nil
}

func (h regHive) SetDWord(key, name string, v uint32) error {
	k, err := h.create(key)
	if err != nil {
		return err
	}
	defer k.Close() //nolint:errcheck // a key handle
	return k.SetDWordValue(name, v)
}

func (h regHive) SetString(key, name, v string) error {
	k, err := h.create(key)
	if err != nil {
		return err
	}
	defer k.Close() //nolint:errcheck // a key handle
	return k.SetStringValue(name, v)
}

func (h regHive) SetBinary(key, name string, v []byte) error {
	k, err := h.create(key)
	if err != nil {
		return err
	}
	defer k.Close() //nolint:errcheck // a key handle
	return k.SetBinaryValue(name, v)
}

func (h regHive) HasKey(key string) (bool, error) {
	k, err := h.open(key)
	if errors.Is(err, registry.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, k.Close()
}

func (h regHive) DeleteKey(key string) error {
	return registry.DeleteKey(registry.LOCAL_MACHINE, h.path(key))
}

func (h regHive) SubKeys(key string) ([]string, error) {
	k, err := h.open(key)
	if errors.Is(err, registry.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer k.Close() //nolint:errcheck // a key handle
	return k.ReadSubKeyNames(-1)
}

func (h regHive) Binaries(key string) (map[string][]byte, error) {
	k, err := h.open(key)
	if errors.Is(err, registry.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer k.Close() //nolint:errcheck // a key handle
	names, err := k.ReadValueNames(-1)
	if err != nil {
		return nil, err
	}
	out := map[string][]byte{}
	for _, n := range names {
		if v, typ, err := k.GetBinaryValue(n); err == nil && typ == registry.BINARY {
			out[n] = v
		}
	}
	return out, nil
}
