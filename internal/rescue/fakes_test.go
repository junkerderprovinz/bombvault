package rescue_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/diskimage"
	"github.com/junkerderprovinz/bombvault/internal/diskimage/linuxdisk"
	"github.com/junkerderprovinz/bombvault/internal/rescue"
	"github.com/junkerderprovinz/bombvault/internal/restic"
)

// fakeRunner records the commands and answers each by the longest reply
// prefix the command line starts with.
type fakeRunner struct {
	mu      sync.Mutex
	ran     []string
	inputs  map[string]string
	replies map[string]string
	fail    map[string]error
	// failOnce fails only the first command with this prefix.
	failOnce map[string]error
	// do runs beside a command with this prefix, for the files it writes.
	do map[string]func(args []string)
}

func (f *fakeRunner) Run(ctx context.Context, name string, args ...string) (string, error) {
	return f.RunInput(ctx, "", name, args...)
}

func (f *fakeRunner) RunInput(_ context.Context, input, name string, args ...string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	line := strings.Join(append([]string{name}, args...), " ")
	f.ran = append(f.ran, line)
	if input != "" {
		if f.inputs == nil {
			f.inputs = map[string]string{}
		}
		f.inputs[line] = input
	}
	for prefix, err := range f.failOnce {
		if strings.HasPrefix(line, prefix) {
			delete(f.failOnce, prefix)
			return "", err
		}
	}
	best := ""
	for prefix := range f.fail {
		if strings.HasPrefix(line, prefix) && len(prefix) > len(best) {
			best = prefix
		}
	}
	if best != "" {
		return "", f.fail[best]
	}
	for prefix, fn := range f.do {
		if strings.HasPrefix(line, prefix) {
			fn(args)
		}
	}
	for prefix := range f.replies {
		if strings.HasPrefix(line, prefix) && len(prefix) > len(best) {
			best = prefix
		}
	}
	return f.replies[best], nil
}

func (f *fakeRunner) ranLike(prefix string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.ContainsFunc(f.ran, func(l string) bool { return strings.HasPrefix(l, prefix) })
}

func (f *fakeRunner) ranWith(part string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.ContainsFunc(f.ran, func(l string) bool { return strings.Contains(l, part) })
}

// fakeProbe opens the repositories listed with the password they take.
type fakeProbe map[string]string

func (p fakeProbe) Opens(_ context.Context, repo string, m restic.Mode) error {
	want, ok := p[repo]
	switch {
	case !ok:
		return errors.New("repository does not exist")
	case !m.Encrypted && want == "":
		return nil
	case m.Encrypted && m.Password == want:
		return nil
	}
	return errors.New("wrong password or no key found")
}

// fakeCatalog holds images by repository location and writes the bytes of
// a disk onto the target.
type fakeCatalog struct {
	asked   []rescue.Repo
	images  map[string][]rescue.Image
	written []byte
	quick   bool
	disk    []byte

	// records are the layout records of every image, restored the file
	// snapshots restored, each as "id:path -> target".
	records  map[string][]byte
	restored []string

	backupRepo     rescue.Repo
	backupSet      string
	backedUp       []diskimage.Range
	backedUpBytes  []byte
	backedUpLayout diskimage.Layout
}

func (c *fakeCatalog) Images(_ context.Context, repo rescue.Repo) ([]rescue.Image, error) {
	c.asked = append(c.asked, repo)
	imgs, ok := c.images[repo.Location]
	if !ok {
		return nil, errors.New("no images")
	}
	out := make([]rescue.Image, len(imgs))
	for i, img := range imgs {
		img.Repo = repo
		out[i] = img
	}
	return out, nil
}

// Backup reads the used ranges of each disk src opens, the way the image
// core does, and keeps them with the bytes they hold.
func (c *fakeCatalog) Backup(ctx context.Context, repo rescue.Repo, set string, src diskimage.Source, disks []diskimage.Identity) (diskimage.BackupResult, error) {
	c.backupRepo, c.backupSet = repo, set
	opened, err := src.Open(ctx, disks)
	if err != nil {
		return diskimage.BackupResult{}, err
	}
	var res diskimage.BackupResult
	for _, d := range opened {
		used, err := d.Used(ctx)
		if err != nil {
			return diskimage.BackupResult{}, err
		}
		c.backedUp = append(c.backedUp, used...)
		for _, r := range used {
			buf := make([]byte, r.Len)
			if _, err := d.ReadAt(buf, r.Off); err != nil {
				return diskimage.BackupResult{}, err
			}
			c.backedUpBytes = append(c.backedUpBytes, buf...)
		}
		c.backedUpLayout = d.Layout()
		res.Disks = append(res.Disks, diskimage.DiskResult{Identity: d.Layout().Identity, Used: int64(len(c.backedUpBytes))})
		_ = d.Close()
	}
	return res, nil
}

func (c *fakeCatalog) Open(context.Context, rescue.Image, int) (io.ReaderAt, error) {
	return bytes.NewReader(c.disk), nil
}

