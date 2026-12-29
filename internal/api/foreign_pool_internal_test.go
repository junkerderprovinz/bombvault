package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/restic"
	"github.com/junkerderprovinz/bombvault/internal/secret"
	"github.com/junkerderprovinz/bombvault/internal/zfs"
	"github.com/junkerderprovinz/bombvault/internal/zfsrepl"
)

// poolHost is a ZFS host that only lists its pools.
type poolHost struct {
	pools []string
	err   error
}

func (h *poolHost) Run(context.Context, []string) (string, error) {
	var out strings.Builder
	for _, p := range h.pools {
		out.WriteString(p + "\t1000\t3000\n")
	}
	return out.String(), h.err
}

func (h *poolHost) Send(context.Context, []string) (io.ReadCloser, func() error, error) {
	return nil, nil, errors.New("nothing is sent here")
}

func (h *poolHost) Receive(context.Context, []string, io.Reader) error {
	return errors.New("nothing is received here")
}

func withPools(s *Service, pools ...string) *poolHost {
	h := &poolHost{pools: pools}
	s.replica.hostEnd = func() (zfsrepl.End, error) { return h, nil }
	return h
}

// prepareZvolVM prepares the restore of zvolvm, whose zvol was backed up from
// the pool tank, into a folder of a host that has pools.
func prepareZvolVM(t *testing.T, pool string, pools ...string) (vmRestorePlan, error) {
	t.Helper()
	eng := &foreignRecordingEngine{snaps: zvolvmRun()}
	s := vmRestoreSvc(t, eng)
	s.ssh = &fakeHostSSH{}
	withPools(s, pools...)
	repoDir := filepath.Join(t.TempDir(), "repo")
	seedResticRepoDir(t, repoDir)
	writeMountFixture(t, "/", "/host/user", "/host/user/vmrestore")
	tg := vmTargetJSON(t, "zvolvm", vmZvolDomainXML, []string{"/host/user/pool/domains/zvolvm/zvolvm.qcow2"}, "/etc/libvirt/qemu/nvram/zvolvm_VARS.fd")
	plan, err := s.prepareRestoreVMForTarget(context.Background(),
		repoRef{repo: repoDir}, "zvolvm", "latest", tg, tagIdentity("vm:zvolvm"), "/host/user/vmrestore", pool)
	if len(eng.restores) != 0 {
		t.Fatalf("preparing restored %v", eng.restores)
	}
	return plan, err
}

func TestAForeignVMKeepsItsPoolWhenThisHostHasIt(t *testing.T) {
	plan, err := prepareZvolVM(t, "", "boot-pool", "tank")
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.blockDisks) != 1 || plan.blockDisks[0].Dataset != "tank/vms/zvolvm/disk1" {
		t.Fatalf("block disks = %+v, want the zvol at its own place", plan.blockDisks)
	}
	if !strings.Contains(plan.domainXML, "/dev/zvol/tank/vms/zvolvm/disk1") {
		t.Fatalf("domain XML = %s, want it left on the zvol", plan.domainXML)
	}
}

func TestAForeignVMGoesIntoTheChosenPool(t *testing.T) {
	plan, err := prepareZvolVM(t, "flash", "boot-pool", "flash")
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.blockDisks) != 1 || plan.blockDisks[0].Dataset != "flash/vms/zvolvm/disk1" || plan.blockDisks[0].Size != 1<<30 {
		t.Fatalf("block disks = %+v, want the zvol in flash at its backed up size", plan.blockDisks)
	}
	if !strings.Contains(plan.domainXML, "<source dev='/dev/zvol/flash/vms/zvolvm/disk1'/>") || strings.Contains(plan.domainXML, "/dev/zvol/tank/") {
		t.Fatalf("domain XML = %s, want the VM pointed at the restored zvol", plan.domainXML)
	}
}

