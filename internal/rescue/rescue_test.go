package rescue_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/diskimage"
	"github.com/junkerderprovinz/bombvault/internal/rescue"
	"github.com/junkerderprovinz/bombvault/internal/restickey"
)

const oldAppKey = "dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd"

func newService(t *testing.T, root sysRoot, r *fakeRunner, cat *fakeCatalog, g *fakeGroup, probe fakeProbe) *rescue.Service {
	t.Helper()
	if r.replies == nil {
		r.replies = map[string]string{}
	}
	r.replies["lsblk"] = lsblkJSON
	return rescue.New(rescue.Options{Root: string(root), Run: r, Catalog: cat, Group: g, Probe: probe, Work: t.TempDir(), Version: "10.9.0"})
}

func TestNetworkSaysCableAndListsWirelessNetworks(t *testing.T) {
	r := &fakeRunner{replies: map[string]string{
		"nmcli --terse --fields DEVICE,TYPE,STATE,CONNECTION device":   "enp1s0:ethernet:connected:Wired connection 1\nwlp2s0:wifi:disconnected:\nlo:loopback:connected (externally):lo\n",
		"nmcli --get-values IP4.ADDRESS device show enp1s0":            "192.168.10.57/24\n",
		"nmcli --terse --fields SSID,SIGNAL,SECURITY device wifi list": "Home\\:5G:42:WPA2\nCafe:81:\nHome\\:5G:30:WPA2\n:20:WPA2\n",
	}}
	s := newService(t, computer(t), r, nil, nil, nil)
	v, err := s.Network(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !v.Connected || v.Via != "cable" || v.Address != "192.168.10.57" {
		t.Errorf("network %+v", v)
	}
	if len(v.Wifi) != 2 || v.Wifi[0].SSID != "Cafe" || v.Wifi[0].Locked || v.Wifi[1].SSID != "Home:5G" || !v.Wifi[1].Locked || v.Wifi[1].Strength != 0.42 {
		t.Errorf("wireless networks %+v", v.Wifi)
	}
}

func TestJoiningAWirelessNetworkKeepsThePasswordOffTheCommandLine(t *testing.T) {
	r := &fakeRunner{replies: map[string]string{
		"nmcli --terse --fields DEVICE,TYPE,STATE,CONNECTION device": "wlp2s0:wifi:connected:Cafe\n",
	}}
	s := newService(t, computer(t), r, nil, nil, nil)
	v, err := s.JoinWifi(context.Background(), "Cafe", "s3cret pass")
	if err != nil {
		t.Fatal(err)
	}
	if v.Via != "Cafe" {
		t.Errorf("connected via %q", v.Via)
	}
	for line, input := range r.inputs {
		if strings.Contains(line, "s3cret") {
			t.Errorf("the password is on the command line: %s", line)
		}
		if strings.HasPrefix(line, "nmcli --ask --wait 30 device wifi connect Cafe") && input != "s3cret pass\n" {
			t.Errorf("nmcli was handed %q", input)
		}
	}
}

func TestDisksOfTheComputerMarkTheStick(t *testing.T) {
	s := newService(t, computer(t), &fakeRunner{}, nil, nil, nil)
	h := s.Handler(http.NotFoundHandler(), nil, "", nil)
	var got struct {
		OK    bool
		Disks []rescue.DiskView
	}
	get(t, h, "/api/rescue/disks", &got)
	if !got.OK || len(got.Disks) != 4 {
		t.Fatalf("disks %+v", got)
	}
	byID := map[string]rescue.DiskView{}
	for _, d := range got.Disks {
		byID[d.ID] = d
	}
	old := byID["nvme-S6Z1"]
	if old.OS != "windows" || len(old.Partitions) != 4 || old.Partitions[0].Role != "esp" || !old.Partitions[2].BitLocker || old.Partitions[3].Role != "recovery" || old.Bus != "NVMe" {
		t.Errorf("old disk %+v", old)
	}
	if stick := byID["0408"]; !stick.System {
		t.Errorf("the stick is not marked: %+v (all %v)", stick, got.Disks)
	}
	if fresh := byID["nvme-S7KH"]; fresh.System || len(fresh.Partitions) != 0 || fresh.Model != "Samsung SSD 990 EVO Plus 2TB" {
		t.Errorf("new disk %+v", fresh)
	}
}

func TestARestServerOpensWithTheKeyFromThePrintedKit(t *testing.T) {
	loc := "rest:https://tower:8000/files"
	cat := &fakeCatalog{images: map[string][]rescue.Image{loc: windowsImages()}}
	s := newService(t, computer(t), &fakeRunner{}, cat, nil, fakeProbe{loc: restickey.Derive(oldAppKey)})
	found, err := s.Find(context.Background(), "rest", map[string]string{"url": "https://tower:8000/files", "password": strings.ToUpper(oldAppKey)})
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 1 || len(found[0].Images) != 2 || len(found[0].Sets) != 1 || found[0].OS != "Windows" {
		t.Fatalf("found %+v", found)
	}
	set := found[0].Sets[0]
	if set.Name != "Windows" || set.ImageCount != 2 || set.LastImage != 1_765_000_000 || len(set.Disks) != 1 || set.Disks[0] != "nvme-S6Z1" {
		t.Errorf("set %+v", set)
	}
	if found[0].Images[0].ID != "img-new" || found[0].Images[0].System != "Windows 11 Pro 24H2" {
		t.Errorf("images %+v", found[0].Images)
	}

	_, err = s.Find(context.Background(), "rest", map[string]string{"url": "rest:https://tower:8000/files", "password": "wrong"})
	if rescue.ReasonOf(err) != rescue.ReasonNothing {
		t.Errorf("a wrong password gave %v", err)
	}
}

func TestS3HandsTheKeysToResticAsEnvironment(t *testing.T) {
	loc := "s3:https://s3.example.org/bucket"
	cat := &fakeCatalog{images: map[string][]rescue.Image{loc: windowsImages()}}
	s := newService(t, computer(t), &fakeRunner{}, cat, nil, fakeProbe{loc: "pw"})
	if _, err := s.Find(context.Background(), "s3", map[string]string{"url": "https://s3.example.org/bucket", "key": "AK", "secret": "SK", "password": "pw"}); err != nil {
		t.Fatal(err)
	}
	if len(cat.asked) != 1 || strings.Join(cat.asked[0].Mode.Env, " ") != "AWS_ACCESS_KEY_ID=AK AWS_SECRET_ACCESS_KEY=SK" {
		t.Errorf("the catalog was asked with %+v", cat.asked)
	}
}

func TestSMBGoesThroughRcloneWithAnObscuredPassword(t *testing.T) {
	want := "rclone::smb,host=nas,user=anna,pass=OBSCURED:backup/bombvault"
	r := &fakeRunner{replies: map[string]string{"rclone obscure -": "OBSCURED\n"}}
	cat := &fakeCatalog{images: map[string][]rescue.Image{want: windowsImages()}}
	s := newService(t, computer(t), r, cat, nil, fakeProbe{want: "pw"})
	if _, err := s.Find(context.Background(), "smb", map[string]string{"share": `\\nas\backup\bombvault`, "user": "anna", "secret": "share-pw", "password": "pw"}); err != nil {
		t.Fatal(err)
	}
	for line := range r.inputs {
		if strings.Contains(line, "share-pw") {
			t.Errorf("the share password is on a command line: %s", line)
		}
	}
}

func TestTheLocalScanFindsARepositoryOnABackupDisk(t *testing.T) {
	r := &fakeRunner{}
	s := newService(t, computer(t), r, nil, nil, nil)
	repo := filepath.Join(s.Root, "media", "sdb1", "BombVault", "files")
	for _, d := range []string{"data", "keys", "snapshots"} {
		if err := os.MkdirAll(filepath.Join(repo, d), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(repo, "config"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	s.Catalog = &fakeCatalog{images: map[string][]rescue.Image{repo: windowsImages()}}
	s.Probe = fakeProbe{repo: "pw"}
	found, err := s.Find(context.Background(), "local", map[string]string{"password": "pw"})
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 1 {
		t.Fatalf("found %+v", found)
	}
	if !r.ranLike("mount -o ro /dev/sdb1 ") || r.ranLike("mount -o ro /dev/sda1") {
		t.Errorf("mounted:\n%s", strings.Join(r.ran, "\n"))
	}
	if err := s.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !r.ranLike("umount " + filepath.Join(s.Root, "media", "sdb1")) {
		t.Errorf("the backup disk was not let go:\n%s", strings.Join(r.ran, "\n"))
	}
}

func TestTheKitIsFoundOnAStick(t *testing.T) {
	g := &fakeGroup{repos: []rescue.Repo{{Name: "files", Location: "/old"}}}
	cat := &fakeCatalog{images: map[string][]rescue.Image{"/old": windowsImages()}}
	s := newService(t, computer(t), &fakeRunner{}, cat, g, nil)
	kit := filepath.Join(s.Root, "media", "sdb1", "Notfall", "bombvault-recovery-kit.md")
	if err := os.MkdirAll(filepath.Dir(kit), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(kit, []byte("# BombVault recovery kit\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	found, err := s.Find(context.Background(), "kit", map[string]string{"file": "F:/bombvault-recovery-kit.md"})
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 1 || found[0].Name != "tower" || len(found[0].Images) != 2 {
		t.Errorf("found %+v", found)
	}
}

func TestTheTwelveWordsFindTheComputerAndTheCodeOpensItOnceAllowed(t *testing.T) {
	g := &fakeGroup{
		deposits: []rescue.Deposit{
			{MemberID: "m1", MemberName: "tower", OwnerID: "laptop", OwnerName: "Annas Laptop", Newest: true},
			{MemberID: "m2", MemberName: "nas", OwnerID: "laptop", OwnerName: "Annas Laptop", Newest: false},
		},
		asks: 1, code: "R4TW8-KQ2MX-7HNPD-V9CJL",
		repos: []rescue.Repo{{Name: "files", Location: "rest:https://tower:8000/files"}},
	}
	cat := &fakeCatalog{images: map[string][]rescue.Image{"rest:https://tower:8000/files": windowsImages()}}
	s := newService(t, computer(t), &fakeRunner{}, cat, g, nil)
	ctx := context.Background()

	if _, err := s.Find(ctx, "phrase", map[string]string{"phrase": "too few words"}); rescue.ReasonOf(err) != rescue.ReasonPhrase {
		t.Errorf("a short phrase gave %v", err)
	}
	words := "one two three four five six seven eight nine ten eleven twelve"
	found, err := s.Find(ctx, "phrase", map[string]string{"phrase": words})
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 1 || !found[0].Locked || found[0].Member != "tower" || found[0].ID != "laptop" {
		t.Fatalf("found %+v", found)
	}

	if _, _, err := s.Open(ctx, "laptop", "WRONG-CODE", true); rescue.ReasonOf(err) != rescue.ReasonCode {
		t.Errorf("a wrong code gave %v", err)
	}
	c, release, err := s.Open(ctx, "laptop", g.code, true)
	if err != nil || c != nil || release != "asked" {
		t.Fatalf("first ask: %v %v %v", c, release, err)
	}
	c, release, err = s.Open(ctx, "laptop", g.code, false)
	if err != nil || release != "allowed" || c == nil {
		t.Fatalf("once allowed: %v %v %v", c, release, err)
	}
	if c.Name != "tower" || c.Locked || len(c.Images) != 2 {
		t.Errorf("computer %+v", c)
	}
	if err := s.Close(ctx); err != nil || !g.left {
		t.Errorf("the stick stays in the group: %v", err)
	}
}

func TestAPlanGrowsWindowsAndMovesTheRecoveryPartitionToTheEnd(t *testing.T) {
	loc := "rest:https://tower:8000/files"
	cat := &fakeCatalog{images: map[string][]rescue.Image{loc: windowsImages()}}
	s := newService(t, computer(t), &fakeRunner{}, cat, nil, fakeProbe{loc: "pw"})
	if _, err := s.Find(context.Background(), "rest", map[string]string{"url": loc, "password": "pw"}); err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	if _, err := s.Plan(ctx, rescue.RestoreAsk{Image: "img-new", Target: "0408"}); !errors.Is(err, rescue.ErrOnStick) {
		t.Errorf("onto the stick: %v", err)
	}
	if _, err := s.Plan(ctx, rescue.RestoreAsk{Image: "img-new", Target: "sata-NONE"}); !errors.Is(err, rescue.ErrNoDisk) {
		t.Errorf("onto a disk that is not there: %v", err)
	}
	p, err := s.Plan(ctx, rescue.RestoreAsk{Image: "img-new", Target: "nvme-S7KH", Grow: true})
	if err != nil {
		t.Fatal(err)
	}
	actions := []string{}
	for _, st := range p.Steps {
		actions = append(actions, st.Action)
	}
	if strings.Join(actions, ",") != "write,write,grow,move" {
		t.Errorf("actions %v", actions)
	}
	rec := p.Steps[3]
	if rec.Start+rec.Bytes > 2*tb-34*512 || rec.Start%(1<<20) != 0 || p.Steps[2].Start+p.Steps[2].Bytes != rec.Start {
		t.Errorf("the recovery partition lands at %d, the system ends at %d", rec.Start, p.Steps[2].Start+p.Steps[2].Bytes)
	}
	if p.WriteBytes != 312*gb || p.Minutes < 1 || p.Target.ID != "nvme-S7KH" || p.Source.ID != "nvme-S6Z1" {
		t.Errorf("plan %+v", p)
	}

	same, err := s.Plan(ctx, rescue.RestoreAsk{Image: "img-new", Target: "nvme-S6Z1", Quick: true})
	if err != nil {
		t.Fatal(err)
	}
	if same.QuickBytes == 0 || same.Steps[3].Action != "write" {
		t.Errorf("onto the same disk: %+v", same)
	}
}

func TestARestoreWritesTheDiskRepairsTheStartAndSaysWhatToKnow(t *testing.T) {
	r := &fakeRunner{replies: map[string]string{"efibootmgr -v": "Boot0001* UEFI QEMU DVD-ROM\n", "hivexget": "1\n"}}
	cat := &fakeCatalog{images: map[string][]rescue.Image{"rest:https://tower:8000/files": windowsImages()}, written: []byte("GPT and the rest")}
	s := newService(t, computer(t), r, cat, nil, fakeProbe{"rest:https://tower:8000/files": "pw"})
	tgt := &memTarget{}
	s.OpenTarget = func(dev diskimage.BlockDevice, want diskimage.Identity, typed string, need int64) (diskimage.Target, error) {
		if err := diskimage.CheckTarget(dev, want, typed, diskimage.Usage{}, need); err != nil {
			return nil, err
		}
		tgt.id = dev.Identity
		return tgt, nil
	}
	ctx := context.Background()
	if _, err := s.Find(ctx, "rest", map[string]string{"url": "https://tower:8000/files", "password": "pw"}); err != nil {
		t.Fatal(err)
	}
	h := s.Handler(http.NotFoundHandler(), nil, "", nil)
	ask := rescue.RestoreAsk{Image: "img-new", Target: "nvme-S7KH", Grow: true, NoTPM: true, Typed: "Samsung SSD"}
	var res struct {
		OK     bool
		Reason string
		Job    rescue.JobView
	}
	post(t, h, "/api/disks/restore", ask, &res)
	if res.OK || res.Reason != "name" {
		t.Fatalf("a wrong name started a restore: %+v", res)
	}
	ask.Typed = "samsung ssd 990 evo plus 2tb"
	post(t, h, "/api/disks/restore", ask, &res)
	if !res.OK || res.Job.Phase != "write" || !res.Job.BitLocker || !res.Job.NoTPM {
		t.Fatalf("start: %+v", res)
	}
	var job struct {
		OK  bool
		Job rescue.JobView
	}
	deadline := time.Now().Add(5 * time.Second)
	for job.Job.Phase != "done" && job.Job.Phase != "failed" && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
		get(t, h, "/api/disks/restore/"+res.Job.ID, &job)
	}
	if job.Job.Phase != "done" {
		t.Fatalf("the restore ended as %+v", job.Job)
	}
	if string(tgt.data) != "GPT and the rest" || !tgt.synced || !tgt.closed {
		t.Errorf("the disk holds %q, synced %v, closed %v", tgt.data, tgt.synced, tgt.closed)
	}
	for _, want := range []string{
		"partx --update /dev/nvme0n1",
		"ntfsresize --force /dev/nvme0n1p3",
		"efibootmgr --create --disk /dev/nvme0n1 --part 1",
		"hivexregedit --merge --prefix HKEY_LOCAL_MACHINE\\SYSTEM",
		"hivexregedit --merge --prefix HKEY_LOCAL_MACHINE\\SOFTWARE",
	} {
		if !r.ranLike(want) {
			t.Errorf("did not run %q:\n%s", want, strings.Join(r.ran, "\n"))
		}
	}
}

func TestTheNetworkGateLetsInOnlyTheDeviceWithThePIN(t *testing.T) {
	var shown []string
	lan := rescue.NewLAN(func(pin string) { shown = append(shown, pin) })
	s := newService(t, computer(t), &fakeRunner{}, nil, nil, nil)
	pages := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("page")) })
	h := s.Handler(pages, lan, "https://192.168.10.57:3443", nil)

	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/rescue/disks", nil))
	if w.Code != http.StatusUnauthorized {
		t.Errorf("without the PIN: %d", w.Code)
	}
	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/rescue", nil))
	if w.Code != http.StatusFound || w.Header().Get("Location") != "/rescue/pin" {
		t.Errorf("the screens without the PIN: %d %s", w.Code, w.Header().Get("Location"))
	}
	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/assets/index.js", nil))
	if w.Body.String() != "page" {
		t.Errorf("the PIN page cannot load its files: %d", w.Code)
	}

	first := shown[0]
	wrong := "000000"
	if first == wrong {
		wrong = "111111"
	}
	for range 5 {
		if lan.SignIn(wrong) != "" {
			t.Fatal("a wrong PIN let a device in")
		}
	}
	if len(shown) != 2 || shown[1] == "" || lan.PIN() != shown[1] {
		t.Fatalf("five wrong PINs did not show a new one: %v", shown)
	}

	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/rescue/pin", strings.NewReader(`{"pin":"`+lan.PIN()+`"}`)))
	cookies := w.Result().Cookies()
	if len(cookies) != 1 || !cookies[0].Secure || !cookies[0].HttpOnly {
		t.Fatalf("PIN answer %s with cookies %v", w.Body, cookies)
	}
	req := httptest.NewRequest(http.MethodGet, "/api/rescue/lan", nil)
	req.AddCookie(cookies[0])
	w = httptest.NewRecorder()
	h.ServeHTTP(w, req)
	var lanView struct {
		OK      bool
		Address string
		PIN     string
	}
	if err := json.Unmarshal(w.Body.Bytes(), &lanView); err != nil || !lanView.OK || lanView.Address != "https://192.168.10.57:3443" {
		t.Errorf("with the PIN: %d %s", w.Code, w.Body)
	}

	if lan.SignIn(lan.PIN()) == "" {
		t.Fatal("a second device was refused the PIN")
	}
	req = httptest.NewRequest(http.MethodGet, "/api/rescue/lan", nil)
	req.AddCookie(cookies[0])
	w = httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != http.StatusUnauthorized {
		t.Errorf("the first device stays in after a second came: %d", w.Code)
	}
}

func get(t *testing.T, h http.Handler, path string, v any) {
	t.Helper()
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
	if err := json.Unmarshal(w.Body.Bytes(), v); err != nil {
		t.Fatalf("GET %s: %d %s", path, w.Code, w.Body)
	}
}

func post(t *testing.T, h http.Handler, path string, body, v any) {
	t.Helper()
	b, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodPost, path, strings.NewReader(string(b))))
	if err := json.Unmarshal(w.Body.Bytes(), v); err != nil {
		t.Fatalf("POST %s: %d %s", path, w.Code, w.Body)
	}
}

func TestTheKeyboardComesFromTheStickUntilOneIsPickedOnIt(t *testing.T) {
	root := computer(t)
	if got := rescue.Keyboard(string(root)); got != "us" {
		t.Errorf("a stick without settings starts with %q", got)
	}
	root.file(t, "run/live/medium/bombvault-rescue.conf", "# BombVault Rescue settings\nkeyboard=de\n\n\n")
	if got := rescue.Keyboard(string(root)); got != "de" {
		t.Errorf("the stick's settings gave %q", got)
	}

	var restarted atomic.Int32
	s := newService(t, root, &fakeRunner{}, nil, nil, nil)
	s.Screen = func(context.Context) error { restarted.Add(1); return nil }
	h := s.Handler(http.NotFoundHandler(), nil, "", nil)
	var got struct {
		OK      bool
		Layout  string
		Layouts []string
	}
	get(t, h, "/api/rescue/keyboard", &got)
	if !got.OK || got.Layout != "de" || len(got.Layouts) < 10 {
		t.Fatalf("keyboard %+v", got)
	}
	var res struct{ OK bool }
	post(t, h, "/api/rescue/keyboard", map[string]string{"layout": "$(reboot)"}, &res)
	if res.OK || rescue.Keyboard(string(root)) != "de" {
		t.Error("took a layout the stick does not offer")
	}
	post(t, h, "/api/rescue/keyboard", map[string]string{"layout": "fr"}, &res)
	if !res.OK || rescue.Keyboard(string(root)) != "fr" {
		t.Errorf("picked fr, the stick starts with %q", rescue.Keyboard(string(root)))
	}
	deadline := time.Now().Add(5 * time.Second)
	for restarted.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if restarted.Load() != 1 {
		t.Errorf("the screen started again %d times", restarted.Load())
	}
}
