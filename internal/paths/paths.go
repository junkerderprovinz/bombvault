// Package paths provides in-app path containment under the host mount root.
package paths

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/junkerderprovinz/bombvault/internal/hostfs"
)

// ErrTraversal is returned when a sub path would escape the root.
var ErrTraversal = errors.New("paths: sub path escapes the root (traversal)")

// ErrAbsoluteSub is returned when sub is an absolute path.
var ErrAbsoluteSub = errors.New("paths: sub must be a relative path")

// Resolve joins root and sub, cleans the result and checks that it lies
// strictly inside root. It rejects an absolute sub and one that escapes root
// after cleaning, such as "../etc" or "a/../../etc".
//
// The paths are container-internal Linux paths, so the path package is right
// on any build OS.
func Resolve(root, sub string) (string, error) {
	if strings.HasPrefix(sub, "/") {
		return "", ErrAbsoluteSub
	}

	cleanRoot := path.Clean(root)
	cleaned := path.Clean(cleanRoot + "/" + sub)
	if !below(cleanRoot, cleaned) {
		return "", ErrTraversal
	}
	return cleaned, nil
}

// below reports whether the cleaned path p lies strictly inside the cleaned
// root. The separator after root keeps /host/user from matching
// /host/user2/foo, and "/" is the one root that already ends in it.
func below(root, p string) bool {
	return p != root && strings.HasPrefix(p, strings.TrimSuffix(root, "/")+"/")
}

// ErrLinkEscape is returned when a link below the root leads out of it.
var ErrLinkEscape = errors.New("paths: a link leads out of the root")

// LinkError is ErrLinkEscape with the link a path ran into and, when the link
// can be read, the folder it leads to.
type LinkError struct {
	Link   string
	Target string
}

// Behind is where p, the link or a path below it, lies once the link is
// followed, "" when that is not known.
func (e *LinkError) Behind(p string) string {
	rest, ok := strings.CutPrefix(p, e.Link)
	if e.Target == "" || !ok || (rest != "" && !strings.HasPrefix(rest, "/")) {
		return ""
	}
	return path.Join(e.Target, rest)
}

func (e *LinkError) Error() string { return ErrLinkEscape.Error() + ": " + e.Link }
func (e *LinkError) Unwrap() error { return ErrLinkEscape }

// ResolveForWrite is Resolve for a folder that is about to be written to. A
// container that writes into its own share can plant a link there, so the
// part of the path that exists has to stay inside root once its links are
// followed. Under the root of a whole computer it stops at a link another
// user could have made.
func ResolveForWrite(root, sub string) (string, error) {
	p, err := Resolve(root, sub)
	if err != nil {
		return "", err
	}
	if path.Clean(root) == "/" {
		if err := refuseLinksOnTheWay(p); err != nil {
			return "", err
		}
	}
	realRoot, err := filepath.EvalSymlinks(hostfs.Native(root))
	if errors.Is(err, fs.ErrNotExist) {
		return p, nil
	}
	if err != nil {
		return "", err
	}
	hops := 0
	for existing := p; ; {
		real, err := filepath.EvalSymlinks(hostfs.Native(existing))
		if errors.Is(err, fs.ErrNotExist) {
			// A link whose target is missing has no real path to check, so the
			// check goes on at the place the link leads to.
			next, dangling, lErr := danglingLinkTarget(existing)
			if lErr != nil {
				return "", lErr
			}
			if dangling {
				if hops++; hops > maxLinkHops {
					return "", ErrLinkEscape
				}
				existing = next
				continue
			}
			existing = path.Dir(existing)
			continue
		}
		if err != nil {
			return "", err
		}
		// On Windows the root's real path is a bare separator that no drive
		// path is relative to, so under it a link only escapes to a place
		// without a virtual name, such as a network share.
		if path.Clean(root) == "/" {
			if hostfs.Virtual(real) == "" {
				return "", ErrLinkEscape
			}
			return p, nil
		}
		rel, err := filepath.Rel(realRoot, real)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || (rel == "." && existing == p) {
			return "", ErrLinkEscape
		}
		return p, nil
	}
}

// maxLinkHops bounds how many missing-target links one path may run through,
// which ends a loop of them.
const maxLinkHops = 40

// danglingLinkTarget reports whether p is a link and, if so, where it leads.
// A target on no drive is out of reach of every root.
func danglingLinkTarget(p string) (string, bool, error) {
	native := hostfs.Native(p)
	fi, err := os.Lstat(native)
	if err != nil || fi.Mode()&fs.ModeSymlink == 0 {
		return "", false, nil
	}
	target, err := os.Readlink(native)
	if err != nil {
		return "", false, err
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(filepath.Dir(native), target)
	}
	next := hostfs.Virtual(filepath.Clean(target))
	if next == "" {
		return "", true, ErrLinkEscape
	}
	return next, true, nil
}

