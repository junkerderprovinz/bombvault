package bootdrill

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/diskimage"
	"github.com/junkerderprovinz/bombvault/internal/diskimage/diskimagetest"
	"github.com/junkerderprovinz/bombvault/internal/diskimage/linuxdisk"
)

// ppm draws a 64 by 48 screen, with text on it unless the text is empty.
func ppm(text string) []byte {
	const w, h = 64, 48
	var b bytes.Buffer
	fmt.Fprintf(&b, "P6\n# a comment\n%d %d\n255\n", w, h)
	px := make([]byte, w*h*3)
	for i, c := range []byte(text) {
		for y := 10; y < 20; y++ {
			x := (i*6 + 4) % w
			px[(y*w+x)*3], px[(y*w+x)*3+1], px[(y*w+x)*3+2] = c, 200, 200
		}
	}
	b.Write(px)
	return b.Bytes()
}

// step is how the fake machine looks at one poll.
type step struct {
	resets int
	off    bool
	screen []byte
	err    error
}

type fakeMachine struct {
	steps  func(i int) step
	i      *int
	closed int
}

func (m *fakeMachine) at() step                              { return m.steps(*m.i) }
func (m *fakeMachine) Resets(context.Context) (int, error)   { return m.at().resets, nil }
func (m *fakeMachine) Running(context.Context) (bool, error) { return !m.at().off, nil }
func (m *fakeMachine) Close(context.Context) error           { m.closed++; return nil }
func (m *fakeMachine) Screenshot(context.Context) ([]byte, error) {
	s := m.at()
	return s.screen, s.err
}

// fakeClock moves by the poll interval on every sleep and counts the polls.
func fakeClock(i *int) clock {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	return clock{
		now: func() time.Time { return now },
		sleep: func(ctx context.Context, d time.Duration) error {
			if err := ctx.Err(); err != nil {
				return err
			}
			now = now.Add(d)
			*i++
			return nil
		},
	}
}

var testWatch = Watch{Timeout: 5 * time.Minute, Poll: 2 * time.Second, Settle: 20 * time.Second, Resets: 3, Window: time.Minute}

func watchSteps(t *testing.T, steps func(i int) step) (Result, int, error) {
	t.Helper()
	i := 0
	m := &fakeMachine{steps: steps, i: &i}
	res, err := watch(context.Background(), m, testWatch, fakeClock(&i))
	return res, i, err
}

func TestAScreenThatStaysTheSameCountsAsUp(t *testing.T) {
	res, polls, err := watchSteps(t, func(i int) step {
		if i < 10 {
			return step{screen: ppm(fmt.Sprint("booting ", i))}
		}
		return step{screen: ppm("login")}
	})
	if err != nil || res.Outcome != Started {
		t.Fatalf("got %+v, %v, want started", res, err)
	}
	if polls != 20 {
		t.Errorf("came up after %d polls, want 20: settled at 10, 20 seconds later", polls)
	}
	f, _ := decodeFrame(ppm("login"))
	if !bytes.Equal(res.Screenshot, f.png) {
		t.Error("the screenshot is not the settled screen")
	}
}

func TestResetsCloseTogetherAreALoop(t *testing.T) {
	res, polls, err := watchSteps(t, func(i int) step {
		return step{resets: i / 4, screen: ppm(fmt.Sprint("start ", i))}
	})
	if err != nil || res.Outcome != Loops || res.Resets != 3 {
		t.Fatalf("got %+v, %v, want a loop after three resets", res, err)
	}
	if polls != 12 {
		t.Errorf("saw the loop after %d polls, want 12", polls)
	}
}

func TestAResetStartsTheSettlingOver(t *testing.T) {
	res, polls, err := watchSteps(t, func(i int) step {
		if i < 8 {
			return step{screen: ppm("firmware")}
		}
		return step{resets: 1, screen: ppm("firmware")}
	})
	if err != nil || res.Outcome != Started || res.Resets != 1 {
		t.Fatalf("got %+v, %v", res, err)
	}
	if polls != 18 {
		t.Errorf("came up after %d polls, want 18: ten after the reset at 8", polls)
	}
}

