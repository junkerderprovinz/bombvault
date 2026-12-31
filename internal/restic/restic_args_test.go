package restic

import (
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestInitArgs(t *testing.T) {
	t.Run("encrypted", func(t *testing.T) {
		got := InitArgs("/repo", Mode{Encrypted: true, Password: "pw"})
		want := []string{"-r", "/repo", "init"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v want %v", got, want)
		}
	})
	t.Run("unencrypted", func(t *testing.T) {
		got := InitArgs("/repo", Mode{Encrypted: false})
		want := []string{"-r", "/repo", "init", "--insecure-no-password"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v want %v", got, want)
		}
	})
}

func TestCatConfigArgs(t *testing.T) {
	t.Run("encrypted", func(t *testing.T) {
		got := CatConfigArgs("/repo", Mode{Encrypted: true, Password: "pw"})
		want := []string{"-r", "/repo", "cat", "config", "--no-lock"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v want %v", got, want)
		}
	})
	t.Run("unencrypted adds insecure flag", func(t *testing.T) {
		got := CatConfigArgs("/repo", Mode{Encrypted: false})
		want := []string{"-r", "/repo", "cat", "config", "--insecure-no-password", "--no-lock"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v want %v", got, want)
		}
	})
	// #138: cat config is strictly read-only (the config object is written once
	// at repo creation, never mutated), so it must never write a lock file
	// regardless of Mode.NoLock — a broken off-site mount's own permission
	// model can fail a lock-file write even when the actual read would have
	// succeeded fine. Pin that this holds for BOTH values of the flag.
	t.Run("always no-lock regardless of Mode.NoLock", func(t *testing.T) {
		for _, m := range []Mode{
			{Encrypted: true, Password: "pw", NoLock: false},
			{Encrypted: true, Password: "pw", NoLock: true},
		} {
			got := CatConfigArgs("/repo", m)
			found := false
			for _, a := range got {
				if a == "--no-lock" {
					found = true
				}
			}
			if !found {
				t.Fatalf("CatConfigArgs(%+v) = %v, want --no-lock present", m, got)
			}
		}
	})
}

// TestNoLockArgs pins the #61 read-only threading: a foreign session sets
// Mode.NoLock so restic never writes a lock file into someone else's repository.
// It threads into both restore builders; a default (locking) mode omits it.
// Cat config is covered separately by TestCatConfigArgs's "always no-lock"
// subtest, since it is unconditionally lock-free now (#138), not gated on this
// flag the way restore still is.
func TestNoLockArgs(t *testing.T) {
	t.Run("restore path", func(t *testing.T) {
		got := RestorePathArgs("/repo", "abc123", "/p", Mode{Encrypted: true, NoLock: true})
		want := []string{"-r", "/repo", "restore", "--sparse", "--no-lock", "--json", "--target", "/p", "--", "abc123:/p"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v want %v", got, want)
		}
	})
	t.Run("restore include", func(t *testing.T) {
		got := RestoreIncludeArgs("/repo", "abc123", "/p", "/", Mode{Encrypted: true, NoLock: true})
		want := []string{"-r", "/repo", "restore", "--sparse", "--no-lock", "--json", "--target", "/", "--include", "/p", "--", "abc123"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v want %v", got, want)
		}
	})
	t.Run("default mode does not add --no-lock", func(t *testing.T) {
		for _, got := range [][]string{
			RestorePathArgs("/repo", "abc123", "/p", Mode{Encrypted: true}),
			RestoreIncludeArgs("/repo", "abc123", "/p", "/", Mode{Encrypted: true}),
		} {
			for _, a := range got {
				if a == "--no-lock" {
					t.Fatalf("a default (locking) mode must not add --no-lock, got %v", got)
				}
			}
		}
	})
}

func TestForgetPolicyArgs(t *testing.T) {
	t.Run("legacy repo-wide pass: paths grouping, emits only set dimensions + prune", func(t *testing.T) {
		got := ForgetPolicyArgs("/repo",
			RetentionPolicy{KeepLast: 5, KeepMonthly: 6}, Mode{Encrypted: true}, nil, true)
		want := []string{"-r", "/repo", "--retry-lock", "5m", "forget", "--group-by", "paths", "--keep-last", "5", "--keep-monthly", "6",
			"--keep-tag", "imported", "--keep-tag", "bv:direct", "--prune"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v want %v", got, want)
		}
	})
	t.Run("unencrypted adds insecure flag, full policy", func(t *testing.T) {
		got := ForgetPolicyArgs("/repo",
			RetentionPolicy{KeepLast: 3, KeepDaily: 7, KeepWeekly: 4, KeepMonthly: 12},
			Mode{Encrypted: false}, nil, true)
		want := []string{"-r", "/repo", "--retry-lock", "5m", "forget", "--insecure-no-password", "--group-by", "paths",
			"--keep-last", "3", "--keep-daily", "7", "--keep-weekly", "4", "--keep-monthly", "12", "--keep-tag", "imported", "--keep-tag", "bv:direct", "--prune"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v want %v", got, want)
		}
	})
	// A tag scopes the policy to one item's snapshots and disables grouping, so
	// snapshots whose path set changed cannot freeze in a paths-group that never
	// receives new ones (#91).
	t.Run("tag-scoped: --tag + ungrouped, with prune", func(t *testing.T) {
		got := ForgetPolicyArgs("/repo",
			RetentionPolicy{KeepLast: 5}, Mode{Encrypted: true}, []string{"container:plex"}, true)
		want := []string{"-r", "/repo", "--retry-lock", "5m", "forget", "--tag", "container:plex", "--group-by", "",
			"--keep-last", "5", "--keep-tag", "imported", "--keep-tag", "bv:direct", "--prune"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v want %v", got, want)
		}
	})
	t.Run("tag-scoped batch pass: no prune flag, JSON to count what it removed", func(t *testing.T) {
		got := ForgetPolicyArgs("/repo",
			RetentionPolicy{KeepDaily: 7}, Mode{Encrypted: true}, []string{"vm:win11"}, false)
		want := []string{"-r", "/repo", "--retry-lock", "5m", "forget", "--tag", "vm:win11", "--group-by", "",
			"--keep-daily", "7", "--keep-tag", "imported", "--keep-tag", "bv:direct", "--json"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v want %v", got, want)
		}
	})
	t.Run("a direct repository's own rules age its direct snapshots", func(t *testing.T) {
		got := ForgetPolicyArgs("/repo",
			RetentionPolicy{KeepLast: 3, Direct: true}, Mode{Encrypted: true}, []string{"vm:win11"}, true)
		want := []string{"-r", "/repo", "--retry-lock", "5m", "forget", "--tag", "vm:win11", "--group-by", "",
			"--keep-last", "3", "--keep-tag", "imported", "--prune"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v want %v", got, want)
		}
	})
}

// TestForgetPolicyArgsSeveralTagsAreOneGroup: a renamed container's old and new
// tags go in as separate --tag flags, which restic matches as alternatives, not
// as one comma-joined value that no snapshot would satisfy.
func TestForgetPolicyArgsSeveralTagsAreOneGroup(t *testing.T) {
	args := ForgetPolicyArgs("/repo", RetentionPolicy{KeepLast: 3},
		Mode{Encrypted: true}, []string{"container:radarr", "container:radarr-movies"}, false)
	joined := strings.Join(args, " ")
	if !strings.Contains(joined, "--tag container:radarr ") || !strings.Contains(joined, "--tag container:radarr-movies") {
		t.Fatalf("both tags must be passed: %v", args)
	}
	if strings.Count(joined, "--group-by") != 1 || !strings.Contains(joined, `--group-by  `) && !strings.Contains(joined, "--group-by \"\"") {
		t.Fatalf("the two tags must form one group: %v", args)
	}
}

// TestForgetPreviewArgs pins the read-only twin of ForgetPolicyArgs: same
// selection and same keep dimensions, but it answers "what WOULD retention
// remove" without touching the repository.
//
// The two flags that matter are --dry-run and --no-lock, and they are only
// correct TOGETHER. In restic 0.17.3 cmd_forget.go the repository is opened
// with openWithExclusiveLock(ctx, gopts, opts.DryRun && gopts.NoLock): with
// --dry-run alone restic still takes the EXCLUSIVE lock, so a "preview" would
// block a running backup (or be blocked by it) and would write lock files into
// a remote repository just to answer a question. --no-lock alone is refused
// outright with "--no-lock is only applicable in combination with --dry-run
// for forget command". Hence: both, always.
func TestForgetPreviewArgs(t *testing.T) {
	t.Run("tag-scoped: --tag + ungrouped, mirroring the real per-identity pass", func(t *testing.T) {
		got := ForgetPreviewArgs("/repo",
			RetentionPolicy{KeepLast: 5}, Mode{Encrypted: true}, "container:plex")
		want := []string{"-r", "/repo", "forget", "--dry-run", "--no-lock", "--json",
			"--tag", "container:plex", "--group-by", "", "--keep-last", "5", "--keep-tag", "imported", "--keep-tag", DirectTag}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v want %v", got, want)
		}
	})
	t.Run("legacy repo-wide pass: paths grouping, only set dimensions", func(t *testing.T) {
		got := ForgetPreviewArgs("/repo",
			RetentionPolicy{KeepLast: 5, KeepMonthly: 6}, Mode{Encrypted: true}, "")
		want := []string{"-r", "/repo", "forget", "--dry-run", "--no-lock", "--json",
			"--group-by", "paths", "--keep-last", "5", "--keep-monthly", "6", "--keep-tag", "imported", "--keep-tag", DirectTag}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v want %v", got, want)
		}
	})
	t.Run("unencrypted adds insecure flag, full policy", func(t *testing.T) {
		got := ForgetPreviewArgs("/repo",
			RetentionPolicy{KeepLast: 3, KeepDaily: 7, KeepWeekly: 4, KeepMonthly: 12},
			Mode{Encrypted: false}, "vm:win11")
		want := []string{"-r", "/repo", "forget", "--insecure-no-password", "--dry-run", "--no-lock", "--json",
			"--tag", "vm:win11", "--group-by", "",
			"--keep-last", "3", "--keep-daily", "7", "--keep-weekly", "4", "--keep-monthly", "12",
			"--keep-tag", "imported", "--keep-tag", DirectTag}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v want %v", got, want)
		}
	})
	// The negative half is the important one: --prune would turn a cheap
	// question into a full index read over the network, and --retry-lock is
	// meaningless once nothing is locked.
	t.Run("never prunes, never waits for a lock, always both dry-run and no-lock", func(t *testing.T) {
		got := ForgetPreviewArgs("/repo", RetentionPolicy{KeepLast: 1}, Mode{Encrypted: true}, "flash")
		var dryRun, noLock bool
		for _, a := range got {
			switch a {
			case "--prune":
				t.Fatalf("a preview must never prune, got %v", got)
			case "--retry-lock":
				t.Fatalf("a preview takes no lock, so it must not wait for one, got %v", got)
			case "--dry-run":
				dryRun = true
			case "--no-lock":
				noLock = true
			}
		}
		if !dryRun || !noLock {
			t.Fatalf("restic 0.17.3 locks exclusively unless --dry-run AND --no-lock are both present, got %v", got)
		}
	})
}

