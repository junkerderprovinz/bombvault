package platform

import (
	"context"
	"os"
	"path/filepath"
)

// Android implements Platform for BombVault running standalone on a phone,
// where the folders of the shared storage are what it backs up. The
// storage's root is the host mount root.
type Android struct{}

var _ Platform = Android{}

func (Android) Kind() Kind { return KindAndroid }

// AppdataFallback returns "", as a phone runs no containers.
func (Android) AppdataFallback(_, _ string) string { return "" }

// ForeignContainerDestBase returns the host mount root itself.
func (Android) ForeignContainerDestBase(hostMountRoot string) string { return hostMountRoot }

// ForeignVMDestBase returns the host mount root itself.
func (Android) ForeignVMDestBase(hostMountRoot string) string { return hostMountRoot }

// ReconcileContainerUpdateStatus does nothing; there is no container UI.
func (Android) ReconcileContainerUpdateStatus(context.Context, SSHRunner, string) error {
	return nil
}

// AndroidShortcuts are the folders of the shared storage the folder window
// offers first, relative to its root.
func AndroidShortcuts() []string {
	return []string{"DCIM", "Pictures", "Documents", "Download", "Android/media/com.whatsapp/WhatsApp/Media"}
}

// UseTools makes the rclone program at rclone findable by restic, which asks
// for it by the name rclone alone. The app ships its programs under library
// names, so the name gets a link in a folder of the data folder that goes
// first on PATH. An empty rclone leaves PATH as it is.
func UseTools(dataDir, rclone string) error {
	if rclone == "" {
		return nil
	}
	dir := filepath.Join(dataDir, "tools")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	link := filepath.Join(dir, "rclone")
	if err := os.Remove(link); err != nil && !os.IsNotExist(err) {
		return err
	}
	if err := os.Symlink(rclone, link); err != nil {
		return err
	}
	return os.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}
