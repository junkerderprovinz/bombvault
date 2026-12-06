package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// NativePaths are where a node installed on a computer keeps its files.
type NativePaths struct {
	// DataDir holds the database, the restic cache and the certificates.
	DataDir string
	// KeyFile holds the node's APP_KEY.
	KeyFile string
	// HostMountRoot is the folder everything the node backs up lies under.
	HostMountRoot string
}

// LoadNative is the configuration of a node installed on a computer rather
// than in a container. It reads no environment: the computer has no Docker
// host to look for and no libvirt or Unraid flash to reach.
func LoadNative(p NativePaths) (Config, error) {
	raw, err := os.ReadFile(p.KeyFile)
	if err != nil {
		return Config{}, fmt.Errorf("read the node's key: %w", err)
	}
	key := strings.TrimSpace(string(raw))
	if !appKeyRe.MatchString(key) {
		return Config{}, fmt.Errorf("the node's key in %s is not 64 lowercase hex characters", p.KeyFile)
	}
	return Config{
		AppKey:  key,
		DataDir: p.DataDir,
		// What the node backs up lies at the same path for it and for the
		// computer, so nothing is translated.
		HostMountRoot:    p.HostMountRoot,
		HostSourceRoot:   p.HostMountRoot,
		DataRootSegments: defaultDataRootSegments,
		PlatformOverride: "desktop",
		BindHost:         "127.0.0.1",
		Port:             3000,
		HTTPSPort:        3443,
		Mode:             ModeNode,
		DBPath:           filepath.Join(p.DataDir, "bombvault.sqlite"),
	}, nil
}
