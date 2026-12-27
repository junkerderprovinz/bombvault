// Package config loads and validates process configuration from environment variables.
package config

import (
	"encoding/hex"
	"fmt"
	"log"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/junkerderprovinz/bombvault/internal/lockbox"
)

// Config holds all process-level configuration for bombvault.
type Config struct {
	AppKey string
	// Box holds the key AppKey comes from and seals what lies in DataDir. It
	// is nil for an instance whose key the system keeps.
	Box     *lockbox.Box
	DataDir string
	// CacheDir holds restic's cache. Empty keeps it below DataDir.
	CacheDir       string
	HostMountRoot  string
	HostSourceRoot string
	// SectionRoot is the folder, relative to HostMountRoot, that a section
	// keeps its own repository in until somebody picks another place, and
	// RestoreRoot the one a restore to a folder writes into. A server leaves
	// both empty for the user/bombvault folders of a fresh install.
	SectionRoot string
	RestoreRoot string
	// DataRootSegments (env DATA_ROOT_SEGMENTS) are the path segments that
	// mark a bind mount's host source as container data, such as "appdata" or
	// "config". A bind is kept when any of them is a whole segment of its
	// source, in any case. The default is ["appdata"], the Unraid layout,
	// which also matches ZimaOS's AppData.
	DataRootSegments []string
	// PlatformOverride (env PLATFORM) forces the platform.Kind instead of
	// detecting it; empty means detect. platform.Detect validates the value
	// and falls back to generic with a warning when it is unknown.
	PlatformOverride string
	LibvirtHost      string
	LibvirtSSHUser   string
	LibvirtSSHPort   string
	// LibvirtURI (env LIBVIRT_URI), when set, replaces the qemu+ssh URI built
	// from LibvirtHost, LibvirtSSHUser and LibvirtSSHPort. TrueNAS Scale needs
	// it because its libvirtd listens on a non-standard socket; the value is
	// in docs/vm-backup-ssh-setup.md.
	LibvirtURI string
	// LibvirtURIHost, LibvirtURIUser and LibvirtURIPort are the SSH target
	// LibvirtURI names, empty when no qemu+ssh URI is set. They fill in for the
	// variables the deployment left unset and let the probe report a target
	// that disagrees with the URI.
	LibvirtURIHost string
	LibvirtURIUser string
	LibvirtURIPort string
	// LibvirtHostWasPlaceholder records that LIBVIRT_HOST still held the value
	// the Unraid template ships, which reaches no host.
	LibvirtHostWasPlaceholder bool
	// BindHost (env BIND_HOST) is the address the WebUI listens on. It defaults
	// to every interface, because the container's own hostname leaves the WebUI
	// unreachable; tests and local runs use 127.0.0.1.
	BindHost          string
	Port              int
	HTTPSPort         int
	HTTPOnly          bool
	FlashTemplatesDir string
	FlashDir          string
	DBPath            string
	// TrustedProxies (env TRUSTED_PROXY, comma-separated addresses or CIDR
	// ranges) are the hops whose X-Forwarded-For is believed. The login
	// throttle counts failures per client, and behind a reverse proxy every
	// request carries the proxy's address, so without this an attacker's
	// failures lock out every client. Empty trusts nobody; otherwise a caller
	// could pick its own throttle bucket with a forged header.
	TrustedProxies []net.IPNet
	// Mode (env MODE) is how this process runs: the whole app, or a node that
	// a home instance controls.
	Mode Mode
	// NodeHome (env NODE_HOME) is what a node knows of the home instance it
	// belongs to, as home wrote it.
	NodeHome string
	// NodeName (env NODE_NAME) is what home shows for a node.
	NodeName string
	// AndroidStorage (env PHONE_STORAGE) is the shared storage of a phone,
	// the root of the folders it backs up. Only PLATFORM=android reads it.
	AndroidStorage string
	// AndroidPackage (env ANDROID_PACKAGE) is the package of the app the engine
	// belongs to, which no app run may stop.
	AndroidPackage string
	// AndroidRoot (env PHONE_ROOT) says the engine runs as root, which the
	// data of other apps needs. ANDROID_ROOT belongs to the system, whose own
	// tools abort when it names anything but their folder.
	AndroidRoot bool
	// AndroidAPK (env PHONE_APK) is the installed app itself, which holds the
	// helper for messages, calls, contacts and calendars.
	AndroidAPK string
	// AndroidRecords (env PHONE_RECORDS) is the abstract socket on which the
	// app reads and adds messages, calls, contacts and calendars for an engine
	// without root. The variable holds the name without its leading @.
	AndroidRecords string
	// ResticBinary (env RESTIC_BINARY) and RcloneBinary (env RCLONE_BINARY)
	// name the programs a host ships with the app, empty for the ones on PATH.
	ResticBinary string
	RcloneBinary string
}