// TestForgetArgs pins that ForgetArgs (forgetting specific snapshot IDs, as
// opposed to the keep-policy sweep in ForgetPolicyArgs) also carries
// --retry-lock so a transient cross-process/cross-domain lock on the repo is
// waited out instead of failing immediately (#94/#96).
func TestForgetArgs(t *testing.T) {
	t.Run("encrypted, no prune", func(t *testing.T) {
		got := ForgetArgs("/repo", []string{"abc123", "def456"}, false, Mode{Encrypted: true})
		want := []string{"-r", "/repo", "--retry-lock", "5m", "forget", "--", "abc123", "def456"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v want %v", got, want)
		}
	})
	t.Run("unencrypted with prune", func(t *testing.T) {
		got := ForgetArgs("/repo", []string{"abc123"}, true, Mode{Encrypted: false})
		want := []string{"-r", "/repo", "--retry-lock", "5m", "forget", "--insecure-no-password", "--prune", "--", "abc123"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v want %v", got, want)
		}
	})
}

// TestPruneArgs pins that PruneArgs carries --retry-lock so a transient
// cross-process/cross-domain lock on the repo is waited out instead of
// failing immediately (#94/#96).
func TestPruneArgs(t *testing.T) {
	t.Run("encrypted", func(t *testing.T) {
		got := PruneArgs("/repo", Mode{Encrypted: true})
		want := []string{"-r", "/repo", "--retry-lock", "5m", "prune"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v want %v", got, want)
		}
	})
	t.Run("unencrypted", func(t *testing.T) {
		got := PruneArgs("/repo", Mode{Encrypted: false})
		want := []string{"-r", "/repo", "--retry-lock", "5m", "prune", "--insecure-no-password"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v want %v", got, want)
		}
	})
}

