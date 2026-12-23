package api

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"filippo.io/age"
	"filippo.io/age/armor"

	"github.com/junkerderprovinz/bombvault/internal/config"
	"github.com/junkerderprovinz/bombvault/internal/model"
	"github.com/junkerderprovinz/bombvault/internal/restic"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

// openWithKeyFile opens a sealed export the way "age -d -i <key file>" does.
func openWithKeyFile(t *testing.T, sealed, key []byte, password string) ([]byte, error) {
	t.Helper()
	lock, err := age.NewScryptIdentity(password)
	if err != nil {
		t.Fatal(err)
	}
	r, err := age.Decrypt(armor.NewReader(bytes.NewReader(key)), lock)
	if err != nil {
		return nil, err
	}
	ids, err := age.ParseIdentities(r)
	if err != nil {
		t.Fatalf("the key file is no identity file: %v", err)
	}
	plain, err := age.Decrypt(bytes.NewReader(sealed), ids...)
	if err != nil {
		return nil, err
	}
	return io.ReadAll(plain)
}

func mustOpen(t *testing.T, sealed, key []byte, password string) []byte {
	t.Helper()
	plain, err := openWithKeyFile(t, sealed, key, password)
	if err != nil {
		t.Fatal(err)
	}
	return plain
}

func readFile(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path) //nolint:gosec // G304: a file below the test's own temp folder
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func keyFilesIn(t *testing.T, dir string) []string {
	t.Helper()
	found, err := filepath.Glob(filepath.Join(dir, "open-with-password-*.key"))
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func lockWithPassword(t *testing.T, svc *Service, password string) {
	t.Helper()
	if err := svc.lockExportsWith(ownerID, password); err != nil {
		t.Fatal(err)
	}
}

// exportingService has the container plex with one file ready to export.
func exportingService(t *testing.T) *Service {
	t.Helper()
	root, templates := filepath.ToSlash(t.TempDir()), t.TempDir()
	appdata := root + "/user/appdata/plex"
	if err := os.MkdirAll(appdata, 0o750); err != nil {
		t.Fatal(err)
	}
	for path, body := range map[string]string{
		appdata + "/prefs.xml":                  "<Prefs/>",
		filepath.Join(templates, "my-plex.xml"): "<Container><Name>plex</Name></Container>",
	} {
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	cfg := config.Config{
		AppKey: appKeyA, DataDir: t.TempDir(), HostMountRoot: root, HostSourceRoot: root,
		FlashTemplatesDir: templates, DataRootSegments: []string{"appdata"},
	}
	svc := NewService(cfg, newFlashExportStore(t), &checkDocker{live: model.Inspect{
		Name:   "/plex",
		Mounts: []model.Mount{{Type: "bind", Source: appdata, Destination: "/config"}},
	}}, nil, nil)
	if _, err := svc.store.MutateSettings(func(s *store.Settings) error {
		s.ContainersPath = "backups/containers"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return svc
}

func TestAContainerExportOpensWithThePasswordAndTheOwnersKeys(t *testing.T) {
	classic, _ := age.GenerateX25519Identity()
	postQuantum, err := age.GenerateHybridIdentity()
	if err != nil {
		t.Fatal(err)
	}
	for name, own := range map[string]struct {
		id        age.Identity
		recipient string
	}{
		"the password alone":        {},
		"beside a classic key":      {classic, classic.Recipient().String()},
		"beside a post-quantum key": {postQuantum, postQuantum.Recipient().String()},
	} {
		t.Run(name, func(t *testing.T) {
			svc := exportingService(t)
			lockWithPassword(t, svc, testPassword)
			if own.id != nil {
				enableExportSealing(t, svc, own.recipient)
			}
			dir, err := svc.ExportContainer(context.Background(), "plex")
			if err != nil {
				t.Fatal(err)
			}
			for _, plain := range []string{"plex.tar.gz", "plex.xml"} {
				if _, err := os.Stat(filepath.Join(dir, plain)); !os.IsNotExist(err) {
					t.Errorf("%s lies there in the clear: %v", plain, err)
				}
			}
			keys := keyFilesIn(t, dir)
			if len(keys) != 1 {
				t.Fatalf("key files %v, want one", keys)
			}
			key, sealed := readFile(t, keys[0]), readFile(t, filepath.Join(dir, "plex.tar.gz.age"))
			if got := tarFiles(t, mustOpen(t, sealed, key, testPassword)); got["user/appdata/plex/prefs.xml"] != "<Prefs/>" {
				t.Errorf("the archive holds %v", got)
			}
			if got := mustOpen(t, readFile(t, filepath.Join(dir, "plex.xml.age")), key, testPassword); !strings.Contains(string(got), "<Name>plex</Name>") {
				t.Errorf("the template reads %q", got)
			}
			if _, err := openWithKeyFile(t, sealed, key, "another password"); err == nil {
				t.Error("another password opens it")
			}
			if own.id == nil {
				return
			}
			r, err := age.Decrypt(bytes.NewReader(sealed), own.id)
			if err != nil {
				t.Fatalf("the owner's key does not open it: %v", err)
			}
			if _, err := io.Copy(io.Discard, r); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestAnOldExportKeepsTheKeyOfItsPassword(t *testing.T) {
	svc := exportingService(t)
	lockWithPassword(t, svc, testPassword)
	dir, err := svc.ExportContainer(context.Background(), "plex")
	if err != nil {
		t.Fatal(err)
	}
	oldKey, oldExport := keyFilesIn(t, dir)[0], readFile(t, filepath.Join(dir, "plex.tar.gz.age"))

	lockWithPassword(t, svc, "another long password")
	if _, err := svc.ExportContainer(context.Background(), "plex"); err != nil {
		t.Fatal(err)
	}
	if keys := keyFilesIn(t, dir); len(keys) != 2 {
		t.Fatalf("key files %v, want one for each password", keys)
	}
	mustOpen(t, oldExport, readFile(t, oldKey), testPassword)
	if _, err := openWithKeyFile(t, readFile(t, filepath.Join(dir, "plex.tar.gz.age")), readFile(t, oldKey), testPassword); err == nil {
		t.Error("the old password opens an export made after it was changed")
	}
}

func TestWithoutAPasswordAContainerExportIsPlain(t *testing.T) {
	svc := exportingService(t)
	lockWithPassword(t, svc, testPassword)
	if err := svc.unlockExportsOf(ownerID); err != nil {
		t.Fatal(err)
	}
	dir, err := svc.ExportContainer(context.Background(), "plex")
	if err != nil {
		t.Fatal(err)
	}
	if got := tarFiles(t, readFile(t, filepath.Join(dir, "plex.tar.gz"))); got["user/appdata/plex/prefs.xml"] != "<Prefs/>" {
		t.Errorf("the archive holds %v", got)
	}
	if keys := keyFilesIn(t, dir); len(keys) != 0 {
		t.Errorf("key files %v beside a plain export", keys)
	}
}

func TestTheOldBackupPasswordLocksPlainExportsWithOneKey(t *testing.T) {
	svc := exportingService(t)
	keepOldBackupPassword(t, svc, "stored words")
	var dir string
	for range 2 {
		var err error
		if dir, err = svc.ExportContainer(context.Background(), "plex"); err != nil {
			t.Fatal(err)
		}
	}
	keys := keyFilesIn(t, dir)
	if len(keys) != 1 {
		t.Fatalf("key files %v, want one", keys)
	}
	mustOpen(t, readFile(t, filepath.Join(dir, "plex.tar.gz.age")), readFile(t, keys[0]), "stored words")
}

func TestThePasswordLocksTheScheduledFlashZip(t *testing.T) {
	root := t.TempDir()
	fake := &flashZipFakeEngine{dumpBytes: buildTestDumpZip(t, map[string][]byte{"bzimage": []byte("kernel")})}
	svc := &Service{cfg: config.Config{HostMountRoot: root, DataDir: t.TempDir(), FlashDir: "/boot"}, engine: fake, store: newFlashExportStore(t)}
	lockWithPassword(t, svc, testPassword)
	settings := store.Settings{FlashZipExportEnabled: true, FlashZipExportPath: "export"}
	if err := svc.exportFlashZip(context.Background(), settings, "deadbeef", restic.Mode{}, "/repo"); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, "export")
	if _, err := os.Stat(filepath.Join(dir, "flash-latest.zip")); !os.IsNotExist(err) {
		t.Errorf("the ZIP lies there in the clear: %v", err)
	}
	plain := mustOpen(t, readFile(t, filepath.Join(dir, "flash-latest.zip.age")), readFile(t, keyFilesIn(t, dir)[0]), testPassword)
	if got := unzipped(t, plain)["bzimage"]; got != "kernel" {
		t.Errorf("the ZIP holds %q", got)
	}
}

func unzipped(t *testing.T, raw []byte) map[string]string {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatalf("no zip: %v", err)
	}
	files := map[string]string{}
	for _, f := range zr.File {
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(r)
		if err != nil {
			t.Fatal(err)
		}
		files[f.Name] = string(body)
	}
	return files
}

// openedDownload opens the one file sealed in a download with the key file
// that comes with it.
func openedDownload(t *testing.T, raw []byte, name, password string) []byte {
	t.Helper()
	files := unzipped(t, raw)
	if len(files) != 2 {
		t.Fatalf("the download holds %d files, want the sealed one and its key", len(files))
	}
	for key, body := range files {
		if strings.HasPrefix(key, "open-with-password-") {
			return mustOpen(t, []byte(files[name]), []byte(body), password)
		}
	}
	t.Fatal("the download has no key file")
	return nil
}

func TestALockedFlashDownloadBringsItsKey(t *testing.T) {
	svc := &Service{
		cfg:    config.Config{HostMountRoot: t.TempDir(), DataDir: t.TempDir(), FlashDir: "/boot", AppKey: appKeyA},
		engine: &downloadFakeEngine{snaps: []restic.Snapshot{{ID: "aaaa1111bbbb2222"}}, dumpBytes: buildTestDumpZip(t, map[string][]byte{"config/go": []byte("start")})},
		store:  newFlashExportStore(t),
	}
	lockWithPassword(t, svc, testPassword)
	h := &Handler{cfg: svc.cfg, store: svc.store, svc: svc}
	w := httptest.NewRecorder()
	h.handleDownloadFlash(w, httptest.NewRequest(http.MethodGet, "/api/flash/download", nil))
	if got := w.Header().Get("Content-Disposition"); got != `attachment; filename="flash-aaaa1111bbbb2222-locked.zip"` {
		t.Errorf("Content-Disposition = %q", got)
	}
	if got := w.Header().Get("Content-Type"); got != "application/zip" {
		t.Errorf("Content-Type = %q", got)
	}
	if got := unzipped(t, openedDownload(t, w.Body.Bytes(), "flash-aaaa1111bbbb2222.zip.age", testPassword)); got["config/go"] != "start" {
		t.Errorf("the ZIP holds %v", got)
	}
}

func TestAPairedPhoneDownloadsADumpThePasswordLocks(t *testing.T) {
	payload := []byte("-- dump\nSELECT 1;\n")
	svc, _ := downloadFixture(t, payload)
	svc.cfg.DataDir = t.TempDir()
	lockWithPassword(t, svc, testPassword)
	w := pairedDownload(svc, "")
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", w.Code, w.Body)
	}
	_, name, _ := strings.Cut(w.Header().Get("Content-Disposition"), `filename="`)
	stem, ok := strings.CutSuffix(name, `-locked.zip"`)
	if !ok {
		t.Fatalf("the download is called %q", name)
	}
	if got := openedDownload(t, w.Body.Bytes(), stem+".sql.age", testPassword); !bytes.Equal(got, payload) {
		t.Errorf("the dump reads %q", got)
	}
}

func setExportCredentials(t *testing.T, st *store.Repo, on bool) {
	t.Helper()
	if _, err := st.MutateSettings(func(s *store.Settings) error {
		s.ExportCredentials = on
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestAnExportWithoutCredentialsIsStillLocked(t *testing.T) {
	in := newInstance(t, "attic", strings.Repeat("d5", 32))
	setExportCredentials(t, in.st, false)
	in.session = staleSession(t, in)

	file := exportOf(t, in)
	if !settingsLocked(file) {
		t.Fatalf("the export is open: %.60s", file)
	}
	plain, err := unlockSettings(file, testPassword)
	if err != nil {
		t.Fatal(err)
	}
	if exp := exported(t, plain); exp.Credentials != nil || exp.BackupKey != "" {
		t.Error("the file carries the credentials or the backup key")
	}
}

func TestAPasswordInTheHeaderTakesTheCredentialsAlong(t *testing.T) {
	in := newInstance(t, "attic", strings.Repeat("d6", 32))
	setExportCredentials(t, in.st, false)
	plain, err := unlockSettings(exportUnder(t, in, "typed words"), "typed words")
	if err != nil {
		t.Fatal(err)
	}
	if exported(t, plain).Credentials == nil {
		t.Error("the credentials stayed out")
	}
}

func exportsCredentials(t *testing.T, st *store.Repo) bool {
	t.Helper()
	s, err := st.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	return s.ExportCredentials
}

func TestTheChoiceOfCredentialsIsOnAndKept(t *testing.T) {
	f := newPlacementFixture(t)
	if !exportsCredentials(t, f.st) {
		t.Fatal("the credentials stay out until somebody asks for them")
	}
	stored, err := f.st.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	v, off := toView(stored), false
	v.ExportCredentials = &off
	if res := f.do("PUT", "/api/settings", v); res["ok"] != true {
		t.Fatalf("PUT: %v", res["error"])
	}
	if exportsCredentials(t, f.st) {
		t.Fatal("the choice was not saved")
	}
	v.ExportCredentials = nil
	if res := f.do("PUT", "/api/settings", v); res["ok"] != true {
		t.Fatalf("PUT without the choice: %v", res["error"])
	}
	if exportsCredentials(t, f.st) {
		t.Fatal("a body without the choice turned it on")
	}

	src, srcStore := newPortableHandler(t, appKeyA)
	seedSource(t, src, srcStore)
	setExportCredentials(t, srcStore, false)
	body, _ := doExport(t, src, "")
	dst, dstStore := newPortableHandler(t, appKeyB)
	if env := doImport(t, dst, body, "?apply=true"); env["ok"] != true {
		t.Fatalf("import: %v", env)
	}
	if exportsCredentials(t, dstStore) {
		t.Error("the import did not take the choice over")
	}
	var file map[string]any
	if err := json.Unmarshal(body, &file); err != nil {
		t.Fatal(err)
	}
	delete(file["settings"].(map[string]any), "exportCredentials")
	older, err := json.Marshal(file)
	if err != nil {
		t.Fatal(err)
	}
	if env := doImport(t, dst, older, "?apply=true"); env["ok"] != true {
		t.Fatalf("import of an older file: %v", env)
	}
	if exportsCredentials(t, dstStore) {
		t.Error("a file without the choice turned it on")
	}
}