// Mode is how a process runs.
type Mode string

const (
	// ModeFull is the app with its web interface and its own schedules.
	ModeFull Mode = "full"
	// ModeNode serves no interface and plans nothing itself: it waits for
	// the home instance it belongs to.
	ModeNode Mode = "node"
)

// Load reads configuration from the provided env map and applies defaults.
// It returns an error if APP_KEY is missing or does not match [0-9a-f]{64}.
func Load(env map[string]string) (Config, error) {
	if !lockbox.ValidKey(env["APP_KEY"]) {
		return Config{}, fmt.Errorf("APP_KEY must be exactly 64 lowercase hex characters")
	}
	return load(env)
}

func load(env map[string]string) (Config, error) {
	mode, err := modeOf(env["MODE"])
	if err != nil {
		return Config{}, err
	}

	uriHost, uriUser, uriPort, hasURI := sshTargetFromURI(env["LIBVIRT_URI"])
	libvirtHost := env["LIBVIRT_HOST"]
	wasPlaceholder := libvirtHost == libvirtHostPlaceholder
	if wasPlaceholder {
		libvirtHost = ""
	}

	c := Config{
		AppKey:           env["APP_KEY"],
		DataDir:          stringOr(env["DATA_DIR"], "/config"),
		HostMountRoot:    stringOr(env["HOST_MOUNT_ROOT"], "/host/user"),
		HostSourceRoot:   stringOr(env["HOST_SOURCE_ROOT"], "/mnt"),
		DataRootSegments: dataRootSegments(env["DATA_ROOT_SEGMENTS"]),
		PlatformOverride: env["PLATFORM"],
		// libvirt is reached over SSH, not through a mounted socket. A
		// variable the deployment did not set falls back to the URI's own
		// target, which on TrueNAS is the only one that works.
		LibvirtHost:               libvirtTarget(libvirtHost, uriHost),
		LibvirtSSHUser:            stringOr(env["LIBVIRT_SSH_USER"], stringOr(uriUser, "root")),
		LibvirtSSHPort:            stringOr(env["LIBVIRT_SSH_PORT"], stringOr(uriPort, "22")),
		LibvirtURI:                env["LIBVIRT_URI"],
		LibvirtURIHost:            uriHost,
		LibvirtURIUser:            uriUser,
		LibvirtURIPort:            uriPort,
		LibvirtHostWasPlaceholder: wasPlaceholder,
		BindHost:                  stringOr(env["BIND_HOST"], "0.0.0.0"),
		Port:                      portOr(env, "PORT", 3000),
		HTTPSPort:                 portOr(env, "HTTPS_PORT", 3443),
		HTTPOnly:                  Truthy(env["HTTP_ONLY"]),
		FlashTemplatesDir:         stringOr(env["FLASH_TEMPLATES_DIR"], "/host/boot/config/plugins/dockerMan/templates-user"),
		// the Unraid flash, /boot mounted at /host/boot
		FlashDir:       stringOr(env["FLASH_DIR"], "/host/boot"),
		TrustedProxies: trustedProxies(env["TRUSTED_PROXY"]),
		Mode:           mode,
		NodeHome:       strings.TrimSpace(env["NODE_HOME"]),
		NodeName:       strings.TrimSpace(env["NODE_NAME"]),
		AndroidPackage: strings.TrimSpace(env["ANDROID_PACKAGE"]),
		AndroidRoot:    Truthy(env["PHONE_ROOT"]),
		AndroidAPK:     strings.TrimSpace(env["PHONE_APK"]),
		ResticBinary:   strings.TrimSpace(env["RESTIC_BINARY"]),
		RcloneBinary:   strings.TrimSpace(env["RCLONE_BINARY"]),
	}
	if name := strings.TrimSpace(env["PHONE_RECORDS"]); name != "" {
		c.AndroidRecords = "@" + name
	}
	if env["PLATFORM"] == androidPlatform {
		c.AndroidStorage = stringOr(env["PHONE_STORAGE"], "/storage/emulated/0")
		c.HostMountRoot = c.AndroidStorage
		c.HostSourceRoot = c.AndroidStorage
		c.SectionRoot = "BombVault/Backups"
		c.RestoreRoot = "BombVault/Restored"
	}
	c.DBPath = filepath.Join(c.DataDir, "bombvault.sqlite")
	if wasPlaceholder {
		log.Printf("config: LIBVIRT_HOST still holds the template placeholder, using %s", c.LibvirtHost)
	}
	if hasURI && (libvirtHost == "" || env["LIBVIRT_SSH_USER"] == "" || env["LIBVIRT_SSH_PORT"] == "") {
		log.Printf("config: SSH target taken from LIBVIRT_URI: %s@%s:%s", c.LibvirtSSHUser, c.LibvirtHost, c.LibvirtSSHPort)
	}
	return c, nil
}

