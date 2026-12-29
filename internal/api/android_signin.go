package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/remotes"
)

// phoneSignIn is the browser sign-in that runs or ran last. Its token stays in
// the engine until the storage is connected.
type phoneSignIn struct {
	mu       sync.Mutex
	provider string
	settings map[string]string
	run      *remotes.SignIn
}

// signInRequest starts a sign-in. Done and Failed are the two lines the page in
// the browser can end with.
type signInRequest struct {
	Provider string            `json:"provider"`
	Settings map[string]string `json:"settings"`
	Done     string            `json:"done"`
	Failed   string            `json:"failed"`
}

// startSignIn returns the address to open in a browser of this phone. A sign-in
// that still waits is given up, because rclone answers on one port.
func (s *Service) startSignIn(req signInRequest) (string, error) {
	p, ok := remotes.FindPhoneProvider(req.Provider)
	if !ok {
		return "", fmt.Errorf("unknown provider %q", req.Provider)
	}
	if p.Auth != remotes.AuthToken {
		return "", fmt.Errorf("%s has no sign-in page", p.Name)
	}
	in := &s.signIn
	in.mu.Lock()
	defer in.mu.Unlock()
	if in.run != nil {
		in.run.Cancel()
	}
	in.run, in.provider, in.settings = nil, p.ID, req.Settings
	run, err := s.remotes().Authorize(s.StopContext(), p.Backend, req.Settings, remotes.AnswerPage(req.Done, req.Failed))
	if err != nil {
		return "", err
	}
	in.run = run
	return run.URL, nil
}

// cancelSignIn gives up the sign-in for a provider, or whichever there is for
// "", and forgets what it brought.
func (s *Service) cancelSignIn(provider string) {
	in := &s.signIn
	in.mu.Lock()
	defer in.mu.Unlock()
	if in.run == nil || provider != "" && provider != in.provider {
		return
	}
	in.run.Cancel()
	in.run, in.provider, in.settings = nil, "", nil
}

// signInState says where the sign-in stands: "none", "waiting", "done" or
// "failed", with the reason for the last.
func (s *Service) signInState() (phase, reason string) {
	in := &s.signIn
	in.mu.Lock()
	defer in.mu.Unlock()
	if in.run == nil {
		return "none", ""
	}
	select {
	case <-in.run.Done():
	default:
		return "waiting", ""
	}
	if _, err := in.run.Token(); err != nil {
		return "failed", err.Error()
	}
	return "done", ""
}

// signedIn adds what a finished sign-in for the provider brought to settings
// that carry no token of their own.
func (s *Service) signedIn(provider string, settings map[string]string) (map[string]string, error) {
	in := &s.signIn
	in.mu.Lock()
	defer in.mu.Unlock()
	if settings["token"] != "" || in.run == nil || in.provider != provider {
		return settings, nil
	}
	select {
	case <-in.run.Done():
	default:
		return nil, errors.New("finish the sign-in in the browser first")
	}
	token, err := in.run.Token()
	if err != nil {
		return nil, err
	}
	out := maps.Clone(in.settings)
	if out == nil {
		out = map[string]string{}
	}
	maps.Copy(out, settings)
	out["token"] = token
	return out, nil
}

// accountCall is where a service says whose account a token opens. Path leads
// to the name in its answer.
type accountCall struct {
	method, url, scheme string
	paths               []string
}

var accountCalls = map[string]accountCall{
	"drive":    {"GET", "https://www.googleapis.com/drive/v3/about?fields=user", "Bearer", []string{"user.emailAddress"}},
	"onedrive": {"GET", "https://graph.microsoft.com/v1.0/me/drive?$select=owner", "Bearer", []string{"owner.user.email", "owner.user.displayName"}},
	"dropbox":  {"POST", "https://api.dropboxapi.com/2/users/get_current_account", "Bearer", []string{"email"}},
	"box":      {"GET", "https://api.box.com/2.0/users/me?fields=login", "Bearer", []string{"login"}},
	"pcloud":   {"GET", "https://api.pcloud.com/userinfo", "Bearer", []string{"email"}},
	"yandex":   {"GET", "https://cloud-api.yandex.net/v1/disk?fields=user", "OAuth", []string{"user.login"}},
	"putio":    {"GET", "https://api.put.io/v2/account/info", "Bearer", []string{"info.mail", "info.username"}},
}

// accountName asks a service whose account a draft signs into. It is empty when
// the service does not say, since the connection works without the name.
func accountName(ctx context.Context, d remotes.Draft) string {
	call, ok := accountCallOf(d)
	if !ok {
		return ""
	}
	name, err := askAccount(ctx, http.DefaultClient, call, d.Settings["token"])
	if err != nil {
		return ""
	}
	return name
}

// accountCallOf is the call for the account of d. pCloud keeps accounts of the
// EU on a host of their own, and no other host may see the token.
func accountCallOf(d remotes.Draft) (accountCall, bool) {
	call, ok := accountCalls[d.Backend]
	if d.Backend == "pcloud" && d.Settings["hostname"] == "eapi.pcloud.com" {
		call.url = "https://eapi.pcloud.com/userinfo"
	}
	return call, ok
}

// askWithToken reads the answer of a service into answer.
func askWithToken(ctx context.Context, client *http.Client, call accountCall, token string, answer any) error {
	var t struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.Unmarshal([]byte(token), &t); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, call.method, call.url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", call.scheme+" "+t.AccessToken)
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return errors.New(resp.Status)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(answer)
}

func askAccount(ctx context.Context, client *http.Client, call accountCall, token string) (string, error) {
	var answer any
	if err := askWithToken(ctx, client, call, token, &answer); err != nil {
		return "", err
	}
	for _, path := range call.paths {
		at := answer
		for key := range strings.SplitSeq(path, ".") {
			o, _ := at.(map[string]any)
			at = o[key]
		}
		if name, _ := at.(string); name != "" {
			return name, nil
		}
	}
	return "", nil
}

// POST /api/android/signin
func (h *Handler) handleStartSignIn(w http.ResponseWriter, r *http.Request) {
	if !h.onlyOnAndroid(w) {
		return
	}
	var req signInRequest
	if !decodeBody(w, r, &req) {
		return
	}
	address, err := h.svc.startSignIn(req)
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"url": address}))
}

// GET /api/android/signin
func (h *Handler) handleSignIn(w http.ResponseWriter, _ *http.Request) {
	if !h.onlyOnAndroid(w) {
		return
	}
	phase, reason := h.svc.signInState()
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"phase": phase, "reason": reason}))
}

// DELETE /api/android/signin
func (h *Handler) handleCancelSignIn(w http.ResponseWriter, _ *http.Request) {
	if !h.onlyOnAndroid(w) {
		return
	}
	h.svc.cancelSignIn("")
	writeJSON(w, http.StatusOK, okEnvelope(nil))
}
