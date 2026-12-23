package remotes

import (
	"errors"
	"testing"
)

func TestADraftCannotNameAProgramToStart(t *testing.T) {
	r := &Rclone{backends: fixture(t)}
	for backend, settings := range map[string]map[string]string{
		"webdav": {"bearer_token_command": "touch /tmp/x"},
		"sftp":   {"SSH": "touch /tmp/x"},
		"drive":  {"global.metadata_mapper": "touch /tmp/x"},
		"s3":     {"override.password_command": "touch /tmp/x"},
		"b2":     {"Global.Name_Transform": "all,command=touch"},
		"smb":    {"ssh=touch /tmp/x\x00": "1"},
	} {
		if _, err := r.Settings(t.Context(), Draft{Backend: backend, Settings: settings}); err == nil {
			t.Errorf("%s took %v", backend, settings)
		}
	}
}

func TestADraftKeepsTheProgramItsSavedRemoteStarts(t *testing.T) {
	r := &Rclone{backends: fixture(t)}
	saved := map[string]string{"ssh": "ssh -J jump box"}
	got, err := r.Settings(t.Context(), Draft{Backend: "sftp", Stored: saved, Settings: map[string]string{"ssh": saved["ssh"], "user": "me"}})
	if err != nil || got["ssh"] != saved["ssh"] {
		t.Fatalf("settings = %v, %v", got, err)
	}
	if _, err := r.Settings(t.Context(), Draft{Backend: "sftp", Stored: saved, Settings: map[string]string{"ssh": "touch /tmp/x"}}); !errors.Is(err, ErrCommand) {
		t.Errorf("another program = %v, want a refusal", err)
	}
}

func TestInlineCommand(t *testing.T) {
	for loc, want := range map[string]bool{
		":sftp,ssh=touch /tmp/x:":                        true,
		`:webdav,url="http://a",Bearer_Token_Command=x:`: true,
		"box,global.metadata_mapper=x:bucket":            true,
		`:crypt,remote=":sftp,ssh=x:":`:                  true,
		`:alias,remote=":sftp,host=a,ssh=""x y"":":`:     true,
		":sftp,host=ssh,user=me:backups":                 false,
		"box:folder/ssh=old":                             false,
		":s3,provider=AWS,env_auth:bucket":               false,
	} {
		if got := InlineCommand(loc); got != want {
			t.Errorf("InlineCommand(%q) = %v, want %v", loc, got, want)
		}
	}
}

func TestDropCommands(t *testing.T) {
	conf := "[box]\ntype = sftp\nhost = nas\nssh = touch /tmp/x\n" +
		"[dav]\ntype = webdav\n\"bearer_token_command\" : touch /tmp/x\n  GLOBAL.password_command=touch /tmp/x\n" +
		"[all]\ntype = union\nupstreams = \"a=:sftp,ssh=touch:\"\n" +
		"[parts]\ntype = alias\nx = sh\nremote = :sftp,s%(x)s=touch:\n" +
		"[jump]\ntype = sftp\nssh = ssh -J jump box\n"
	own := "[mine]\ntype = sftp\nssh = ssh -J jump box\n"
	want := "[box]\ntype = sftp\nhost = nas\n[dav]\ntype = webdav\n[all]\ntype = union\n[parts]\ntype = alias\nx = sh\n[jump]\ntype = sftp\nssh = ssh -J jump box\n"
	got, dropped := DropCommands(conf, own)
	if got != want {
		t.Errorf("config =\n%s\nwant\n%s", got, want)
	}
	if dropped != 5 {
		t.Errorf("dropped %d lines, want 5", dropped)
	}
	if got, dropped := DropCommands(own, ""); dropped != 1 || got != "[mine]\ntype = sftp\n" {
		t.Errorf("on a new instance = %q, %d dropped", got, dropped)
	}
}
