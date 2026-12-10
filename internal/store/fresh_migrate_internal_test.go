package store

import (
	"bytes"
	"log"
	"strings"
	"testing"
)

func TestAFreshDatabaseMigratesWithoutTalkingAboutRenumberedSteps(t *testing.T) {
	db, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	var buf bytes.Buffer
	out, flags := log.Writer(), log.Flags()
	log.SetOutput(&buf)
	log.SetFlags(0)
	t.Cleanup(func() { log.SetOutput(out); log.SetFlags(flags) })

	if err := Migrate(db); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	if strings.Contains(buf.String(), "already satisfied") {
		t.Fatalf("a fresh database has no numbering history to report:\n%s", buf.String())
	}
}
