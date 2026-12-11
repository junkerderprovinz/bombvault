// Package rescuemedia downloads the BombVault Rescue ISO of the app's own
// version, checks it against the signed checksum of its release, and writes
// it onto a USB stick or saves it.
package rescuemedia

import (
	"bufio"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
)

// PublicKey checks the signature on the checksum each release carries for
// its ISO. The private half signs in the release workflow.
var PublicKey = ed25519.PublicKey(mustBase64("FpRw1TlPRZ4UxVyNpG9HkQ9xDAn1lPsHeXYT7c7nW4c="))

func mustBase64(s string) []byte {
	b, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		panic(err)
	}
	return b
}

// ReleaseURL is where the files of a release are downloaded from.
const ReleaseURL = "https://github.com/junkerderprovinz/bombvault/releases/download"

// ISOName is the file name of the ISO of version.
func ISOName(version string) string { return "bombvault-rescue-" + version + "-amd64.iso" }

// The refusals of the rescue stick page.
var (
	ErrSignature = errors.New("the checksum of the ISO is not signed by BombVault")
	ErrChecksum  = errors.New("the downloaded ISO does not match its checksum")
	ErrBusy      = errors.New("the stick is being made already")
	ErrNoISO     = errors.New("the ISO is not downloaded yet")
	ErrNoStick   = errors.New("that stick is not plugged in")
	ErrKeyboard  = errors.New("the stick does not offer that keyboard layout")
	// ErrNeedsRoot is a write the app cannot do as the person signed in,
	// because the stick's device belongs to root.
	ErrNeedsRoot = errors.New("writing a stick on Linux needs administrator rights, which the app doesn't have. You can save the ISO and write it with GNOME Disks (Restore Disk Image) or a similar tool")
)

// Stick is a USB stick the ISO can go onto.
type Stick struct {
	ID    string `json:"id"`
	Model string `json:"model"`
	Bytes int64  `json:"bytes"`
	// Where is the drive letter or the device, such as F: or /dev/sdc.
	Where string `json:"where"`
	// Version is the rescue version already on it, "" for any other stick.
	Version string `json:"version,omitempty"`
}

// Job is a download or a write while it runs, in the shape of the
// interface's RescueJob.
type Job struct {
	Phase string  `json:"phase"`
	Done  float64 `json:"done"`
	Error string  `json:"error,omitempty"`
	// Code names a failure the page explains in its own language.
	Code string `json:"code,omitempty"`
}

// Media is the rescue stick page of the app.
type Media struct {
	Version string
	// Dir keeps the downloaded ISO.
	Dir     string
	BaseURL string
	Client  *http.Client
	Key     ed25519.PublicKey
	// Sticks lists the USB sticks plugged in.
	Sticks func(ctx context.Context) ([]Stick, error)
	// Write puts the ISO onto s with settings and reads it back, telling
	// report the phase ("write" or "verify") and the share done.
	Write func(ctx context.Context, iso string, s Stick, settings Settings, report func(phase string, done float64)) error
	// Save asks the person where to keep a copy of the ISO, "" when they
	// cancel.
	Save func(ctx context.Context, name string) (string, error)

	mu  sync.Mutex
	job *Job
}

func (m *Media) iso() string { return filepath.Join(m.Dir, ISOName(m.Version)) }

func (m *Media) url(name string) string {
	return strings.TrimSuffix(m.BaseURL, "/") + "/v" + m.Version + "/" + name
}

// View is the page's RescueMedia.
type View struct {
	Version    string  `json:"version"`
	ISOBytes   int64   `json:"isoBytes"`
	Downloaded bool    `json:"downloaded"`
	SHA256     string  `json:"sha256"`
	Sticks     []Stick `json:"sticks"`
}

// Status tells whether the ISO is downloaded and which sticks are plugged in.
func (m *Media) Status(ctx context.Context) (View, error) {
	v := View{Version: m.Version, Sticks: []Stick{}}
	if fi, err := os.Stat(m.iso()); err == nil {
		v.Downloaded, v.ISOBytes = true, fi.Size()
		if sum, err := os.ReadFile(m.iso() + ".sha256"); err == nil {
			v.SHA256, _, _ = strings.Cut(string(sum), " ")
		}
	}
	sticks, err := m.Sticks(ctx)
	if err != nil {
		return v, err
	}
	v.Sticks = append(v.Sticks, sticks...)
	return v, nil
}

// Job is the download or write in progress or the last one, nil before any.
func (m *Media) Job() *Job {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.job == nil {
		return nil
	}
	j := *m.job
	return &j
}

func (m *Media) set(phase string, done float64) {
	m.mu.Lock()
	m.job.Phase, m.job.Done = phase, done
	m.mu.Unlock()
}

