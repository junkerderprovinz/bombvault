package imager

import (
	"slices"
	"strings"
	"testing"
)

func TestResticArgsKeepEveryValueInsideItsFlag(t *testing.T) {
	got, err := ResticArgs(BackupRequest{
		Repo: "-o sftp.command=evil", Host: "pc", Parent: "0123abcd",
		Tags: []string{"disk:1", "files:root"}, Excludes: []string{"/var/cache/*"},
	}, "/home/.bombvault-snapshot", true)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"backup", "--json", "--one-file-system", "--repo=-o sftp.command=evil",
		"--option=rclone.program=" + Rclone, "--host=pc", "--parent=0123abcd",
		"--tag=disk:1", "--tag=files:root", "--exclude=/var/cache/*", "--", "/home/.bombvault-snapshot",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("got  %q\nwant %q", got, want)
	}
}

func TestResticArgsRefuseWhatIsNoSnapshotOrTag(t *testing.T) {
	for _, b := range []BackupRequest{
		{},
		{Repo: "r", Parent: "--force"},
		{Repo: "r", Tags: []string{"a,b"}},
		{Repo: "r", Excludes: []string{"x\ny"}},
	} {
		if _, err := ResticArgs(b, "/", false); err == nil {
			t.Errorf("%+v passed", b)
		}
	}
}

func TestResticEnvDropsLoaderAndPathVariables(t *testing.T) {
	got := ResticEnv(map[string]string{
		"RESTIC_PASSWORD": "pw", "AWS_ACCESS_KEY_ID": "k", "LD_PRELOAD": "/tmp/x.so",
		"PATH": "/home/u/bin", "HOME": "/home/u", "GODEBUG": "x",
	})
	joined := strings.Join(got, "\n")
	for _, bad := range []string{"LD_PRELOAD", "/home/u/bin", "GODEBUG"} {
		if strings.Contains(joined, bad) {
			t.Errorf("%s passed: %q", bad, got)
		}
	}
	for _, good := range []string{"RESTIC_PASSWORD=pw", "AWS_ACCESS_KEY_ID=k", "HOME=/home/u"} {
		if !slices.Contains(got, good) {
			t.Errorf("%s missing: %q", good, got)
		}
	}
	if !strings.HasPrefix(got[0], "PATH=/usr/local/sbin") {
		t.Errorf("PATH = %q", got[0])
	}
}
