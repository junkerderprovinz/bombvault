package conditions_test

import (
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/conditions"
)

func TestKeepAwakeLetsGoOnceAndThenNoMore(t *testing.T) {
	release := conditions.KeepAwake("a test")
	release()
	release()
}
