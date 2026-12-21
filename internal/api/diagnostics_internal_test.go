package api

import (
	"bytes"
	"compress/gzip"
	"context"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/dockercli"
	"github.com/junkerderprovinz/bombvault/internal/logring"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

func init() {
	diagCPUWindow = 100 * time.Millisecond
	diagSummaryWindow = 100 * time.Millisecond
	diagReachTimeout = 500 * time.Millisecond
}

// readable is what a person sees of a member: a profile is gzipped, so it is
// unpacked before it is searched.
func readable(t *testing.T, f diagFile) string {
	t.Helper()
	if !strings.HasSuffix(f.Name, ".pprof") {
		return string(f.Data)
	}
	zr, err := gzip.NewReader(bytes.NewReader(f.Data))
	if err != nil {
		t.Fatalf("%s is not gzipped: %v", f.Name, err)
	}
	b, err := io.ReadAll(zr)
	if err != nil {
		t.Fatalf("unpack %s: %v", f.Name, err)
	}
	return string(b)
}

func TestTheBundleCarriesNoPlantedSecret(t *testing.T) {
	const appKey = "5ec7e75ec7e75ec7e75ec7e75ec7e75ec7e75ec7e75ec7e75ec7e75ec7e7aaaa"
	a := newInstance(t, "attic", appKey)
	b := newInstance(t, "cellar", strings.Repeat("c3", 32))
	for _, in := range []*instance{a, b} {
		in.h.docker = dockercli.Absent{}
		in.svc.docker = dockercli.Absent{}
	}
	pairThroughRelay(t, a, b)
	code, out := a.do(t, http.MethodPost, "/api/group/phrase/show", map[string]any{"password": testPassword})
	words, _ := out["phrase"].(string)
	if code != http.StatusOK || len(strings.Fields(words)) != 12 {
		t.Fatalf("show phrase: %d %v", code, out)
	}

	const (
		s3Secret   = "PLANTED-S3-SECRET"
		restPass   = "PLANTED-REST-PASSWORD"
		smtpPass   = "PLANTED-SMTP-PASSWORD"
		matrixTok  = "PLANTED-MATRIX-TOKEN"
		rcloneKey  = "PLANTED-RCLONE-KEY"
		repoPass   = "PLANTED-REPO-PASSWORD"
		envValue   = "PLANTED-ENV-VALUE"
		loggedPass = "PLANTED-LOGGED-PASSWORD"
	)
	if err := a.svc.SetCloudCreds(CloudCreds{S3KeyID: "AKIAEXAMPLE", S3Secret: s3Secret, RESTUser: "bv", RESTPassword: restPass}); err != nil {
		t.Fatal(err)
	}
	if err := a.svc.SetRcloneConf("[remote]\ntype = s3\nsecret_access_key = " + rcloneKey + "\n"); err != nil {
		t.Fatal(err)
	}
	if err := a.svc.SetNotifyConfig(oldNotify(map[string]any{"on": "failure", "smtpEnabled": true, "smtpHost": "smtp.example", "smtpUsername": "bv", "smtpPassword": smtpPass, "matrixEnabled": true, "matrixHomeserver": "https://matrix.example", "matrixRoom": "!r:example", "matrixToken": matrixTok})); err != nil {
		t.Fatal(err)
	}
	if _, err := a.st.MutateSettings(func(s *store.Settings) error {
		s.ContainersPath = "rest:http://bob:" + repoPass + "@127.0.0.1:1/containers"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	t.Setenv("BOMBVAULT_PLANTED_TOKEN", envValue)
	prev := log.Writer()
	log.SetOutput(logring.Default.Tee(io.Discard))
	t.Cleanup(func() { log.SetOutput(prev) })
	log.Printf("restic: Fatal: unable to open repository at rest:https://admin:%s@backup.example:8000/repo", loggedPass)

	files, err := a.h.buildDiagnostics(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	planted := []string{
		appKey, testPassword, words, s3Secret, restPass, smtpPass, matrixTok,
		rcloneKey, repoPass, envValue, loggedPass,
	}
	for _, f := range files {
		body := readable(t, f)
		for _, s := range planted {
			if strings.Contains(body, s) {
				t.Errorf("%s carries the planted %q", f.Name, s)
			}
		}
	}
	// The bundle has to see what it hides, or this test is green because the
	// members are empty.
	byName := map[string]string{}
	for _, f := range files {
		byName[f.Name] = readable(t, f)
	}
	for member, want := range map[string]string{
		"process.json": "BOMBVAULT_PLANTED_TOKEN",
		"log.txt":      "unable to open repository",
		"state.json":   "127.0.0.1:1",
	} {
		if !strings.Contains(byName[member], want) {
			t.Errorf("%s does not carry %q, so it proves nothing: %s", member, want, byName[member])
		}
	}
	if !strings.Contains(byName["state.json"], `"active": true`) {
		t.Errorf("state.json does not show the group: %s", byName["state.json"])
	}
}

func TestAReachableFolderAndServerCountAsReachable(t *testing.T) {
	dir := t.TempDir()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	for _, repo := range []string{
		filepath.ToSlash(dir),
		"rest:http://" + ln.Addr().String() + "/containers",
		"s3:http://" + ln.Addr().String() + "/bucket",
	} {
		got := checkReach(context.Background(), repo)
		if !got.Reachable || got.Error != "" {
			t.Errorf("%s: %+v, want reachable", repo, got)
		}
	}
}

func TestAMissingFolderOrAClosedPortIsNotReachable(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	closed := ln.Addr().String()
	_ = ln.Close()
	for _, repo := range []string{
		filepath.ToSlash(filepath.Join(t.TempDir(), "gone")),
		"rest:http://" + closed + "/containers",
		"sftp://bv@" + closed + "//backups",
	} {
		got := checkReach(context.Background(), repo)
		if got.Reachable || got.Error == "" || !got.Checked {
			t.Errorf("%s: %+v, want an unreachable location with its reason", repo, got)
		}
	}
}

func TestARemoteWithoutAnAddressIsNotChecked(t *testing.T) {
	got := checkReach(context.Background(), "rclone:remote:backups")
	if got.Checked || got.Reachable {
		t.Errorf("an rclone remote names no address to try: %+v", got)
	}
}

func TestAPublicAddressIsHidden(t *testing.T) {
	for in, want := range map[string]string{
		"192.168.10.10/24": "192.168.10.10/24",
		"172.17.0.3/16":    "172.17.0.3/16",
		"fe80::1/64":       "fe80::1/64",
		"fd00::5/64":       "fd00::5/64",
		"203.0.113.7/24":   "public IPv4/24",
		"2001:db8::7/64":   "public IPv6/64",
	} {
		if got := shownAddress(in); got != want {
			t.Errorf("shownAddress(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestTheTopListCountsFlatAndCumulativeTime(t *testing.T) {
	top := topFunctions([]profileSample{
		{stack: []string{"main.spin", "main.run"}, nanos: 300},
		{stack: []string{"main.spin", "main.run"}, nanos: 100},
		{stack: []string{"runtime.gcBgMarkWorker"}, nanos: 100},
		{stack: []string{"main.run"}, nanos: 0},
	}, 30)
	if len(top) != 3 || top[0].name != "main.spin" || top[0].flat != 400 || top[0].cum != 400 {
		t.Fatalf("top = %+v, want main.spin first with 400 flat", top)
	}
	var run topFunc
	for _, f := range top {
		if f.name == "main.run" {
			run = f
		}
	}
	if run.flat != 0 || run.cum != 400 {
		t.Errorf("main.run = %+v, want 0 flat and 400 cumulative", run)
	}
}

func TestTheProcessFileReadsTheKernelsCounters(t *testing.T) {
	if _, err := os.Stat("/proc/self/stat"); err != nil {
		t.Skip("no /proc on this system")
	}
	p := readProcSelf()
	if p.threads == 0 || p.rssBytes == 0 {
		t.Errorf("readProcSelf = %+v, want threads and resident memory", p)
	}
}
