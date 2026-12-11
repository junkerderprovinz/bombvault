package api

import (
	"errors"
	"fmt"
	"strings"

	"github.com/junkerderprovinz/bombvault/internal/hostfs"
	"github.com/junkerderprovinz/bombvault/internal/paths"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

// A backup or off-site location is either a restic remote URL or a path
// relative to the "Host Data" mount (the host's /mnt by default, mounted at
// /host/user).
// The functions below turn paths.Resolve's sentinels for a local location into
// a message that tells the operator what to enter instead.

// errRepoPathGuidance tags a repo-location refusal that has to show the
// operator's own path to be useful, like errRestoreDestination. The path is the
// location they typed, not a secret, so the error bypasses the path scrubber.
var errRepoPathGuidance = errors.New("repository location refused")

// repoPathErr is errRepoPathGuidance for errors.Is and unwraps to the paths
// sentinel that caused it. suggest is the relative path to enter instead of an
// absolute one, which the page puts in its own sentence.
type repoPathErr struct {
	msg     string
	cause   error
	suggest string
}

func (e *repoPathErr) Error() string { return e.msg }

func (e *repoPathErr) Unwrap() error { return e.cause }

func (e *repoPathErr) Is(target error) bool { return target == errRepoPathGuidance }

// errNamedRepoOverlap refuses a location that is, holds or lies inside a
// repository set up under Repositories: the backups there would answer to two
// rows, and a target there would be the only copy that retention ages.
var errNamedRepoOverlap = errors.New("that location is a repository set up under Repositories in Settings, Storage locations, or lies inside or around one")

// errUnprefixedRemote refuses a location that looks like a remote without a
// restic prefix, which restic would take for a folder of that name under the
// mount root.
var errUnprefixedRemote = errors.New("this location looks like a remote but carries no restic prefix; an rclone remote needs rclone: in front of its name, as in rclone:myremote:bucket")

var errLocationNeeded = errors.New("a repository needs a location: a folder under the host mount, or a restic remote such as b2:bucket")

// errRestoreFolderRemote refuses a remote restore folder: restores land on
// this host.
var errRestoreFolderRemote = errors.New("restore folder must be a local path under the mount root")

// remoteURLHint ends both guidance messages so a refused local path does not
// read as "only local paths are supported".
const remoteURLHint = "or a restic remote URL (rest:, sftp:, s3:, b2:, rclone:)"

// hostRelativeSuggestion strips the host source root from an absolute host
// path, so "/mnt/remotes/nas/bombvault" becomes "remotes/nas/bombvault". A path
// outside that root only loses its leading slash, and on Windows the colon
// after its drive.
func hostRelativeSuggestion(sourceRoot, loc string) string {
	root := strings.TrimSuffix(sourceRoot, "/")
	if root != "" && strings.HasPrefix(loc, root+"/") {
		loc = strings.TrimPrefix(loc, root+"/")
	}
	return driveForm(strings.TrimLeft(loc, "/"))
}

// hostRootName names the mount in messages: the Unraid template's label plus the
// host path behind it. An instance installed on a computer has the whole
// computer under its root and no mount.
func hostRootName(sourceRoot string) string {
	if sourceRoot == "/" {
		return "the root folder of this computer"
	}
	if root := strings.TrimSuffix(sourceRoot, "/"); root != "" {
		return `the "Host Data" mount (` + root + ")"
	}
	return `the "Host Data" mount`
}

// repoPathError converts a paths.Resolve failure for a local repo location into
// the error resolveRepo returns. The two known sentinels get guidance; any other
// cause is wrapped plainly rather than dressed up as advice.
func repoPathError(sourceRoot, loc string, err error) error {
	switch {
	case errors.Is(err, paths.ErrAbsoluteSub):
		suggest := hostRelativeSuggestion(sourceRoot, loc)
		msg := fmt.Sprintf("%q is an absolute host path. Backup and off-site locations are relative to %s, so enter %q instead, %s.",
			loc, hostRootName(sourceRoot), suggest, remoteURLHint)
		if sourceRoot == "/" {
			msg = fmt.Sprintf("%q is a full path. Enter %q instead, %s.", loc, suggest, remoteURLHint)
		}
		return &repoPathErr{cause: err, suggest: suggest, msg: msg}
	case errors.Is(err, paths.ErrTraversal):
		return &repoPathErr{cause: err, msg: fmt.Sprintf(
			"%q points outside %s. Enter a path inside it, %s.",
			loc, hostRootName(sourceRoot), remoteURLHint)}
	}
	return fmt.Errorf("resolve repo path: %w", err)
}

// localPathRefusal is the refusal of a local location that does not resolve
// under the mount, worded as resolveRepo words it.
func localPathRefusal(mountRoot, sourceRoot, loc string) error {
	if _, err := paths.Resolve(mountRoot, loc); err != nil {
		return repoPathError(sourceRoot, loc, err)
	}
	return nil
}

// The refusals of a local location Windows cannot reach the way it is written.
var (
	errLocationNotOnDrive   = errors.New("a storage location on this computer is a folder on a drive, written like C/Users/Name/Backups")
	errLocationNetworkShare = errors.New("a network path cannot hold backups here. Map the share as a drive in Windows, then pick the folder on that drive")
)

// ErrNoLocation refuses a backup or an off-site copy of a section whose own
// repository has no location, before anything reaches restic.
var ErrNoLocation = errors.New("section has no storage location")

// codeNoLocation is the code a refusal by ErrNoLocation carries, which the page
// turns into a sentence in its language.
const codeNoLocation = "no-location"

// sectionNames are the labels the settings page gives the sections.
var sectionNames = map[string]string{
	"containers": "Containers",
	"vms":        "VMs",
	"flash":      "Flash",
	"config":     "Self-backup",
	"files":      "Folders",
	zfsDomain:    "ZFS datasets",
}

type noLocationErr struct{ domain string }

func (e *noLocationErr) Error() string {
	name := sectionNames[e.domain]
	return fmt.Sprintf("%s has no storage location yet. Open Settings, Storage locations and switch on a line for %s.", name, name)
}

func (e *noLocationErr) Is(target error) bool { return target == ErrNoLocation }

// sectionRepo resolves a section's own repository location, refusing an empty
// one: path.Clean would turn it into the mount root and call that a traversal.
// On a node it is the repository home placed the section at.
func (s *Service) sectionRepo(domain, loc string) (string, error) {
	p, placed, err := s.placedSection(domain)
	if err != nil {
		return "", err
	}
	if placed {
		return s.placedRepo(p), nil
	}
	if strings.TrimSpace(loc) == "" {
		return "", &noLocationErr{domain: domain}
	}
	return s.resolveRepo(loc)
}

// requireOwnLocation refuses a section without placement whose own folder is
// in use but has no location.
func (s *Service) requireOwnLocation(settings store.Settings, domain string) error {
	if strings.TrimSpace(domainPathRaw(domain, settings)) != "" {
		return nil
	}
	if off, err := s.localOff(domain); err == nil && off {
		return nil
	}
	return &noLocationErr{domain: domain}
}

// ownRepoFor resolves a domain's own repository, "" for a switched-off own
// folder without a location: that one has none, and its items' named
// repositories are still in use.
func (s *Service) ownRepoFor(settings store.Settings, domain string) (string, error) {
	own, err := s.repoFor(settings, domain, "local")
	if errors.Is(err, ErrNoLocation) && s.requireOwnLocation(settings, domain) == nil {
		return "", nil
	}
	return own, err
}

// errLinkOutOfMount refuses a stored path with a link above it that leads out of
// the host mount. A container that writes into its own share can plant such a
// link, and a backup would then read through it and a restore write through it.
var errLinkOutOfMount = errors.New("a link above this path leads out of the Host Data mount, so nothing is read or written through it. Remove the link or choose another path")

// refuseLinkOutOfMount holds stored paths to errLinkOutOfMount.
func (s *Service) refuseLinkOutOfMount(stored []string) error {
	for _, p := range stored {
		if err := paths.CheckStoredPath(s.cfg.HostMountRoot, p); err != nil {
			if errors.Is(err, paths.ErrLinkEscape) {
				return s.linkRefusal(p, err)
			}
			return err
		}
	}
	return nil
}

// linkRefusal is errLinkOutOfMount for folder, which err found behind a link.
// The desktop has no mount to speak of, so it names where the link leads.
func (s *Service) linkRefusal(folder string, err error) error {
	if linkErr, ok := errors.AsType[*paths.LinkError](err); ok && s.onDesktop() {
		return &linkOnTheWayErr{folder: hostfs.Native(folder), real: hostfs.Native(linkErr.Behind(folder))}
	}
	return fmt.Errorf("%s: %w", s.toHostPath(folder), errLinkOutOfMount)
}

// folderRefusal is the refusal of sub, a folder ResolveForWrite turned down
// with err. Anything but a link gets the generic words, which name no host
// path.
func (s *Service) folderRefusal(sub string, err error, generic string) error {
	if !errors.Is(err, paths.ErrLinkEscape) {
		return errors.New(generic)
	}
	folder, rErr := paths.Resolve(s.cfg.HostMountRoot, sub)
	if rErr != nil {
		return errors.New(generic)
	}
	return s.linkRefusal(folder, err)
}

// linkOnTheWayErr is errLinkOutOfMount on a desktop: the folder behind a link
// and, when the link can be read, where that folder really lies.
type linkOnTheWayErr struct {
	folder, real string
}

func (e *linkOnTheWayErr) Error() string {
	if e.real == "" {
		return fmt.Sprintf("%s is behind a link, and BombVault doesn't read or write through links. Choose the folder the link points to instead", e.folder)
	}
	return fmt.Sprintf("%s is behind a link, and BombVault doesn't read or write through links. The link points to %s. Choose that folder instead", e.folder, e.real)
}

func (e *linkOnTheWayErr) Unwrap() error { return errLinkOutOfMount }
