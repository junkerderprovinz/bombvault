package desktop

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/config"
)

// tempPaths are the instance's files below a fresh folder, with / as root.
func tempPaths(t *testing.T) config.NativePaths {
	t.Helper()
	dir := t.TempDir()
	return config.NativePaths{
		DataDir:       filepath.Join(dir, "state", "bombvault-desktop"),
		KeyFile:       filepath.Join(dir, "conf", "bombvault-desktop", "app.key"),
		HostMountRoot: "/",
	}
}

func TestRunServesTheInterfaceOnTheListenerItIsGiven(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	p := tempPaths(t)
	ln, err := loopbackListener(0)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- runInstance(ctx, p, ln, Tools{}) }()
	t.Cleanup(func() {
		cancel()
		select {
		case err := <-done:
			if err != nil {
				t.Errorf("run = %v", err)
			}
		case <-time.After(30 * time.Second):
			t.Error("run did not stop")
		}
	})

	base := "http://" + ln.Addr().String()
	var status map[string]any
	deadline := time.Now().Add(30 * time.Second)
	for {
		resp, err := http.Get(base + "/api/status")
		if err == nil {
			_ = json.NewDecoder(resp.Body).Decode(&status)
			_ = resp.Body.Close()
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the interface never answered: %v", err)
		}
		time.Sleep(50 * time.Millisecond)
	}
	if sections, _ := status["sections"].([]any); len(sections) != 2 || sections[0] != "files" || sections[1] != "disks" {
		t.Errorf("sections = %v, want [files disks]", status["sections"])
	}
	addr, err := os.ReadFile(filepath.Join(p.DataDir, addressFile))
	if err != nil || strings.TrimSpace(string(addr)) != base {
		t.Errorf("address file = %q, %v, want %q", addr, err, base)
	}
	if _, err := os.Stat(filepath.Join(home, ".ssh")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("~/.ssh: %v, want none", err)
	}
}

func TestTheListenerTakesLoopbackAlone(t *testing.T) {
	ln, err := loopbackListener(0)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close() //nolint:errcheck // test listener
	host, _, err := net.SplitHostPort(ln.Addr().String())
	if err != nil || host != "127.0.0.1" {
		t.Errorf("listening on %s, want 127.0.0.1", ln.Addr())
	}
}

func TestTheInterfaceRefusesARequestForAnotherHost(t *testing.T) {
	h := loopbackOnly(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }))
	for host, want := range map[string]int{
		"127.0.0.1:41234":    http.StatusOK,
		"localhost:41234":    http.StatusOK,
		"[::1]:41234":        http.StatusOK,
		"evil.example:41234": http.StatusForbidden,
		"192.168.1.20:41234": http.StatusForbidden,
	} {
		r := httptest.NewRequest(http.MethodGet, "/api/status", nil)
		r.Host = host
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want {
			t.Errorf("Host %s = %d, want %d", host, w.Code, want)
		}
	}
}