// dockerHostName is the name Docker Desktop and the Unraid template give the
// host. TrueNAS apps do not get it.
const dockerHostName = "host.docker.internal"

var (
	lookupHost = net.LookupHost
	routeFile  = "/proc/net/route"
)

// defaultHostName is the host to reach over SSH when nothing names one. It
// prefers host.docker.internal and falls back to the container's default
// gateway, which is the Docker host on a bridge network.
// libvirtTarget probes for the Docker host only when neither LIBVIRT_HOST nor
// the URI names one, since the probe logs a fallback it would not use.
func libvirtTarget(host, uriHost string) string {
	if host != "" {
		return host
	}
	if uriHost != "" {
		return uriHost
	}
	return defaultHostName()
}

func defaultHostName() string {
	if _, err := lookupHost(dockerHostName); err == nil {
		return dockerHostName
	}
	gw := defaultGateway(routeFile)
	if gw == "" {
		return dockerHostName
	}
	log.Printf("config: %s does not resolve and LIBVIRT_HOST is unset, using the default gateway %s as the host", dockerHostName, gw)
	return gw
}

// defaultGateway returns the gateway of the default route in a /proc/net/route
// table, or "" when there is none.
func defaultGateway(path string) string {
	data, err := os.ReadFile(path) //nolint:gosec // G304: /proc/net/route, or a table a test wrote
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(data), "\n")[1:] {
		f := strings.Fields(line)
		if len(f) < 3 || f[1] != "00000000" {
			continue
		}
		b, err := hex.DecodeString(f[2])
		if err != nil || len(b) != 4 || f[2] == "00000000" {
			continue
		}
		// The kernel prints the address as a little-endian hex word.
		return net.IPv4(b[3], b[2], b[1], b[0]).String()
	}
	return ""
}

// libvirtHostPlaceholder is the value the Unraid template ships for
// LIBVIRT_HOST. It reaches no host, so it counts as unset.
const libvirtHostPlaceholder = "192.168.x.x"

// sshTargetFromURI reads the SSH target out of a qemu+ssh libvirt URI. Any
// other scheme gives ok == false and changes nothing.
func sshTargetFromURI(uri string) (host, user, port string, ok bool) {
	if uri == "" {
		return "", "", "", false
	}
	u, err := url.Parse(uri)
	if err != nil || u.Scheme != "qemu+ssh" || u.Hostname() == "" {
		return "", "", "", false
	}
	if u.User != nil {
		user = u.User.Username()
	}
	return u.Hostname(), user, u.Port(), true
}

