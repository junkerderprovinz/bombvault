package api

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/platform"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

func TestADesktopSetRefusalSpeaksOfThisComputer(t *testing.T) {
	for _, desktop := range []bool{false, true} {
		f := newPlacementFixture(t)
		if desktop {
			f.svc.SetPlatform(platform.Desktop{})
		}
		if err := os.MkdirAll(filepath.Join(filepath.FromSlash(f.root), "docs"), 0o750); err != nil {
			t.Fatal(err)
		}
		f.eng.listErr[f.domainPath("files")] = ErrBackupPathNotMounted
		for path, want := range map[string]string{
			"missing": store.ReasonSetFolderGoneDesktop,
			"../up":   reasonSetPathInvalidDesktop,
			"docs":    store.ReasonRepoGoneDesktop,
		} {
			res := f.do(http.MethodPost, "/api/files/sets", map[string]any{"name": "docs", "path": path})
			if got := res["error"] == want; got != desktop {
				t.Errorf("desktop=%v: path %s answered %v", desktop, path, res)
			}
		}
	}
}

func TestAnAbsoluteSetPathIsRefusedWithThePathToEnter(t *testing.T) {
	for _, desktop := range []bool{false, true} {
		f := newPlacementFixture(t)
		if desktop {
			f.svc.SetPlatform(platform.Desktop{})
		}
		res := f.do(http.MethodPost, "/api/files/sets", map[string]any{"name": "docs", "path": "/home/anna/docs"})
		if res["code"] != codeSetPathInvalid || res["suggest"] != "home/anna/docs" {
			t.Errorf("desktop=%v: POST = %v, want code %s with the suggestion home/anna/docs", desktop, res, codeSetPathInvalid)
		}
	}
}

func TestASetNameAResticTagCannotCarryIsCoded(t *testing.T) {
	f := newPlacementFixture(t)
	f.svc.SetPlatform(platform.Desktop{})
	res := f.do(http.MethodPost, "/api/files/sets", map[string]any{"name": "Quelle Daten", "path": "docs"})
	if res["code"] != codeSetNameInvalid {
		t.Errorf("POST = %v, want code %s", res, codeSetNameInvalid)
	}
}
