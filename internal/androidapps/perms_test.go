package androidapps_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/androidapps"
)

const dump = `Packages:
  Package [org.example.notes] (abc123):
    userId=10231
    requested permissions:
      android.permission.INTERNET
      android.permission.CAMERA
      android.permission.READ_CONTACTS: restricted=true
      android.permission.POST_NOTIFICATIONS
    install permissions:
      android.permission.INTERNET: granted=true
    User 0: ceDataInode=1 installed=true hidden=false
      gids=[3003]
      runtime permissions:
        android.permission.CAMERA: granted=true, flags=[ USER_SET|USER_FIXED]
        android.permission.READ_CONTACTS: granted=false, flags=[ ]
        android.permission.POST_NOTIFICATIONS: granted=true, flags=[ ]
    User 10: ceDataInode=1 installed=true
      runtime permissions:
        android.permission.READ_SMS: granted=true, flags=[ ]
`

func TestGrantedRuntimePermissionsAreReadFromTheFirstUser(t *testing.T) {
	got := androidapps.GrantedPermissions(dump)
	want := []string{"android.permission.CAMERA", "android.permission.POST_NOTIFICATIONS"}
	if !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestRequestedPermissionsDropTheirFlags(t *testing.T) {
	got := androidapps.RequestedPermissions(dump)
	if !slices.Contains(got, "android.permission.READ_CONTACTS") || len(got) != 4 {
		t.Fatalf("got %v", got)
	}
}

func TestADumpWithoutThoseSectionsHasNoPermissions(t *testing.T) {
	if got := androidapps.GrantedPermissions("Packages:\n  Package [x]:\n"); len(got) != 0 {
		t.Fatalf("got %v", got)
	}
}

func permsEngine(t *testing.T) (*androidapps.Engine, *log, *fakeRunner, *fakeRepo) {
	t.Helper()
	e, l, run, repo := newEngine(t)
	run.out["/system/bin/dumpsys package org.example.notes"] = dump
	return e, l, run, repo
}

func TestBackingUpPermissionsStoresTheGrantedOnesAsTheirOwnPart(t *testing.T) {
	e, l, _, _ := permsEngine(t)
	rep, err := e.BackupApp(context.Background(), notes, []androidapps.Part{androidapps.PartPermissions})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Parts) != 1 || rep.Parts[0].Snapshot == "" {
		t.Fatalf("report %+v", rep)
	}
	at := l.index("restic backup ")
	if at < 0 || !strings.Contains(l.lines[at], "tags=app:org.example.notes,app:org.example.notes:perms") {
		t.Fatalf("log %v", l.lines)
	}
	if l.index("/system/bin/am") >= 0 {
		t.Fatalf("permissions are read from a running app: %v", l.lines)
	}
}

func TestRestoringPermissionsGrantsOnlyWhatTheInstalledAppDeclares(t *testing.T) {
	e, l, run, repo := permsEngine(t)
	repo.latest["app:org.example.notes,app:org.example.notes:perms"] = "s-perms"
	repo.files["s-perms"] = []string{"/perms/org.example.notes/permissions.json"}
	repo.content = map[string]string{"/perms/org.example.notes/permissions.json": `{"package":"org.example.notes","granted":["android.permission.CAMERA","android.permission.RECORD_AUDIO","android.permission.POST_NOTIFICATIONS"]}`}
	var notesSeen []string
	e.Note = func(s string) { notesSeen = append(notesSeen, s) }
	_ = run
	if err := e.RestoreApp(context.Background(), notes, []androidapps.Part{androidapps.PartPermissions}); err != nil {
		t.Fatal(err)
	}
	if l.index("/system/bin/pm grant org.example.notes android.permission.CAMERA") < 0 ||
		l.index("/system/bin/pm grant org.example.notes android.permission.POST_NOTIFICATIONS") < 0 {
		t.Fatalf("log %v", l.lines)
	}
	if l.index("/system/bin/pm grant org.example.notes android.permission.RECORD_AUDIO") >= 0 {
		t.Fatalf("a permission the app does not declare was granted: %v", l.lines)
	}
	if len(notesSeen) != 1 || !strings.Contains(notesSeen[0], "RECORD_AUDIO") {
		t.Fatalf("notes %v", notesSeen)
	}
}

func TestAPermissionTheSystemRefusesIsNotedAndTheRestGoesOn(t *testing.T) {
	e, l, run, repo := permsEngine(t)
	repo.latest["app:org.example.notes,app:org.example.notes:perms"] = "s-perms"
	repo.files["s-perms"] = []string{"/perms/org.example.notes/permissions.json"}
	repo.content = map[string]string{"/perms/org.example.notes/permissions.json": `{"package":"org.example.notes","granted":["android.permission.CAMERA","android.permission.POST_NOTIFICATIONS"]}`}
	run.err = map[string]error{"/system/bin/pm grant org.example.notes android.permission.CAMERA": context.DeadlineExceeded}
	var notesSeen []string
	e.Note = func(s string) { notesSeen = append(notesSeen, s) }
	if err := e.RestoreApp(context.Background(), notes, []androidapps.Part{androidapps.PartPermissions}); err != nil {
		t.Fatal(err)
	}
	if l.index("/system/bin/pm grant org.example.notes android.permission.POST_NOTIFICATIONS") < 0 || len(notesSeen) != 1 {
		t.Fatalf("log %v notes %v", l.lines, notesSeen)
	}
}

func TestPermissionsComeAfterTheDataInTheRestoreOrder(t *testing.T) {
	parts, _ := androidapps.ParseParts([]string{"perms", "data", "apk"})
	want := []androidapps.Part{androidapps.PartAPK, androidapps.PartData, androidapps.PartPermissions}
	if !slices.Equal(parts, want) {
		t.Fatalf("got %v", parts)
	}
}

func TestRestoringPermissionsWithoutRootIsRefused(t *testing.T) {
	e, l, _, _ := permsEngine(t)
	e.InstallDir = t.TempDir()
	err := e.RestoreApp(context.Background(), notes, []androidapps.Part{androidapps.PartPermissions})
	if err == nil || !strings.Contains(err.Error(), "needs root") || len(l.lines) != 0 {
		t.Fatalf("err %v log %v", err, l.lines)
	}
}
