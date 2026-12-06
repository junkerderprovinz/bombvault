package jobimport

import (
	"os"
	"reflect"
	"strings"
	"testing"
)

func TestBorgmaticConfigBecomesOneJobPerRepository(t *testing.T) {
	// The container saw the folder of the configuration as /etc/borgmatic.d.
	read := func(name string) ([]byte, error) {
		return dirReader("testdata/borgmatic")(strings.TrimPrefix(name, "/etc/borgmatic.d/"))
	}
	jobs, err := Borgmatic(readFixture(t, "borgmatic/config.yaml"), "config.yaml", read)
	if err != nil {
		t.Fatal(err)
	}
	if len(jobs) != 2 {
		t.Fatalf("got %d jobs, want one per repository: %+v", len(jobs), jobs)
	}
	box, usb := jobs[0], jobs[1]
	if box.Tool != ToolBorgmatic || box.Name != "config-storagebox" || usb.Name != "config-usb" || !box.Enabled {
		t.Errorf("jobs = %+v, %+v", box, usb)
	}
	if want := []string{"/mnt/user/documents", "/mnt/user/photos"}; !reflect.DeepEqual(box.Sources, want) {
		t.Errorf("sources = %q, want %q", box.Sources, want)
	}
	wantEx := []string{"*.tmp", "/mnt/user/documents/Scans/raw", "node_modules", "/mnt/user/photos/**/thumbs", "*.part", "/mnt/user/photos/.Trash-99"}
	if !reflect.DeepEqual(box.Excludes, wantEx) || !reflect.DeepEqual(usb.Excludes, wantEx) {
		t.Errorf("excludes = %q, want %q", box.Excludes, wantEx)
	}
	for _, n := range []Note{
		{Code: NoteFilter, Detail: "/home/*/.cache"},
		{Code: NoteFilter, Detail: `re:\.bak$`},
		{Code: NoteFilter, Detail: "fm:/mnt/user/documents/*.iso"},
		{Code: NoteOptions, Detail: "exclude_caches, exclude_if_present .nobackup, before_backup"},
		{Code: NoteDatabases, Detail: "postgresql nextcloud, mariadb all"},
		{Code: NoteEncryptionKey},
		{Code: NoteRetention},
		{Code: NoteNoSchedule},
		{Code: NoteSSHKey},
		{Code: NoteBorgServer},
	} {
		if !hasNote(box.Notes, n.Code, n.Detail) {
			t.Errorf("missing note %+v in %+v", n, box.Notes)
		}
	}
	if want := (Destination{Kind: KindSFTP, Location: "sftp://u123456@u123456.your-storagebox.de:23/borg/bombvault"}); box.Dest != want {
		t.Errorf("storage box destination = %+v, want %+v", box.Dest, want)
	}
	if want := (Destination{Kind: KindLocal, Path: "/mnt/disks/usb-backup/borg"}); usb.Dest != want {
		t.Errorf("usb destination = %+v, want %+v", usb.Dest, want)
	}
	if hasNote(usb.Notes, NoteSSHKey, "") || hasNote(usb.Notes, NoteBorgServer, "") {
		t.Errorf("a local repository needs no SSH: %+v", usb.Notes)
	}
	for _, j := range jobs {
		for _, n := range j.Notes {
			for _, secret := range []string{"not-a-real-passphrase", "example-db-password", "hc-ping"} {
				if containsFold(n.Detail, secret) {
					t.Errorf("note %+v carries %q", n, secret)
				}
			}
		}
	}
}

