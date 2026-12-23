package remotes

import (
	"regexp"
	"strings"
)

var (
	plainKeyRe   = regexp.MustCompile(`^[A-Za-z0-9_]+$`)
	inlineListRe = regexp.MustCompile(`,|(^|[\s"=]):`)
)

// RunsCommand reports whether rclone starts a program on this machine, or a
// remote described inside the value, because of an option. The commands of an
// SFTP remote that end in sum_command run at the far end.
func RunsCommand(name, value string) bool {
	name, value = strings.ToLower(strings.TrimSpace(name)), strings.TrimSpace(value)
	switch {
	case value == "":
		return false
	case name == "remote":
		return InlineRemote(value)
	case name == "upstreams", name == "remotes":
		return inlineListRe.MatchString(value)
	case name == "ssh", name == "shared_credentials_file", strings.Contains(name, "metadata_mapper"):
		return true
	}
	return strings.HasSuffix(name, "_command") && !strings.HasSuffix(name, "sum_command") && name != "server_command"
}

// InlineRemote reports whether a location carries options of its own, as
// rclone::sftp,ssh=x:path and rclone:nas,host=x:path do.
func InlineRemote(location string) bool {
	location = strings.TrimPrefix(strings.TrimSpace(location), "rclone:")
	if strings.HasPrefix(location, "/") {
		return false
	}
	remote, _, _ := strings.Cut(location, ":")
	return strings.HasPrefix(location, ":") || strings.Contains(remote, ",")
}

// PlainConf reports whether a config only describes remotes of its own. It is
// not plain when a remote starts a program or borrows from another one, which
// rclone allows by a second header for the same name and by a name such as
// nas.copy, whose missing options come from nas. Anything in a form only
// rclone's own parser reads, such as a quoted key or key: value, is not plain
// either.
func PlainConf(conf string) bool {
	for line := range strings.SplitSeq(conf, "\n") {
		line = strings.TrimRight(line, " \t\r")
		if m := sectionHeaderRe.FindStringSubmatch(line); m != nil {
			if strings.Contains(m[1], ".") || strings.TrimSpace(m[1]) != m[1] {
				return false
			}
			continue
		}
		line = strings.TrimSpace(line)
		if line == "" || line[0] == '#' || line[0] == ';' {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		key, value = strings.TrimSpace(key), strings.TrimSpace(value)
		if !ok || !plainKeyRe.MatchString(key) || strings.Contains(value, "%(") ||
			strings.HasPrefix(value, `"`) || strings.HasPrefix(value, "`") || RunsCommand(key, value) {
			return false
		}
	}
	return true
}

// SecretGoesAlong reports whether changing a remote from stored to options
// would use a secret the form left empty for a remote that says something
// else. fixed holds what the provider sets whatever the form says.
func SecretGoesAlong(b Backend, stored, form, options, fixed map[string]string) bool {
	typed := func(name string) bool { return strings.TrimSpace(form[name]) != "" }
	kept := false
	for name, value := range stored {
		if value != "" && value != "true" && value != "false" && holdsSecret(b, name) && !typed(name) {
			kept = true
			break
		}
	}
	if !kept {
		return false
	}
	changed := func(name string) bool {
		_, set := fixed[name]
		return options[name] != stored[name] && !set && (!holdsSecret(b, name) || !typed(name))
	}
	for name := range options {
		if changed(name) {
			return true
		}
	}
	for name := range stored {
		if changed(name) {
			return true
		}
	}
	return false
}

func holdsSecret(b Backend, name string) bool {
	if PasswordOption(b, name) {
		return true
	}
	for _, place := range []string{"_url", "_endpoint", "_file", "_command", "host_keys"} {
		if strings.HasSuffix(name, place) {
			return false
		}
	}
	return secretNameRe.MatchString(name)
}
