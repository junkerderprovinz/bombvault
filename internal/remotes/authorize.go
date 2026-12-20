package remotes

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// signInTime is how long somebody has to sign in before rclone stops waiting.
const signInTime = 15 * time.Minute

// SignIn is an `rclone authorize` that waits for somebody to sign in at URL in
// a browser on the same device.
type SignIn struct {
	URL    string
	cancel context.CancelFunc
	done   chan struct{}
	token  string
	err    error
}

// Done is closed once the sign-in has ended.
func (s *SignIn) Done() <-chan struct{} { return s.done }

// Token is what a draft takes as its token. It waits for the sign-in to end.
func (s *SignIn) Token() (string, error) {
	<-s.done
	return s.token, s.err
}

// Cancel ends the sign-in and waits until its port is free again.
func (s *SignIn) Cancel() {
	s.cancel()
	<-s.done
}

var (
	signInURLRe = regexp.MustCompile(`http://127\.0\.0\.1:\d+/auth\?state=\S+`)
	pasteRe     = regexp.MustCompile(`(?s)--->\s*(.*?)\s*<---End paste`)
	refusedRe   = regexp.MustCompile(`Description: (.+)`)
)

// Authorize starts a sign-in for a backend. settings are what its sign-in page
// depends on, such as a region or a client of one's own, and page is the
// template of the page the browser ends on.
func (r *Rclone) Authorize(ctx context.Context, backend string, settings map[string]string, page string) (*SignIn, error) {
	dir, err := os.MkdirTemp(filepath.Dir(r.Config), "rclone-signin-")
	if err != nil {
		return nil, fmt.Errorf("make room for the sign-in: %w", err)
	}
	template := filepath.Join(dir, "page.html")
	if err := os.WriteFile(template, []byte(page), 0o600); err != nil {
		_ = os.RemoveAll(dir)
		return nil, fmt.Errorf("write the page of the sign-in: %w", err)
	}
	// rclone answers with everything the sign-in found, and not the token alone,
	// only when it gets this argument, be it empty.
	blob := ""
	if len(settings) > 0 {
		raw, err := json.Marshal(settings)
		if err != nil {
			return nil, err
		}
		blob = base64.RawStdEncoding.EncodeToString(raw)
	}
	ctx, cancel := context.WithTimeout(ctx, signInTime)
	s := &SignIn{cancel: cancel, done: make(chan struct{})}
	cmd := r.command(ctx, []string{"RCLONE_CONFIG=" + filepath.Join(dir, "rclone.conf")},
		"authorize", backend, blob, "--auth-no-open-browser", "--template", template)
	log := &signInLog{found: make(chan string, 1)}
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, log
	if err := cmd.Start(); err != nil {
		cancel()
		_ = os.RemoveAll(dir)
		return nil, fmt.Errorf("start rclone: %w", err)
	}
	go func() {
		defer close(s.done)
		defer func() { _ = os.RemoveAll(dir) }()
		defer cancel()
		err := cmd.Wait()
		switch m := pasteRe.FindStringSubmatch(out.String()); {
		case ctx.Err() != nil:
			s.err = errors.New("the sign-in was cancelled")
		case err != nil:
			s.err = errors.New(log.reason(err))
		case m == nil || m[1] == "":
			s.err = errors.New("the sign-in gave no token")
		default:
			s.token = m[1]
		}
	}()
	select {
	case s.URL = <-log.found:
		return s, nil
	case <-s.done:
		return nil, s.err
	}
}

// signInLog collects what rclone says and picks the address to sign in at.
type signInLog struct {
	mu    sync.Mutex
	text  bytes.Buffer
	found chan string
	sent  bool
}

func (l *signInLog) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	n, _ := l.text.Write(p)
	// A line rclone is still writing could hold half of the address.
	whole := l.text.Bytes()[:bytes.LastIndexByte(l.text.Bytes(), '\n')+1]
	if at := signInURLRe.Find(whole); at != nil && !l.sent {
		l.sent = true
		l.found <- string(at)
	}
	return n, nil
}

// reason is why the sign-in failed, in the words of the service if it gave any.
func (l *signInLog) reason(err error) string {
	l.mu.Lock()
	defer l.mu.Unlock()
	if m := refusedRe.FindStringSubmatch(l.text.String()); m != nil {
		return m[1]
	}
	for line := range strings.Lines(l.text.String()) {
		if msg, ok := strings.CutPrefix(line, "Error: "); ok {
			return strings.TrimSpace(msg)
		}
	}
	return lastError(l.text.String(), err)
}

// AnswerPage is the page a browser shows after a sign-in, with one of two
// lines of plain text.
func AnswerPage(done, failed string) string {
	text := func(s string) string { return strings.ReplaceAll(html.EscapeString(s), "{", "&#123;") }
	return `<!DOCTYPE html><html><head><meta charset="utf-8"><meta name="viewport" content="width=device-width"><title>BombVault</title>` +
		`<style>:root{color-scheme:light dark}body{font-family:sans-serif;display:grid;place-items:center;min-height:90vh;margin:0}</style></head>` +
		`<body><h1>{{ if .OK }}` + text(done) + `{{ else }}` + text(failed) + `{{ end }}</h1></body></html>`
}
