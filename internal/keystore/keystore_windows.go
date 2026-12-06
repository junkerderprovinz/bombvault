package keystore

import (
	"bytes"
	"unsafe"

	"golang.org/x/sys/windows"
)

// entropy ties a blob to this use, so another program that asks DPAPI to
// unseal every machine blob it finds does not get the key without it.
var entropy = []byte("BombVault instance key")

const flags = windows.CRYPTPROTECT_LOCAL_MACHINE | windows.CRYPTPROTECT_UI_FORBIDDEN

func seal(key []byte) ([]byte, error) {
	in, ent := blob(key), blob(entropy)
	var out windows.DataBlob
	if err := windows.CryptProtectData(&in, nil, &ent, 0, nil, flags, &out); err != nil {
		return nil, err
	}
	return take(out), nil
}

func unseal(data []byte) ([]byte, error) {
	in, ent := blob(data), blob(entropy)
	var out windows.DataBlob
	if err := windows.CryptUnprotectData(&in, nil, &ent, 0, nil, flags, &out); err != nil {
		return nil, err
	}
	return take(out), nil
}

func blob(b []byte) windows.DataBlob {
	return windows.DataBlob{Size: uint32(len(b)), Data: &b[0]} //nolint:gosec // G115: a key file is far below 4 GiB
}

// take copies the bytes DPAPI allocated and frees them.
func take(b windows.DataBlob) []byte {
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(b.Data))) //nolint:errcheck,gosec // G103: DPAPI hands back memory it allocated
	return bytes.Clone(unsafe.Slice(b.Data, b.Size))                //nolint:gosec // G103: Size is the length DPAPI gave
}
