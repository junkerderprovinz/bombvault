//go:build !linux && !windows

package hostos

func name() string { return "" }
