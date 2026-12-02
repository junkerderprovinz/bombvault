package api

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"filippo.io/age"

	"github.com/junkerderprovinz/bombvault/internal/config"
	"github.com/junkerderprovinz/bombvault/internal/restic"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

// ageRoundTripDecrypt decrypts an age blob with id and returns the plaintext.
func ageRoundTripDecrypt(t *testing.T, cipher []byte, id *age.X25519Identity) []byte {
	t.Helper()
	r, err := age.Decrypt(bytes.NewReader(cipher), id)
	if err != nil {
		t.Fatalf("decrypt: %v", err)
	}
	out, err := io.ReadAll(r)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	return out
}

// Off yields nothing, on with a valid recipient yields it, and on with an empty
// or invalid list is an error.
func TestExportRecipients(t *testing.T) {
	svc := &Service{}
	id, _ := age.GenerateX25519Identity()

	if rs, on, err := svc.exportRecipients(store.Settings{}); err != nil || on || rs != nil {
		t.Fatalf("disabled must yield (nil,false,nil), got (%v,%v,%v)", rs, on, err)
	}
	rs, on, err := svc.exportRecipients(store.Settings{ExportEncryptEnabled: true, ExportAgeRecipients: id.Recipient().String()})
	if err != nil || !on || len(rs) != 1 {
		t.Fatalf("enabled+valid must yield one recipient, got (%v,%v,%v)", rs, on, err)
	}
	for _, bad := range []string{"", "   ", "garbage"} {
		if _, on, err := svc.exportRecipients(store.Settings{ExportEncryptEnabled: true, ExportAgeRecipients: bad}); err == nil || !on {
			t.Fatalf("enabled+%q must be a hard error with on=true, got on=%v err=%v", bad, on, err)
		}
	}
}

func TestASettingsSaveRefusesRecipientsAgeCannotSealTo(t *testing.T) {
	f := newPlacementFixture(t)
	classic, _ := age.GenerateX25519Identity()
	pq, err := age.GenerateHybridIdentity()
	if err != nil {
		t.Fatal(err)
	}
	stored, err := f.st.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	v := toView(stored)

	for _, c := range []struct{ name, list, code string }{
		{"a classic and a post-quantum key", classic.Recipient().String() + "\n" + pq.Recipient().String(), "age-recipients-mixed"},
		{"1025 keys", strings.Repeat(classic.Recipient().String()+"\n", 1025), "age-recipients-too-many"},
		{"something else", "garbage", "age-recipient-invalid"},
	} {
		v.ExportAgeRecipients = c.list
		if res := f.do("PUT", "/api/settings", v); res["ok"] != false || res["code"] != c.code {
			t.Errorf("%s: answer %v, want code %s", c.name, res, c.code)
		}
		if now, _ := f.st.GetSettings(); now.ExportAgeRecipients != stored.ExportAgeRecipients {
			t.Errorf("%s: stored %q", c.name, now.ExportAgeRecipients)
		}
	}

	v.ExportAgeRecipients = pq.Recipient().String()
	if res := f.do("PUT", "/api/settings", v); res["ok"] != true {
		t.Fatalf("a post-quantum key: %v", res)
	}
	if now, _ := f.st.GetSettings(); now.ExportAgeRecipients != pq.Recipient().String() {
		t.Fatalf("stored %q after saving a post-quantum key", now.ExportAgeRecipients)
	}
}