// Plan leaves every partition where it is, or on a bigger disk with
// GrowSystem moves the partitions behind the system one to the end and grows
// it, as the image core does.
func (c *fakeCatalog) Plan(_ context.Context, img rescue.Image, disk int, target diskimage.Identity, grow string) (*diskimage.Plan, error) {
	l := img.Disks[disk]
	if target.Size < l.Identity.Size {
		return nil, diskimage.ErrTargetTooSmall
	}
	p := &diskimage.Plan{Snapshot: img.ID, Source: l.Identity, Target: target, Scheme: l.Scheme, Grow: grow,
		SameDisk: target.Serial == l.Identity.Serial, Bigger: target.Size > l.Identity.Size}
	end := (target.Size - 34*512) / (1 << 20) * (1 << 20)
	sys := -1
	for i, part := range l.Partitions {
		p.Partitions = append(p.Partitions, diskimage.PlannedPartition{Partition: part, NewStart: part.Start, NewSize: part.Size})
		if part.Role == diskimage.RoleSystem {
			sys = i
		}
	}
	if grow == diskimage.GrowSystem && sys >= 0 {
		for i := len(p.Partitions) - 1; i > sys; i-- {
			pp := &p.Partitions[i]
			pp.NewStart = (end - pp.Size) / (1 << 20) * (1 << 20)
			end = pp.NewStart
		}
		p.Partitions[sys].NewSize = end - p.Partitions[sys].Start
	}
	return p, nil
}

func (c *fakeCatalog) Records(context.Context, rescue.Image, int) (map[string][]byte, error) {
	return c.records, nil
}

func (c *fakeCatalog) RestoreFiles(_ context.Context, _ rescue.Image, snap linuxdisk.FileSnapshot, target string, report func(done float64)) error {
	report(0.5)
	c.restored = append(c.restored, snap.ID+":"+snap.Path+" -> "+target)
	return nil
}

func (c *fakeCatalog) Restore(_ context.Context, _ rescue.Image, _ *diskimage.Plan, t diskimage.Target, twoWay bool, report func(done float64)) error {
	c.quick = twoWay
	report(0)
	if _, err := t.WriteAt(c.written, 0); err != nil {
		return err
	}
	report(1)
	return t.Sync()
}

// fakeGroup is a group with deposits that a member hands out after asking.
type fakeGroup struct {
	joined   string
	left     bool
	deposits []rescue.Deposit
	// asks counts the calls before the member allows the request.
	asks  int
	code  string
	repos []rescue.Repo
	kit   string
}

func (g *fakeGroup) Join(_ context.Context, phrase string) error {
	if len(strings.Fields(phrase)) != 12 {
		return errors.New("phrase: twelve words are needed")
	}
	g.joined = phrase
	return nil
}

func (g *fakeGroup) Leave(context.Context) error { g.left = true; return nil }

func (g *fakeGroup) Deposits(context.Context) ([]rescue.Deposit, error) { return g.deposits, nil }

func (g *fakeGroup) OpenDeposit(_ context.Context, _, _, code string, _ bool) (string, error) {
	if code != g.code {
		return "allowed", errors.New("the recovery code does not open this deposit")
	}
	if g.asks > 0 {
		g.asks--
		return "asked", nil
	}
	return "allowed", nil
}

func (g *fakeGroup) ReadKit(_ context.Context, text, _ string) error {
	if !strings.Contains(text, "BombVault recovery kit") {
		return errors.New("this is not a recovery kit")
	}
	g.kit = text
	return nil
}

func (g *fakeGroup) Repos(context.Context) ([]rescue.Repo, string, error) {
	return g.repos, "tower", nil
}

// memTarget is a disk in memory.
type memTarget struct {
	mu     sync.Mutex
	id     diskimage.Identity
	data   []byte
	synced bool
	closed bool
}

func (m *memTarget) WriteAt(p []byte, off int64) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if need := int(off) + len(p); need > len(m.data) {
		m.data = append(m.data, make([]byte, need-len(m.data))...)
	}
	return copy(m.data[off:], p), nil
}

func (m *memTarget) Identity() diskimage.Identity { return m.id }
func (m *memTarget) Sync() error                  { m.synced = true; return nil }
func (m *memTarget) Close() error                 { m.closed = true; return nil }

// sysRoot lays out a fake /sys, /proc and /run under a temporary folder.
type sysRoot string

