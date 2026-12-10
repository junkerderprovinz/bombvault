package api

import (
	"bytes"
	"log"
	"strings"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/platform"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

func TestAComputerListsTheRepositoriesOfItsFoldersAloneAndQuietly(t *testing.T) {
	in := newInstance(t, "laptop", strings.Repeat("c3", 32))
	in.svc.SetPlatform(platform.Desktop{})
	if _, err := in.st.MutateSettings(func(s *store.Settings) error {
		s.ContainersPath, s.VMsPath, s.FlashPath, s.ConfigPath, s.ZFSPath = "", "", "", "", ""
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	var logged bytes.Buffer
	was := log.Writer()
	log.SetOutput(&logged)
	defer log.SetOutput(was)

	if _, err := in.svc.OwnRepos(); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(logged.String(), "could not be listed") {
		t.Errorf("a computer looked for the sections it has not: %s", logged.String())
	}
}
