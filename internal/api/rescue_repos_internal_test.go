package api

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/restickey"
)

func TestTheReposOfAnEmergencyCarryWhatOpensThem(t *testing.T) {
	kit := kitOfTheOldInstall(t)
	f := newPlacementFixture(t)
	if _, _, err := f.svc.EmergencyRepos(); !errors.Is(err, errNoEmergency) {
		t.Fatalf("repos without an emergency: %v", err)
	}

	if err := f.svc.ReadEmergencyKit(context.Background(), kit, ""); err != nil {
		t.Fatal(err)
	}
	repos, server, err := f.svc.EmergencyRepos()
	if err != nil {
		t.Fatal(err)
	}
	if server == "" {
		t.Error("the emergency names no server")
	}
	var names []string
	for _, r := range repos {
		names = append(names, r.Name+" "+filepath.Base(r.Location))
	}
	if want := "containers containers,vms vms,vms vms,files files"; strings.Join(names, ",") != want {
		t.Fatalf("got repos %v, want the readable ones %s", names, want)
	}
	for _, r := range repos {
		if r.Location == "" || !r.Mode.Encrypted || r.Mode.Password != restickey.Derive(oldKey) || !r.Mode.NoLock {
			t.Errorf("repo %+v does not open the old backups read only", r)
		}
	}
}