func TestStatusNamesTheRunningInstance(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/health" {
			http.NotFound(w, r)
			return
		}
		_, _ = io.WriteString(w, `{"ok":true,"version":"10.7.15"}`)
	}))
	defer srv.Close()
	p := tempPaths(t)
	if err := os.MkdirAll(p.DataDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(p.DataDir, addressFile), []byte(srv.URL+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if code := status(p, &out); code != 0 {
		t.Errorf("status = %d, want 0; %s", code, out.String())
	}
	if !strings.Contains(out.String(), srv.URL) || !strings.Contains(out.String(), "10.7.15") {
		t.Errorf("status said %q", out.String())
	}
}

func TestStatusSaysSoWhenNothingRuns(t *testing.T) {
	var out bytes.Buffer
	if code := status(tempPaths(t), &out); code == 0 {
		t.Errorf("status = 0 with nothing running; %s", out.String())
	}
	if !strings.Contains(out.String(), "not running") {
		t.Errorf("status said %q", out.String())
	}
}

func TestStatusSeesTheAppThatHoldsTheDataFolder(t *testing.T) {
	p := tempPaths(t)
	lock, err := holdDataDir(p.DataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close() //nolint:errcheck // the test's own lock
	var out bytes.Buffer
	if code := status(p, &out); code != 0 {
		t.Errorf("status = %d, want 0; %s", code, out.String())
	}
	if !strings.Contains(out.String(), "desktop app") || !strings.Contains(out.String(), p.DataDir) {
		t.Errorf("status said %q", out.String())
	}
}

func TestTheAutostartEntryStartsTheAppInTheTray(t *testing.T) {
	entry := autostartEntry("/home/anna/My Apps/BombVault.AppImage")
	for _, line := range []string{
		"[Desktop Entry]\n",
		"Type=Application\n",
		"Name=BombVault\n",
		"Exec=\"/home/anna/My Apps/BombVault.AppImage\" --tray\n",
	} {
		if !strings.Contains(entry, line) {
			t.Errorf("entry lacks %q:\n%s", line, entry)
		}
	}
	if got := autostartEntry("/opt/bombvault-desktop"); !strings.Contains(got, "Exec=/opt/bombvault-desktop --tray\n") {
		t.Errorf("a plain path is quoted:\n%s", got)
	}
	if got := autostartEntry("/opt/a%b$c"); !strings.Contains(got, `Exec="/opt/a%%b\\$c" --tray`+"\n") {
		t.Errorf("percent and dollar are not escaped:\n%s", got)
	}
}

func TestTheUnitRestartsOnFailureAndYieldsToTheUser(t *testing.T) {
	unit := unitFile("/opt/bombvault/bombvault-desktop", []string{"--port", "8765"})
	for _, line := range []string{
		"ExecStart=/opt/bombvault/bombvault-desktop run --port 8765",
		"Restart=on-failure",
		"Nice=10",
		"IOSchedulingClass=idle",
		"WantedBy=default.target",
	} {
		if !strings.Contains(unit, line+"\n") {
			t.Errorf("unit lacks %q:\n%s", line, unit)
		}
	}
}

func TestTheUnitQuotesAProgramPathWithSpaces(t *testing.T) {
	unit := unitFile("/home/anna/My Apps/bombvault-desktop", nil)
	if !strings.Contains(unit, `ExecStart="/home/anna/My Apps/bombvault-desktop" run`+"\n") {
		t.Errorf("unit:\n%s", unit)
	}
	if unit := unitFile("/opt/100%/bombvault-desktop", nil); !strings.Contains(unit, "ExecStart=/opt/100%%/bombvault-desktop run\n") {
		t.Errorf("a percent sign is not escaped:\n%s", unit)
	}
}

func TestInstallUnitWritesTheUserUnit(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("systemd and XDG_CONFIG_HOME are Linux's")
	}
	conf := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", conf)
	var out bytes.Buffer
	if code := installUnit(nil, &out, false); code != 0 {
		t.Fatalf("install-unit = %d: %s", code, out.String())
	}
	written, err := os.ReadFile(filepath.Join(conf, "systemd", "user", "bombvault-desktop.service")) //nolint:gosec // G304: a temp path of this test
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(written), "Restart=on-failure") {
		t.Errorf("unit:\n%s", written)
	}
	if !strings.Contains(out.String(), "systemctl --user enable --now bombvault-desktop") {
		t.Errorf("install-unit said %q", out.String())
	}
}

func TestABundledRcloneIsFoundFirst(t *testing.T) {
	dir := t.TempDir()
	name := "rclone"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	bundled := filepath.Join(dir, name)
	if err := os.WriteFile(bundled, []byte("#!/bin/sh\n"), 0o700); err != nil { //nolint:gosec // G306: a test program
		t.Fatal(err)
	}
	t.Setenv("PATH", t.TempDir())
	if err := useRclone(bundled); err != nil {
		t.Fatal(err)
	}
	if first := filepath.SplitList(os.Getenv("PATH"))[0]; first != dir {
		t.Errorf("PATH starts with %q, want the folder of the bundled rclone %q", first, dir)
	}
	if err := useRclone(filepath.Join(dir, "rclone-1.76")); err == nil {
		t.Error("an rclone under another name was taken, which restic would not find")
	}
}

// Two instances over one data folder would race each other into the same
// new repository and leave it with two keys, so the second one is refused.
func TestASecondInstanceOnTheSameDataFolderIsRefused(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	p := tempPaths(t)
	first, err := Open(p, Tools{})
	if err != nil {
		t.Fatal(err)
	}
	if second, err := Open(p, Tools{}); !errors.Is(err, ErrRunning) {
		if second != nil {
			second.Close(false)
		}
		t.Errorf("second Open = %v, want ErrRunning", err)
	}
	first.Close(false)
	again, err := Open(p, Tools{})
	if err != nil {
		t.Fatalf("Open after the first closed = %v", err)
	}
	again.Close(false)
}

func TestTheLaunchAgentStartsTheAppInTheTray(t *testing.T) {
	plist := launchAgent("/Applications/BombVault.app/Contents/MacOS/BombVault", []string{TrayFlag})
	for _, want := range []string{
		"<key>Label</key>\n\t<string>" + launchAgentLabel + "</string>",
		"<string>/Applications/BombVault.app/Contents/MacOS/BombVault</string>\n\t\t<string>--tray</string>",
		"<key>RunAtLoad</key>\n\t<true/>",
	} {
		if !strings.Contains(plist, want) {
			t.Errorf("plist lacks %q:\n%s", want, plist)
		}
	}
}

func TestTheLaunchAgentEscapesMarkupInThePath(t *testing.T) {
	plist := launchAgent("/Users/a&b/<BombVault>", nil)
	if !strings.Contains(plist, "<string>/Users/a&amp;b/&lt;BombVault&gt;</string>") {
		t.Errorf("path is not escaped:\n%s", plist)
	}
}