func TestResetsSpreadOutButNeverUpAreALoopToo(t *testing.T) {
	res, _, err := watchSteps(t, func(i int) step {
		return step{resets: i / 60, screen: ppm(fmt.Sprint("spinner ", i))}
	})
	if err != nil || res.Outcome != Loops {
		t.Fatalf("got %+v, %v, want a loop when it restarts and never settles", res, err)
	}
}

func TestADarkScreenFails(t *testing.T) {
	res, _, err := watchSteps(t, func(int) step { return step{screen: ppm("")} })
	if err != nil || res.Outcome != Failed || res.Reason != ReasonDark {
		t.Fatalf("got %+v, %v, want dark", res, err)
	}
	if len(res.Screenshot) == 0 {
		t.Error("a dark screen still comes back as a picture")
	}
}

func TestAScreenThatNeverSettlesFails(t *testing.T) {
	res, _, err := watchSteps(t, func(i int) step { return step{screen: ppm(fmt.Sprint(i))} })
	if err != nil || res.Outcome != Failed || res.Reason != ReasonUnsettled {
		t.Fatalf("got %+v, %v, want unsettled", res, err)
	}
}

func TestAMachineThatSwitchesOffFails(t *testing.T) {
	res, _, err := watchSteps(t, func(i int) step { return step{off: i > 3, screen: ppm("bye")} })
	if err != nil || res.Outcome != Failed || res.Reason != ReasonOff {
		t.Fatalf("got %+v, %v, want off", res, err)
	}
}

func TestAScreenshotThatFailsEndsTheWatch(t *testing.T) {
	_, _, err := watchSteps(t, func(int) step { return step{err: errors.New("no screen")} })
	if err == nil || !strings.Contains(err.Error(), "no screen") {
		t.Fatalf("got %v", err)
	}
}

func TestPPMWithASmallerMaxvalReads(t *testing.T) {
	raw := append([]byte("P6 2 1 15\n"), 15, 0, 0, 0, 15, 0)
	f, err := decodeFrame(raw)
	if err != nil || f.blank {
		t.Fatalf("got %+v, %v", f, err)
	}
	if _, err := decodeFrame([]byte("P6 2 1 255\n\x00")); err == nil {
		t.Error("a short PPM read")
	}
	if _, err := decodeFrame([]byte("GIF89a")); err == nil {
		t.Error("a GIF read as a screen")
	}
}

// fakeRunner starts fake machines and checks that the disk is there while
// one runs.
type fakeRunner struct {
	t        *testing.T
	startErr error
	machine  *fakeMachine
	spec     Spec
}

func (r *fakeRunner) Name() string { return "fake" }

func (r *fakeRunner) Start(_ context.Context, s Spec) (Machine, error) {
	r.spec = s
	if _, err := os.Stat(s.Disk); err != nil {
		r.t.Errorf("the disk is not there when the machine starts: %v", err)
	}
	if r.startErr != nil {
		return nil, r.startErr
	}
	return r.machine, nil
}

// testRepo holds one image of a disk with a data partition and a second one
// with an ESP, which a start has to pick.
func testRepo(t *testing.T) (*diskimagetest.Repo, string) {
	t.Helper()
	return testRepoFrom(t, func(s diskimage.ImageSource) diskimage.Source { return s })
}

// filesSource reads its disks as those of a file mode image.
type filesSource struct{ diskimage.ImageSource }

func (s filesSource) Open(ctx context.Context, ids []diskimage.Identity) ([]diskimage.Disk, error) {
	disks, err := s.ImageSource.Open(ctx, ids)
	for i, d := range disks {
		disks[i] = filesDisk{d}
	}
	return disks, err
}

type filesDisk struct{ diskimage.Disk }

func (d filesDisk) Layout() diskimage.Layout {
	l := d.Disk.Layout()
	l.System = map[string]string{"linux.mode": linuxdisk.ModeFiles}
	return l
}

