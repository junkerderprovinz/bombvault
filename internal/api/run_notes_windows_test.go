package api

import (
	"slices"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/backup"
	"github.com/junkerderprovinz/bombvault/internal/config"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

// restic names the files of a desktop as /C/Users/..., and the person at the
// computer knows them as C:\Users\....
func TestTheNotesOfABackupNameThePathsTheWayWindowsDoes(t *testing.T) {
	s := &Service{cfg: config.Config{HostMountRoot: "/", HostSourceRoot: "/"}}
	got := s.sawLessNotes(backup.Summary{
		Missing:    "/C/Users/Anna/Fotos, /D/Musik",
		Unreadable: "/C/Users/Anna/src/locked.db is open in another program; /C/Users/Anna/Größe ä/b.txt is open in another program; /C/Users/Anna/src/name.",
	})
	want := []string{
		store.NoteFoldersMissing + `: C:\Users\Anna\Fotos, D:\Musik`,
		store.NoteFilesInUse + `: C:\Users\Anna\src\locked.db, C:\Users\Anna\Größe ä\b.txt`,
		store.NoteFilesUnreadable + `: C:\Users\Anna\src\name.`,
	}
	if !slices.Equal(got, want) {
		t.Fatalf("notes = %q, want %q", got, want)
	}
}
