package api

import (
	"context"
	"strings"
	"testing"
)

func connectPhone(t *testing.T, svc *Service, req connectRequest) connection {
	t.Helper()
	got, err := svc.connectRemote(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestAnSFTPServerIsReachedInItsStartFolder(t *testing.T) {
	svc, _, _ := newConnectionSvc(t, nil)
	useFakeRclone(t, svc)
	login := map[string]string{"host": "nas.lan", "port": "2222", "user": "anna", "pass": "pw", "host_keys": "pinned"}

	got := connectPhone(t, svc, connectRequest{Provider: "sftp", Name: "sftp-nas", Dir: "/sicherung/", Settings: login})

	if got.Location != "rclone:sftp-nas:/sicherung" {
		t.Fatalf("location = %q, want the folder from the root of the server", got.Location)
	}
	remote, _ := storedRemote(t, svc, "sftp-nas")
	if remote["pass"] != "obscured-pw" || remote["port"] != "2222" || remote["key_file"] != "" {
		t.Fatalf("remote = %v, want the password and no key the phone does not have", remote)
	}
}

func TestAStartFolderThatIsNotThereYetIsTaken(t *testing.T) {
	svc, _, _ := newConnectionSvc(t, nil)
	useFakeRclone(t, svc)
	login := map[string]string{"host": "nas.lan", "user": "anna", "pass": "pw", "host_keys": "pinned"}

	if got := connectPhone(t, svc, connectRequest{Provider: "sftp", Name: "nas", Dir: "missing", Settings: login}); got.Location != "rclone:nas:missing" {
		t.Fatalf("location = %q", got.Location)
	}
	smb := map[string]string{"host": "nas.lan", "user": "anna", "pass": "pw"}
	if _, err := svc.connectRemote(context.Background(), connectRequest{Provider: "smb", Name: "smb", Dir: "missing", Settings: smb}); err == nil {
		t.Fatal("a share the server does not have was taken")
	}
}

func TestAStorageThatDoesNotAnswerIsNotKept(t *testing.T) {
	svc, _, _ := newConnectionSvc(t, nil)
	useFakeRclone(t, svc)

	_, err := svc.connectRemote(context.Background(), connectRequest{Provider: "smb", Name: "smb-nas", Dir: "share",
		Settings: map[string]string{"host": "down", "user": "anna", "pass": "pw"}})

	if err == nil || !strings.Contains(err.Error(), "refused") {
		t.Fatalf("err = %v, want what the server said", err)
	}
	if _, ok := storedRemote(t, svc, "smb-nas"); ok {
		t.Fatal("the remote was stored")
	}
}

func TestACloudAddressIsCompletedToWhereItsFilesAre(t *testing.T) {
	for _, c := range []struct{ provider, typed, want string }{
		{"nextcloud", "cloud.example.com", "https://cloud.example.com/remote.php/dav/files/anna%20b/"},
		{"nextcloud", "https://example.com/cloud/", "https://example.com/cloud/remote.php/dav/files/anna%20b/"},
		{"nextcloud", "https://cloud.example.com/remote.php/dav/files/x/", "https://cloud.example.com/remote.php/dav/files/x/"},
		{"owncloud", "http://nas:8080", "http://nas:8080/remote.php/webdav/"},
		{"seafile", "seafile.example.com", "https://seafile.example.com"},
		{"webdav", "https://nas.example.org/dav", "https://nas.example.org/dav"},
	} {
		p, err := findProvider(c.provider)
		if err != nil {
			t.Fatal(err)
		}
		if got := filesAddress(p, c.typed, "anna b"); got != c.want {
			t.Errorf("%s %s = %s, want %s", c.provider, c.typed, got, c.want)
		}
	}
}
