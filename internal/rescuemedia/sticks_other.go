//go:build !linux && !windows

package rescuemedia

import "context"

// Sticks lists nothing: only Linux and Windows write the rescue stick.
func Sticks(string) func(context.Context) ([]Stick, error) {
	return func(context.Context) ([]Stick, error) { return nil, nil }
}