func testRepoFrom(t *testing.T, source func(diskimage.ImageSource) diskimage.Source) (*diskimagetest.Repo, string) {
	t.Helper()
	dir := t.TempDir()
	var imgs []diskimage.ImageFile
	for _, d := range []struct {
		serial string
		typ    [16]byte
	}{{"DATA", diskimagetest.TypeBasicData}, {"BOOT", diskimagetest.TypeESP}} {
		img := make([]byte, 4<<20)
		diskimagetest.WriteGPT(img, []diskimagetest.Part{{First: 2048, Last: 4096, Type: d.typ, Name: d.serial}})
		copy(img[2048*512:], "BOOT ME "+d.serial)
		p := filepath.Join(dir, d.serial+".img")
		if err := os.WriteFile(p, img, 0o600); err != nil {
			t.Fatal(err)
		}
		imgs = append(imgs, diskimage.ImageFile{Path: p, Identity: diskimage.Identity{Serial: d.serial, Bus: "nvme", Sector: 512}})
	}
	src := source(diskimage.ImageSource{Images: imgs})
	ids, err := src.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	repo := diskimagetest.NewRepo()
	_, err = diskimage.Backup(context.Background(), diskimage.BackupOptions{
		SetID: "1", Source: src, Disks: ids, Repo: repo,
		StageDir: filepath.Join(dir, "stage"), CacheDir: filepath.Join(dir, "cache"),
	})
	if err != nil {
		t.Fatal(err)
	}
	id, _ := repo.Latest()
	return repo, id
}

func runWith(t *testing.T, ctx context.Context, r *fakeRunner) (Result, string, error) {
	t.Helper()
	repo, snap := testRepo(t)
	dir := t.TempDir()
	i := 0
	if r.machine != nil {
		r.machine.i = &i
	}
	res, err := Run(ctx, Options{Repo: repo, Snapshot: snap, Dir: dir, Runner: r, Watch: testWatch, clock: fakeClock(&i)})
	return res, dir, err
}

func assertNothingLeft(t *testing.T, dir string) {
	t.Helper()
	left, err := os.ReadDir(dir)
	if err != nil || len(left) != 0 {
		t.Errorf("left behind %v, %v", left, err)
	}
}

func TestRunStartsTheDiskWithTheESPAndCleansUp(t *testing.T) {
	m := &fakeMachine{steps: func(int) step { return step{screen: ppm("up")} }}
	r := &fakeRunner{t: t, machine: m}
	res, dir, err := runWith(t, context.Background(), r)
	if err != nil || !res.OK() || res.Runner != "fake" {
		t.Fatalf("got %+v, %v", res, err)
	}
	if !r.spec.NVMe {
		t.Error("a disk from an NVMe drive starts on SATA")
	}
	if m.closed != 1 {
		t.Errorf("closed the machine %d times, want once", m.closed)
	}
	assertNothingLeft(t, dir)
}

func TestRunWritesTheImageIntoTheDisk(t *testing.T) {
	var got []byte
	m := &fakeMachine{steps: func(int) step { return step{screen: ppm("up")} }}
	r := &fakeRunner{t: t, machine: m}
	r.machine.steps = func(int) step {
		if got == nil {
			got, _ = os.ReadFile(r.spec.Disk)
		}
		return step{screen: ppm("up")}
	}
	if _, _, err := runWith(t, context.Background(), r); err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(got[2048*512:], []byte("BOOT ME BOOT")) {
		t.Error("the machine's disk does not hold the disk with the ESP")
	}
}

func TestRunRestoresTheFilesOfAFileModeImageIntoEveryDiskBeforeTheStart(t *testing.T) {
	repo, snap := testRepoFrom(t, func(s diskimage.ImageSource) diskimage.Source { return filesSource{s} })
	var filled []string
	files := func(_ context.Context, disks []diskimage.SnapshotDisk, paths []string) error {
		if len(disks) != 2 || len(paths) != 2 {
			t.Fatalf("files of %d disks into %d paths, want both disks", len(disks), len(paths))
		}
		for i, p := range paths {
			b, err := os.ReadFile(p) //nolint:gosec // G304: a disk file of the test
			if err != nil || !bytes.HasPrefix(b[2048*512:], []byte("BOOT ME "+disks[i].Manifest.Identity.Serial)) {
				t.Errorf("%s does not hold the blocks of %s before its files: %v", p, disks[i].Manifest.Identity.Serial, err)
			}
		}
		filled = paths
		return nil
	}
	i := 0
	m := &fakeMachine{steps: func(int) step { return step{screen: ppm("up")} }, i: &i}
	r := &fakeRunner{t: t, machine: m}
	dir := t.TempDir()
	res, err := Run(context.Background(), Options{Repo: repo, Snapshot: snap, Dir: dir, Runner: r, Watch: testWatch, Files: files, clock: fakeClock(&i)})
	if err != nil || !res.OK() {
		t.Fatalf("got %+v, %v", res, err)
	}
	if len(filled) != 2 || r.spec.Disk != filled[1] || len(r.spec.Extra) != 1 || r.spec.Extra[0] != filled[0] {
		t.Errorf("started %s with %v, want the disk with the ESP first and the other one beside it, of %v", r.spec.Disk, r.spec.Extra, filled)
	}
	assertNothingLeft(t, dir)
}

