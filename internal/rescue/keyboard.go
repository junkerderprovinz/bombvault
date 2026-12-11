package rescue

import (
	"cmp"
	"context"
	"errors"
	"log"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/rescuemedia"
)

// ErrKeyboard is a layout the stick does not offer.
var ErrKeyboard = errors.New("the stick does not offer that keyboard layout")

// pickedKeyboard holds the layout picked on the stick, which outlives a
// start of the screen but not the stick's.
const pickedKeyboard = "run/bombvault/keyboard"

// Keyboard is the layout the stick's screen starts with: the one picked on
// the stick, else the one the app that wrote the stick chose, else US.
func Keyboard(root string) string {
	if b, err := os.ReadFile(filepath.Join(root, pickedKeyboard)); err == nil { //nolint:gosec // G304: the stick's own file
		if k := rescuemedia.ParseSettings(append([]byte("keyboard="), b...)).Keyboard; k != "" {
			return k
		}
	}
	b, _ := os.ReadFile(filepath.Join(root, "run", "live", "medium", "bombvault-rescue.conf")) //nolint:gosec // G304: the stick's medium
	return cmp.Or(rescuemedia.ParseSettings(b).Keyboard, "us")
}

// SetKeyboard keeps layout for the screen and starts the screen again with
// it, after the answer to the page is out.
func (s *Service) SetKeyboard(layout string) error {
	if !slices.Contains(rescuemedia.Keyboards, layout) {
		return ErrKeyboard
	}
	p := filepath.Join(s.Root, pickedKeyboard)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil { //nolint:gosec // G301: the stick's own folder
		return err
	}
	if err := os.WriteFile(p, []byte(layout+"\n"), 0o644); err != nil { //nolint:gosec // G306: a layout name
		return err
	}
	if s.Screen != nil {
		// The restart ends this program, so the page gets its answer first.
		time.AfterFunc(500*time.Millisecond, func() {
			if err := s.Screen(context.Background()); err != nil {
				log.Printf("rescue: starting the screen again: %v", err)
			}
		})
	}
	return nil
}
