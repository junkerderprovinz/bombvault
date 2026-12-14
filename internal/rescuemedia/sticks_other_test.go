//go:build !linux && !windows

package rescuemedia

import (
	"context"
	"testing"
)

func TestSticksListsNothingWhereThereIsNoStickWriter(t *testing.T) {
	sticks, err := Sticks("/")(context.Background())
	if err != nil || len(sticks) != 0 {
		t.Fatalf("Sticks = %v, %v, want no sticks and no error", sticks, err)
	}
}