func TestRunRefusesAFileModeImageWithoutAWayToRestoreItsFiles(t *testing.T) {
	repo, snap := testRepoFrom(t, func(s diskimage.ImageSource) diskimage.Source { return filesSource{s} })
	r := &fakeRunner{t: t}
	_, err := Run(context.Background(), Options{Repo: repo, Snapshot: snap, Dir: t.TempDir(), Runner: r, Watch: testWatch})
	if !errors.Is(err, ErrFiles) {
		t.Fatalf("got %v, want ErrFiles", err)
	}
}

func TestRunCleansUpWhenTheMachineDoesNotStart(t *testing.T) {
	r := &fakeRunner{t: t, startErr: errors.New("no room")}
	_, dir, err := runWith(t, context.Background(), r)
	if err == nil || !strings.Contains(err.Error(), "no room") {
		t.Fatalf("got %v", err)
	}
	assertNothingLeft(t, dir)
}

func TestRunCleansUpWhenTheWatchFails(t *testing.T) {
	m := &fakeMachine{steps: func(int) step { return step{err: errors.New("no screen")} }}
	_, dir, err := runWith(t, context.Background(), &fakeRunner{t: t, machine: m})
	if err == nil || m.closed != 1 {
		t.Fatalf("got %v, closed %d times", err, m.closed)
	}
	assertNothingLeft(t, dir)
}

func TestRunCleansUpWhenCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	m := &fakeMachine{steps: func(i int) step {
		if i == 3 {
			cancel()
		}
		return step{screen: ppm(fmt.Sprint(i))}
	}}
	_, dir, err := runWith(t, ctx, &fakeRunner{t: t, machine: m})
	if !errors.Is(err, context.Canceled) || m.closed != 1 {
		t.Fatalf("got %v, closed %d times", err, m.closed)
	}
	assertNothingLeft(t, dir)
}

func TestRunCleansUpALoop(t *testing.T) {
	m := &fakeMachine{steps: func(i int) step { return step{resets: i, screen: ppm("again")} }}
	res, dir, err := runWith(t, context.Background(), &fakeRunner{t: t, machine: m})
	if err != nil || res.Outcome != Loops || m.closed != 1 {
		t.Fatalf("got %+v, %v, closed %d times", res, err, m.closed)
	}
	assertNothingLeft(t, dir)
}

func TestLocalSaysWhyItCannotRun(t *testing.T) {
	good := host{
		goos:     "linux",
		openRW:   func(string) error { return nil },
		lookPath: func(f string) (string, error) { return "/usr/bin/" + f, nil },
		exists:   func(p string) bool { return strings.HasPrefix(p, "/usr/share/qemu/ovmf-x64/") },
	}
	q, err := localOn(good)
	if err != nil || q.Bin != "/usr/bin/qemu-system-x86_64" || q.Firmware.Code != "/usr/share/qemu/ovmf-x64/OVMF_CODE-pure-efi.fd" {
		t.Fatalf("got %+v, %v", q, err)
	}
	for _, c := range []struct {
		name string
		edit func(*host)
		want error
	}{
		{"windows", func(h *host) { h.goos = "windows" }, ErrNotLinux},
		{"no kvm", func(h *host) { h.openRW = func(string) error { return os.ErrPermission } }, ErrNoKVM},
		{"no qemu", func(h *host) { h.lookPath = func(string) (string, error) { return "", os.ErrNotExist } }, ErrNoQEMU},
		{"no firmware", func(h *host) { h.exists = func(string) bool { return false } }, ErrNoFirmware},
	} {
		t.Run(c.name, func(t *testing.T) {
			h := good
			c.edit(&h)
			if _, err := localOn(h); !errors.Is(err, c.want) {
				t.Errorf("got %v, want %v", err, c.want)
			}
		})
	}
}

