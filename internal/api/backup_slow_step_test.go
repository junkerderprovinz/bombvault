package api_test

import (
	"context"
	"log"
	"strings"
	"testing"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/api"
	"github.com/junkerderprovinz/bombvault/internal/config"
	"github.com/junkerderprovinz/bombvault/internal/model"
)

// slowInspectDocker answers every inspect only after delay.
type slowInspectDocker struct {
	*fakeServiceDocker
	delay time.Duration
}

func (d slowInspectDocker) Inspect(ctx context.Context, name string) (model.Inspect, error) {
	time.Sleep(d.delay)
	return d.fakeServiceDocker.Inspect(ctx, name)
}

// Between two containers of a pass a backup holds its section with nothing on
// the activity list, so a step that takes long has to name itself in the log.
func TestABackupStepThatTakesLongIsLoggedByName(t *testing.T) {
	defer api.SetSlowBackupStepForTest(20 * time.Millisecond)()
	rig := newFirstBackupRig(t)
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: rig.root, HostMountRoot: rig.root}
	svc := api.NewService(cfg, rig.st, slowInspectDocker{rig.dock, 150 * time.Millisecond}, fakeVirsh{}, rig.eng)
	t.Cleanup(svc.WaitForSamples)

	var out lockedBuffer
	prev, flags := log.Writer(), log.Flags()
	log.SetOutput(&out)
	t.Cleanup(func() { log.SetOutput(prev); log.SetFlags(flags) })

	if _, err := svc.Backup(context.Background(), "nginx"); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	for _, want := range []string{
		`api: backup of "nginx": still inspecting the container after`,
		`api: backup of "nginx": inspecting the container took`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the log lacks %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "preparing the repository") {
		t.Errorf("a quick step was logged:\n%s", got)
	}
}