// LoadFromEnv reads configuration from the process environment. The key comes
// from app.key in the data folder, which takes over the APP_KEY variable of an
// older install and is made where neither exists. While Box is locked AppKey
// stays empty, and TakeKey fills it in later.
func LoadFromEnv() (Config, error) {
	env := make(map[string]string)
	for _, kv := range os.Environ() {
		if i := strings.IndexByte(kv, '='); i >= 0 {
			env[kv[:i]] = kv[i+1:]
		}
	}
	envKey := env["APP_KEY"]
	delete(env, "APP_KEY")
	c, err := load(env)
	if err != nil {
		return Config{}, err
	}
	c.Box, err = lockbox.Open(c.DataDir, lockbox.Options{EnvKey: envKey, EnvOnly: envKey != "" && c.PlatformOverride == androidPlatform})
	if err != nil {
		return Config{}, err
	}
	if !c.Box.Locked() {
		err = c.TakeKey()
	}
	return c, err
}

// TakeKey sets AppKey from an open Box.
func (c *Config) TakeKey() error {
	key, err := c.Box.AppKey()
	c.AppKey = key
	return err
}

// androidPlatform is the PLATFORM value of a phone.
const androidPlatform = "android"

// Truthy reads a switch set in the environment: 1 or true in any case.
func Truthy(v string) bool {
	v = strings.TrimSpace(v)
	return v == "1" || strings.EqualFold(v, "true")
}

func modeOf(raw string) (Mode, error) {
	switch m := Mode(strings.ToLower(strings.TrimSpace(raw))); m {
	case "", ModeFull:
		return ModeFull, nil
	case ModeNode:
		return ModeNode, nil
	}
	return "", fmt.Errorf("MODE=%q is neither full nor node; leave it empty for the full app", raw)
}

func stringOr(v, def string) string {
	if v == "" {
		return def
	}
	return v
}

// portOr reads the port in env[name]. A value that is no port is logged and
// replaced by def, so a typo in the template still brings the WebUI up.
func portOr(env map[string]string, name string, def int) int {
	v := env[name]
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 1 || n > 65535 {
		log.Printf("config: %s=%q is not a port between 1 and 65535, using %d", name, v, def)
		return def
	}
	return n
}

// defaultDataRootSegments matches Unraid's appdata share.
var defaultDataRootSegments = []string{"appdata"}

// trustedProxies parses TRUSTED_PROXY. Each entry is a CIDR ("10.0.0.0/8") or
// a single address, which becomes a /32 or /128. An entry that does not parse
// is logged and skipped rather than failing startup, which leaves that proxy
// untrusted.
func trustedProxies(raw string) []net.IPNet {
	var out []net.IPNet
	for _, part := range strings.Split(raw, ",") {
		entry := strings.TrimSpace(part)
		if entry == "" {
			continue
		}
		if _, netw, err := net.ParseCIDR(entry); err == nil {
			out = append(out, *netw)
			continue
		}
		ip := net.ParseIP(entry)
		if ip == nil {
			log.Printf("config: TRUSTED_PROXY: ignoring unparseable entry %q", entry)
			continue
		}
		bits := 32
		if ip.To4() == nil {
			bits = 128
		}
		out = append(out, net.IPNet{IP: ip, Mask: net.CIDRMask(bits, bits)})
	}
	return out
}

// dataRootSegments parses DATA_ROOT_SEGMENTS as a comma-separated list of
// path-segment names (each trimmed, lower-cased, empty entries dropped).
// Unset, empty, or all-empty-after-trim input falls back to
// defaultDataRootSegments.
func dataRootSegments(raw string) []string {
	if raw == "" {
		return defaultDataRootSegments
	}
	var out []string
	for _, part := range strings.Split(raw, ",") {
		if seg := strings.ToLower(strings.TrimSpace(part)); seg != "" {
			out = append(out, seg)
		}
	}
	if len(out) == 0 {
		return defaultDataRootSegments
	}
	return out
}
