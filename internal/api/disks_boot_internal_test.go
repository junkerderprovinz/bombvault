package api

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/config"
	"github.com/junkerderprovinz/bombvault/internal/diskimage"
	"github.com/junkerderprovinz/bombvault/internal/diskimage/bootdrill"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

// screenPPM is a small screen with a bar of text on it.
func screenPPM() []byte {
	var b bytes.Buffer
	fmt.Fprintf(&b, "P6 16 8 255\n")
	px := make([]byte, 16*8*3)
	for i := 3 * 16 * 3; i < 4*16*3; i++ {
		px[i] = 220
	}
	b.Write(px)
	return b.Bytes()
}

type bootMachine struct{ loops bool }

func (m bootMachine) Resets(context.Context) (int, error) {
	if m.loops {
		return int(time.Now().UnixMilli() / 10 % 1000), nil
	}
	return 0, nil
}
func (bootMachine) Running(context.Context) (bool, error)      { return true, nil }
func (bootMachine) Screenshot(context.Context) ([]byte, error) { return screenPPM(), nil }
func (bootMachine) Close(context.Context) error                { return nil }

type bootRunner struct{ loops bool }

func (bootRunner) Name() string { return "fake" }
func (r bootRunner) Start(context.Context, bootdrill.Spec) (bootdrill.Machine, error) {
	return bootMachine(r), nil
}

var quickWatch = bootdrill.Watch{Timeout: 5 * time.Second, Poll: 5 * time.Millisecond, Settle: 30 * time.Millisecond, Resets: 3, Window: time.Second}

// canBootHere lets the fixture start images itself with a fake runner.
func (f diskFixture) canBootHere(loops bool) {
	dir := f.t.TempDir()
	f.svc.disks.bootHere = func(context.Context) (bootdrill.Runner, string, error) { return bootRunner{loops}, dir, nil }
	f.svc.disks.bootWatch = quickWatch
	f.svc.disks.bootPoll = 5 * time.Millisecond
}

func (f diskFixture) cannotBootHere() {
	f.svc.disks.bootHere = func(context.Context) (bootdrill.Runner, string, error) { return nil, "", bootdrill.ErrNotLinux }
}

