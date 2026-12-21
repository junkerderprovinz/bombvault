package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/restic"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

// receiverBox is a rest-server that gives each user the folder of its name.
type receiverBox struct {
	*httptest.Server
	mu     sync.Mutex
	logins map[string]string
	repos  map[string]bool
}

func newReceiverBox(t *testing.T) *receiverBox {
	t.Helper()
	b := &receiverBox{logins: map[string]string{}, repos: map[string]bool{}}
	b.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b.mu.Lock()
		defer b.mu.Unlock()
		user, password, _ := r.BasicAuth()
		if want, ok := b.logins[user]; !ok || want != password || !strings.HasPrefix(r.URL.Path, "/"+user+"/") {
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}
		if !b.repos[strings.TrimSuffix(strings.Trim(r.URL.Path, "/"), "/config")] {
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(b.Close)
	return b
}

func (b *receiverBox) letIn(user, password string) string {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.logins[user] = password
	return fmt.Sprintf("rest:http://%s:%s@%s/%s", user, password, strings.TrimPrefix(b.URL, "http://"), user)
}

// open answers as restic does for the repository at loc.
func (b *receiverBox) open(loc string, _ []string) error {
	u, err := url.Parse(strings.TrimPrefix(loc, "rest:"))
	if err != nil {
		return err
	}
	password, _ := u.User.Password()
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.logins[u.User.Username()] != password || !strings.HasPrefix(u.Path, "/"+u.User.Username()+"/") {
		return errors.New("Fatal: unable to open config file: unexpected HTTP response (401): 401 Unauthorized")
	}
	if !b.repos[strings.Trim(u.Path, "/")] {
		return noRepository{}
	}
	return nil
}

// receiverPlaces makes each of folders a place of the phone under login, all
// of them with backups.
func receiverPlaces(t *testing.T, b *receiverBox, login string, folders ...string) (*resticFixture, []store.OffsiteTarget) {
	t.Helper()
	f := newPhoneFixture(t)
	f.svc.engine = &signInEngine{answer: b.open}
	var places []store.OffsiteTarget
	for _, folder := range folders {
		p, err := f.st.UpsertOffsiteTarget(store.OffsiteTarget{Role: store.RoleRepo, Name: folder, Repo: login + "/" + folder, Enabled: true})
		if err != nil {
			t.Fatal(err)
		}
		u, err := url.Parse(strings.TrimPrefix(login, "rest:"))
		if err != nil {
			t.Fatal(err)
		}
		b.repos[strings.Trim(u.Path, "/")+"/"+folder] = true
		f.svc.markRepoEstablished(p.Repo)
		places = append(places, p)
	}
	return f, places
}

func placeReposOf(t *testing.T, st *store.Repo, places []store.OffsiteTarget) []string {
	t.Helper()
	var out []string
	for _, p := range places {
		row, err := st.GetNamedRepo(p.ID)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, row.Repo)
	}
	return out
}

func TestTheRoomOfAReceiverSaysThatItsLoginEnded(t *testing.T) {
	box := newReceiverBox(t)
	f, places := receiverPlaces(t, box, box.letIn("pixel", "old"), "BombVault")
	room := "/api/android/storage?repo=" + places[0].ID

	if out := f.do(http.MethodGet, room, nil); out["ok"] != true || out["used"] != nil {
		t.Errorf("while the login holds: %v", out)
	}
	delete(box.repos, "pixel/BombVault")
	if out := f.do(http.MethodGet, room, nil); out["ok"] != true {
		t.Errorf("before the first backup: %v", out)
	}
	delete(box.logins, "pixel")
	if out := f.do(http.MethodGet, room, nil); out["ok"] != false || out["code"] != codeSignedOut {
		t.Errorf("after the server took the login back: %v", out)
	}
	box.Close()
	if out := f.do(http.MethodGet, room, nil); out["code"] != nil {
		t.Errorf("while the server is away: %v", out)
	}
}

