//go:build !windows

package main

func holdImager() (func() error, error) { return func() error { return nil }, nil }