func TestBorgmaticReadsTheOlderSectionedFormat(t *testing.T) {
	jobs, err := Borgmatic(readFixture(t, "borgmatic-legacy/appdata.yaml"), "appdata.yaml", dirReader("testdata/borgmatic-legacy"))
	if err != nil {
		t.Fatal(err)
	}
	if len(jobs) != 1 {
		t.Fatalf("jobs = %+v", jobs)
	}
	job := jobs[0]
	if job.Name != "appdata" || !reflect.DeepEqual(job.Sources, []string{"/mnt/user/appdata"}) {
		t.Errorf("job = %+v", job)
	}
	wantEx := []string{"*.log", "/mnt/user/appdata/plex/Library/Application Support/Plex Media Server/Cache"}
	if !reflect.DeepEqual(job.Excludes, wantEx) {
		t.Errorf("excludes = %q, want %q", job.Excludes, wantEx)
	}
	for _, n := range []Note{
		{Code: NoteEncryptionKey},
		{Code: NoteRetention},
		{Code: NoteOptions, Detail: "before_backup, after_backup"},
		{Code: NoteDatabases, Detail: "mysql wordpress"},
	} {
		if !hasNote(job.Notes, n.Code, n.Detail) {
			t.Errorf("missing note %+v in %+v", n, job.Notes)
		}
	}
	if want := (Destination{Kind: KindSFTP, Location: "sftp://backup@nas.example.lan/borg/bombvault"}); job.Dest != want {
		t.Errorf("destination = %+v, want %+v", job.Dest, want)
	}
}

func TestBorgmaticMergesIncludedFiles(t *testing.T) {
	files := map[string]string{
		"common.yaml": "repositories:\n    - path: /mnt/backup/borg/common\nexclude_patterns:\n    - '*.tmp'\n    - '*.log'\nkeep_daily: 7\n",
	}
	read := func(name string) ([]byte, error) {
		if data, ok := files[name]; ok {
			return []byte(data), nil
		}
		return nil, os.ErrNotExist
	}
	config := []byte("<<: !include common.yaml\nsource_directories:\n    - /data\nexclude_patterns:\n    - !omit '*.log'\n    - '*.bak'\n")
	jobs, err := Borgmatic(config, "data.yml", read)
	if err != nil {
		t.Fatal(err)
	}
	if len(jobs) != 1 || jobs[0].Name != "data" {
		t.Fatalf("jobs = %+v", jobs)
	}
	if want := []string{"*.tmp", "*.bak"}; !reflect.DeepEqual(jobs[0].Excludes, want) {
		t.Errorf("excludes = %q, want %q", jobs[0].Excludes, want)
	}
	if !hasNote(jobs[0].Notes, NoteRetention, "") || jobs[0].Dest.Path != "/mnt/backup/borg" {
		t.Errorf("job = %+v", jobs[0])
	}
}

func TestBorgmaticPatternsAddRootsAndExcludes(t *testing.T) {
	config := []byte(`repositories:
    - path: /backup/borg/home
patterns:
    - R /home/sam
    - '- /home/sam/.cache'
    - '- **/*.o'
    - '+ /home/sam/projects/keep'
    - P fm
    - '! *.tmp'
patterns_from:
    - /etc/borgmatic/missing.patterns
`)
	jobs, err := Borgmatic(config, "home.yaml", func(string) ([]byte, error) { return nil, os.ErrNotExist })
	if err != nil {
		t.Fatal(err)
	}
	job := jobs[0]
	if !reflect.DeepEqual(job.Sources, []string{"/home/sam"}) {
		t.Errorf("sources = %q", job.Sources)
	}
	if want := []string{"/home/sam/.cache", "/**/*.o", "*.tmp"}; !reflect.DeepEqual(job.Excludes, want) {
		t.Errorf("excludes = %q, want %q", job.Excludes, want)
	}
	if !hasNote(job.Notes, NoteInclude, "+ /home/sam/projects/keep") || !hasNote(job.Notes, NoteFilter, "patterns_from /etc/borgmatic/missing.patterns") {
		t.Errorf("notes = %+v", job.Notes)
	}
}

func TestBorgmaticRefusesWhatIsNotAConfiguration(t *testing.T) {
	none := func(string) ([]byte, error) { return nil, os.ErrNotExist }
	for _, data := range []string{"services:\n    web:\n        image: nginx\n", "not: [yaml", "", "- just\n- a list\n"} {
		if _, err := Borgmatic([]byte(data), "x.yaml", none); err == nil {
			t.Errorf("%q was accepted", data)
		}
	}
}

