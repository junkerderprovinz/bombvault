package main

import (
	"errors"

	"github.com/junkerderprovinz/bombvault/internal/winsvc"
)

// holdServices stops the services that run the program while it is replaced,
// since the installer moves a running program aside and a service would go on
// running the old one.
func holdServices() (func() error, error) {
	imager, err := winsvc.Imager.Hold()
	if err != nil {
		return nil, err
	}
	vault, err := winsvc.Vault.Hold()
	if err != nil {
		_ = imager()
		return nil, err
	}
	return func() error { return errors.Join(imager(), vault()) }, nil
}
