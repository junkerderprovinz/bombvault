//go:build !windows

package api

func localFormRefusal(_, _ string) error { return nil }

func driveForm(loc string) string { return loc }
