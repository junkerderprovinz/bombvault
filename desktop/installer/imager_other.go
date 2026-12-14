//go:build !windows

package main

func holdServices() (func() error, error) { return func() error { return nil }, nil }
