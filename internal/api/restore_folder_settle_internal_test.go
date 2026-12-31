package api

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/store"
)

func TestRestoredFilesGoBesideTheBackupsUntilSomebodyChoosesAFolder(t *testing.T) {
	const moved = "user/backup/container"
	for name, c := range map[string]struct {
		change func(*store.Settings)
		onDisk string
		want   string
	}{
		"backups in a share of their own":     {want: "user/backup/restore"},
		"an empty folder from a test restore": {onDisk: "user/bombvault/restore/", want: "user/backup/restore"},
		"restored files in the old folder":    {onDisk: "user/bombvault/restore/web/index.html", want: store.ServerRestoreFolder},
		"backups in the old share":            {onDisk: "user/bombvault/vms/config", want: store.ServerRestoreFolder},
		"somebody chose the folder":           {change: func(s *store.Settings) { s.RestoreFolderChosen = true }, want: store.ServerRestoreFolder},
		"another folder is set":               {change: func(s *store.Settings) { s.RestoreFolder = "user/back" }, want: "user/back"},
		"backups that are a share as a whole": {change: func(s *store.Settings) { s.ContainersPath = "user/backups" }, want: store.ServerRestoreFolder},
		"backups in the cloud":                {change: func(s *store.Settings) { s.ContainersPath = "s3:https://s3.example.com/a/b" }, want: store.ServerRestoreFolder},
		"a repository in the folder above":    {change: func(s *store.Settings) { s.FilesPath = "user/backup" }, want: store.ServerRestoreFolder},
		"only the folders keep another place": {change: func(s *store.Settings) {
			s.ContainersPath, s.FilesPath = store.DefaultSectionPath("containers"), "disk3/safe/files"
		}, want: "disk3/safe/restore"},
		"every section in its default folder": {change: func(s *store.Settings) { s.ContainersPath = store.DefaultSectionPath("containers") }, want: store.ServerRestoreFolder},
	} {
		t.Run(name, func(t *testing.T) {
			f := newPlacementFixture(t)
			s := storedSettings(t, f.st)
			for _, d := range offsiteConfigDomains {
				setDomainPath(&s, d, store.DefaultSectionPath(d))
			}
			s.ContainersPath = moved
			if c.change != nil {
				c.change(&s)
			}
			if err := f.st.UpdateSettings(s); err != nil {
				t.Fatal(err)
			}
			if c.onDisk != "" {
				putOnDisk(t, filepath.Join(f.root, c.onDisk), c.onDisk[len(c.onDisk)-1] == '/')
			}

			if err := SettleRestoreFolder(f.st, f.root); err != nil {
				t.Fatal(err)
			}

			if got := storedSettings(t, f.st).RestoreFolder; got != c.want {
				t.Errorf("restores go to %q, want %q", got, c.want)
			}
		})
	}
}

func putOnDisk(t *testing.T, path string, folder bool) {
	t.Helper()
	dir := path
	if !folder {
		dir = filepath.Dir(path)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if folder {
		return
	}
	if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestMovingTheBackupsInTheSettingsTakesTheRestoreFolderAlong(t *testing.T) {
	f := newPlacementFixture(t)
	s := storedSettings(t, f.st)
	s.ContainersPath, s.VMsPath, s.FilesPath = "", "", ""
	if err := f.st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	v := toView(s)
	v.ContainersPath = "user/backup/container"

	if res := f.do("PUT", "/api/settings", v); res["ok"] != true {
		t.Fatalf("PUT: %v", res["error"])
	}

	if got := storedSettings(t, f.st).RestoreFolder; got != "user/backup/restore" {
		t.Errorf("restores go to %q, want them beside the backups", got)
	}
}

func TestARestoreFolderPickedInTheSettingsStays(t *testing.T) {
	f := newPlacementFixture(t)
	s := storedSettings(t, f.st)
	s.ContainersPath, s.RestoreFolder = "user/backup/container", "user/back"
	if err := f.st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	v := toView(s)
	v.RestoreFolder = store.ServerRestoreFolder

	if res := f.do("PUT", "/api/settings", v); res["ok"] != true {
		t.Fatalf("PUT: %v", res["error"])
	}
	if err := SettleRestoreFolder(f.st, f.root); err != nil {
		t.Fatal(err)
	}

	if got := storedSettings(t, f.st).RestoreFolder; got != store.ServerRestoreFolder {
		t.Errorf("restores go to %q, want the folder somebody picked", got)
	}
}
