package restic

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Damage is what a check named for restic's repair commands.
type Damage struct {
	// Packs are the damaged data files, for repair packs.
	Packs []string
	// Snapshots are the backups whose own record cannot be read, for repair
	// snapshots.
	Snapshots []string
}

// damageErr carries the Damage of a failed check beside its own error.
type damageErr struct {
	error
	damage Damage
}

func (e *damageErr) Unwrap() error { return e.error }

// DamageOf returns what the check behind err found damaged, which is nothing
// when err is no failed check.
func DamageOf(err error) Damage {
	var d *damageErr
	if errors.As(err, &d) {
		return d.damage
	}
	return Damage{}
}

// FoundDamage reports whether err is a check that got through and found the
// repository damaged.
func FoundDamage(err error) bool {
	return errors.Is(err, ErrRepoDamaged) || len(DamageOf(err).Snapshots) > 0
}

var damagedSnapshotRe = regexp.MustCompile(`(?m)^snapshot error ([0-9a-f]{64}): failed to load snapshot .*$`)

func damagedSnapshots(stderr string) []string {
	var ids []string
	for _, m := range damagedSnapshotRe.FindAllStringSubmatch(stderr, -1) {
		if !containsMarker(m[0], notReadMarkers) && !slices.Contains(ids, m[1]) {
			ids = append(ids, m[1])
		}
	}
	return ids
}

// CheckAllDataArgs returns the argv for a check that reads every pack and
// every snapshot file where they are stored. A copy in the cache would hide
// that the stored one is damaged.
func CheckAllDataArgs(repo string, m Mode) []string {
	args := append(repoFlag(repo, m), retryLockFlags()...)
	args = append(args, "--no-cache", "check", "--read-data")
	if !m.Encrypted {
		args = append(args, insecureFlag)
	}
	return args
}

// repairArgs returns the argv for one of restic's repair commands.
func repairArgs(repo string, m Mode, what ...string) []string {
	args := repoFlag(repo, m)
	args = append(args, storageClassFlags(repo, m.StorageClass)...)
	args = append(args, retryLockFlags()...)
	args = append(args, limitFlags(m.Limits)...)
	args = append(args, compressionFlags(m.Compression)...)
	if !m.Encrypted {
		args = append(args, insecureFlag)
	}
	args = append(args, "--no-cache", "repair")
	return append(args, what...)
}

// ErrSharedRepair refuses to repair a repository other servers write to.
var ErrSharedRepair = errors.New("other servers write to this repository too, so it cannot be repaired from here")

func (m Mode) refuseRepair() error {
	if m.Sharing != SharingNone {
		return ErrSharedRepair
	}
	return nil
}

// CheckAllData reads the whole repository. DamageOf names what its error
// found.
func (r Restic) CheckAllData(ctx context.Context, repo string, m Mode) error {
	return r.runCheck(ctx, repo, CheckAllDataArgs(repo, m), m)
}

// RepairIndex rebuilds the list of what is stored in which pack.
func (r Restic) RepairIndex(ctx context.Context, repo string, m Mode) error {
	if err := m.refuseRepair(); err != nil {
		return err
	}
	return r.runCounted(ctx, repairArgs(repo, m, "index"), m)
}

// RepairPacks saves what is still readable in the damaged packs and removes
// them. restic puts a copy of each into dir first.
func (r Restic) RepairPacks(ctx context.Context, repo, dir string, packs []string, m Mode) error {
	if err := m.refuseRepair(); err != nil || len(packs) == 0 {
		return err
	}
	args := append(repairArgs(repo, m, "packs", "--"), packs...)
	_, err := r.runIn(ctx, dir, args, m)
	return err
}

// ForgetUnreadable removes the named snapshots, whose record is beyond
// reading.
func (r Restic) ForgetUnreadable(ctx context.Context, repo string, snapshots []string, m Mode) error {
	if err := m.refuseRepair(); err != nil || len(snapshots) == 0 {
		return err
	}
	_, err := r.run(ctx, append(repairArgs(repo, m, "snapshots", "--forget", "--"), snapshots...), m)
	return err
}

// Trim is what a repair of the snapshots takes out of the repository. restic
// names a lost file once, however many snapshots hold it, so the files are
// counted across all of them.
type Trim struct {
	// Shortened are the short ids of the snapshots that lose files, Gone those
	// with nothing left.
	Shortened []string `json:"shortened"`
	Gone      []string `json:"gone"`
	// Lost are the paths of the files and folders whose data is gone.
	Lost []string `json:"lost"`
}

// TrimSnapshots takes files whose data is gone out of every snapshot. With
// preview it changes nothing and returns what would go.
func (r Restic) TrimSnapshots(ctx context.Context, repo string, preview bool, m Mode) (Trim, error) {
	if err := m.refuseRepair(); err != nil {
		return Trim{}, err
	}
	what := []string{"snapshots", "--forget"}
	if preview {
		what = append(what, "--dry-run")
	}
	out, err := r.run(ctx, repairArgs(repo, m, what...), m)
	if err != nil {
		return Trim{}, err
	}
	return parseTrim(out), nil
}

var (
	trimHeadRe = regexp.MustCompile(`^snapshot ([0-9a-f]{8}) of `)
	trimLostRe = regexp.MustCompile(`^  (?:file|dir) ("(?:[^"\\]|\\.)*"): (?:removed|replaced|not readable)`)
)

// parseTrim reads restic's account of each snapshot. One that stays as it is
// has a heading and nothing below it.
func parseTrim(out []byte) Trim {
	t := Trim{Shortened: []string{}, Gone: []string{}, Lost: []string{}}
	id := ""
	for line := range strings.Lines(string(out)) {
		line = strings.TrimRight(line, "\r\n")
		if m := trimHeadRe.FindStringSubmatch(line); m != nil {
			id = m[1]
			continue
		}
		if m := trimLostRe.FindStringSubmatch(line); m != nil {
			if path, err := strconv.Unquote(m[1]); err == nil && !slices.Contains(t.Lost, path) {
				t.Lost = append(t.Lost, path)
			}
			continue
		}
		switch {
		case strings.HasSuffix(line, "delete empty snapshot"), strings.HasPrefix(line, "removed empty snapshot"):
			t.Gone = append(t.Gone, id)
		case strings.HasSuffix(line, "save new snapshot"), strings.HasPrefix(line, "saved new snapshot"):
			t.Shortened = append(t.Shortened, id)
		}
	}
	return t
}
