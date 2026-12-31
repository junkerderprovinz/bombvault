package dbdump

import (
	"path"
	"strings"
)

// The variables the scripts read about how the server was started. They reach
// an exec through its environment, never through its arguments, because one of
// them can be the password.
const (
	envServerPassword = "BV_SERVER_PASSWORD" //nolint:gosec // G101: a variable name, not a password
	envServerPort     = "BV_SERVER_PORT"
	envServerSocket   = "BV_SERVER_SOCKET"
	envServerConfig   = "BV_SERVER_CONFIG"
	envReplicaHost    = "BV_REPLICA_HOST"
)

// ServerEnv is what the scripts of an engine have to know about the command
// the container starts its server with, as variables for the exec. A Redis
// password usually stands nowhere else: the running server hides its own
// arguments from /proc. command is the container's entrypoint followed by its
// command, and env its environment, for the variables a shell line in it uses.
func ServerEnv(e Engine, command, env []string) []string {
	flags := map[string]string{}
	switch e {
	case EngineRedis, EngineValkey:
		flags["--requirepass"] = envServerPassword
		flags["--port"] = envServerPort
		flags["--unixsocket"] = envServerSocket
	case EngineMongoDB:
		flags["--port"] = envServerPort
	default:
		return nil
	}

	words := serverWords(command, env)
	if e == EngineRedis {
		words = append(words, shellWords(envValue(env, "REDIS_ARGS"), env)...)
	}
	found := map[string]string{}
	for i, word := range words {
		flag, value, joined := strings.Cut(word.text, "=")
		name, known := flags[flag]
		switch {
		case !known:
			if e != EngineMongoDB && path.Ext(word.text) == ".conf" {
				found[envServerConfig] = word.text
			}
			continue
		case joined:
			found[name] = value
		case i+1 == len(words):
			continue
		case words[i+1].file:
			found[name+"_FILE"] = words[i+1].text
		default:
			found[name] = words[i+1].text
		}
	}

	var out []string
	for _, name := range []string{envServerPassword, envServerPassword + "_FILE", envServerPort, envServerSocket, envServerConfig} {
		if found[name] != "" {
			out = append(out, name+"="+found[name])
		}
	}
	return out
}

// ReplicaHostEnv names the member a replica set of one is set up with again
// after its data folder was emptied, the address the apps already use.
func ReplicaHostEnv(host string) string { return envReplicaHost + "=" + host }

// word is one argument of the server. file says that text is the path of a
// file whose content is the argument.
type word struct {
	text string
	file bool
}

// serverWords splits the script of an "sh -c" command into the arguments the
// shell would hand on, and passes any other command through as it is.
func serverWords(command, env []string) []word {
	var words []word
	for i := 0; i < len(command); i++ {
		if command[i] == "-c" && i > 0 && strings.HasSuffix(path.Base(command[i-1]), "sh") && i+1 < len(command) {
			i++
			words = append(words, shellWords(command[i], env)...)
			continue
		}
		words = append(words, word{text: command[i]})
	}
	return words
}

// shellWords splits a shell line at blanks outside quotes and resolves the
// forms people pass a password with: a variable, one with a default, and
// $(cat file).
func shellWords(line string, env []string) []word {
	var (
		words []word
		cur   word
		open  bool
		quote byte
	)
	for i := 0; i < len(line); {
		c := line[i]
		switch {
		case quote != '\'' && c == '\\' && i+1 < len(line):
			cur.text += string(line[i+1])
			open = true
			i += 2
			continue
		case quote != 0 && c == quote:
			quote = 0
		case quote == 0 && (c == '\'' || c == '"'):
			quote, open = c, true
		case quote == 0 && strings.IndexByte(" \t\r\n;&|", c) >= 0:
			if open {
				words = append(words, cur)
			}
			cur, open = word{}, false
		case quote != '\'' && c == '$':
			text, file, size := expand(line[i:], env)
			cur.text += text
			cur.file = file
			open = true
			i += size
			continue
		default:
			cur.text += string(c)
			open = true
		}
		i++
	}
	if open {
		words = append(words, cur)
	}
	return words
}

// expand resolves the expansion s starts with and returns how much of s it
// covers. What it does not know stays as written.
func expand(s string, env []string) (text string, file bool, size int) {
	if strings.HasPrefix(s, "$(") {
		end := strings.IndexByte(s, ')')
		if end < 0 {
			return s, false, len(s)
		}
		inner := strings.TrimSpace(s[2:end])
		if name, ok := strings.CutPrefix(inner, "cat "); ok {
			return strings.Trim(strings.TrimSpace(name), `"'`), true, end + 1
		}
		return s[:end+1], false, end + 1
	}
	if strings.HasPrefix(s, "${") {
		end := strings.IndexByte(s, '}')
		if end < 0 {
			return s, false, len(s)
		}
		name, fallback, _ := strings.Cut(s[2:end], ":-")
		if value := envValue(env, name); value != "" {
			return value, false, end + 1
		}
		return fallback, false, end + 1
	}
	end := 1
	for end < len(s) && (s[end] == '_' || s[end] >= '0' && s[end] <= '9' || s[end] >= 'A' && s[end] <= 'Z' || s[end] >= 'a' && s[end] <= 'z') {
		end++
	}
	if end == 1 {
		return "$", false, 1
	}
	return envValue(env, s[1:end]), false, end
}