// begin claims the one job there is at a time.
func (m *Media) begin(phase string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.job != nil && m.job.Phase != "done" && m.job.Phase != "failed" {
		return ErrBusy
	}
	m.job = &Job{Phase: phase}
	return nil
}

func (m *Media) finish(err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err != nil {
		m.job.Phase, m.job.Error = "failed", err.Error()
		if errors.Is(err, ErrNeedsRoot) {
			m.job.Code = "needsRoot"
		}
		return
	}
	m.job.Phase, m.job.Done = "done", 1
}

// StartDownload fetches the ISO in the background and keeps it once its
// checksum matches the signed one.
func (m *Media) StartDownload() error {
	if err := m.begin("download"); err != nil {
		return err
	}
	go func() { m.finish(m.download(context.Background())) }()
	return nil
}

func (m *Media) download(ctx context.Context) error {
	name := ISOName(m.Version)
	sums, err := m.fetch(ctx, name+".sha256")
	if err != nil {
		return err
	}
	sig, err := m.fetch(ctx, name+".sha256.sig")
	if err != nil {
		return err
	}
	if !ed25519.Verify(m.Key, sums, sig) {
		return ErrSignature
	}
	want, err := checksumOf(sums, name)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(m.Dir, 0o700); err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, m.url(name), nil)
	if err != nil {
		return err
	}
	resp, err := m.Client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close() //nolint:errcheck // a read-only body
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download %s: %s", name, resp.Status)
	}
	part := m.iso() + ".part"
	f, err := os.Create(part) //nolint:gosec // G304: the app's own folder
	if err != nil {
		return err
	}
	h := sha256.New()
	_, err = io.Copy(io.MultiWriter(f, h), &counter{r: resp.Body, total: resp.ContentLength, report: func(done float64) { m.set("download", done) }})
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = os.Remove(part)
		return err
	}
	m.set("check", 1)
	if hex.EncodeToString(h.Sum(nil)) != want {
		_ = os.Remove(part)
		return ErrChecksum
	}
	if err := os.WriteFile(m.iso()+".sha256", sums, 0o600); err != nil {
		return err
	}
	return os.Rename(part, m.iso())
}

func (m *Media) fetch(ctx context.Context, name string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, m.url(name), nil)
	if err != nil {
		return nil, err
	}
	resp, err := m.Client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close() //nolint:errcheck // a read-only body
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download %s: %s", name, resp.Status)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 1<<16))
}

// checksumOf finds the SHA-256 of name in sha256sum's output.
func checksumOf(sums []byte, name string) (string, error) {
	sc := bufio.NewScanner(strings.NewReader(string(sums)))
	for sc.Scan() {
		sum, file, ok := strings.Cut(sc.Text(), " ")
		if ok && strings.TrimLeft(file, " *") == name && len(sum) == 64 {
			return strings.ToLower(sum), nil
		}
	}
	return "", fmt.Errorf("the checksum file names no %s", name)
}

// StartWrite puts the downloaded ISO onto the stick id in the background.
func (m *Media) StartWrite(ctx context.Context, id string, settings Settings) error {
	if settings.Keyboard != "" && !slices.Contains(Keyboards, settings.Keyboard) {
		return ErrKeyboard
	}
	if _, err := os.Stat(m.iso()); err != nil {
		return ErrNoISO
	}
	sticks, err := m.Sticks(ctx)
	if err != nil {
		return err
	}
	var stick *Stick
	for i := range sticks {
		if sticks[i].ID == id {
			stick = &sticks[i]
		}
	}
	if stick == nil {
		return ErrNoStick
	}
	if err := m.begin("write"); err != nil {
		return err
	}
	// The write outlasts the request that started it.
	go func() { m.finish(m.Write(context.WithoutCancel(ctx), m.iso(), *stick, settings, m.set)) }()
	return nil
}

// SaveCopy copies the downloaded ISO to where the person picks.
func (m *Media) SaveCopy(ctx context.Context) (string, error) {
	if _, err := os.Stat(m.iso()); err != nil {
		return "", ErrNoISO
	}
	to, err := m.Save(ctx, ISOName(m.Version))
	if err != nil || to == "" {
		return "", err
	}
	return to, copyFile(m.iso(), to)
}

func copyFile(from, to string) error {
	in, err := os.Open(from) //nolint:gosec // G304: the app's own ISO
	if err != nil {
		return err
	}
	defer in.Close()          //nolint:errcheck // opened for reading
	out, err := os.Create(to) //nolint:gosec // G304: where the person chose to save it
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}

// counter reports the share of total read so far.
type counter struct {
	r      io.Reader
	n      int64
	total  int64
	report func(float64)
}

func (c *counter) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	if c.total > 0 {
		c.report(float64(c.n) / float64(c.total))
	}
	return n, err
}