func TestAForeignVMRefusesAMissingPoolUntilOneIsChosen(t *testing.T) {
	for _, pool := range []string{"", "   "} {
		if _, err := prepareZvolVM(t, pool, "flash"); missingPoolName(err) != "tank" {
			t.Errorf("pool %q: err = %v, want a refusal naming tank", pool, err)
		}
	}
}

func TestAForeignVMGoesOnlyOntoAPoolOfThisHost(t *testing.T) {
	for _, pool := range []string{"nope", "-badpool", "flash/vms", "flash;reboot", "boot-pool"} {
		_, err := prepareZvolVM(t, pool, "boot-pool", "flash")
		if err == nil || !strings.Contains(err.Error(), pool) {
			t.Errorf("pool %q: err = %v, want a refusal naming it", pool, err)
			continue
		}
		if got := scrubError(err); strings.Contains(got, "[path]") {
			t.Errorf("pool %q: the message lost the name: %s", pool, got)
		}
	}
}

func TestAForeignVMIsNotRestoredWhenThePoolsCannotBeRead(t *testing.T) {
	eng := &foreignRecordingEngine{snaps: zvolvmRun()}
	s := vmRestoreSvc(t, eng)
	s.ssh = &fakeHostSSH{}
	withPools(s).err = errors.New("zfs: command not found")
	repoDir := filepath.Join(t.TempDir(), "repo")
	seedResticRepoDir(t, repoDir)
	writeMountFixture(t, "/", "/host/user", "/host/user/vmrestore")
	tg := vmTargetJSON(t, "zvolvm", vmZvolDomainXML, []string{"/host/user/pool/domains/zvolvm/zvolvm.qcow2"}, "")
	_, err := s.prepareRestoreVMForTarget(context.Background(),
		repoRef{repo: repoDir}, "zvolvm", "latest", tg, tagIdentity("vm:zvolvm"), "/host/user/vmrestore", "flash")
	if err == nil || !strings.Contains(err.Error(), "zfs: command not found") {
		t.Fatalf("err = %v, want the reason the pools could not be read", err)
	}
}

func TestZvolsOfTwoPoolsDoNotLandOnEachOther(t *testing.T) {
	s := vmRestoreSvc(t, &foreignRecordingEngine{})
	withPools(s, "flash")
	_, err := s.zvolPlaces(context.Background(), "vm", []string{"tank/vms/disk", "fast/vms/disk"}, "flash")
	if err == nil || !strings.Contains(err.Error(), "flash/vms/disk") {
		t.Fatalf("err = %v, want a refusal naming the place both disks would take", err)
	}
	got, err := s.zvolPlaces(context.Background(), "vm", []string{"tank/vms/disk0", "tank/vms/disk1"}, "flash")
	if want := []string{"flash/vms/disk0", "flash/vms/disk1"}; err != nil || !slices.Equal(got, want) {
		t.Fatalf("places = %v, err %v, want %v", got, err, want)
	}
}

// openForeignZvolVM opens an old backup folder that holds zvolvm.
func openForeignZvolVM(t *testing.T, s *Service) string {
	t.Helper()
	tg := vmTargetJSON(t, "zvolvm", vmZvolDomainXML, []string{"/host/user/pool/domains/zvolvm/zvolvm.qcow2"}, "")
	repoDir := filepath.Join(s.cfg.HostMountRoot, "backups", "other")
	if err := os.MkdirAll(filepath.Join(repoDir, "vm-def"), 0o750); err != nil {
		t.Fatal(err)
	}
	seedForeignRepoMarker(t, s, "backups/other")
	enc, err := secret.Encrypt(foreignTestKey, []byte(tg.Definition))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repoDir, "vm-def", "zvolvm.def"), enc, 0o600); err != nil {
		t.Fatal(err)
	}
	id, _, err := s.OpenForeign(context.Background(), "backups/other", foreignTestKey, nil)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestForeignVMPoolsListsWhereTheDisksCanGo(t *testing.T) {
	s := newForeignTestService(t, &foreignRecordingEngine{opens: opensEncrypted, snaps: zvolvmRun()})
	s.ssh = &fakeHostSSH{}
	id := openForeignZvolVM(t, s)

	withPools(s, "boot-pool", "flash", "bulk")
	missing, pools, err := s.ForeignVMPools(context.Background(), id, "zvolvm")
	want := []zfs.Pool{{Name: "flash", SizeBytes: 4000, FreeBytes: 3000}, {Name: "bulk", SizeBytes: 4000, FreeBytes: 3000}}
	if err != nil || missing != "tank" || !reflect.DeepEqual(pools, want) {
		t.Fatalf("missing=%q pools=%+v err=%v, want tank and %+v", missing, pools, err, want)
	}

	withPools(s, "tank", "flash")
	if missing, pools, err = s.ForeignVMPools(context.Background(), id, "zvolvm"); err != nil || missing != "" || pools != nil {
		t.Fatalf("missing=%q pools=%v err=%v, want nothing when tank exists", missing, pools, err)
	}
}