const ubuntuCaps = `<domainCapabilities>
  <path>/usr/bin/qemu-system-x86_64</path>
  <domain>kvm</domain>
  <os supported='yes'>
    <loader supported='yes'>
      <value>/usr/share/OVMF/OVMF_CODE_4M.ms.fd</value>
      <value>/usr/share/OVMF/OVMF_CODE_4M.secboot.fd</value>
      <value>/usr/share/OVMF/OVMF_CODE_4M.fd</value>
      <enum name='type'><value>rom</value><value>pflash</value></enum>
    </loader>
  </os>
</domainCapabilities>`

func TestLibvirtFirmwareIsTheOneWithoutSecureBoot(t *testing.T) {
	fw, err := firmwareOf(ubuntuCaps)
	if err != nil || fw != firmwares[0] {
		t.Fatalf("got %+v, %v", fw, err)
	}
	other := strings.ReplaceAll(ubuntuCaps, "/usr/share/OVMF/OVMF_CODE_4M.fd", "/opt/fw/OVMF_CODE.x.fd")
	if fw, err := firmwareOf(other); err != nil || fw.Vars != "/opt/fw/OVMF_VARS.x.fd" {
		t.Errorf("got %+v, %v", fw, err)
	}
	none := strings.ReplaceAll(ubuntuCaps, "<value>pflash</value>", "")
	if _, err := firmwareOf(none); !errors.Is(err, ErrNoFirmware) {
		t.Errorf("got %v, want no firmware", err)
	}
	qemu := strings.ReplaceAll(ubuntuCaps, "<domain>kvm</domain>", "<domain>qemu</domain>")
	if _, err := firmwareOf(qemu); !errors.Is(err, ErrNoKVM) {
		t.Errorf("got %v, want no KVM", err)
	}
}

// fakeVirsh records the calls of the libvirt runner.
type fakeVirsh struct {
	caps     string
	capsErr  error
	startErr error
	calls    []string
	xml      string
	stopped  bool
}

func (v *fakeVirsh) DomainCapabilities(context.Context) (string, error) { return v.caps, v.capsErr }
func (v *fakeVirsh) Define(_ context.Context, p string) error {
	b, err := os.ReadFile(p) //nolint:gosec // G304: the runner's own file
	v.xml = string(b)
	v.calls = append(v.calls, "define")
	return err
}
func (v *fakeVirsh) Start(context.Context, string) error {
	v.calls = append(v.calls, "start")
	return v.startErr
}
func (v *fakeVirsh) Destroy(context.Context, string) error {
	v.calls = append(v.calls, "destroy")
	return nil
}
func (v *fakeVirsh) Undefine(context.Context, string) error {
	v.calls = append(v.calls, "undefine")
	return nil
}
func (v *fakeVirsh) State(context.Context, string) (string, error) { return "shut off", nil }
func (v *fakeVirsh) Screenshot(context.Context, string) ([]byte, error) {
	return ppm("x"), nil
}
func (v *fakeVirsh) WatchReboots(context.Context, string) (func() int, func(), error) {
	return func() int { return 2 }, func() { v.stopped = true }, nil
}

