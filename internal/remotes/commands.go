package remotes

import (
	"errors"
	"regexp"
	"strings"
)

// commandOption matches the options that make rclone start a program on this
// computer, or read one from a file as an AWS credentials file can name it. The
// last three count for the whole process, and rclone reads them from any remote
// under a global. or override. key.
const commandOption = `(?:(?:global|override)\.)?(?:ssh|bearer_token_command|shared_credentials_file|metadata_mapper|password_command|name_transform)`

var (
	commandRe = regexp.MustCompile(`(?i)^` + commandOption + `$`)
	inlineRe  = regexp.MustCompile(`(?i),` + commandOption + `=`)
	// optionRe is what a key of a remote looks like. A key with a = in it
	// would name another option once it stands in the environment.
	optionRe = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)
	// variableRe is a reference rclone's config reader fills in from another
	// line, which can put an option together from harmless parts.
	variableRe = regexp.MustCompile(`%\([^)]+\)s`)
)

// ErrCommand refuses a remote that makes rclone start a program. Locations and
// settings also come from paired instances and from files, and neither may run
// anything here.
var ErrCommand = errors.New("this rclone option starts a program on this computer, which BombVault does not allow")

// InlineCommand reports whether a remote given inline, such as
// ":sftp,host=nas:folder", names a program to start, also inside a remote it
// wraps.
func InlineCommand(remote string) bool { return inlineRe.MatchString(remote) }

// DropCommands takes the lines out of an rclone config that make rclone start
// a program own does not start already, and returns how many there were.
func DropCommands(conf, own string) (string, int) {
	known := map[string]bool{}
	for line := range strings.SplitSeq(own, "\n") {
		if key, value := configLine(line); commandRe.MatchString(key) {
			known[strings.ToLower(key)+"="+value] = true
		}
	}
	var kept strings.Builder
	dropped := 0
	for line := range strings.SplitAfterSeq(conf, "\n") {
		key, value := configLine(line)
		if commandRe.MatchString(key) && !known[strings.ToLower(key)+"="+value] || key != "" && (InlineCommand(value) || variableRe.MatchString(value)) {
			dropped++
			continue
		}
		kept.WriteString(line)
	}
	return kept.String(), dropped
}

// configLine splits a line the way rclone's config reader does, which takes a
// colon as well as = and a key in quotes. Section headers and comments have no
// key.
func configLine(line string) (key, value string) {
	line = strings.TrimSpace(line)
	i := strings.IndexAny(line, "=:")
	if i < 0 || strings.ContainsRune("#;[", rune(line[0])) {
		return "", ""
	}
	return strings.Trim(line[:i], " \t\"`"), strings.TrimSpace(line[i+1:])
}