// Every save sends the whole settings form, so a stored list age would refuse
// must not block the save of an unrelated setting.
func TestASaveOfAnotherSettingKeepsARecipientListItWouldRefuse(t *testing.T) {
	f := newPlacementFixture(t)
	classic, _ := age.GenerateX25519Identity()
	pq, err := age.GenerateHybridIdentity()
	if err != nil {
		t.Fatal(err)
	}
	mixed := classic.Recipient().String() + "\n" + pq.Recipient().String()
	stored, err := f.st.MutateSettings(func(s *store.Settings) error {
		s.ExportAgeRecipients = mixed
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	v := toView(stored)
	v.CatchUpMissed = !stored.CatchUpMissed
	if res := f.do("PUT", "/api/settings", v); res["ok"] != true {
		t.Fatalf("saving another setting: %v", res)
	}
	if now, _ := f.st.GetSettings(); now.CatchUpMissed == stored.CatchUpMissed || now.ExportAgeRecipients != mixed {
		t.Fatalf("catch-up %v, recipients %q", now.CatchUpMissed, now.ExportAgeRecipients)
	}
}

// With recipients writeTarGz writes dest+".age" instead of dest, and it
// decrypts to a gzip tar.
func TestWriteTarGzAgeRoundTrip(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "data")
	if err := os.MkdirAll(src, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "f.txt"), []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	svc := &Service{cfg: config.Config{HostMountRoot: root}}
	id, _ := age.GenerateX25519Identity()

	dest := filepath.Join(root, "out.tar.gz")
	final, err := svc.writeTarGz(dest, []string{src}, []age.Recipient{id.Recipient()})
	if err != nil {
		t.Fatal(err)
	}
	if final != dest+".age" {
		t.Fatalf("final path = %q, want %q", final, dest+".age")
	}
	if _, err := os.Stat(dest); !os.IsNotExist(err) {
		t.Fatalf("plaintext dest must not exist, stat err = %v", err)
	}
	raw, err := os.ReadFile(final) //nolint:gosec // test file
	if err != nil {
		t.Fatal(err)
	}
	plain := ageRoundTripDecrypt(t, raw, id)
	if !bytes.HasPrefix(plain, []byte{0x1f, 0x8b}) {
		t.Fatal("decrypted payload is not gzip")
	}
}

// With recipients writeExportFile writes path+".age", which decrypts to the
// original bytes; without them it writes plaintext.
func TestWriteExportFileAge(t *testing.T) {
	dir := t.TempDir()
	id, _ := age.GenerateX25519Identity()
	payload := []byte("<domain/>")

	// Encrypted.
	final, err := writeExportFile(filepath.Join(dir, "vm.xml"), payload, []age.Recipient{id.Recipient()})
	if err != nil {
		t.Fatal(err)
	}
	if final != filepath.Join(dir, "vm.xml.age") {
		t.Fatalf("final = %q", final)
	}
	raw, _ := os.ReadFile(final) //nolint:gosec // test file
	if got := ageRoundTripDecrypt(t, raw, id); !bytes.Equal(got, payload) {
		t.Fatalf("round-trip mismatch: %q", got)
	}

	// Plaintext.
	pfinal, err := writeExportFile(filepath.Join(dir, "plain.xml"), payload, nil)
	if err != nil {
		t.Fatal(err)
	}
	if pfinal != filepath.Join(dir, "plain.xml") {
		t.Fatalf("plain final = %q", pfinal)
	}
	if got, _ := os.ReadFile(pfinal); !bytes.Equal(got, payload) { //nolint:gosec // test file
		t.Fatal("plaintext write mismatch")
	}
}

// With encryption on, exportFlashZip writes only flash-latest.zip.age, which
// decrypts to the DumpZip payload.
func TestExportFlashZipAgeRoundTrip(t *testing.T) {
	root := t.TempDir()
	fake := &flashZipFakeEngine{dumpBytes: buildTestStoredZip(t, map[string][]byte{"bzimage": []byte("sealed")})}
	id, _ := age.GenerateX25519Identity()
	svc := &Service{
		cfg:    config.Config{HostMountRoot: root, DataDir: t.TempDir(), FlashDir: "/boot"},
		engine: fake,
		store:  newFlashExportStore(t),
	}
	settings := store.Settings{
		FlashZipExportEnabled: true,
		FlashZipExportPath:    "export",
		ExportEncryptEnabled:  true,
		ExportAgeRecipients:   id.Recipient().String(),
	}
	if err := svc.exportFlashZip(context.Background(), settings, "deadbeef", restic.Mode{}, "/repo"); err != nil {
		t.Fatalf("exportFlashZip: %v", err)
	}
	dir := filepath.Join(root, "export")
	if _, err := os.Stat(filepath.Join(dir, "flash-latest.zip")); !os.IsNotExist(err) {
		t.Fatalf("plaintext zip must not exist, stat err = %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "flash-latest.zip.age")) //nolint:gosec // test file
	if err != nil {
		t.Fatalf("read sealed zip: %v", err)
	}
	plain := filepath.Join(t.TempDir(), "flash.zip")
	if err := os.WriteFile(plain, ageRoundTripDecrypt(t, raw, id), 0o600); err != nil { //nolint:gosec // G703: the test's own TempDir
		t.Fatal(err)
	}
	if got := readZipEntry(t, plain, "bzimage"); string(got) != "sealed" {
		t.Fatalf("decrypted zip holds %q, want the dumped snapshot", got)
	}
	// The plaintext temp must be gone.
	if _, err := os.Stat(filepath.Join(dir, ".flash-export.tmp.zip")); !os.IsNotExist(err) {
		t.Fatalf("temp must be removed, stat err = %v", err)
	}
}

// Encryption on without a recipient is an error and writes nothing.
func TestExportFlashZipRemovesTheLatestFileItDidNotWrite(t *testing.T) {
	root := t.TempDir()
	fake := &flashZipFakeEngine{dumpBytes: buildTestStoredZip(t, map[string][]byte{"bzimage": []byte("x")})}
	svc := &Service{cfg: config.Config{HostMountRoot: root, DataDir: t.TempDir(), FlashDir: "/boot"}, engine: fake, store: newFlashExportStore(t)}
	dir := filepath.Join(root, "export")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	stale := filepath.Join(dir, "flash-latest.zip.age")
	if err := os.WriteFile(stale, []byte("sealed once"), 0o600); err != nil {
		t.Fatal(err)
	}
	settings := store.Settings{FlashZipExportEnabled: true, FlashZipExportPath: "export"}
	if err := svc.exportFlashZip(context.Background(), settings, "deadbeef", restic.Mode{}, "/repo"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Fatalf("the sealed file of before stayed beside the plain export: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "flash-latest.zip")); err != nil {
		t.Fatal(err)
	}
}

func TestExportWithoutARecipientLeavesAFailedRun(t *testing.T) {
	root := t.TempDir()
	svc := &Service{cfg: config.Config{HostMountRoot: root, FlashDir: "/boot"}, engine: &flashZipFakeEngine{}, store: newFlashExportStore(t)}
	settings := store.Settings{FlashZipExportEnabled: true, FlashZipExportPath: "export", ExportEncryptEnabled: true}
	if err := svc.exportFlashZip(context.Background(), settings, "deadbeef", restic.Mode{}, "/repo"); err == nil {
		t.Fatal("no error")
	}
	run, err := svc.store.LastRunOfKind(store.FlashTargetID, "export")
	if err != nil || run == nil || run.Status != "failed" {
		t.Fatalf("run = %+v, %v", run, err)
	}
}

func TestExcludesTypedAsHostPathsReadAsResticSeesThem(t *testing.T) {
	s := &Service{cfg: config.Config{HostSourceRoot: "/mnt", HostMountRoot: "/host/user"}}
	got := s.excludesAsSeenHere([]string{"/mnt/user/data/cache", ".git", "*.tmp", "/config/cache"})
	want := []string{"/host/user/user/data/cache", ".git", "*.tmp", "/config/cache"}
	if !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestExportFlashZipEncryptionNoRecipientFailsLoud(t *testing.T) {
	root := t.TempDir()
	fake := &flashZipFakeEngine{dumpBytes: []byte("nope")}
	svc := &Service{
		cfg:    config.Config{HostMountRoot: root, FlashDir: "/boot"},
		engine: fake,
		store:  newFlashExportStore(t),
	}
	settings := store.Settings{
		FlashZipExportEnabled: true,
		FlashZipExportPath:    "export",
		ExportEncryptEnabled:  true,
		ExportAgeRecipients:   "", // no recipient
	}
	if err := svc.exportFlashZip(context.Background(), settings, "deadbeef", restic.Mode{}, "/repo"); err == nil {
		t.Fatal("expected a hard error when encryption is on with no recipient")
	}
	if fake.dumpCalls != 0 {
		t.Fatalf("DumpZip must not run before recipients are resolved (calls = %d)", fake.dumpCalls)
	}
	if entries, err := os.ReadDir(filepath.Join(root, "export")); err == nil {
		for _, e := range entries {
			t.Fatalf("no artifact may be written on fail-loud, found %s", e.Name())
		}
	}
}

// downloadFakeEngine serves Snapshots + DumpZip for DownloadFlashZip tests.
type downloadFakeEngine struct {
	ResticEngine
	snaps     []restic.Snapshot
	dumpBytes []byte
	dumpCalls int
}

func (f *downloadFakeEngine) Snapshots(_ context.Context, _ string, _ restic.Mode) ([]restic.Snapshot, error) {
	return f.snaps, nil
}

func (f *downloadFakeEngine) DumpZip(_ context.Context, _, _, _ string, w io.Writer, _ restic.Mode) error {
	f.dumpCalls++
	_, err := w.Write(f.dumpBytes)
	return err
}

// With encryption on, the streamed bytes are an age blob that decrypts to the
// DumpZip payload.
func TestDownloadFlashZipAgeRoundTrip(t *testing.T) {
	root := t.TempDir()
	// A real zip with stored entries, as restic writes it: dumpFlashZipCompat
	// recompresses the dump and has to parse it.
	payload := buildTestStoredZip(t, map[string][]byte{"f.txt": []byte("hello flash")})
	fake := &downloadFakeEngine{
		snaps:     []restic.Snapshot{{ID: "aaaa1111bbbb2222"}},
		dumpBytes: payload,
	}
	id, _ := age.GenerateX25519Identity()
	st := newFlashExportStore(t)
	s := mustLoadSettings(t, st)
	s.FlashPath = "backups/flash"
	s.ExportEncryptEnabled = true
	s.ExportAgeRecipients = id.Recipient().String()
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	svc := &Service{cfg: config.Config{HostMountRoot: root, DataDir: root, FlashDir: "/boot", AppKey: strings.Repeat("a", 64)}, engine: fake, store: st}

	var buf bytes.Buffer
	var resolved string
	if err := svc.DownloadFlashZip(context.Background(), "latest", "", func(id string) { resolved = id }, &buf); err != nil {
		t.Fatalf("DownloadFlashZip: %v", err)
	}
	if resolved != "aaaa1111bbbb2222" {
		t.Fatalf("resolved = %q", resolved)
	}
	if bytes.Equal(buf.Bytes(), payload) {
		t.Fatal("stream must be ciphertext, not the raw zip payload")
	}
	// Recompression changes the bytes (Store to Deflate), so compare the zip
	// content instead.
	got := ageRoundTripDecrypt(t, buf.Bytes(), id)
	zr, err := zip.NewReader(bytes.NewReader(got), int64(len(got)))
	if err != nil {
		t.Fatalf("decrypted stream is not a valid zip: %v", err)
	}
	if len(zr.File) != 1 || zr.File[0].Name != "f.txt" {
		t.Fatalf("decrypted zip entries = %v, want only [f.txt]", zr.File)
	}
	rc, err := zr.File[0].Open()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rc.Close() }()
	content, err := io.ReadAll(rc)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(content, []byte("hello flash")) {
		t.Fatalf("decrypted f.txt content = %q, want %q", content, "hello flash")
	}
}

// Encryption on without a recipient fails before onResolved fires and before
// any byte is written.
func TestDownloadFlashZipEncryptionNoRecipientFailsLoud(t *testing.T) {
	root := t.TempDir()
	fake := &downloadFakeEngine{snaps: []restic.Snapshot{{ID: "aaaa1111bbbb2222"}}, dumpBytes: []byte("x")}
	st := newFlashExportStore(t)
	s := mustLoadSettings(t, st)
	s.FlashPath = "backups/flash"
	s.ExportEncryptEnabled = true
	s.ExportAgeRecipients = "" // no recipient
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	svc := &Service{cfg: config.Config{HostMountRoot: root, FlashDir: "/boot", AppKey: strings.Repeat("a", 64)}, engine: fake, store: st}

	var buf bytes.Buffer
	called := false
	err := svc.DownloadFlashZip(context.Background(), "latest", "", func(string) { called = true }, &buf)
	if err == nil {
		t.Fatal("expected a hard error when encryption is on with no recipient")
	}
	if called {
		t.Fatal("onResolved must not fire on fail-loud (headers would be committed)")
	}
	if buf.Len() != 0 {
		t.Fatal("no bytes may be written on fail-loud")
	}
	if fake.dumpCalls != 0 {
		t.Fatalf("DumpZip must not run (calls = %d)", fake.dumpCalls)
	}
}

// mustLoadSettings returns the migrated store's current settings row.
func mustLoadSettings(t *testing.T, st *store.Repo) store.Settings {
	t.Helper()
	s, err := st.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	return s
}