func TestBorgPatternsBecomeResticExcludesWhereTheyMeanTheSame(t *testing.T) {
	for _, c := range []struct {
		pattern, style, want string
	}{
		{"*.pyc", "fm", "*.pyc"},
		{"*/.git", "fm", ".git"},
		{"/var/tmp", "fm", "/var/tmp"},
		{"var/tmp/", "fm", "/var/tmp"},
		{"pp:/mnt/user/isos", "fm", "/mnt/user/isos"},
		{"pf:/etc/machine-id", "fm", "/etc/machine-id"},
		{"sh:home/*/.cache", "fm", "/home/*/.cache"},
		{"/srv/**/logs", "sh", "/srv/**/logs"},
		{"fm:*cache*", "sh", "*cache*"},
		{"/home/*/.cache", "fm", ""},
		{"re:^/tmp", "fm", ""},
		{"sh:/srv/{a,b}", "fm", ""},
		{"sh:/srv/[!a]*", "fm", ""},
		{"pp:/srv/x*", "fm", ""},
		{"~/.cache", "fm", ""},
		{"*", "fm", ""},
	} {
		got, ok := borgExclude(c.pattern, c.style)
		if got != c.want || ok != (c.want != "") {
			t.Errorf("borgExclude(%q, %q) = %q, %v, want %q", c.pattern, c.style, got, ok, c.want)
		}
	}
}

func TestBorgRepositoryLocations(t *testing.T) {
	for _, c := range []struct {
		repo  string
		want  Destination
		notes []Note
	}{
		{"/mnt/backup/borg/repo", Destination{Kind: KindLocal, Path: "/mnt/backup/borg"}, nil},
		{"file:///mnt/backup/repo", Destination{Kind: KindLocal, Path: "/mnt/backup"}, nil},
		{"ssh://sam@nas:2222/./borg/repo", Destination{Kind: KindSFTP, Location: "sftp://sam@nas:2222/borg/bombvault"}, []Note{{Code: NoteSSHKey}, {Code: NoteBorgServer}}},
		{"ssh://sam@nas/~/repo", Destination{Kind: KindSFTP, Location: "sftp://sam@nas/bombvault"}, []Note{{Code: NoteSSHKey}, {Code: NoteBorgServer}}},
		{"ssh://sam@nas/srv/borg/repo", Destination{Kind: KindSFTP, Location: "sftp://sam@nas//srv/borg/bombvault"}, []Note{{Code: NoteSSHKey}, {Code: NoteBorgServer}}},
		{"ssh://sam:hunter2@nas/srv/borg/repo", Destination{Kind: KindSFTP, Location: "sftp://sam@nas//srv/borg/bombvault"}, []Note{{Code: NoteSSHKey}, {Code: NoteBorgServer}}},
		{"sam@nas:borg/repo", Destination{Kind: KindSFTP, Location: "sftp://sam@nas/borg/bombvault"}, []Note{{Code: NoteSSHKey}, {Code: NoteBorgServer}}},
		{"sam@nas:/srv/borg/repo", Destination{Kind: KindSFTP, Location: "sftp://sam@nas//srv/borg/bombvault"}, []Note{{Code: NoteSSHKey}, {Code: NoteBorgServer}}},
		{"sam@nas:~/repo", Destination{Kind: KindSFTP, Location: "sftp://sam@nas/bombvault"}, []Note{{Code: NoteSSHKey}, {Code: NoteBorgServer}}},
		{"sftp://sam@nas/borg/repo", Destination{Kind: KindSFTP, Location: "sftp://sam@nas/borg/bombvault"}, []Note{{Code: NoteSSHKey}}},
		{"sftp://sam@nas//srv/repo", Destination{Kind: KindSFTP, Location: "sftp://sam@nas//srv/bombvault"}, []Note{{Code: NoteSSHKey}}},
		{"rclone:onedrive:Backups/borg", Destination{Kind: KindRclone, Location: "rclone:onedrive:Backups/bombvault"}, []Note{{Code: NoteRcloneRemote, Detail: "onedrive"}}},
		{"s3:https://s3.example.com/bucket/borg", Destination{}, []Note{{Code: NoteDestination, Detail: "s3"}}},
		{"https://borgstore.example.com", Destination{}, []Note{{Code: NoteDestination, Detail: "https"}}},
		{"", Destination{}, []Note{{Code: NoteDestination}}},
	} {
		got, notes := borgDestination(c.repo)
		if got != c.want || !reflect.DeepEqual(notes, c.notes) {
			t.Errorf("borgDestination(%q) = %+v, %+v, want %+v, %+v", c.repo, got, notes, c.want, c.notes)
		}
	}
}

