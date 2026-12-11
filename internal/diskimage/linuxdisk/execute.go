package linuxdisk

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Hooks carry out the steps of a restore. Blocks and Files belong to the
// image core, which knows the repository.
type Hooks struct {
	Run    func(ctx context.Context, stdin []byte, name string, args ...string) error
	Blocks func(ctx context.Context, disk, target string) error
	Files  func(ctx context.Context, set int, target string) error
	// Step hears each step before it runs and after, with its error.
	Step func(s Step, done bool, err error)
}

// Execute runs the steps of rp, then its cleanup whatever happened. The
// records go to a private folder for the steps that name them and are
// removed again.
func Execute(ctx context.Context, rp RestorePlan, records map[string][]byte, h Hooks) error {
	dir, err := os.MkdirTemp("", "bombvault-restore-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir) //nolint:errcheck // a temporary folder
	paths := map[string]string{}
	all := maps.Clone(records)
	maps.Copy(all, rp.Records)
	for name, b := range all {
		p := filepath.Join(dir, strings.ReplaceAll(name, "/", "_"))
		if err := os.WriteFile(p, b, 0o600); err != nil {
			return err
		}
		paths[name] = p
	}
	var runErr error
	for _, s := range rp.Steps {
		if err := ctx.Err(); err != nil {
			runErr = err
			break
		}
		err := do(ctx, s, rp, paths, h)
		if h.Step != nil {
			h.Step(s, true, err)
		}
		if err != nil && !s.Optional {
			runErr = fmt.Errorf("%s: %w", s.Do, err)
			break
		}
	}
	for _, s := range rp.Cleanup {
		err := do(context.WithoutCancel(ctx), s, rp, paths, h)
		if h.Step != nil {
			h.Step(s, true, err)
		}
	}
	return runErr
}

func do(ctx context.Context, s Step, rp RestorePlan, paths map[string]string, h Hooks) error {
	if h.Step != nil {
		h.Step(s, false, nil)
	}
	switch s.Kind {
	case StepRun:
		args := make([]string, len(s.Cmd)-1)
		for i, a := range s.Cmd[1:] {
			if rec, ok := strings.CutPrefix(a, "@"); ok {
				p, found := paths[rec]
				if !found {
					return fmt.Errorf("the image holds no record %s", rec)
				}
				a = p
			}
			args[i] = a
		}
		return h.Run(ctx, s.Stdin, s.Cmd[0], args...)
	case StepBlocks:
		return h.Blocks(ctx, s.Disk, s.Target)
	case StepFiles:
		return h.Files(ctx, s.Set, s.Target)
	case StepFixup:
		return ApplyFixup(s.Root, rp.Changed, rp.Renamed)
	}
	return fmt.Errorf("unknown step %q", s.Kind)
}

// fixupFiles are the files of a system that name its disks by UUID.
var fixupFiles = []string{
	"etc/fstab", "etc/crypttab", "etc/default/grub", "etc/kernel/cmdline",
	"boot/grub/grub.cfg", "boot/grub2/grub.cfg", "etc/mdadm/mdadm.conf",
	"boot/loader/entries/*.conf", "boot/efi/loader/entries/*.conf", "efi/loader/entries/*.conf",
	"boot/refind_linux.conf", "etc/initramfs-tools/conf.d/resume",
	"boot/efi/EFI/*/grub.cfg", "efi/EFI/*/grub.cfg", "etc/zfs/zfs-list.cache/*",
}

// ApplyFixup replaces every old UUID of changed with its new one, and the
// old name of each renamed group and pool with its new one, in the files
// under root that name disks, so the restored system finds them.
func ApplyFixup(root string, changed map[string]string, renamed []Rename) error {
	if len(changed) > 0 {
		var olds []string
		for old := range changed {
			olds = append(olds, regexp.QuoteMeta(old))
		}
		re := regexp.MustCompile(`(?i)` + strings.Join(olds, "|"))
		err := eachFixupFile(root, func(p string) error {
			return rewriteFile(p, func(b []byte) []byte { return newUUIDs(b, re, changed) })
		})
		if err != nil {
			return err
		}
	}
	for _, rn := range renamed {
		if err := applyRename(root, rn); err != nil {
			return err
		}
	}
	return nil
}

// eachFixupFile calls fn for each file under root that names disks.
func eachFixupFile(root string, fn func(p string) error) error {
	for _, pattern := range fixupFiles {
		matches, err := filepath.Glob(filepath.Join(root, filepath.FromSlash(pattern)))
		if err != nil {
			return err
		}
		for _, p := range matches {
			if err := fn(p); err != nil {
				return err
			}
		}
	}
	return nil
}

func newUUIDs(b []byte, re *regexp.Regexp, changed map[string]string) []byte {
	return re.ReplaceAllFunc(b, func(m []byte) []byte {
		for old, nw := range changed {
			if strings.EqualFold(old, string(m)) {
				if string(m) == strings.ToUpper(string(m)) {
					return []byte(strings.ToUpper(nw))
				}
				return []byte(nw)
			}
		}
		return m
	})
}

// rewriteFile writes the regular file p again with what edit makes of it,
// when that differs.
func rewriteFile(p string, edit func([]byte) []byte) error {
	fi, err := os.Lstat(p)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	if !fi.Mode().IsRegular() {
		return nil
	}
	b, err := os.ReadFile(p) //nolint:gosec // G304: a file of the restored system
	if err != nil {
		return err
	}
	out := edit(b)
	if string(out) == string(b) {
		return nil
	}
	return os.WriteFile(p, out, fi.Mode().Perm()) //nolint:gosec // G703: a file of the restored system
}
