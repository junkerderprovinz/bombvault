// Package elevate runs a program of the app with administrator rights, after
// the UAC prompt for them.
package elevate

import "errors"

// ErrRefused means the person turned the administrator prompt down.
var ErrRefused = errors.New("the administrator prompt was turned down")