// bootState waits for the start test of set id to end and returns how the
// card sees it.
func (f diskFixture) bootState(id string) map[string]any {
	f.t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		res := f.do(http.MethodGet, "/api/disks/sets/"+id+"/drill/boot", nil)
		boot, _ := res["boot"].(map[string]any)
		if boot == nil {
			f.t.Fatalf("boot state = %v", res)
		}
		if boot["running"] != true {
			return boot
		}
		if time.Now().After(deadline) {
			f.t.Fatal("the start test never ended")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func (f diskFixture) imagedSet() string {
	f.t.Helper()
	id := f.createSet()
	if _, err := f.svc.BackupDiskSet(context.Background(), id); err != nil {
		f.t.Fatal(err)
	}
	return id
}

func TestAStartTestRunsHereAndKeepsTheScreen(t *testing.T) {
	f := newDiskFixture(t)
	f.canBootHere(false)
	id := f.imagedSet()
	if boot := f.do(http.MethodGet, "/api/disks/sets/"+id+"/drill/boot", nil)["boot"].(map[string]any); boot["where"] != "here" {
		t.Errorf("before the test = %v", boot)
	}
	res := f.do(http.MethodPost, "/api/disks/sets/"+id+"/drill", map[string]any{"kind": "boot"})
	if res["ok"] != true || res["running"] != true {
		t.Fatalf("start = %v", res)
	}
	drill := f.bootState(id)["drill"].(map[string]any)
	if drill["ok"] != true || drill["outcome"] != "started" || drill["shot"] != true || drill["server"] != f.svc.pairName() {
		t.Errorf("drill = %v", drill)
	}
	screen := f.download("/api/disks/sets/" + id + "/drill/boot/screen")
	if screen.Code != http.StatusOK || screen.Header().Get("Content-Type") != "image/png" || !bytes.HasPrefix(screen.Body.Bytes(), []byte("\x89PNG")) {
		t.Errorf("screen: %d %q", screen.Code, screen.Header().Get("Content-Type"))
	}
	set := f.do(http.MethodGet, "/api/disks/sets", nil)["sets"].([]any)[0].(map[string]any)
	if boot := set["drills"].(map[string]any)["boot"].(map[string]any); boot["outcome"] != "started" {
		t.Errorf("set's start test = %v", boot)
	}
}

func TestAStartTestThatLoopsIsRecordedAsALoop(t *testing.T) {
	f := newDiskFixture(t)
	f.canBootHere(true)
	id := f.imagedSet()
	if res := f.do(http.MethodPost, "/api/disks/sets/"+id+"/drill", map[string]any{"kind": "boot"}); res["ok"] != true {
		t.Fatalf("start = %v", res)
	}
	drill := f.bootState(id)["drill"].(map[string]any)
	if drill["ok"] != false || drill["outcome"] != "loops" {
		t.Errorf("drill = %v", drill)
	}
}

func TestAComputerWithoutAServerSaysWhyItCannotStartAnImage(t *testing.T) {
	f := newDiskFixture(t)
	f.cannotBootHere()
	id := f.imagedSet()
	if boot := f.do(http.MethodGet, "/api/disks/sets/"+id+"/drill/boot", nil)["boot"].(map[string]any); boot["why"] != bootWhyNoServer {
		t.Errorf("boot = %v", boot)
	}
	if res := f.do(http.MethodPost, "/api/disks/sets/"+id+"/drill", map[string]any{"kind": "boot"}); res["ok"] == true || res["reason"] != bootWhyNoServer {
		t.Errorf("start = %v", res)
	}
	if res := f.download("/api/disks/sets/" + id + "/drill/boot/screen"); res.Code != http.StatusNotFound {
		t.Errorf("a screen without a test: %d", res.Code)
	}
}

// asNodeOf makes the fixture a node whose folders home placed, with its
// calls to home answered by home's own handler.
func (f diskFixture) asNodeOf(home diskFixture, nodeID string) {
	f.t.Helper()
	f.svc.cfg.Mode = config.ModeNode
	if err := f.svc.store.SetNodePlacement(store.NodePlacement{Domain: "files", Repo: "/srv/placed/files"}); err != nil {
		f.t.Fatal(err)
	}
	answers := home.svc.answersForNode(nodeID)
	f.svc.disks.callHome = func(_ context.Context, path string, body []byte) (int, []byte, error) {
		rec := httptest.NewRecorder()
		answers.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, path, bytes.NewReader(body)))
		return rec.Code, rec.Body.Bytes(), nil
	}
	home.svc.disks.nodeRepo = func(context.Context, string) (diskimage.Repo, error) { return f.repo, nil }
}

func TestANodeHasItsHomeStartTheImage(t *testing.T) {
	node, home := newDiskFixture(t), newDiskFixture(t)
	node.cannotBootHere()
	home.canBootHere(false)
	node.svc.disks.bootPoll = 5 * time.Millisecond
	node.asNodeOf(home, "node-1")
	id := node.imagedSet()
	if boot := node.do(http.MethodGet, "/api/disks/sets/"+id+"/drill/boot", nil)["boot"].(map[string]any); boot["where"] != "server" {
		t.Fatalf("before the test = %v", boot)
	}
	if res := node.do(http.MethodPost, "/api/disks/sets/"+id+"/drill", map[string]any{"kind": "boot"}); res["ok"] != true {
		t.Fatalf("start = %v", res)
	}
	drill := node.bootState(id)["drill"].(map[string]any)
	if drill["ok"] != true || drill["server"] != home.svc.pairName() || drill["shot"] != true {
		t.Errorf("drill = %v", drill)
	}
}

func TestANodeSaysWhenHomeCannotStartImages(t *testing.T) {
	node, home := newDiskFixture(t), newDiskFixture(t)
	node.cannotBootHere()
	home.svc.disks.bootHere = func(context.Context) (bootdrill.Runner, string, error) { return nil, "", bootdrill.ErrNoKVM }
	node.asNodeOf(home, "node-1")
	id := node.imagedSet()
	if boot := node.do(http.MethodGet, "/api/disks/sets/"+id+"/drill/boot", nil)["boot"].(map[string]any); boot["why"] != "server-no-kvm" {
		t.Errorf("boot = %v", boot)
	}
	home.canBootHere(false)
	home.svc.disks.nodeRepo = func(context.Context, string) (diskimage.Repo, error) { return nil, nil }
	if boot := node.do(http.MethodGet, "/api/disks/sets/"+id+"/drill/boot", nil)["boot"].(map[string]any); boot["why"] != bootWhyLocation {
		t.Errorf("without home's copy = %v", boot)
	}
}
