//go:build !windows

package keystore

func seal(key []byte) ([]byte, error) { return key, nil }

func unseal(data []byte) ([]byte, error) { return data, nil }