func TestCheckArgs(t *testing.T) {
	if got, want := CheckArgs("/repo", Mode{Encrypted: true}), []string{"-r", "/repo", "--retry-lock", "5m", "check"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
	if got, want := CheckArgs("/repo", Mode{Encrypted: false}), []string{"-r", "/repo", "--retry-lock", "5m", "check", "--insecure-no-password"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
	// Receiver read-only check (#61 discipline): NoLock swaps --retry-lock for
	// --no-lock so the integrity check never writes a lock into the received
	// (append-only / immutable) repo.
	t.Run("no-lock swaps out retry-lock", func(t *testing.T) {
		got := CheckArgs("/repo", Mode{Encrypted: true, NoLock: true})
		want := []string{"-r", "/repo", "--no-lock", "check"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v want %v", got, want)
		}
		if argsContain(got, "--retry-lock") {
			t.Fatalf("a NoLock check must not add --retry-lock, got %v", got)
		}
	})
}

func TestCheckDataArgs(t *testing.T) {
	t.Run("encrypted builds read-data-subset", func(t *testing.T) {
		got := CheckDataArgs("/repo", Sample{Percent: 5}, Mode{Encrypted: true})
		want := []string{"-r", "/repo", "--retry-lock", "5m", "check", "--read-data-subset=5%"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v want %v", got, want)
		}
	})
	t.Run("unencrypted adds insecure flag", func(t *testing.T) {
		got := CheckDataArgs("/repo", Sample{Percent: 10}, Mode{Encrypted: false})
		want := []string{"-r", "/repo", "--retry-lock", "5m", "check", "--read-data-subset=10%", "--insecure-no-password"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v want %v", got, want)
		}
	})
	t.Run("a turn names its part", func(t *testing.T) {
		got := CheckDataArgs("/repo", Sample{Percent: 5, Part: 3}, Mode{Encrypted: true})
		want := []string{"-r", "/repo", "--retry-lock", "5m", "check", "--read-data-subset=3/20"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v want %v", got, want)
		}
	})
	t.Run("percent clamps below 1 up to 1", func(t *testing.T) {
		got := CheckDataArgs("/repo", Sample{Percent: 0}, Mode{Encrypted: true})
		want := []string{"-r", "/repo", "--retry-lock", "5m", "check", "--read-data-subset=1%"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v want %v", got, want)
		}
	})
	t.Run("percent clamps above 100 down to 100", func(t *testing.T) {
		got := CheckDataArgs("/repo", Sample{Percent: 250}, Mode{Encrypted: true})
		want := []string{"-r", "/repo", "--retry-lock", "5m", "check", "--read-data-subset=100%"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v want %v", got, want)
		}
	})
	// Receiver read-only deep check (#61 discipline): NoLock swaps --retry-lock
	// for --no-lock so the deep check never writes a lock into the received repo.
	t.Run("no-lock swaps out retry-lock", func(t *testing.T) {
		got := CheckDataArgs("/repo", Sample{Percent: 5}, Mode{Encrypted: true, NoLock: true})
		want := []string{"-r", "/repo", "--no-lock", "check", "--read-data-subset=5%"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v want %v", got, want)
		}
		if argsContain(got, "--retry-lock") {
			t.Fatalf("a NoLock deep check must not add --retry-lock, got %v", got)
		}
	})
}

func TestIsRemoteRepo(t *testing.T) {
	remote := []string{"rclone:b2:my-bucket/path", "s3:s3.amazonaws.com/bucket", "sftp:user@host:/srv", "b2:bucket", "rest:https://host/"}
	for _, r := range remote {
		if !IsRemoteRepo(r) {
			t.Errorf("expected %q to be remote", r)
		}
	}
	local := []string{"user/bombvault/container", "/host/user/x", "backups/flash", ""}
	for _, l := range local {
		if IsRemoteRepo(l) {
			t.Errorf("expected %q to be local", l)
		}
	}
}

func TestLooksLikeUnprefixedRemote(t *testing.T) {
	// A scheme-like "word:" prefix that is NOT a recognized remote — the common
	// mistake of omitting the rclone: prefix.
	unprefixed := []string{"BackBlaze:BombVault-test", "MyRemote:bucket", "gdrive:folder/sub"}
	for _, u := range unprefixed {
		if !LooksLikeUnprefixedRemote(u) {
			t.Errorf("expected %q to look like an unprefixed remote", u)
		}
	}
	// Recognized remotes must NOT be flagged (they carry a valid prefix)...
	// ...nor must plain local paths (no scheme).
	ok := []string{
		"rclone:BackBlaze:BombVault-test", "s3:s3.amazonaws.com/bucket", "b2:bucket", "sftp:user@host:/srv",
		"user/bombvault/container", "/host/user/x", "backups/flash", "",
	}
	for _, o := range ok {
		if LooksLikeUnprefixedRemote(o) {
			t.Errorf("expected %q NOT to be flagged as an unprefixed remote", o)
		}
	}
}

func TestRetentionPolicyAny(t *testing.T) {
	if (RetentionPolicy{}).Any() {
		t.Fatal("empty policy must be inert")
	}
	if !(RetentionPolicy{KeepWeekly: 1}).Any() {
		t.Fatal("a set dimension must make the policy active")
	}
	if !(RetentionPolicy{KeepYearly: 3}).Any() {
		t.Fatal("a yearly rule alone must make the policy active")
	}
}

func TestForgetPolicyArgsKeepsYearlyAfterMonthly(t *testing.T) {
	got := ForgetPolicyArgs("/repo",
		RetentionPolicy{KeepLast: 2, KeepMonthly: 12, KeepYearly: 5}, Mode{Encrypted: true}, []string{"vm:win11"}, false)
	want := []string{"-r", "/repo", "--retry-lock", "5m", "forget", "--tag", "vm:win11", "--group-by", "",
		"--keep-last", "2", "--keep-monthly", "12", "--keep-yearly", "5", "--keep-tag", "imported", "--keep-tag", DirectTag, "--json"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
	preview := ForgetPreviewArgs("/repo", RetentionPolicy{KeepYearly: 1}, Mode{Encrypted: true}, "flash")
	if !slices.Contains(preview, "--keep-yearly") {
		t.Fatalf("the preview must ask the same yearly question, got %v", preview)
	}
}

func TestBackupArgs(t *testing.T) {
	got := BackupArgs("/repo", []string{"-weird", "/p"}, []string{"container:plex"}, Mode{Encrypted: true})
	want := []string{"-r", "/repo", "--retry-lock", "5m", "backup", "--json", "--host", "bombvault", "--tag", "container:plex", "--", "-weird", "/p"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestEveryBackupCarriesTheHostOfItsMode(t *testing.T) {
	m := Mode{Host: "bv-0123456789ab"}
	for name, args := range map[string][]string{
		"paths":   BackupArgs("/repo", []string{"/src"}, []string{"t"}, m),
		"dir":     BackupDirArgs("/repo", []string{"t"}, m),
		"blocks":  BackupDirFromArgs("/repo", "", []string{"t"}, m),
		"stdin":   BackupStdinArgs("/repo", "/disk", []string{"t"}, m),
		"command": BackupCommandArgs("/repo", "/dump.sql", []string{"t"}, m, []string{"pg_dumpall"}),
	} {
		i := slices.Index(args, "--host")
		if i < 0 || args[i+1] != "bv-0123456789ab" || slices.Contains(args, LegacyHost) {
			t.Errorf("%s: %v does not carry the mode's host alone", name, args)
		}
	}
}

func TestBackupArgsUnencrypted(t *testing.T) {
	got := BackupArgs("/repo", []string{"/src"}, []string{"t"}, Mode{Encrypted: false})
	want := []string{"-r", "/repo", "--retry-lock", "5m", "backup", "--insecure-no-password", "--json", "--host", "bombvault", "--tag", "t", "--", "/src"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestBackupArgsExcludes(t *testing.T) {
	// The flash backup passes ".git" so it is dropped by restic --exclude, placed
	// after the --tag flags and before the -- path separator (#31).
	got := BackupArgs("/repo", []string{"/host/boot"}, []string{"flash"}, Mode{Encrypted: true}, ".git")
	want := []string{"-r", "/repo", "--retry-lock", "5m", "backup", "--json", "--host", "bombvault", "--tag", "flash", "--exclude", ".git", "--", "/host/boot"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestBackupArgsContainerExcludes(t *testing.T) {
	// A container backup carries the RESOLVED per-container exclude list (the
	// exclusion assistant / excludes editor output): anchored host-mount paths
	// and bare names alike each become their own --exclude flag, in order,
	// between the --tag flags and the -- path separator.
	got := BackupArgs("/repo", []string{"/host/user/user/appdata/plex"}, []string{"container:plex"}, Mode{Encrypted: true},
		"/host/user/user/appdata/plex/Cache", "logs")
	want := []string{"-r", "/repo", "--retry-lock", "5m", "backup", "--json", "--host", "bombvault", "--tag", "container:plex",
		"--exclude", "/host/user/user/appdata/plex/Cache", "--exclude", "logs", "--", "/host/user/user/appdata/plex"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

// TestBackupArgsLimits pins the flag shape a remote PRIMARY backup carries when
// Mode.Limits is set (a domain whose backup path is itself a restic remote —
// s3:/rest:/sftp:/… — with bandwidth limits configured via the primary-remote
// safety settings, internal/api's primaryRemoteTarget). The global
// --limit-upload/--limit-download flags land in the SAME slot CopyArgs already
// uses (right after --retry-lock, before the subcommand — restic requires
// global flags before the verb), so the two builders share flag placement.
func TestBackupArgsLimits(t *testing.T) {
	t.Run("both limits set prepend global flags before the subcommand", func(t *testing.T) {
		got := BackupArgs("s3:bucket/repo", []string{"/src"}, []string{"container:plex"}, Mode{Encrypted: true, Limits: Limits{UploadKBps: 1024, DownloadKBps: 512}})
		want := []string{"-r", "s3:bucket/repo", "--retry-lock", "5m", "--limit-upload", "1024", "--limit-download", "512",
			"backup", "--json", "--host", "bombvault", "--tag", "container:plex", "--", "/src"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v want %v", got, want)
		}
	})
	t.Run("zero Limits (local primary, or a remote primary with no limits configured) omits the flags — byte-identical to before Limits existed", func(t *testing.T) {
		got := BackupArgs("/repo", []string{"/src"}, []string{"container:plex"}, Mode{Encrypted: true})
		want := []string{"-r", "/repo", "--retry-lock", "5m", "backup", "--json", "--host", "bombvault", "--tag", "container:plex", "--", "/src"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v want %v", got, want)
		}
	})
	t.Run("upload only", func(t *testing.T) {
		got := BackupArgs("s3:bucket/repo", []string{"/src"}, []string{"flash"}, Mode{Encrypted: true, Limits: Limits{UploadKBps: 2048}})
		want := []string{"-r", "s3:bucket/repo", "--retry-lock", "5m", "--limit-upload", "2048",
			"backup", "--json", "--host", "bombvault", "--tag", "flash", "--", "/src"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v want %v", got, want)
		}
	})
}

// TestBackupStdinArgsLimits mirrors TestBackupArgsLimits for the stdin-backup
// builder (the zvol VM-disk path), so a remote primary's bandwidth limits apply
// there too — a VM domain backed up to a remote primary is not exempt.
func TestBackupStdinArgsLimits(t *testing.T) {
	got := BackupStdinArgs("rest:http://host:8000/repo", "/vm-disks/tank/vm-disk1@snap", []string{"vm:truenasvm"}, Mode{Encrypted: true, Limits: Limits{UploadKBps: 500, DownloadKBps: 500}})
	want := []string{"-r", "rest:http://host:8000/repo", "--retry-lock", "5m", "--limit-upload", "500", "--limit-download", "500",
		"backup", "--json", "--host", "bombvault", "--tag", "vm:truenasvm",
		"--stdin", "--stdin-filename", "/vm-disks/tank/vm-disk1@snap"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

// TestBackupArgsSameBasenamePositionals pins the multi-source case where two
// positional sources share their basename leaf (/a/end and /b/end): both are
// passed through after -- verbatim and in order — no dedupe, no rewrite —
// because restic records snapshot Paths from the positionals as given
// (absolute-path preservation is contract-proven against the real binary in
// restic_positionals_contract_test.go). RESTORE-01's longest-prefix mapping
// against snapshot Paths relies on those two sources staying distinct.
func TestBackupArgsSameBasenamePositionals(t *testing.T) {
	got := BackupArgs("/repo", []string{"/a/end", "/b/end"}, []string{"container:plex"}, Mode{Encrypted: true})
	want := []string{"-r", "/repo", "--retry-lock", "5m", "backup", "--json", "--host", "bombvault", "--tag", "container:plex", "--", "/a/end", "/b/end"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

// TestBackupArgsExcludeCaches pins the CACHEDIR.TAG toggle's argv shape (RESTIC-01,
// D-06): when the item-level union of a container's per-root exclude-caches
// toggles is true, BackupArgs emits the constant --exclude-caches flag exactly
// between the --tag loop and the --exclude loop — a backup-subcommand flag,
// always after the verb and before the -- separator, never in the global-flag
// slot (Pitfall 4, Phase 3 research). No user-controlled string reaches argv
// through this feature: only the boolean union emits the bare constant flag.
func TestBackupArgsExcludeCaches(t *testing.T) {
	t.Run("union true emits the flag between tags and excludes", func(t *testing.T) {
		got := BackupArgs("/repo", []string{"/host/user/user/appdata/plex"}, []string{"container:plex"}, Mode{Encrypted: true, ExcludeCaches: true},
			"/host/user/user/appdata/plex/Cache", "logs")
		want := []string{"-r", "/repo", "--retry-lock", "5m", "backup", "--json", "--host", "bombvault", "--tag", "container:plex",
			"--exclude-caches", "--exclude", "/host/user/user/appdata/plex/Cache", "--exclude", "logs", "--", "/host/user/user/appdata/plex"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v want %v", got, want)
		}
	})
	t.Run("zero value omits the flag — byte-identical to before ExcludeCaches existed", func(t *testing.T) {
		got := BackupArgs("/repo", []string{"/host/user/user/appdata/plex"}, []string{"container:plex"}, Mode{Encrypted: true},
			"/host/user/user/appdata/plex/Cache", "logs")
		want := []string{"-r", "/repo", "--retry-lock", "5m", "backup", "--json", "--host", "bombvault", "--tag", "container:plex",
			"--exclude", "/host/user/user/appdata/plex/Cache", "--exclude", "logs", "--", "/host/user/user/appdata/plex"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v want %v", got, want)
		}
	})
	t.Run("Limits set but ExcludeCaches false still omits the flag", func(t *testing.T) {
		got := BackupArgs("s3:bucket/repo", []string{"/src"}, []string{"container:plex"}, Mode{Encrypted: true, Limits: Limits{UploadKBps: 1024}})
		want := []string{"-r", "s3:bucket/repo", "--retry-lock", "5m", "--limit-upload", "1024",
			"backup", "--json", "--host", "bombvault", "--tag", "container:plex", "--", "/src"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v want %v", got, want)
		}
	})
}

func TestBackupArgsIgnoreInodeOnlyWhenAsked(t *testing.T) {
	got := BackupArgs("/repo", []string{"/src"}, []string{"container:plex"}, Mode{Encrypted: true, IgnoreInode: true}, "logs")
	want := []string{"-r", "/repo", "--retry-lock", "5m", "backup", "--json", "--host", "bombvault", "--tag", "container:plex",
		"--ignore-inode", "--exclude", "logs", "--", "/src"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
	if got := BackupArgs("/repo", []string{"/src"}, nil, Mode{Encrypted: true}); slices.Contains(got, "--ignore-inode") {
		t.Fatalf("an ordinary backup carries --ignore-inode: %v", got)
	}
}

func TestBackupArgsSkipFilesAboveTheSizeLimit(t *testing.T) {
	m := Mode{Encrypted: true, ExcludeCaches: true, ExcludeLargerThan: 300 << 20}
	got := BackupArgs("/repo", []string{"/src"}, []string{"fileset:Fotos"}, m, "*.tmp")
	want := []string{"-r", "/repo", "--retry-lock", "5m", "backup", "--json", "--host", "bombvault", "--tag", "fileset:Fotos",
		"--exclude-caches", "--exclude-larger-than", "314572800", "--exclude", "*.tmp", "--", "/src"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
	if got := BackupDirArgs("/repo", []string{"fileset:Fotos"}, Mode{Encrypted: true}); slices.Contains(got, "--exclude-larger-than") {
		t.Fatalf("a set without a limit carries --exclude-larger-than: %v", got)
	}
}

// TestBackupArgsHasNoGroupBy pins that the path-based backup builder leaves
// grouping at restic's default. Every container, VM, flash, config and folder
// snapshot is grouped by host and paths; a --group-by host,tags here would put
// snapshots of different sources into one retention group.
func TestBackupArgsHasNoGroupBy(t *testing.T) {
	for _, got := range [][]string{
		BackupArgs("/repo", []string{"/src"}, []string{"container:plex"}, Mode{Encrypted: true}),
		BackupArgs("/repo", []string{"/src"}, nil, Mode{Encrypted: false}, "logs"),
		BackupArgs("s3:bucket/repo", []string{"/a", "/b"}, []string{"flash"},
			Mode{Encrypted: true, ExcludeCaches: true, Limits: Limits{UploadKBps: 512}}),
	} {
		for _, a := range got {
			if a == "--group-by" {
				t.Fatalf("BackupArgs must not group by tags, got %v", got)
			}
		}
	}
}

// TestBackupDirArgs pins the argv of a backup taken inside a directory on the
// positional ".". The --group-by flag is what makes restic find the previous
// snapshot of the same dataset although the absolute working directory carries
// a different snapshot name every run.
func TestBackupDirArgs(t *testing.T) {
	t.Run("encrypted", func(t *testing.T) {
		got := BackupDirArgs("/repo", []string{"zfs:cache/appdata"}, Mode{Encrypted: true})
		want := []string{"-r", "/repo", "--retry-lock", "5m", "backup", "--json", "--host", "bombvault",
			"--group-by", "host,tags", "--tag", "zfs:cache/appdata", "--", "."}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v want %v", got, want)
		}
	})
	t.Run("unencrypted with excludes", func(t *testing.T) {
		got := BackupDirArgs("/repo", []string{"zfs:cache/appdata/plex"}, Mode{Encrypted: false},
			"/mnt/cache/appdata/plex/.zfs/snapshot/bombvault-20260923T010000/Library/Cache", "*.tmp")
		want := []string{"-r", "/repo", "--retry-lock", "5m", "backup", "--insecure-no-password", "--json",
			"--host", "bombvault", "--group-by", "host,tags", "--tag", "zfs:cache/appdata/plex",
			"--exclude", "/mnt/cache/appdata/plex/.zfs/snapshot/bombvault-20260923T010000/Library/Cache",
			"--exclude", "*.tmp", "--", "."}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v want %v", got, want)
		}
	})
	t.Run("limits and exclude-caches keep the slots they have in BackupArgs", func(t *testing.T) {
		got := BackupDirArgs("s3:bucket/repo", []string{"zfs:tank/data"},
			Mode{Encrypted: true, ExcludeCaches: true, Limits: Limits{UploadKBps: 1024, DownloadKBps: 512}}, "logs")
		want := []string{"-r", "s3:bucket/repo", "--retry-lock", "5m", "--limit-upload", "1024", "--limit-download", "512",
			"backup", "--json", "--host", "bombvault", "--group-by", "host,tags", "--tag", "zfs:tank/data",
			"--exclude-caches", "--exclude", "logs", "--", "."}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v want %v", got, want)
		}
	})
}

// TestRestoreAllArgs pins the argv for restoring a whole snapshot into a target
// directory, the shape the ZFS domain needs because its snapshot tree root is
// the dataset root.
func TestRestoreAllArgs(t *testing.T) {
	t.Run("encrypted", func(t *testing.T) {
		got := RestoreAllArgs("/repo", "abc123", "/mnt/cache/appdata", Mode{Encrypted: true})
		want := []string{"-r", "/repo", "restore", "--sparse", "--json", "--target", "/mnt/cache/appdata", "--", "abc123"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v want %v", got, want)
		}
	})
	t.Run("unencrypted", func(t *testing.T) {
		got := RestoreAllArgs("/repo", "abc123", "/restore", Mode{Encrypted: false})
		want := []string{"-r", "/repo", "restore", "--sparse", "--insecure-no-password", "--json", "--target", "/restore", "--", "abc123"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v want %v", got, want)
		}
	})
	t.Run("a foreign source repository is only read", func(t *testing.T) {
		got := RestoreAllArgs("/repo", "abc123", "/restore", Mode{Encrypted: true, NoLock: true})
		want := []string{"-r", "/repo", "restore", "--sparse", "--no-lock", "--json", "--target", "/restore", "--", "abc123"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v want %v", got, want)
		}
	})
	t.Run("excluded paths", func(t *testing.T) {
		got := RestoreAllArgs("/repo", "abc123", "/mnt/cache/appdata", Mode{Encrypted: true}, "/plex", "/db")
		want := []string{"-r", "/repo", "restore", "--sparse", "--json", "--target", "/mnt/cache/appdata",
			"--exclude", "/plex", "--exclude", "/db", "--", "abc123"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v want %v", got, want)
		}
	})
}

func TestDumpZipArgsEncrypted(t *testing.T) {
	got := DumpZipArgs("/repo", "abc123", "/host/boot", Mode{Encrypted: true})
	want := []string{"-r", "/repo", "dump", "-a", "zip", "--", "abc123:/host/boot", "/"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestDumpTarArgsDifferFromTheZipInTheFormatAlone(t *testing.T) {
	got := DumpTarArgs("/repo", "abc123", "/host/user", Mode{Encrypted: true})
	want := []string{"-r", "/repo", "dump", "-a", "tar", "--", "abc123:/host/user", "/"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestDumpZipArgsNoPassword(t *testing.T) {
	got := DumpZipArgs("/repo", "abc123", "/host/boot", Mode{Encrypted: false})
	want := []string{"-r", "/repo", "dump", "-a", "zip", "--insecure-no-password", "--", "abc123:/host/boot", "/"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

// TestBackupStdinArgs pins the flag shape for Task 10's zvol-aware VM disk
// backup path (v8.0.0 TrueNAS platform expansion): a `zfs send` stream piped
// into `restic backup --stdin` instead of a local file path. Mirrors
// BackupArgs' flag ordering (repo, storage-class, retry-lock, backup,
// insecure, --json, --host, --tag per tag) — the only structural difference
// is --stdin/--stdin-filename replacing the "-- <paths>" positional.
func TestBackupStdinArgs(t *testing.T) {
	got := BackupStdinArgs("/repo", "/vm-disks/tank/vm-disk1@bombvault-snap", []string{"vm:truenasvm"}, Mode{Encrypted: true})
	want := []string{"-r", "/repo", "--retry-lock", "5m", "backup", "--json", "--host", "bombvault", "--tag", "vm:truenasvm",
		"--stdin", "--stdin-filename", "/vm-disks/tank/vm-disk1@bombvault-snap"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestBackupStdinArgsUnencrypted(t *testing.T) {
	got := BackupStdinArgs("/repo", "/vm-disks/tank/vm-disk1@snap", []string{"t"}, Mode{Encrypted: false})
	want := []string{"-r", "/repo", "--retry-lock", "5m", "backup", "--insecure-no-password", "--json", "--host", "bombvault", "--tag", "t",
		"--stdin", "--stdin-filename", "/vm-disks/tank/vm-disk1@snap"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

// TestBackupCommandArgs pins the argv of a database dump: restic runs the
// helper itself (`--stdin-from-command`) so a command that exits non-zero
// leaves no snapshot behind. The command follows the separator, and the
// builder keeps BackupArgs' flag ordering so a remote primary's limits and
// storage class still apply.
func TestBackupCommandArgs(t *testing.T) {
	command := []string{"/usr/local/bin/bombvault", "dbdump-stream", "--container", "pg", "--engine", "postgres", "--max-seconds", "21600"}

	t.Run("encrypted", func(t *testing.T) {
		got := BackupCommandArgs("/repo", "/dbdump/pg.sql", []string{"dbdump:pg", "p1"}, Mode{Encrypted: true}, command)
		want := []string{"-r", "/repo", "--retry-lock", "5m", "backup", "--json", "--host", "bombvault",
			"--tag", "dbdump:pg", "--tag", "p1", "--stdin-filename", "/dbdump/pg.sql", "--stdin-from-command", "--",
			"/usr/local/bin/bombvault", "dbdump-stream", "--container", "pg", "--engine", "postgres", "--max-seconds", "21600"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v want %v", got, want)
		}
	})
	t.Run("unencrypted names the insecure flag right after the verb", func(t *testing.T) {
		got := BackupCommandArgs("/repo", "/dbdump/pg.sql", []string{"dbdump:pg"}, Mode{Encrypted: false}, command)
		want := []string{"-r", "/repo", "--retry-lock", "5m", "backup", "--insecure-no-password", "--json", "--host", "bombvault",
			"--tag", "dbdump:pg", "--stdin-filename", "/dbdump/pg.sql", "--stdin-from-command", "--",
			"/usr/local/bin/bombvault", "dbdump-stream", "--container", "pg", "--engine", "postgres", "--max-seconds", "21600"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v want %v", got, want)
		}
	})
	t.Run("limits keep the global slot", func(t *testing.T) {
		got := BackupCommandArgs("rest:http://host:8000/repo", "/dbdump/pg.sql", nil,
			Mode{Encrypted: true, Limits: Limits{UploadKBps: 500, DownloadKBps: 250}}, command)
		want := []string{"-r", "rest:http://host:8000/repo", "--retry-lock", "5m", "--limit-upload", "500", "--limit-download", "250",
			"backup", "--json", "--host", "bombvault", "--stdin-filename", "/dbdump/pg.sql", "--stdin-from-command", "--",
			"/usr/local/bin/bombvault", "dbdump-stream", "--container", "pg", "--engine", "postgres", "--max-seconds", "21600"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v want %v", got, want)
		}
	})
	t.Run("a dump walks no filesystem, so it never excludes caches", func(t *testing.T) {
		got := BackupCommandArgs("/repo", "/dbdump/pg.sql", nil, Mode{Encrypted: true, ExcludeCaches: true}, command)
		if argsContain(got, "--exclude-caches") {
			t.Fatalf("got %v, want no --exclude-caches", got)
		}
	})
}

// TestDumpRawArgs pins the restore-side counterpart of BackupStdinArgs: no
// -a/--archive flag (unlike DumpZipArgs), which streams a single matched
// file's raw bytes unmodified — the exact bytes BackupStdin wrote — verified
// against a real restic binary in TestBackupStdinRoundtrip.
func TestDumpRawArgs(t *testing.T) {
	got := DumpRawArgs("/repo", "abc123", "/vm-disks/tank/vm-disk1@snap", Mode{Encrypted: true})
	want := []string{"-r", "/repo", "--retry-lock", "5m", "dump", "--", "abc123", "/vm-disks/tank/vm-disk1@snap"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestDumpRawArgsUnencrypted(t *testing.T) {
	got := DumpRawArgs("/repo", "abc123", "/vm-disks/tank/vm-disk1@snap", Mode{Encrypted: false})
	want := []string{"-r", "/repo", "--retry-lock", "5m", "dump", "--insecure-no-password", "--", "abc123", "/vm-disks/tank/vm-disk1@snap"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestDumpRawArgsWithoutALock(t *testing.T) {
	got := DumpRawArgs("/repo", "abc123", "/data/big.img", Mode{Encrypted: true, NoLock: true})
	want := []string{"-r", "/repo", "dump", "--no-lock", "--", "abc123", "/data/big.img"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestCopyArgsEncrypted(t *testing.T) {
	got := CopyArgs("/dest", "/src", nil, Limits{}, Mode{Encrypted: true})
	want := []string{"-r", "/dest", "--retry-lock", "5m", "copy", "--from-repo", "/src"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestCopyArgsNoPasswordWithIDs(t *testing.T) {
	got := CopyArgs("/dest", "/src", []string{"abc123"}, Limits{}, Mode{Encrypted: false})
	want := []string{"-r", "/dest", "--retry-lock", "5m", "copy", "--from-repo", "/src", "--insecure-no-password", "--from-insecure-no-password", "--", "abc123"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

// TestCopyArgsTwoEnds pins that the two ends of a copy answer separately.
//
// Before the pull, one flag decided both: every caller copied between two
// repositories of THIS instance, which share a password, so `m.Encrypted` was
// the honest answer for the source as well. A cross-instance pull is the case
// where it is not, and getting it wrong is invisible in argv review - the
// command still looks plausible, restic just refuses to open the source and
// says something that reads as "wrong key".
//
// All four combinations, because each one is a real deployment: an encrypted
// box pulling from an encrypted one, from a plain one, and both mirrors of
// that.
func TestCopyArgsTwoEnds(t *testing.T) {
	cases := []struct {
		name string
		mode Mode
		want []string
	}{
		{
			name: "encrypted into encrypted names neither flag",
			mode: Mode{Encrypted: true, From: &From{Encrypted: true}},
			want: []string{"-r", "/dest", "--retry-lock", "5m", "copy", "--from-repo", "/src"},
		},
		{
			name: "plain source into encrypted destination names only the source",
			mode: Mode{Encrypted: true, From: &From{Encrypted: false}},
			want: []string{"-r", "/dest", "--retry-lock", "5m", "copy", "--from-repo", "/src", "--from-insecure-no-password"},
		},
		{
			name: "encrypted source into plain destination names only the destination",
			mode: Mode{Encrypted: false, From: &From{Encrypted: true}},
			want: []string{"-r", "/dest", "--retry-lock", "5m", "copy", "--from-repo", "/src", "--insecure-no-password"},
		},
		{
			name: "no source side falls back to the destination, byte for byte as before",
			mode: Mode{Encrypted: false},
			want: []string{"-r", "/dest", "--retry-lock", "5m", "copy", "--from-repo", "/src", "--insecure-no-password", "--from-insecure-no-password"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := CopyArgs("/dest", "/src", nil, Limits{}, tc.mode)
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %v want %v", got, tc.want)
			}
		})
	}
}

// TestFromSideFallback pins the fallback itself, because it is what keeps every
// caller that predates the pull unchanged. A source side that quietly stopped
// falling back would break off-site replication for every encrypted instance,
// and the argv test above cannot see it: the flags would still be right, only
// the PASSWORD would be missing.
func TestFromSideFallback(t *testing.T) {
	m := Mode{Encrypted: true, Password: "dest-secret"}
	if got := m.fromSide(); got.Password != "dest-secret" || !got.Encrypted {
		t.Fatalf("without a source side the destination's credentials must stand in, got %+v", got)
	}
	m.From = &From{Encrypted: true, Password: "source-secret"}
	if got := m.fromSide(); got.Password != "source-secret" {
		t.Fatalf("a source side must win over the destination's, got %+v", got)
	}
}

func TestCopyArgsLimits(t *testing.T) {
	t.Run("both limits set prepend global flags before the subcommand", func(t *testing.T) {
		got := CopyArgs("/dest", "/src", nil, Limits{UploadKBps: 1024, DownloadKBps: 512}, Mode{Encrypted: true})
		want := []string{"-r", "/dest", "--retry-lock", "5m", "--limit-upload", "1024", "--limit-download", "512", "copy", "--from-repo", "/src"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v want %v", got, want)
		}
	})
	t.Run("upload only", func(t *testing.T) {
		got := CopyArgs("/dest", "/src", nil, Limits{UploadKBps: 2048}, Mode{Encrypted: true})
		want := []string{"-r", "/dest", "--retry-lock", "5m", "--limit-upload", "2048", "copy", "--from-repo", "/src"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v want %v", got, want)
		}
	})
	t.Run("zero limits omit the flags", func(t *testing.T) {
		got := CopyArgs("/dest", "/src", nil, Limits{}, Mode{Encrypted: true})
		want := []string{"-r", "/dest", "--retry-lock", "5m", "copy", "--from-repo", "/src"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v want %v", got, want)
		}
	})
	t.Run("limit flags stay before the subcommand and positional ids", func(t *testing.T) {
		// --limit-upload is a GLOBAL flag: restic rejects it after the subcommand,
		// and it must never leak past -- into the snapshot-id positionals.
		got := CopyArgs("/dest", "/src", []string{"abc123"}, Limits{UploadKBps: 1024}, Mode{Encrypted: true})
		want := []string{"-r", "/dest", "--retry-lock", "5m", "--limit-upload", "1024", "copy", "--from-repo", "/src", "--", "abc123"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v want %v", got, want)
		}
	})
}

// TestCacheCleanupArgs pins the persistent-cache janitor argv: `restic cache
// --cleanup` takes NO repo flag and no mode flags — the cache command never
// opens a repository, it operates on the cache base dir restic resolves from
// RESTIC_CACHE_DIR (exported by Env) or its platform default.
func TestCacheCleanupArgs(t *testing.T) {
	got := CacheCleanupArgs()
	want := []string{"cache", "--cleanup"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

// A folder name becomes a restic --exclude pattern that matches exactly that
// folder. The bracket cases are failures seen with the real engine.
func TestEscapeGlob(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		// Plain names pass through unchanged, or every stored selection changes.
		{"/host/user/appdata/plex/Cache", "/host/user/appdata/plex/Cache"},
		// A character class that cannot match the name it came from.
		{"/media/Movies/Inception (2010) [1080p]", `/media/Movies/Inception (2010) \[1080p\]`},
		// A class that matches the siblings "Season 0" and "Season 1" instead.
		{"/media/Season [01]", `/media/Season \[01\]`},
		// An unmatched bracket makes restic refuse the whole backup run.
		{"/media/Movies [2024", `/media/Movies \[2024`},
		{"/media/star*name", `/media/star\*name`},
		{"/media/q?mark", `/media/q\?mark`},
		{`/media/back\slash`, `/media/back\\slash`},
		{"", ""},
	} {
		if got := EscapeGlob(tc.in); got != tc.want {
			t.Errorf("EscapeGlob(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestRestorePathArgs(t *testing.T) {
	t.Run("encrypted", func(t *testing.T) {
		got := RestorePathArgs("/repo", "abc123", "/host/user/user/appdata/plex", Mode{Encrypted: true})
		want := []string{"-r", "/repo", "restore", "--sparse", "--json", "--target", "/host/user/user/appdata/plex", "--", "abc123:/host/user/user/appdata/plex"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v want %v", got, want)
		}
	})
	t.Run("unencrypted", func(t *testing.T) {
		got := RestorePathArgs("/repo", "abc123", "/p", Mode{Encrypted: false})
		want := []string{"-r", "/repo", "restore", "--sparse", "--insecure-no-password", "--json", "--target", "/p", "--", "abc123:/p"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v want %v", got, want)
		}
	})
}

// TestRestoreSubtreeToArgs pins issue #62's fix: a to-folder restore roots at the
// snapshot's OWN subtree (<id>:<subtreePath>) and points --target at the chosen
// folder, so the subtree's contents land directly in the folder instead of being
// nested under the absolute /host/user/… path. It also pins that RestorePathArgs
// is exactly the target==subtree special case.
func TestRestoreSubtreeToArgs(t *testing.T) {
	t.Run("subtree rooted, target is a different folder", func(t *testing.T) {
		got := RestoreSubtreeToArgs("/repo", "abc123", "/host/user/user/appdata/plex", "/host/user/restore/plex", Mode{Encrypted: true})
		want := []string{"-r", "/repo", "restore", "--sparse", "--json", "--target", "/host/user/restore/plex", "--", "abc123:/host/user/user/appdata/plex"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v want %v", got, want)
		}
	})
	t.Run("unencrypted + no-lock", func(t *testing.T) {
		got := RestoreSubtreeToArgs("/repo", "abc123", "/p", "/t", Mode{Encrypted: false, NoLock: true})
		want := []string{"-r", "/repo", "restore", "--sparse", "--insecure-no-password", "--no-lock", "--json", "--target", "/t", "--", "abc123:/p"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v want %v", got, want)
		}
	})
	t.Run("RestorePathArgs is the target==subtree special case", func(t *testing.T) {
		got := RestorePathArgs("/repo", "abc123", "/p", Mode{Encrypted: true})
		want := RestoreSubtreeToArgs("/repo", "abc123", "/p", "/p", Mode{Encrypted: true})
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("RestorePathArgs must equal RestoreSubtreeToArgs with target==subtree; got %v want %v", got, want)
		}
	})
}

// TestRestoreSubtreeIncludeArgs pins the selective files-domain restore: it roots
// at the snapshot's OWN subtree (<id>:<subtreePath>), points --target at the chosen
// folder, and passes the selected path as an --include RELATIVE to that subtree —
// so the selection lands directly under the folder instead of being nested under
// the absolute /host/user/… path (issue #62).
func TestRestoreSubtreeIncludeArgs(t *testing.T) {
	t.Run("encrypted", func(t *testing.T) {
		got := RestoreSubtreeIncludeArgs("/repo", "abc123", "/host/user/appdata/documents", "/reports/2024.pdf", "/host/user/restore/docs", Mode{Encrypted: true})
		want := []string{"-r", "/repo", "restore", "--sparse", "--json", "--target", "/host/user/restore/docs", "--include", "/reports/2024.pdf", "--", "abc123:/host/user/appdata/documents"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v want %v", got, want)
		}
	})
	t.Run("unencrypted + no-lock", func(t *testing.T) {
		got := RestoreSubtreeIncludeArgs("/repo", "abc123", "/p", "/f", "/t", Mode{Encrypted: false, NoLock: true})
		want := []string{"-r", "/repo", "restore", "--sparse", "--insecure-no-password", "--no-lock", "--json", "--target", "/t", "--include", "/f", "--", "abc123:/p"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v want %v", got, want)
		}
	})
}

func TestSnapshotsArgs(t *testing.T) {
	t.Run("encrypted", func(t *testing.T) {
		got := SnapshotsArgs("/repo", Mode{Encrypted: true})
		want := []string{"-r", "/repo", "snapshots", "--no-lock", "--json"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v want %v", got, want)
		}
	})
	t.Run("unencrypted", func(t *testing.T) {
		got := SnapshotsArgs("/repo", Mode{Encrypted: false})
		want := []string{"-r", "/repo", "snapshots", "--insecure-no-password", "--no-lock", "--json"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v want %v", got, want)
		}
	})
}

func TestSnapshotParentArgs(t *testing.T) {
	t.Run("encrypted", func(t *testing.T) {
		got := SnapshotArgs("/repo", "abc123", Mode{Encrypted: true})
		want := []string{"-r", "/repo", "snapshots", "--no-lock", "--json", "--", "abc123"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v want %v", got, want)
		}
	})
	t.Run("unencrypted", func(t *testing.T) {
		got := SnapshotArgs("/repo", "abc123", Mode{Encrypted: false})
		want := []string{"-r", "/repo", "snapshots", "--insecure-no-password", "--no-lock", "--json", "--", "abc123"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v want %v", got, want)
		}
	})
	t.Run("the parent of a snapshot without one is empty", func(t *testing.T) {
		list := []byte(`[{"id":"feedface","parent":"aaaabbbb"},{"id":"feedfacf"}]`)
		got, err := parseSnapshotParent(list)
		if err != nil {
			t.Fatalf("parseSnapshotParent: %v", err)
		}
		if got != "aaaabbbb" {
			t.Fatalf("parent = %q, want aaaabbbb", got)
		}
		got, err = parseSnapshotParent([]byte(`[{"id":"feedfacf"}]`))
		if err != nil {
			t.Fatalf("parseSnapshotParent: %v", err)
		}
		if got != "" {
			t.Fatalf("parent = %q, want empty", got)
		}
	})
	t.Run("an empty list is an error", func(t *testing.T) {
		if _, err := parseSnapshotParent([]byte(`[]`)); err == nil {
			t.Fatal("parseSnapshotParent of an empty list returned no error")
		}
	})
}

func TestDiffArgs(t *testing.T) {
	t.Run("encrypted", func(t *testing.T) {
		got := DiffArgs("/repo", "aaaa1111", "bbbb2222", Mode{Encrypted: true})
		// Read-only, like SnapshotsArgs: --no-lock sits with --json so this never
		// blocks a concurrent backup/forget --prune (#94/#96).
		want := []string{"-r", "/repo", "diff", "--no-lock", "--json", "--", "aaaa1111", "bbbb2222"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v want %v", got, want)
		}
	})
	t.Run("unencrypted adds insecure flag", func(t *testing.T) {
		got := DiffArgs("/repo", "aaaa1111", "bbbb2222", Mode{Encrypted: false})
		want := []string{"-r", "/repo", "diff", "--no-lock", "--json", "--insecure-no-password", "--", "aaaa1111", "bbbb2222"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v want %v", got, want)
		}
	})
}

func TestTagArgs(t *testing.T) {
	t.Run("encrypted, one tag per --add, id after --", func(t *testing.T) {
		got := TagArgs("/repo", []string{"aaaa1111"}, []string{"keep", "milestone"}, nil, Mode{Encrypted: true})
		want := []string{"-r", "/repo", "tag", "--add", "keep", "--add", "milestone", "--", "aaaa1111"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v want %v", got, want)
		}
	})
	t.Run("unencrypted adds insecure flag", func(t *testing.T) {
		got := TagArgs("/repo", []string{"aaaa1111"}, []string{"keep"}, nil, Mode{Encrypted: false})
		want := []string{"-r", "/repo", "tag", "--insecure-no-password", "--add", "keep", "--", "aaaa1111"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v want %v", got, want)
		}
	})
	t.Run("removes and adds in one call over several snapshots", func(t *testing.T) {
		got := TagArgs("/repo", []string{"aaaa1111", "bbbb2222"}, []string{"new"}, []string{"old"}, Mode{Encrypted: true})
		want := []string{"-r", "/repo", "tag", "--add", "new", "--remove", "old", "--", "aaaa1111", "bbbb2222"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v want %v", got, want)
		}
	})
}

func TestStatsArgs(t *testing.T) {
	t.Run("encrypted raw-data", func(t *testing.T) {
		got := StatsArgs("/repo", "raw-data", Mode{Encrypted: true})
		// Read-only, like SnapshotsArgs: --no-lock sits with --json so this never
		// blocks a concurrent backup/forget --prune (#94/#96).
		want := []string{"-r", "/repo", "stats", "--no-lock", "--json", "--mode", "raw-data"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v want %v", got, want)
		}
	})
	t.Run("unencrypted restore-size adds insecure flag", func(t *testing.T) {
		got := StatsArgs("/repo", "restore-size", Mode{Encrypted: false})
		want := []string{"-r", "/repo", "stats", "--no-lock", "--json", "--mode", "restore-size", "--insecure-no-password"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v want %v", got, want)
		}
	})
}

func TestStatsRestoreSizeArgs(t *testing.T) {
	t.Run("encrypted", func(t *testing.T) {
		got := StatsRestoreSizeArgs("/repo", "deadbeef", Mode{Encrypted: true})
		// Per-snapshot restore-size stats: `stats --mode restore-size --no-lock
		// --json <snap>`. Read-only like SnapshotsArgs, so it takes --no-lock
		// (#94/#96). The snapshot id goes after -- (arg-injection guard, house
		// pattern).
		want := []string{"-r", "/repo", "stats", "--mode", "restore-size", "--no-lock", "--json", "--", "deadbeef"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v want %v", got, want)
		}
	})
	t.Run("unencrypted adds insecure flag", func(t *testing.T) {
		got := StatsRestoreSizeArgs("/repo", "deadbeef", Mode{Encrypted: false})
		want := []string{"-r", "/repo", "stats", "--mode", "restore-size", "--no-lock", "--json", "--insecure-no-password", "--", "deadbeef"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v want %v", got, want)
		}
	})
}

// TestSubcommandSkipsGlobalFlagValues pins that subcommand() (used to name the
// restic subcommand in user-facing error/log messages) correctly walks past
// EVERY value-taking global flag that a real builder places before the
// subcommand, not just -r. retryLockFlags (added to backup/forget/check/prune/
// copy) and limitFlags (added to copy) both sit before the subcommand word, so
// a subcommand() that only knew about -r would return a flag's value ("5m" or
// a limit number) instead of "backup"/"forget"/"check"/"prune"/"copy" — see the
// --retry-lock/--limit-* regression this pins against. Built from the actual
// argv builders (not hand-written argv) so it breaks if a future global flag is
// added to a builder without also being taught to subcommand().
func TestSubcommandSkipsGlobalFlagValues(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want string
	}{
		{"backup", BackupArgs("repo", []string{"/x"}, nil, Mode{}), "backup"},
		{"forget", ForgetPolicyArgs("repo", RetentionPolicy{KeepLast: 1}, Mode{}, []string{"container:x"}, true), "forget"},
		{"check", CheckArgs("repo", Mode{}), "check"},
		{"prune", PruneArgs("repo", Mode{}), "prune"},
		{"copy", CopyArgs("dest", "src", nil, Limits{UploadKBps: 100, DownloadKBps: 50}, Mode{}), "copy"},
		{"compressed backup", BackupArgs("repo", []string{"/x"}, nil, Mode{Compression: CompressionMax}), "backup"},
		{"compressed dir backup", BackupDirArgs("repo", nil, Mode{Compression: CompressionOff}), "backup"},
		{"compressed stdin backup", BackupStdinArgs("repo", "/db.sql", nil, Mode{Compression: CompressionMax}), "backup"},
		{"compressed forget --prune", ForgetArgs("repo", []string{"abc"}, true, Mode{Compression: CompressionMax}), "forget"},
		{"compressed prune", PruneArgs("repo", Mode{Compression: CompressionOff}), "prune"},
		{"compressed copy", CopyArgs("dest", "src", nil, Limits{}, Mode{Compression: CompressionMax}), "copy"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := subcommand(c.args); got != c.want {
				t.Fatalf("subcommand(%v) = %q, want %q", c.args, got, c.want)
			}
		})
	}
}

// TestStorageClassFlags pins the off-site S3 storage-class selector (Feature 1):
// the `-o s3.storage-class=<class>` GLOBAL option is emitted ONLY for a native
// s3: repo AND a whitelisted, restore-readable class, placed right after the repo
// flag (before the subcommand). It is omitted for a non-s3 (rclone:) repo, an
// empty class, and a non-whitelisted class even if one reaches the builder.
func TestStorageClassFlags(t *testing.T) {
	const s3Repo = "s3:s3.amazonaws.com/bucket/repo"
	const rcloneRepo = "rclone:remote:bucket/repo"

	t.Run("InitArgs s3 emits class after repo flag", func(t *testing.T) {
		got := InitArgs(s3Repo, Mode{Encrypted: true, StorageClass: "STANDARD_IA"})
		want := []string{"-r", s3Repo, "-o", "s3.storage-class=STANDARD_IA", "init"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v want %v", got, want)
		}
	})
	t.Run("BackupArgs s3 emits class before retry-lock and subcommand", func(t *testing.T) {
		got := BackupArgs(s3Repo, []string{"/p"}, nil, Mode{Encrypted: true, StorageClass: "GLACIER_IR"})
		// Expect -r <repo> -o s3.storage-class=GLACIER_IR --retry-lock 5m backup ...
		want := []string{"-r", s3Repo, "-o", "s3.storage-class=GLACIER_IR", "--retry-lock", resticRetryLock, "backup"}
		if len(got) < len(want) || !reflect.DeepEqual(got[:len(want)], want) {
			t.Fatalf("got prefix %v, want %v", got, want)
		}
		if subcommand(got) != "backup" {
			t.Fatalf("subcommand misidentified: %q", subcommand(got))
		}
	})
	t.Run("CopyArgs s3 dest emits class after repo flag", func(t *testing.T) {
		got := CopyArgs(s3Repo, "s3:src/repo", nil, Limits{}, Mode{Encrypted: true, StorageClass: "STANDARD"})
		want := []string{"-r", s3Repo, "-o", "s3.storage-class=STANDARD", "--retry-lock", resticRetryLock, "copy", "--from-repo", "s3:src/repo"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v want %v", got, want)
		}
		if subcommand(got) != "copy" {
			t.Fatalf("subcommand misidentified: %q", subcommand(got))
		}
	})
	t.Run("rclone repo omits the class", func(t *testing.T) {
		for _, got := range [][]string{
			InitArgs(rcloneRepo, Mode{Encrypted: true, StorageClass: "STANDARD_IA"}),
			BackupArgs(rcloneRepo, []string{"/p"}, nil, Mode{Encrypted: true, StorageClass: "STANDARD_IA"}),
			CopyArgs(rcloneRepo, "rclone:src", nil, Limits{}, Mode{Encrypted: true, StorageClass: "STANDARD_IA"}),
		} {
			if argsContain(got, "-o") {
				t.Fatalf("rclone repo must not emit -o storage class: %v", got)
			}
		}
	})
	t.Run("empty class omits the flag", func(t *testing.T) {
		got := InitArgs(s3Repo, Mode{Encrypted: true, StorageClass: ""})
		want := []string{"-r", s3Repo, "init"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v want %v", got, want)
		}
	})
	t.Run("non-whitelisted class is never emitted", func(t *testing.T) {
		for _, bad := range []string{"GLACIER", "DEEP_ARCHIVE", "BOGUS"} {
			got := InitArgs(s3Repo, Mode{Encrypted: true, StorageClass: bad})
			if argsContain(got, "-o") {
				t.Fatalf("non-whitelisted class %q must not be emitted: %v", bad, got)
			}
		}
	})
	t.Run("StorageClassAllowed matches the whitelist and rejects archival tiers", func(t *testing.T) {
		for _, ok := range AllowedStorageClasses {
			if !StorageClassAllowed(ok) {
				t.Fatalf("%q should be allowed", ok)
			}
		}
		for _, no := range []string{"GLACIER", "DEEP_ARCHIVE", "", "standard_ia", "unknown"} {
			if StorageClassAllowed(no) {
				t.Fatalf("%q must not be allowed", no)
			}
		}
	})
}

// argsContain reports whether needle appears as an element of args.
func argsContain(args []string, needle string) bool {
	for _, a := range args {
		if a == needle {
			return true
		}
	}
	return false
}

func TestRestoreVerifyArgsReadsEveryFileBack(t *testing.T) {
	got := RestoreVerifyArgs("/repo", "abc123", []string{"/data/a", "/data/b"}, "/sandbox", Mode{})
	want := []string{"-r", "/repo", "restore", "--sparse", "--insecure-no-password", "--json", "--verify", "--target", "/sandbox",
		"--include", "/data/a", "--include", "/data/b", "--", "abc123"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestCompressionReachesEveryWrite(t *testing.T) {
	m := Mode{Encrypted: true, Compression: CompressionMax}
	writes := map[string][]string{
		"backup":         BackupArgs("/repo", []string{"/p"}, nil, m),
		"backup dir":     BackupDirArgs("/repo", []string{"zfs:tank"}, m),
		"backup stdin":   BackupStdinArgs("/repo", "/zvol", nil, m),
		"backup command": BackupCommandArgs("/repo", "/dump.sql", nil, m, []string{"pg_dump"}),
		"copy":           CopyArgs("/dest", "/src", nil, Limits{}, m),
		"prune":          PruneArgs("/repo", m),
		"forget prune":   ForgetPolicyArgs("/repo", RetentionPolicy{KeepLast: 1}, m, nil, true),
	}
	for name, args := range writes {
		i := slices.Index(args, "--compression")
		if i < 0 || i+1 >= len(args) || args[i+1] != "max" {
			t.Errorf("%s: want --compression max, got %v", name, args)
		}
		if sub := slices.IndexFunc(args, func(a string) bool {
			return a == "backup" || a == "copy" || a == "prune" || a == "forget"
		}); sub < i {
			t.Errorf("%s: --compression is a global flag and belongs before the subcommand, got %v", name, args)
		}
	}
	if args := SnapshotsArgs("/repo", m); slices.Contains(args, "--compression") {
		t.Errorf("a read has nothing to compress, got %v", args)
	}
}

func TestAutomaticCompressionLeavesArgvAlone(t *testing.T) {
	for _, c := range []Compression{"", CompressionAuto} {
		got := BackupArgs("/repo", []string{"/p"}, nil, Mode{Encrypted: true, Compression: c})
		if slices.Contains(got, "--compression") {
			t.Fatalf("%q: restic's own default needs no flag, got %v", c, got)
		}
	}
	got := CopyArgs("/dest", "/src", nil, Limits{}, Mode{Encrypted: true, Compression: CompressionOff})
	if i := slices.Index(got, "--compression"); i < 0 || got[i+1] != "off" {
		t.Fatalf("off must reach restic, got %v", got)
	}
}

func TestParseCompression(t *testing.T) {
	for in, want := range map[string]Compression{"": CompressionAuto, "auto": CompressionAuto, "off": CompressionOff, " MAX ": CompressionMax} {
		got, err := ParseCompression(in)
		if err != nil || got != want {
			t.Errorf("ParseCompression(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	if _, err := ParseCompression("best"); err == nil {
		t.Error("an unknown mode must be refused")
	}
}

func TestAReadOnlySessionListsAndDumpsWithoutALock(t *testing.T) {
	reads := map[string]func(Mode) []string{
		"ls":       func(m Mode) []string { return LsArgs("/repo", "abc", m) },
		"ls path":  func(m Mode) []string { return LsPathArgs("/repo", "abc", "/data", m) },
		"dump zip": func(m Mode) []string { return DumpZipArgs("/repo", "abc", "/boot", m) },
		"dump tar": func(m Mode) []string { return DumpTarArgs("/repo", "abc", "/boot", m) },
		"dump raw": func(m Mode) []string { return DumpRawArgs("/repo", "abc", "/disk.img", m) },
	}
	for name, args := range reads {
		if got := args(Mode{NoLock: true}); !slices.Contains(got[:slices.Index(got, "--")], "--no-lock") {
			t.Errorf("%s under NoLock: %v, want --no-lock before the ids", name, got)
		}
		if got := args(Mode{}); slices.Contains(got, "--no-lock") {
			t.Errorf("%s of an own repository: %v, want the lock kept", name, got)
		}
	}
}

func TestAPullReadsItsSourceWithoutALock(t *testing.T) {
	got := CopyArgs("/dest", "/src", nil, Limits{}, Mode{Encrypted: true, From: &From{Encrypted: true, NoLock: true}})
	if i := slices.Index(got, "--no-lock"); i < 0 || i > slices.Index(got, "copy") {
		t.Fatalf("got %v, want the global --no-lock before copy", got)
	}
	if got := CopyArgs("/dest", "/src", nil, Limits{}, Mode{Encrypted: true}); slices.Contains(got, "--no-lock") {
		t.Fatalf("an off-site copy between own repositories got %v", got)
	}
}

func TestARepackKeepsTheRepositorysStorageClass(t *testing.T) {
	m := Mode{Encrypted: true, StorageClass: "GLACIER_IR"}
	const repo = "s3:https://s3.example.com/bucket/vms"
	for name, got := range map[string][]string{
		"prune":            PruneArgs(repo, m),
		"forget by policy": ForgetPolicyArgs(repo, RetentionPolicy{KeepLast: 3}, m, nil, true),
		"forget by id":     ForgetArgs(repo, []string{"abc"}, true, m),
	} {
		if i := slices.Index(got, "-o"); i < 0 || got[i+1] != "s3.storage-class=GLACIER_IR" {
			t.Errorf("%s: %v, want the storage class on the packs it writes", name, got)
		}
	}
	if got := ForgetPolicyArgs(repo, RetentionPolicy{KeepLast: 3}, m, nil, false); slices.Contains(got, "-o") {
		t.Errorf("a forget without prune writes no packs, got %v", got)
	}
}

// A restore writes into a folder on a disk, where a file with holes, such as a
// thin disk image, would otherwise take its full size.
func TestEveryRestoreThatWritesFilesKeepsHoles(t *testing.T) {
	m := Mode{Encrypted: true}
	for name, args := range map[string][]string{
		"subtree":         RestoreSubtreeToArgs("/repo", "abc123", "/p", "/t", m),
		"include":         RestoreIncludeArgs("/repo", "abc123", "/p/a", "/t", m),
		"subtree include": RestoreSubtreeIncludeArgs("/repo", "abc123", "/p", "/a", "/t", m),
		"all":             RestoreAllArgs("/repo", "abc123", "/t", m),
		"verify":          RestoreVerifyArgs("/repo", "abc123", []string{"/p/a"}, "/t", m),
	} {
		if !slices.Contains(args, "--sparse") {
			t.Errorf("%s restore = %q, want --sparse", name, args)
		}
	}
}

func TestLsTreeArgsListsEveryDepthBelowTheFolder(t *testing.T) {
	got := LsTreeArgs("/repo", "abc", "/disk", Mode{Encrypted: true})
	sep := slices.Index(got, "--")
	if !slices.Contains(got[:sep], "--recursive") || !slices.Contains(got[:sep], "--json") {
		t.Fatalf("got %v, want a recursive JSON listing", got)
	}
	if !slices.Equal(got[sep+1:], []string{"abc", "/disk"}) {
		t.Fatalf("got %v, want the snapshot and folder after --", got)
	}
}

// A dump waits for a prune that holds the repository, as the other locking
// reads do, rather than failing at once.
func TestDumpRawWaitsForTheRepositoryLock(t *testing.T) {
	got := DumpRawArgs("/repo", "abc", "/disk/manifest.json", Mode{Encrypted: true})
	want := []string{"-r", "/repo", "--retry-lock", "5m", "dump", "--", "abc", "/disk/manifest.json"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
	if got := DumpRawArgs("/repo", "abc", "/f", Mode{Encrypted: true, NoLock: true}); argsContain(got, "--retry-lock") {
		t.Fatalf("a dump without a lock waits for none, got %v", got)
	}
}

func TestForgetPolicyArgsKeepsProtectedSnapshots(t *testing.T) {
	got := ForgetPolicyArgs("/repo", RetentionPolicy{KeepLast: 3, KeepProtected: true},
		Mode{Encrypted: true}, []string{"app:a.b:data"}, false)
	want := []string{"-r", "/repo", "--retry-lock", "5m", "forget", "--tag", "app:a.b:data", "--group-by", "",
		"--keep-last", "3", "--keep-tag", "imported", "--keep-tag", "bv:direct", "--keep-tag", "protected", "--json"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}
