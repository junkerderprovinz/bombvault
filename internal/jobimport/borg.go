package jobimport

import (
	"path"
	"strings"
)

// borgStyles are the pattern styles Borg selects with a two letter prefix.
var borgStyles = map[string]bool{"fm": true, "sh": true, "re": true, "pp": true, "pf": true}

// borgExclude translates one Borg exclude pattern into a restic one. style is
// what a pattern without a prefix is: fm in an exclude list, sh in a patterns
// file.
func borgExclude(p, style string) (string, bool) {
	if len(p) > 3 && p[2] == ':' && borgStyles[p[:2]] {
		style, p = p[:2], p[3:]
	}
	// A pattern that would match everything is never taken, and a home
	// folder is unknown here.
	if strings.HasPrefix(p, "~") || strings.Trim(p, "/*") == "" {
		return "", false
	}
	// Borg drops a leading slash and matches from the root.
	anchored := "/" + strings.Trim(p, "/")
	switch style {
	case "pp", "pf":
		if hasWildcard(p) {
			return "", false
		}
		return anchored, true
	case "sh":
		// Brace lists and negated classes have no counterpart in restic.
		if strings.ContainsAny(p, "{}") || strings.Contains(p, "[!") {
			return "", false
		}
		return anchored, true
	case "fm":
		if !hasWildcard(p) {
			return anchored, true
		}
		if strings.Contains(p, "[!") {
			return "", false
		}
		return namePattern(p)
	}
	return "", false
}

// borgExcludes adds the patterns of an exclude list, noting each one restic
// cannot match the same way.
func (j *Job) borgExcludes(patterns []string) {
	for _, p := range patterns {
		p = strings.TrimSpace(p)
		if p == "" || p[0] == '#' {
			continue
		}
		if e, ok := borgExclude(p, "fm"); ok {
			j.Excludes = append(j.Excludes, e)
		} else {
			j.note(NoteFilter, p)
		}
	}
}

// borgPatterns reads the lines of a Borg patterns file. A root is a folder to
// back up, an exclusion is translated, and an include rule is noted, since
// the first rule that matches decides and a list of restic excludes has no
// order.
func (j *Job) borgPatterns(lines []string) {
	style := "sh"
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" || line[0] == '#' {
			continue
		}
		kind, rest, _ := strings.Cut(line, " ")
		rest = strings.TrimSpace(rest)
		switch kind {
		case "R":
			j.Sources = append(j.Sources, slashPath(rest))
		case "P":
			style = rest
		case "-", "!":
			if e, ok := borgExclude(rest, style); ok {
				j.Excludes = append(j.Excludes, e)
			} else {
				j.note(NoteFilter, line)
			}
		case "+":
			j.note(NoteInclude, line)
		default:
			j.note(NoteFilter, line)
		}
	}
}

// borgDestination reads a Borg repository location the way Borg 1 does, where
// one slash after the host of an ssh:// URL starts an absolute path. A Borg
// repository is no place for other files, so BombVault's goes next to it, in
// the folder that holds it.
func borgDestination(repo string) (Destination, []Note) {
	repo = strings.TrimSpace(repo)
	repo = strings.TrimPrefix(repo, "file://")
	switch {
	case strings.HasPrefix(repo, "/") || hasDrive(repo):
		return Destination{Kind: KindLocal, Path: path.Dir(slashPath(repo))}, nil
	case !strings.Contains(repo, ":"):
		// A relative path or one below a home folder: where it lies depends
		// on where borg ran.
		return Destination{}, []Note{{Code: NoteDestination}}
	case strings.HasPrefix(repo, "rclone:"):
		remote, folder, _ := strings.Cut(strings.TrimPrefix(repo, "rclone:"), ":")
		return Destination{Kind: KindRclone, Location: "rclone:" + remote + ":" + underSubfolder(parentDir(folder))},
			[]Note{{Code: NoteRcloneRemote, Detail: remote}}
	}
	scheme, rest, isURL := strings.Cut(repo, "://")
	if !isURL || strings.Contains(scheme, ":") {
		scheme, _, _ = strings.Cut(repo, ":")
		if scheme == "s3" || scheme == "b2" {
			return Destination{}, []Note{{Code: NoteDestination, Detail: scheme}}
		}
		// Borg 1's user@host:path, below the login's home unless absolute.
		host, folder, _ := strings.Cut(repo, ":")
		for _, home := range []string{"/./", "/~/", "./", "~/"} {
			if rel, ok := strings.CutPrefix(folder, home); ok {
				folder = rel
				break
			}
		}
		if strings.HasPrefix(folder, "~") || strings.HasPrefix(folder, "/~") {
			return Destination{}, []Note{{Code: NoteDestination, Detail: "ssh"}}
		}
		return borgSSH(host, folder, true)
	}
	host, folder, _ := strings.Cut(rest, "/")
	switch scheme {
	case "ssh":
		switch {
		case strings.HasPrefix(folder, "./"), strings.HasPrefix(folder, "~/"):
			folder = folder[2:]
		case strings.HasPrefix(folder, "~"):
			return Destination{}, []Note{{Code: NoteDestination, Detail: scheme}}
		default:
			folder = path.Clean("/" + folder)
		}
		return borgSSH(host, folder, true)
	case "sftp":
		return borgSSH(host, folder, false)
	}
	return Destination{}, []Note{{Code: NoteDestination, Detail: scheme}}
}

// borgSSH is the SFTP location next to a repository Borg reached over SSH.
// Borg runs its own program on the other end there, so the server has to
// offer SFTP as well for BombVault.
func borgSSH(host, repo string, borgServe bool) (Destination, []Note) {
	host, user, _ := splitUserinfo(host)
	if user != "" {
		host = user + "@" + host
	}
	notes := []Note{{Code: NoteSSHKey}}
	if borgServe {
		notes = append(notes, Note{Code: NoteBorgServer})
	}
	return sftpDestination(host, parentDir(repo)), notes
}

// parentDir is the folder that holds p, empty for one directly in the
// starting folder.
func parentDir(p string) string {
	d := path.Dir(strings.TrimRight(p, "/"))
	if d == "." {
		return ""
	}
	return d
}
