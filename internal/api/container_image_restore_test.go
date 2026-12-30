package api_test

import (
	"context"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/api"
	"github.com/junkerderprovinz/bombvault/internal/config"
	"github.com/junkerderprovinz/bombvault/internal/restic"
)

// loadingDocker is a host without the image a restore needs, which takes it
// from an archive.
type loadingDocker struct {
	*fakeServiceDocker
	archive string
}

func (d *loadingDocker) BuiltHere(context.Context, string) (bool, error) { return true, nil }

func (d *loadingDocker) ImageSave(context.Context, string) (io.ReadCloser, error) {
	return io.NopCloser(strings.NewReader("")), nil
}

func (d *loadingDocker) ImageLoad(_ context.Context, archive io.Reader) (string, error) {
	b, err := io.ReadAll(archive)
	d.archive = string(b)
	d.calls = append(d.calls, "load")
	return "sha256:built", err
}

func (d *loadingDocker) ImageID(_ context.Context, ref string) (string, error) {
	if ref == "sha256:built" && d.archive != "" {
		return ref, nil
	}
	return "", nil
}

func TestARestoreLoadsTheSavedImageBeforeItTouchesTheContainer(t *testing.T) {
	const appdata = "/host/user/user/appdata/plex"
	backup := restic.Snapshot{ID: "aaaa1111", Time: "2026-10-21T03:00:00Z", Tags: []string{"container:plex", "p1", "bv:image:sha256:built"}, Paths: []string{appdata}}
	image := restic.Snapshot{ID: "bbbb2222", Time: "2026-10-20T03:00:00Z", Tags: []string{"image:plex", "p1", "bv:image:sha256:built"}, Paths: []string{"/image/plex.tar"}}
	for _, tc := range []struct {
		name    string
		snaps   []restic.Snapshot
		want    []string
		archive string
	}{
		{"with a saved image", []restic.Snapshot{image, backup}, []string{"load", "imageTag:sha256:built->plex:latest", "stop:plex", "remove:plex", "createAndStart:/plex"}, "the archive"},
		{"without one", []restic.Snapshot{backup}, []string{"pull:plex:latest", "stop:plex", "remove:plex", "createAndStart:/plex"}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st, fake, eng, _ := restoreScaffold(t, []string{appdata}, tc.snaps, restic.FileEntry{Path: appdata, Type: "dir"})
			eng.dumpRawData = []byte("the archive")
			d := &loadingDocker{fakeServiceDocker: fake}
			dir := t.TempDir()
			cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: "/host/user", FlashTemplatesDir: dir + "/flash"}
			svc := api.NewService(cfg, st, d, fakeVirsh{}, eng)

			if err := svc.Restore(context.Background(), "plex", "aaaa1111", true, "", false); err != nil {
				t.Fatalf("Restore: %v", err)
			}
			got := slices.DeleteFunc(slices.Clone(d.calls), func(c string) bool {
				verb, _, _ := strings.Cut(c, ":")
				return !slices.Contains([]string{"load", "imageTag", "pull", "stop", "remove", "createAndStart"}, verb)
			})
			if !slices.Equal(got, tc.want) {
				t.Errorf("calls = %v, want %v", got, tc.want)
			}
			if d.archive != tc.archive {
				t.Errorf("loaded %q from %v, want %q", d.archive, eng.dumpRawCalls, tc.archive)
			}
		})
	}
}
