package rescuemedia

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// release serves the files of one release the way GitHub does, signed with
// a fresh key.
func release(t *testing.T, iso []byte, tamper bool) (*httptest.Server, ed25519.PublicKey) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	name := ISOName("10.8.1")
	sum := sha256.Sum256(iso)
	sums := []byte(hex.EncodeToString(sum[:]) + "  " + name + "\n")
	sig := ed25519.Sign(priv, sums)
	served := iso
	if tamper {
		served = append(bytes.Clone(iso), 'x')
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/v10.8.1/"+name, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(served) })
	mux.HandleFunc("/v10.8.1/"+name+".sha256", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(sums) })
	mux.HandleFunc("/v10.8.1/"+name+".sha256.sig", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(sig) })
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv, pub
}

func media(t *testing.T, srv *httptest.Server, key ed25519.PublicKey) *Media {
	t.Helper()
	return &Media{
		Version: "10.8.1",
		Dir:     t.TempDir(),
		BaseURL: srv.URL,
		Client:  srv.Client(),
		Key:     key,
		Sticks: func(context.Context) ([]Stick, error) {
			return []Stick{{ID: "usb-1", Model: "SanDisk Ultra Fit", Bytes: 32 << 30, Where: "F:", Version: "10.7.15"}}, nil
		},
	}
}

func wait(t *testing.T, m *Media) *Job {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if j := m.Job(); j != nil && (j.Phase == "done" || j.Phase == "failed") {
			return j
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("the job did not end")
	return nil
}

func TestTheISOIsKeptOnceItsSignedChecksumMatches(t *testing.T) {
	iso := bytes.Repeat([]byte("rescue"), 100_000)
	srv, key := release(t, iso, false)
	m := media(t, srv, key)
	if err := m.StartDownload(); err != nil {
		t.Fatal(err)
	}
	if j := wait(t, m); j.Phase != "done" {
		t.Fatalf("job %+v", j)
	}
	v, err := m.Status(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(iso)
	if !v.Downloaded || v.ISOBytes != int64(len(iso)) || v.SHA256 != hex.EncodeToString(sum[:]) || len(v.Sticks) != 1 {
		t.Errorf("status %+v", v)
	}
}

func TestAChecksumSignedWithAnotherKeyIsRefused(t *testing.T) {
	srv, _ := release(t, []byte("iso"), false)
	other, _, _ := ed25519.GenerateKey(rand.Reader)
	m := media(t, srv, other)
	_ = m.StartDownload()
	if j := wait(t, m); j.Phase != "failed" || j.Error != ErrSignature.Error() {
		t.Errorf("job %+v", j)
	}
	if _, err := os.Stat(m.iso()); err == nil {
		t.Error("the ISO was kept")
	}
}

func TestAnISOThatDoesNotMatchItsChecksumIsThrownAway(t *testing.T) {
	srv, key := release(t, []byte("iso"), true)
	m := media(t, srv, key)
	_ = m.StartDownload()
	if j := wait(t, m); j.Phase != "failed" || j.Error != ErrChecksum.Error() {
		t.Errorf("job %+v", j)
	}
	entries, _ := os.ReadDir(m.Dir)
	if len(entries) != 0 {
		t.Errorf("left %v", entries)
	}
}

func TestWritingNeedsTheISOAndAStickThatIsPluggedIn(t *testing.T) {
	srv, key := release(t, []byte("iso"), false)
	m := media(t, srv, key)
	var wrote []string
	m.Write = func(_ context.Context, iso string, s Stick, settings Settings, report func(string, float64)) error {
		wrote = append(wrote, filepath.Base(iso)+" "+s.Where+" "+settings.Keyboard)
		report("verify", 0.5)
		return nil
	}
	if err := m.StartWrite(context.Background(), "usb-1", Settings{}); !errors.Is(err, ErrNoISO) {
		t.Fatalf("before the download: %v", err)
	}
	_ = m.StartDownload()
	wait(t, m)
	if err := m.StartWrite(context.Background(), "usb-2", Settings{}); !errors.Is(err, ErrNoStick) {
		t.Fatalf("a stick that is not there: %v", err)
	}
	if err := m.StartWrite(context.Background(), "usb-1", Settings{Keyboard: "xx"}); !errors.Is(err, ErrKeyboard) {
		t.Fatalf("a layout the stick does not offer: %v", err)
	}
	if err := m.StartWrite(context.Background(), "usb-1", Settings{Keyboard: "de"}); err != nil {
		t.Fatal(err)
	}
	if j := wait(t, m); j.Phase != "done" || len(wrote) != 1 || wrote[0] != ISOName("10.8.1")+" F: de" {
		t.Errorf("job %+v, wrote %v", j, wrote)
	}
}

func TestAWriteWithoutRightsTellsThePageWhy(t *testing.T) {
	srv, key := release(t, []byte("iso"), false)
	m := media(t, srv, key)
	m.Write = func(context.Context, string, Stick, Settings, func(string, float64)) error {
		return ErrNeedsRoot
	}
	_ = m.StartDownload()
	wait(t, m)
	if err := m.StartWrite(context.Background(), "usb-1", Settings{}); err != nil {
		t.Fatal(err)
	}
	if j := wait(t, m); j.Phase != "failed" || j.Code != "needsRoot" {
		t.Errorf("job %+v", j)
	}
}

func TestThePageAsksForTheISOBeforeAStickIsWritten(t *testing.T) {
	srv, key := release(t, []byte("iso"), false)
	m := media(t, srv, key)
	h := m.Handler(http.NotFoundHandler())

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/disks/rescue-media", nil))
	if !strings.Contains(rec.Body.String(), `"version":"10.8.1"`) || !strings.Contains(rec.Body.String(), `"version":"10.7.15"`) {
		t.Errorf("media %s", rec.Body)
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/disks/rescue-media/write", strings.NewReader(`{"stick":"usb-1"}`)))
	if !strings.Contains(rec.Body.String(), `"ok":false`) || !strings.Contains(rec.Body.String(), ErrNoISO.Error()) {
		t.Errorf("write %s", rec.Body)
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/settings", nil))
	if rec.Code != http.StatusNotFound {
		t.Errorf("the rest went to %d", rec.Code)
	}
}