func TestANewReceiverLoginGoesIntoEveryPlaceOnThatServer(t *testing.T) {
	box, other := newReceiverBox(t), newReceiverBox(t)
	f, places := receiverPlaces(t, box, box.letIn("pixel", "old"), "BombVault", "Archive/My Photos")
	elsewhere, err := f.st.UpsertOffsiteTarget(store.OffsiteTarget{Role: store.RoleRepo, Name: "cellar", Repo: other.letIn("pixel", "old") + "/BombVault", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	login := box.letIn("pixel", "new")

	if out := f.do(http.MethodPost, "/api/android/storage/login", map[string]any{"repo": places[0].ID, "location": login}); out["ok"] != true {
		t.Fatalf("answer = %v", out)
	}

	if got, want := placeReposOf(t, f.st, places), []string{login + "/BombVault", login + "/Archive/My Photos"}; !slices.Equal(got, want) {
		t.Errorf("locations = %v, want %v", got, want)
	}
	if got := placeReposOf(t, f.st, []store.OffsiteTarget{elsewhere}); got[0] != elsewhere.Repo {
		t.Errorf("the place on another server = %v", got)
	}
	for _, p := range places {
		if f.svc.recordedEstablishment(p.Repo) != repoNeverEstablished || f.svc.recordedEstablishment(strings.Replace(p.Repo, "old", "new", 1)) != repoWasEstablished {
			t.Errorf("%s: the record that it holds backups did not move along", p.Name)
		}
	}
}

func TestAPlaceFollowsItsServerToANewAddress(t *testing.T) {
	box, moved := newReceiverBox(t), newReceiverBox(t)
	f, places := receiverPlaces(t, box, box.letIn("pixel", "old"), "BombVault")
	login := moved.letIn("pixel", "new")
	moved.repos["pixel/BombVault"] = true
	f.svc.engine = &signInEngine{answer: moved.open}

	if err := f.svc.renewReceiverLogin(context.Background(), places[0].ID, login); err != nil {
		t.Fatal(err)
	}
	if got := placeReposOf(t, f.st, places); got[0] != login+"/BombVault" {
		t.Errorf("location = %v", got)
	}
}

func TestAReceiverLoginThatDoesNotWorkChangesNothing(t *testing.T) {
	wait := receiverLoginWait
	receiverLoginWait = 0
	t.Cleanup(func() { receiverLoginWait = wait })
	for name, c := range map[string]struct {
		login func(*receiverBox) string
		want  func(error) bool
	}{
		"refused": {func(b *receiverBox) string {
			return strings.Replace(b.letIn("pixel", "other"), "other", "typo", 1)
		}, isSignedOut},
		"no backups there": {func(b *receiverBox) string { return b.letIn("pixel-2", "new") }, func(err error) bool { return errors.Is(err, errOtherAccount) }},
		"another key":      {func(b *receiverBox) string { return b.letIn("pixel", "foreign") }, func(err error) bool { return errors.Is(err, errOtherAccount) }},
		"not a receiver":   {func(*receiverBox) string { return "rclone:koofr:phone" }, func(err error) bool { return errors.Is(err, errOtherKind) }},
	} {
		t.Run(name, func(t *testing.T) {
			box := newReceiverBox(t)
			f, places := receiverPlaces(t, box, box.letIn("pixel", "old"), "BombVault", "Photos")
			f.svc.engine = &signInEngine{answer: func(loc string, env []string) error {
				if strings.Contains(loc, "foreign") {
					return fmt.Errorf("Fatal: %w", restic.ErrWrongPassword)
				}
				return box.open(loc, env)
			}}
			before := placeReposOf(t, f.st, places)

			err := f.svc.renewReceiverLogin(context.Background(), places[0].ID, c.login(box))

			if err == nil || !c.want(err) {
				t.Errorf("err = %v", err)
			}
			if after := placeReposOf(t, f.st, places); !slices.Equal(after, before) {
				t.Errorf("locations = %v, want %v", after, before)
			}
		})
	}
}

func TestAFolderTheNewLoginDoesNotOpenKeepsItsOldOne(t *testing.T) {
	box := newReceiverBox(t)
	f, places := receiverPlaces(t, box, box.letIn("pixel", "old"), "BombVault", "Photos")
	login := box.letIn("pixel", "new")
	delete(box.repos, "pixel/Photos")

	if err := f.svc.renewReceiverLogin(context.Background(), places[0].ID, login); err != nil {
		t.Fatal(err)
	}
	if got, want := placeReposOf(t, f.st, places), []string{login + "/BombVault", places[1].Repo}; !slices.Equal(got, want) {
		t.Errorf("locations = %v, want %v", got, want)
	}
}

func TestALoginTheReceiverReadsLaterIsWaitedFor(t *testing.T) {
	box := newReceiverBox(t)
	f, places := receiverPlaces(t, box, box.letIn("pixel", "old"), "BombVault")
	login := strings.Replace(places[0].Repo, "old", "new", 1)
	time.AfterFunc(100*time.Millisecond, func() { box.letIn("pixel", "new") })

	if err := f.svc.renewReceiverLogin(context.Background(), places[0].ID, strings.TrimSuffix(login, "/BombVault")); err != nil {
		t.Fatal(err)
	}
	if got := placeReposOf(t, f.st, places); got[0] != login {
		t.Errorf("location = %v, want %s", got, login)
	}
}
