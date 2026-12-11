package main

import "github.com/junkerderprovinz/bombvault/internal/winsvc"

// holdImager stops the disk reader while its program is replaced, since the
// installer moves a running program aside and the service would go on
// running the old one.
func holdImager() (func() error, error) { return winsvc.Imager.Hold() }
