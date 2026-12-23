package remotes

import (
	"maps"
	"testing"
)

func TestPlainConf(t *testing.T) {
	for conf, want := range map[string]bool{
		"": true,
		"# note\n; note\n[nas]\ntype = sftp\nhost = nas.example\nmd5sum_command = md5sum\nserver_command = sftp\n": true,
		"[c]\ntype = crypt\nremote = nas:a,b\npassword = x\n":                                                      true,
		"[u]\ntype = union\nupstreams = nas:a other:b\n":                                                           true,
		"[x]\ntype = sftp\nssh = sh -c id\n":                                                                       false,
		"[x]\ntype = sftp\nSSH = sh -c id\n":                                                                       false,
		"[x]\ntype = sftp\nssh: sh -c id\n":                                                                        false,
		"[x]\ntype = sftp\n\"ssh\" = sh -c id\n":                                                                   false,
		"[x]\ntype = sftp\r\nssh = sh -c id\r\n":                                                                   false,
		"[x]\ntype = webdav\nbearer_token_command = id\n":                                                          false,
		"[x]\ntype = s3\nshared_credentials_file = /data/aws\n":                                                    false,
		"[x]\ntype = local\noverride.metadata_mapper = id\n":                                                       false,
		"[x]\ntype = alias\nremote = :sftp,ssh=id:/\n":                                                             false,
		"[x]\ntype = alias\nremote = nas,host=other:/\n":                                                           false,
		"[x]\ntype = alias\nremote = \"nas,host=other:/\"\n":                                                       false,
		"[x]\ntype = alias\nremote = %(y)s\n":                                                                      false,
		"[u]\ntype = union\nupstreams = nas:a :sftp,ssh=id:/\n":                                                    false,
		"[x]\ntype = alias\nremote = a:\n [nas]\nhost = other\n":                                                   false,
		"[nas ]\nhost = other\n":                                                                                   false,
		"[nas.copy]\ntype = sftp\nhost = other\n":                                                                  false,
		"[u]\ntype = combine\nupstreams = a=:local:/\n":                                                            false,
	} {
		if got := PlainConf(conf); got != want {
			t.Errorf("%q: %v", conf, got)
		}
	}
}

func TestInlineRemote(t *testing.T) {
	for location, want := range map[string]bool{
		"rclone:nas:a,b":               false,
		"rclone:nas:":                  false,
		"rest:https://nas.example/a,b": false,
		"/mnt/user/a,b:c":              false,
		"rclone::sftp,ssh=id:x":        true,
		"rclone::local:/x":             true,
		"rclone:nas,host=other:x":      true,
		"nas,host=other:x":             true,
	} {
		if got := InlineRemote(location); got != want {
			t.Errorf("%s: %v", location, got)
		}
	}
}

func TestSecretGoesAlong(t *testing.T) {
	webdav := Backend{Options: []Option{{Name: "url"}, {Name: "user", Secret: true}, {Name: "pass", Secret: true, Password: true}}}
	stored := map[string]string{"url": "https://nas.example", "user": "tower", "pass": "sealed", "vendor": "other", "auth_url": "https://nas.example/auth"}
	with := func(changes map[string]string) map[string]string {
		out := maps.Clone(stored)
		maps.Copy(out, changes)
		return out
	}
	for name, c := range map[string]struct {
		stored, form, options map[string]string
		want                  bool
	}{
		"nothing changed":        {stored, map[string]string{"url": "https://nas.example"}, stored, false},
		"another address":        {stored, map[string]string{"url": "https://other"}, with(map[string]string{"url": "https://other"}), true},
		"another token address":  {stored, map[string]string{"auth_url": "https://other"}, with(map[string]string{"auth_url": "https://other"}), true},
		"a password":             {stored, map[string]string{"pass": "typed"}, with(map[string]string{"pass": "obscured"}), false},
		"address and password":   {stored, map[string]string{"url": "https://other", "pass": "typed"}, with(map[string]string{"url": "https://other", "pass": "obscured"}), false},
		"what the provider sets": {stored, map[string]string{"url": "https://nas.example"}, with(map[string]string{"vendor": "fixed"}), false},
		"no secret":              {map[string]string{"url": "a", "key_file": "/config/key"}, map[string]string{"url": "b"}, map[string]string{"url": "b", "key_file": "/config/key"}, false},
	} {
		if got := SecretGoesAlong(webdav, c.stored, c.form, c.options, map[string]string{"vendor": "fixed"}); got != c.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}
