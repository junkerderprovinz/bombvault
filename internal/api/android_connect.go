package api

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/junkerderprovinz/bombvault/internal/remotes"
)

// connectRequest is a storage the phone signs into. Name is the remote to keep
// it as, a free one when empty.
type connectRequest struct {
	Provider string            `json:"provider"`
	Name     string            `json:"name"`
	Settings map[string]string `json:"settings"`
	// Dir is the share, the bucket or the start folder. A leading slash starts
	// at the root of an SFTP server, otherwise the home of its user.
	Dir string `json:"dir"`
	// Repo is the place to sign into again. Its remote and folder stay, and a
	// setting left out stays as the remote has it.
	Repo string `json:"repo"`
}

// connection is a storage the phone reached, or a question to answer before it
// can be reached.
type connection struct {
	Location string
	Question *remotes.Question
	draft    remotes.Draft
}

// connectRemote signs into a storage and keeps it as a remote once it answered.
// A place that is signed into again keeps its old login until then.
func (s *Service) connectRemote(ctx context.Context, req connectRequest) (connection, error) {
	p, ok := remotes.FindPhoneProvider(req.Provider)
	if !ok {
		return connection{}, fmt.Errorf("unknown provider %q", req.Provider)
	}
	var again *renewal
	if req.Repo != "" {
		var err error
		if again, err = s.renewalOf(req.Repo, p); err != nil {
			return connection{}, err
		}
		req.Dir = again.dir
	}
	settings, err := s.signedIn(p.ID, req.Settings)
	if err != nil {
		return connection{}, err
	}
	if settings["url"] != "" {
		settings["url"] = filesAddress(p, settings["url"], settings["user"])
	}
	if host := settings["host"]; host != "" {
		if _, after, ok := strings.Cut(host, "://"); ok {
			host = after
		}
		settings["host"] = strings.TrimRight(strings.TrimSpace(host), "/")
	}
	d, err := s.draftFor(p, settings)
	if err != nil {
		return connection{}, err
	}
	d.Asks = true
	if again != nil {
		d.Stored = again.kept
	}
	// A question is answered in a call with one field more than the one that
	// brought it up, so what that one learned is kept under the login alone.
	answers := setupAnswers(settings)
	login := maps.Clone(settings)
	maps.DeleteFunc(login, func(k, _ string) bool { _, ok := answers[k]; return ok })
	asked, key := draftKey(p.ID, req.Repo, login), draftKey(p.ID, req.Repo, settings)
	s.drafts.recall(asked, &d)
	s.drafts.recall(key, &d)
	// A phone has no SSH key of its own, and rclone gives up on a missing one.
	delete(d.Settings, "key_file")
	if d.Backend == "webdav" && d.Settings["vendor"] == "" && d.Stored["vendor"] == "" {
		d.Settings["vendor"] = "other"
	}
	s.remotes().FindPath(ctx, &d)
	defer func() { s.drafts.keep(key, d) }()
	question, err := s.remotes().Setup(ctx, &d, answers)
	if question == nil && err == nil && d.Backend == "kdrive" && d.Settings["drive_id"] == "" && d.Stored["drive_id"] == "" {
		question = pickKDrive(ctx, &d)
	}
	if question != nil {
		key = asked
	}
	if err != nil || question != nil {
		return connection{Question: question}, err
	}
	if _, err := pinHostKey(ctx, &d); err != nil {
		return connection{}, err
	}
	dir := strings.TrimSpace(req.Dir)
	if dir != "/" {
		dir = strings.TrimRight(dir, "/")
	}
	// Whoever names a start folder that is not there yet gets it with the first
	// backup, and a place that had one is looked at for its backups below.
	if err := s.remotes().Reach(ctx, &d, dir); err != nil && (p.ID != "sftp" && again == nil || !strings.Contains(err.Error(), "directory not found")) {
		return connection{}, err
	}
	if err := finishDraft(&d); err != nil {
		return connection{}, err
	}
	if again != nil {
		if err := s.renew(ctx, again, d); err != nil {
			return connection{}, err
		}
		s.cancelSignIn(p.ID)
		return connection{Location: again.repo, draft: d}, nil
	}
	remote, err := s.storeDraft(ctx, d, func(conf string) string { return cmp.Or(req.Name, freeRemoteName(conf, p.ID)) })
	if err != nil {
		return connection{}, err
	}
	s.cancelSignIn(p.ID)
	return connection{Location: "rclone:" + remote + ":" + dir, draft: d}, nil
}

// kDriveList is where Infomaniak lists the drives a sign-in opens.
var kDriveList = "https://api.infomaniak.com/2/drive/init?with=drives"

// pickKDrive sets the only drive the sign-in opens. Otherwise it asks which
// one, with no choices when the service does not list them.
func pickKDrive(ctx context.Context, d *remotes.Draft) *remotes.Question {
	q := &remotes.Question{Name: "drive_id"}
	var list struct {
		Data struct {
			Drives []struct {
				ID   int64  `json:"id"`
				Name string `json:"name"`
			} `json:"drives"`
		} `json:"data"`
	}
	if err := askWithToken(ctx, http.DefaultClient, accountCall{method: "GET", url: kDriveList, scheme: "Bearer"}, d.Settings["token"], &list); err != nil {
		return q
	}
	for _, drive := range list.Data.Drives {
		q.Choices = append(q.Choices, remotes.Example{Value: strconv.FormatInt(drive.ID, 10), Help: drive.Name})
	}
	if len(q.Choices) != 1 {
		return q
	}
	d.Settings["drive_id"] = q.Choices[0].Value
	return nil
}

// filesAddress completes the address of a cloud that runs in a folder of its
// server, as people have it in their browser, to the one its files are under.
// For a server alone FindPath does that.
func filesAddress(p remotes.Provider, typed, user string) string {
	addr := strings.TrimSpace(typed)
	if !strings.Contains(addr, "://") {
		addr = "https://" + addr
	}
	at, err := url.Parse(addr)
	vendor := p.Preset["vendor"]
	if vendor == "" || err != nil || strings.Trim(at.Path, "/") == "" || strings.Contains(addr, "/remote.php/") {
		return addr
	}
	return strings.TrimRight(addr, "/") + "/" + remotes.DAVPaths(vendor, user)[0]
}

// POST /api/android/connect
func (h *Handler) handleAndroidConnect(w http.ResponseWriter, r *http.Request) {
	if !h.onlyOnAndroid(w) {
		return
	}
	req := connectRequest{Settings: map[string]string{}}
	if !decodeBody(w, r, &req) {
		return
	}
	got, err := h.svc.connectRemote(r.Context(), req)
	if errors.Is(err, errOtherAccount) {
		writeJSON(w, http.StatusOK, codedFailEnvelope(err, codeOtherAccount))
		return
	}
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"location": got.Location, "account": accountName(r.Context(), got.draft), "question": got.Question}))
}