// refuseLinksOnTheWay walks the part of p that exists from the top and stops
// at a link someone else could have planted. Under the root of a whole
// computer every link stays inside the root, so where it leads proves nothing.
func refuseLinksOnTheWay(p string) error {
	at := ""
	for _, name := range strings.Split(strings.TrimPrefix(p, "/"), "/") {
		at += "/" + name
		fi, err := os.Lstat(hostfs.Native(at))
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if linkToRefuse(fi) {
			return &LinkError{Link: at, Target: linkTarget(at)}
		}
	}
	return nil
}

// linkTarget is the folder the link at at leads to, "" when the link cannot
// be read or leads to no drive.
func linkTarget(at string) string {
	native := hostfs.Native(at)
	target, err := os.Readlink(native)
	if err != nil {
		return ""
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(filepath.Dir(native), target)
	}
	return hostfs.Virtual(filepath.Clean(target))
}

// CheckStoredPath is ResolveForWrite for an absolute path stored earlier, which
// a link can lead out of root at any time after it was checked. A path outside
// root is left to the checks that know what it is.
func CheckStoredPath(root, absPath string) error {
	cleanRoot := filepath.ToSlash(path.Clean(root))
	cleaned := filepath.ToSlash(path.Clean(absPath))
	if !below(cleanRoot, cleaned) {
		return nil
	}
	_, err := ResolveForWrite(root, strings.TrimPrefix(cleaned[len(cleanRoot):], "/"))
	return err
}

// Within reports whether absPath is absolute and lies strictly inside root.
// Restore uses it to re-check stored appdata paths before writing to them.
func Within(root, absPath string) bool {
	if !strings.HasPrefix(absPath, "/") {
		return false
	}
	return below(path.Clean(root), path.Clean(absPath))
}

// EnsureDir creates path and all parents with mode 0o700. Like the other
// helpers below it takes path in virtual form too (see hostfs.Native).
func EnsureDir(path string) error {
	return os.MkdirAll(hostfs.Native(path), 0o700)
}

// EnsureDirReadable creates path and sets it to 0o755, so a restore target on
// a user share such as /mnt/user stays readable for the operator's non-root
// SMB user. The Chmod covers what a umask strips from MkdirAll's mode, and an
// existing 0o700 directory.
func EnsureDirReadable(path string) error {
	path = hostfs.Native(path)
	if err := os.MkdirAll(path, 0o755); err != nil { //nolint:gosec // G301: restore target on a user-visible share must be operator-readable
		return err
	}
	return os.Chmod(path, 0o755) //nolint:gosec // G302: must be readable by the non-root share user
}

// ErrNotEmpty is returned by EnsureEmptyDir for a path that holds something.
var ErrNotEmpty = errors.New("paths: the folder is not empty")

// EnsureEmptyDir creates dir like EnsureDirReadable, or accepts an empty
// directory that is already there and leaves its mode alone. A file, a link
// or a directory with anything in it returns ErrNotEmpty.
func EnsureEmptyDir(dir string) error {
	dir = hostfs.Native(dir)
	if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil { //nolint:gosec // G301: restore target on a user-visible share must be operator-readable
		return err
	}
	err := os.Mkdir(dir, 0o755) //nolint:gosec // G301: as above
	if err == nil {
		return os.Chmod(dir, 0o755) //nolint:gosec // G302: as above
	}
	if !errors.Is(err, fs.ErrExist) {
		return err
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return ErrNotEmpty
	}
	f, err := os.Open(dir) //nolint:gosec // G304: dir is resolved under the host mount by the caller
	if err != nil {
		return err
	}
	defer f.Close() //nolint:errcheck // read-only
	if _, err := f.Readdirnames(1); !errors.Is(err, io.EOF) {
		if err == nil {
			return ErrNotEmpty
		}
		return err
	}
	return nil
}

// EmptyOrMissing reports whether nothing is at dir, or an empty directory.
func EmptyOrMissing(dir string) bool {
	dir = hostfs.Native(dir)
	entries, err := os.ReadDir(dir)
	if err == nil {
		return len(entries) == 0
	}
	// Windows fails to read a file as a directory with the error of a missing path.
	_, err = os.Stat(dir)
	return errors.Is(err, fs.ErrNotExist)
}
