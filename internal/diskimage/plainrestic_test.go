package diskimage_test

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/backup"
	"github.com/junkerderprovinz/bombvault/internal/diskimage"
	"github.com/junkerderprovinz/bombvault/internal/diskimage/diskimagetest"
)

// resticRepo backs the staging folder up with the restic binary and leaves
// every other call to the in-memory repository, which is empty on a first run.
type resticRepo struct {
	*diskimagetest.Repo
	repo string
}

func (r resticRepo) Backup(ctx context.Context, dir, parent string, tags []string) (backup.BlockBackup, error) {
	args := []string{"-r", r.repo, "backup", "--json", "--no-scan"}
	for _, tag := range tags {
		args = append(args, "--tag", tag)
	}
	cmd := exec.CommandContext(ctx, "restic", append(args, ".")...) //nolint:gosec // G204: the repository and tags come from the test
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		return backup.BlockBackup{}, err
	}
	var res backup.BlockBackup
	sc := bufio.NewScanner(bytes.NewReader(out))
	sc.Buffer(nil, 1<<20)
	for sc.Scan() {
		var m struct {
			Type      string `json:"message_type"`
			New       int    `json:"files_new"`
			Changed   int    `json:"files_changed"`
			Unmodif   int    `json:"files_unmodified"`
			Snapshot  string `json:"snapshot_id"`
			DataAdded int64  `json:"data_added"`
		}
		if json.Unmarshal(sc.Bytes(), &m) == nil && m.Type == "summary" {
			res = backup.BlockBackup{New: m.New, Changed: m.Changed, Unmodified: m.Unmodif}
			res.Summary.SnapshotID = m.Snapshot
			res.Summary.Bytes = m.DataAdded
		}
	}
	return res, sc.Err()
}

func TestImageWritesBackToADiskWithPlainResticTarAndDd(t *testing.T) {
	for _, tool := range []string{"restic", "tar", "dd", "sh"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s is not installed", tool)
		}
	}
	dir := t.TempDir()
	repoDir := filepath.Join(dir, "repo")
	t.Setenv("RESTIC_PASSWORD", "test")
	t.Setenv("RESTIC_REPOSITORY", repoDir)
	if out, err := exec.Command("restic", "init").CombinedOutput(); err != nil {
		t.Fatalf("restic init: %v\n%s", err, out)
	}

	d := newTestDisk(t, dir, "SNA", 4<<20)
	_, err := diskimage.Backup(context.Background(), diskimage.BackupOptions{
		SetID:    "7",
		Source:   diskimage.ImageSource{Images: []diskimage.ImageFile{d.image()}},
		Disks:    []diskimage.Identity{d.id},
		Repo:     resticRepo{Repo: diskimagetest.NewRepo(), repo: repoDir},
		StageDir: filepath.Join(dir, "stage"),
		CacheDir: filepath.Join(dir, "cache"),
	})
	if err != nil {
		t.Fatal(err)
	}

	// The commands of the recovery guide, with a file standing in for the disk.
	target := filepath.Join(dir, "target.img")
	script := `set -e
snap=$(restic snapshots --tag disk:7 --json | grep -o '"short_id":"[0-9a-f]*"' | tail -n 1 | cut -d'"' -f4)
disk=$(restic dump "$snap" /bombvault-disks.json | grep -o '"disks":\["[^"]*' | cut -d'"' -f4)
truncate -s "$(restic dump "$snap" "/$disk/bombvault-disk.json" | grep -o '"size":[0-9]*' | tail -n 1 | cut -d: -f2)" "$TARGET"
restic dump "$snap" "/$disk/seg" | tar -xO | dd of="$TARGET" bs=4M conv=notrunc status=none
`
	cmd := exec.Command("sh", "-c", script)
	cmd.Env = append(os.Environ(), "TARGET="+target)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("recovery commands: %v\n%s", err, out)
	}

	got, err := os.ReadFile(target) //nolint:gosec // G304: a file in the test's own temp folder
	if err != nil {
		t.Fatal(err)
	}
	if sha256.Sum256(got) != sha256.Sum256(d.view()) {
		t.Fatal("the disk written back with restic, tar and dd differs from the imaged disk")
	}
}