func TestVortaExportCarriesFoldersExclusionsScheduleAndRepository(t *testing.T) {
	job, err := Vorta(readFixture(t, "vorta-home.json"))
	if err != nil {
		t.Fatal(err)
	}
	if job.Tool != ToolVorta || job.Name != "Home folder" || !job.Enabled {
		t.Errorf("job = %+v", job)
	}
	if want := []string{"/home/sam/Documents", "/home/sam/Pictures"}; !reflect.DeepEqual(job.Sources, want) {
		t.Errorf("sources = %q", job.Sources)
	}
	if want := []string{"node_modules", "*.iso", "/home/sam/Downloads"}; !reflect.DeepEqual(job.Excludes, want) {
		t.Errorf("excludes = %q, want %q", job.Excludes, want)
	}
	if job.Schedule != "0 0/6 * * *" {
		t.Errorf("schedule = %q", job.Schedule)
	}
	for _, n := range []Note{
		{Code: NoteFilter, Detail: "~/.cache"},
		{Code: NoteFilter, Detail: "preset python-cache"},
		{Code: NoteOptions, Detail: "exclude_if_present .nobackup, post_backup_cmd, extra_borg_arguments"},
		{Code: NoteEncryptionKey},
		{Code: NoteRetention},
		{Code: NoteSSHKey},
		{Code: NoteBorgServer},
	} {
		if !hasNote(job.Notes, n.Code, n.Detail) {
			t.Errorf("missing note %+v in %+v", n, job.Notes)
		}
	}
	if want := (Destination{Kind: KindSFTP, Location: "sftp://k3x9q2@k3x9q2.repo.borgbase.com/bombvault"}); job.Dest != want {
		t.Errorf("destination = %+v, want %+v", job.Dest, want)
	}
	for _, n := range job.Notes {
		if containsFold(n.Detail, "not-a-real-vorta-password") || containsFold(n.Detail, "notify-send") {
			t.Errorf("note %+v carries what the profile keeps to itself", n)
		}
	}
}

func TestVortaOlderExportWithAFixedTime(t *testing.T) {
	job, err := Vorta(readFixture(t, "vorta-old.json"))
	if err != nil {
		t.Fatal(err)
	}
	if job.Schedule != "daily 03:05" || !reflect.DeepEqual(job.Excludes, []string{"*.m3u"}) {
		t.Errorf("job = %+v", job)
	}
	if !hasNote(job.Notes, NoteOptions, "exclude_if_present .nobackup") {
		t.Errorf("an unmarked line counts as switched on: %+v", job.Notes)
	}
	if hasNote(job.Notes, NoteEncryptionKey, "") || hasNote(job.Notes, NoteRetention, "") {
		t.Errorf("an unencrypted repository without pruning needs neither note: %+v", job.Notes)
	}
	if want := (Destination{Kind: KindLocal, Path: "/media/sam/backup-disk/borg"}); job.Dest != want {
		t.Errorf("destination = %+v", job.Dest)
	}
}

func TestVortaIntervalsToCadence(t *testing.T) {
	for _, c := range []struct {
		mode, unit string
		count      int
		want       string
	}{
		{"interval", "hours", 1, "0 * * * *"},
		{"interval", "hours", 12, "0 0/12 * * *"},
		{"interval", "minutes", 30, "0/30 * * * *"},
		{"interval", "hours", 5, ""},
		{"interval", "days", 1, ""},
		{"interval", "minutes", 90, ""},
	} {
		got, ok := vortaCadence(vortaProfile{ScheduleMode: c.mode, IntervalUnit: c.unit, IntervalCount: c.count})
		if got != c.want || ok != (c.want != "") {
			t.Errorf("%d %s = %q, %v, want %q", c.count, c.unit, got, ok, c.want)
		}
	}
}

func TestVortaRefusesWhatIsNotAProfileExport(t *testing.T) {
	for _, data := range []string{`{"Backup":{"Name":"x"}}`, `[]`, `not json`} {
		if _, err := Vorta([]byte(data)); err == nil {
			t.Errorf("%s was accepted", data)
		}
	}
}
