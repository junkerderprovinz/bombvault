package dockercli

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/moby/moby/client"
)

const (
	builtID  = "sha256:1111111111111111111111111111111111111111111111111111111111111111"
	loadedID = "sha256:2222222222222222222222222222222222222222222222222222222222222222"
)

// imageDaemon answers the image calls of a daemon at the given API version.
func imageDaemon(t *testing.T, api string, handlers map[string]http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimPrefix(r.URL.Path, "/v"+api)
		if h, ok := handlers[r.Method+" "+path]; ok {
			h(w, r)
			return
		}
		http.Error(w, `{"message":"no such image"}`, http.StatusNotFound)
	}))
	t.Cleanup(srv.Close)
	c, err := client.New(client.WithHost("tcp://"+strings.TrimPrefix(srv.URL, "http://")), client.WithAPIVersion(api))
	if err != nil {
		t.Fatal(err)
	}
	return &Client{api: c}
}

func answer(body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, body) }
}

func TestBuiltHereTellsBuiltImagesFromRegistryImages(t *testing.T) {
	const descriptor = `"Descriptor":{"mediaType":"application/vnd.oci.image.index.v1+json","digest":"` + builtID + `","size":1}`
	const digests = `"RepoDigests":["web@` + builtID + `"]`
	cases := map[string]struct {
		api, inspect string
		want         bool
	}{
		"classic store, built":                    {"1.52", `{"Id":"` + builtID + `","RepoTags":["web:latest"],"RepoDigests":[]}`, true},
		"classic store, pulled":                   {"1.52", `{"Id":"` + builtID + `",` + digests + `}`, false},
		"containerd store, built":                 {"1.53", `{"Id":"` + builtID + `",` + digests + `,` + descriptor + `,"Identity":{"Build":[{"Ref":"abc"}]}}`, true},
		"containerd store, loaded or committed":   {"1.53", `{"Id":"` + builtID + `",` + digests + `,` + descriptor + `}`, true},
		"containerd store, pulled":                {"1.53", `{"Id":"` + builtID + `",` + digests + `,` + descriptor + `,"Identity":{"Pull":[{"Repository":"docker.io/library/web"}]}}`, false},
		"containerd store, built and pushed":      {"1.53", `{"Id":"` + builtID + `",` + digests + `,` + descriptor + `,"Identity":{"Build":[{"Ref":"abc"}],"Pull":[{"Repository":"docker.io/me/web"}]}}`, false},
		"containerd store that knows no identity": {"1.52", `{"Id":"` + builtID + `",` + digests + `,` + descriptor + `}`, false},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			c := imageDaemon(t, tc.api, map[string]http.HandlerFunc{"GET /images/" + builtID + "/json": answer(tc.inspect)})
			got, err := c.BuiltHere(context.Background(), builtID)
			if err != nil {
				t.Fatal(err)
			}
			if got != tc.want {
				t.Errorf("BuiltHere = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestBuiltHereFailsForAMissingImage(t *testing.T) {
	c := imageDaemon(t, "1.52", nil)
	if _, err := c.BuiltHere(context.Background(), builtID); err == nil {
		t.Fatal("want an error for an image the daemon does not have")
	}
}

func TestImageSaveStreamsTheArchive(t *testing.T) {
	c := imageDaemon(t, "1.52", map[string]http.HandlerFunc{"GET /images/get": func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Query()["names"]; len(got) != 1 || got[0] != builtID {
			t.Errorf("saved %v, want only %s", got, builtID)
		}
		_, _ = io.WriteString(w, "archive")
	}})
	r, err := c.ImageSave(context.Background(), builtID)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close() }()
	if got, _ := io.ReadAll(r); string(got) != "archive" {
		t.Errorf("read %q, want the archive", got)
	}
}

func TestImageLoadReturnsTheIDOfTheLoadedImage(t *testing.T) {
	line := func(s string) string {
		b, _ := json.Marshal(map[string]string{"stream": s})
		return string(b) + "\n"
	}
	for name, body := range map[string]string{
		"named by id":  line("Loaded image ID: " + loadedID + "\n"),
		"named by tag": line("Loaded image: web:latest\n"),
	} {
		t.Run(name, func(t *testing.T) {
			var sent string
			c := imageDaemon(t, "1.52", map[string]http.HandlerFunc{
				"POST /images/load": func(w http.ResponseWriter, r *http.Request) {
					b, _ := io.ReadAll(r.Body)
					sent = string(b)
					_, _ = io.WriteString(w, body)
				},
				"GET /images/web:latest/json":       answer(`{"Id":"` + loadedID + `"}`),
				"GET /images/" + loadedID + "/json": answer(`{"Id":"` + loadedID + `"}`),
			})
			id, err := c.ImageLoad(context.Background(), strings.NewReader("archive"))
			if err != nil {
				t.Fatal(err)
			}
			if id != loadedID || sent != "archive" {
				t.Errorf("loaded %q from %q, want %q from the archive", id, sent, loadedID)
			}
		})
	}
}

func TestImageLoadReportsWhatTheDaemonRefused(t *testing.T) {
	c := imageDaemon(t, "1.52", map[string]http.HandlerFunc{
		"POST /images/load": answer(`{"errorDetail":{"message":"no space left on device"},"error":"no space left on device"}` + "\n"),
	})
	_, err := c.ImageLoad(context.Background(), strings.NewReader("archive"))
	if err == nil || !strings.Contains(err.Error(), "no space left on device") {
		t.Fatalf("err = %v, want the daemon's reason", err)
	}
}