func (r sysRoot) file(t *testing.T, rel, body string) {
	t.Helper()
	p := filepath.Join(string(r), filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil { //nolint:gosec // G301: test folder
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil { //nolint:gosec // G306: test file
		t.Fatal(err)
	}
}

func (r sysRoot) disk(t *testing.T, name, serial, model string, bytes int64, parts ...string) {
	t.Helper()
	base := "sys/block/" + name + "/"
	r.file(t, base+"size", strconv.FormatInt(bytes/512, 10)+"\n")
	r.file(t, base+"queue/logical_block_size", "512\n")
	r.file(t, base+"serial", serial+"\n")
	r.file(t, base+"device/model", model+"\n")
	for _, p := range parts {
		r.file(t, base+p+"/partition", "1\n")
	}
}

const (
	gb = int64(1) << 30
	tb = int64(1000) * 1000 * 1000 * 1000
)

// computer is a fake computer the stick started: a new empty disk, the old
// Windows disk, a USB backup disk and the stick itself.
func computer(t *testing.T) sysRoot {
	t.Helper()
	root := sysRoot(t.TempDir())
	root.disk(t, "nvme0n1", "S7KH", "Samsung SSD 990 EVO Plus 2TB", 2*tb)
	root.disk(t, "nvme1n1", "S6Z1", "Samsung SSD 990 PRO 1TB", 1*tb, "nvme1n1p1", "nvme1n1p2", "nvme1n1p3", "nvme1n1p4")
	root.disk(t, "sdb", "WD01", "Elements", 4*tb, "sdb1")
	root.disk(t, "sda", "0408", "Ultra Fit", 32*gb, "sda1")
	root.file(t, "proc/self/mountinfo", "22 1 0:21 / /run/live/medium ro - iso9660 /dev/sda1 ro\n")
	return root
}

const lsblkJSON = `{"blockdevices":[
 {"name":"nvme0n1","partn":null,"size":2000000000000,"fstype":null,"label":null,"parttype":null},
 {"name":"nvme1n1","partn":null,"size":1000000000000,"fstype":null,"label":null,"parttype":null,"children":[
  {"name":"nvme1n1p1","partn":1,"size":272629760,"fstype":"vfat","label":"EFI","parttype":"c12a7328-f81f-11d2-ba4b-00a0c93ec93b"},
  {"name":"nvme1n1p2","partn":2,"size":16777216,"fstype":null,"label":null,"parttype":"e3c9e316-0b5c-4db8-817d-f92df00215ae"},
  {"name":"nvme1n1p3","partn":3,"size":998000000000,"fstype":"BitLocker","label":null,"parttype":"ebd0a0a2-b9e5-4433-87c0-68b6b72699c7"},
  {"name":"nvme1n1p4","partn":4,"size":1073741824,"fstype":"ntfs","label":"Recovery","parttype":"de94bba4-06d1-4d40-a16a-bfd50179d6ac"}]},
 {"name":"sdb","partn":null,"size":4000000000000,"fstype":null,"label":null,"parttype":null,"children":[
  {"name":"sdb1","partn":1,"size":4000000000000,"fstype":"exfat","label":"Backup","parttype":"ebd0a0a2-b9e5-4433-87c0-68b6b72699c7"}]},
 {"name":"sda","partn":null,"size":32000000000,"fstype":"iso9660","label":"BOMBVAULT","parttype":null,"children":[
  {"name":"sda1","partn":1,"size":900000000,"fstype":"iso9660","label":"BOMBVAULT","parttype":null}]}
]}`

// windowsLayout is the 1 TB Windows disk of the image.
func windowsLayout() diskimage.Layout {
	const mb = int64(1) << 20
	return diskimage.Layout{
		Identity: diskimage.Identity{Serial: "S6Z1", Model: "Samsung SSD 990 PRO 1TB", Bus: "nvme", Size: 1 * tb, Sector: 512},
		Scheme:   "gpt",
		Partitions: []diskimage.Partition{
			{Index: 1, Start: 1 * mb, Size: 260 * mb, Role: diskimage.RoleESP, FS: "vfat", GUID: "0f6d0b1e-1111-4a5b-9c0d-aaaaaaaaaaaa"},
			{Index: 2, Start: 261 * mb, Size: 16 * mb, Role: diskimage.RoleMSR},
			{Index: 3, Start: 277 * mb, Size: 1*tb - 277*mb - 1025*mb - 1*mb, Role: diskimage.RoleSystem, FS: "ntfs", BitLocker: true},
			{Index: 4, Start: 1*tb - 1025*mb, Size: 1024 * mb, Role: diskimage.RoleRecovery, FS: "ntfs"},
		},
		System: map[string]string{"windows.name": "Windows 11 Pro 24H2"},
	}
}

func windowsImages() []rescue.Image {
	return []rescue.Image{
		{ID: "img-new", Host: "bv-1a2b3c4d5e6f", SetID: "set1", SetName: "Windows", At: time.Unix(1_765_000_000, 0), Added: 3 * gb, Disks: []diskimage.Layout{windowsLayout()}, Stored: []int64{312 * gb}},
		{ID: "img-old", Host: "bv-1a2b3c4d5e6f", SetID: "set1", SetName: "Windows", At: time.Unix(1_764_000_000, 0), Added: 300 * gb, Disks: []diskimage.Layout{windowsLayout()}, Stored: []int64{300 * gb}},
	}
}