func TestTheForeignVMPoolsRouteAnswersWithoutAReadableHost(t *testing.T) {
	s := newForeignTestService(t, &foreignRecordingEngine{opens: opensEncrypted, snaps: zvolvmRun()})
	s.ssh = &fakeHostSSH{}
	id := openForeignZvolVM(t, s)
	ask := func() map[string]any {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, "/api/foreign/vm-pools", strings.NewReader(`{"session":"`+id+`","item":"zvolvm"}`))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		NewHandler(s.cfg, s.store, nil, s, nil, nil).handleForeignVMPools(w, req)
		var out map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil || w.Code != http.StatusOK || out["ok"] != true {
			t.Fatalf("answer %d %s", w.Code, w.Body)
		}
		return out
	}

	withPools(s, "flash")
	out := ask()
	pools, _ := out["pools"].([]any)
	if out["missingPool"] != "tank" || len(pools) != 1 {
		t.Fatalf("answer = %v, want tank missing and the pool flash", out)
	}

	withPools(s).err = errors.New("the host does not answer")
	out = ask()
	if pools, ok := out["pools"].([]any); out["missingPool"] != "" || !ok || len(pools) != 0 {
		t.Fatalf("answer = %v, want an empty list", out)
	}
}

// dryEngine previews a restore that writes nothing into a folder.
type dryEngine struct{ *foreignRecordingEngine }

func (dryEngine) RestorePreview(context.Context, string, restic.PreviewStep, restic.Mode, func(restic.PreviewItem)) error {
	return nil
}

func TestCheckRestoreFlagsAMissingPool(t *testing.T) {
	s := newForeignTestService(t, dryEngine{&foreignRecordingEngine{opens: opensEncrypted, snaps: zvolvmRun()}})
	s.ssh = &fakeHostSSH{}
	id := openForeignZvolVM(t, s)
	withPools(s, "flash")
	s.cfg.HostMountRoot, s.cfg.HostSourceRoot = "/host/user", "/mnt"
	writeMountFixture(t, "/", "/host/user", "/host/user/vmrestore")

	req := RestoreCheckRequest{Kind: checkForeign, Session: id, Domain: "vms", Name: "zvolvm", SnapshotID: "latest", TargetPath: "vmrestore"}
	res, err := s.CheckRestore(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	last := res.Checks[len(res.Checks)-1]
	if res.Ready || last.ID != lineSpace || last.Reason != reasonNoPool || last.Detail != "tank" {
		t.Fatalf("ready=%v checks=%+v, want a failed space line naming tank", res.Ready, res.Checks)
	}

	req.ZvolPool = "flash"
	if res, err = s.CheckRestore(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	if res.Plan == nil || len(res.Plan.Zvols) != 1 || res.Plan.Zvols[0].Dataset != "flash/vms/zvolvm/disk1" {
		t.Fatalf("plan = %+v, want the zvol on flash", res.Plan)
	}
}