func TestLibvirtRunnerDefinesTheDomainOnTheHostPath(t *testing.T) {
	v := &fakeVirsh{caps: ubuntuCaps}
	l, err := NewLibvirt(context.Background(), v, func(p string) (string, error) { return "/mnt/user" + filepath.ToSlash(p), nil })
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	m, err := l.Start(context.Background(), Spec{Name: "bombvault-boot-1", Disk: filepath.Join(dir, "disk.img"), MemoryMiB: 512, CPUs: 2, Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"<name>bombvault-boot-1</name>", "/mnt/user" + filepath.ToSlash(dir), "<nvram template='/usr/share/OVMF/OVMF_VARS_4M.fd'/>", "<memory unit='MiB'>512</memory>"} {
		if !strings.Contains(v.xml, want) {
			t.Errorf("the domain lacks %q:\n%s", want, v.xml)
		}
	}
	if n, _ := m.Resets(context.Background()); n != 2 {
		t.Errorf("resets = %d", n)
	}
	if on, _ := m.Running(context.Background()); on {
		t.Error("a shut off domain runs")
	}
	_ = m.Close(context.Background())
	_ = m.Close(context.Background())
	if got := strings.Join(v.calls, " "); got != "define start destroy undefine" || !v.stopped {
		t.Errorf("calls %q, watch stopped %v", got, v.stopped)
	}
	assertNothingLeft(t, dir)
}

func TestLibvirtRunnerUndefinesWhenTheStartFails(t *testing.T) {
	v := &fakeVirsh{caps: ubuntuCaps, startErr: errors.New("no memory")}
	l, err := NewLibvirt(context.Background(), v, func(p string) (string, error) { return p, nil })
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if _, err := l.Start(context.Background(), Spec{Name: "b", Disk: "d", Dir: dir}); err == nil {
		t.Fatal("a failed start went through")
	}
	if got := strings.Join(v.calls, " "); got != "define start destroy undefine" {
		t.Errorf("calls %q", got)
	}
	assertNothingLeft(t, dir)
}

func TestLibvirtSaysWhyItCannotRun(t *testing.T) {
	cases := []struct {
		err  error
		want error
	}{
		{errors.New("virshcli: domcapabilities: error: unsupported configuration: KVM is not supported by '/usr/bin/qemu-system-x86_64' on this host"), ErrNoKVM},
		{errors.New(`exec: "virsh": executable file not found in $PATH`), ErrNoLibvirt},
	}
	for _, c := range cases {
		if _, err := NewLibvirt(context.Background(), &fakeVirsh{capsErr: c.err}, nil); !errors.Is(err, c.want) {
			t.Errorf("%v: got %v, want %v", c.err, err, c.want)
		}
	}
}

func TestQEMUArgsFollowTheDisk(t *testing.T) {
	q := &QEMU{Bin: "qemu", Firmware: firmwares[0]}
	args := strings.Join(q.args(Spec{Name: "n", Disk: "/d.img", MemoryMiB: 1024, NVMe: true}, "/v.fd", "/s"), " ")
	for _, want := range []string{"accel=kvm", "-m 1024", "nvme,drive=disk0", "file=/d.img", "readonly=on,file=/usr/share/OVMF/OVMF_CODE_4M.fd", "unix:/s,server=on,wait=off"} {
		if !strings.Contains(args, want) {
			t.Errorf("args lack %q: %s", want, args)
		}
	}
	if args := strings.Join(q.args(Spec{Disk: "/d.img"}, "/v.fd", "/s"), " "); !strings.Contains(args, "ide-hd,drive=disk0") {
		t.Errorf("a SATA disk: %s", args)
	}
}

func TestTheOtherDisksOfASystemSitBesideTheStartDisk(t *testing.T) {
	q := &QEMU{Bin: "qemu", Firmware: firmwares[0]}
	args := strings.Join(q.args(Spec{Disk: "/d.img", Extra: []string{"/e.img"}}, "/v.fd", "/s"), " ")
	for _, want := range []string{"id=disk0,format=raw,file=/d.img", "id=disk1,format=raw,file=/e.img", "ide-hd,drive=disk0,bus=ide.0", "ide-hd,drive=disk1,bus=ide.1"} {
		if !strings.Contains(args, want) {
			t.Errorf("args lack %q: %s", want, args)
		}
	}
	args = strings.Join(q.args(Spec{Disk: "/d.img", Extra: []string{"/e.img"}, NVMe: true}, "/v.fd", "/s"), " ")
	if !strings.Contains(args, "nvme,drive=disk1,serial=bombvault1") {
		t.Errorf("a second NVMe disk: %s", args)
	}

	v := &fakeVirsh{caps: ubuntuCaps}
	l, err := NewLibvirt(context.Background(), v, func(p string) (string, error) { return "/host" + filepath.ToSlash(p), nil })
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	m, err := l.Start(context.Background(), Spec{Name: "n", Disk: "/d.img", Extra: []string{"/e.img"}, Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close(context.Background()) //nolint:errcheck // a fake
	for _, want := range []string{"<source file='/host/e.img'/>", "<target dev='sdb' bus='sata'/>"} {
		if !strings.Contains(v.xml, want) {
			t.Errorf("the domain lacks %q:\n%s", want, v.xml)
		}
	}
}
