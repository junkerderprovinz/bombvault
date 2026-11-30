package api

import (
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/config"
)

// unraidSegments is config.Load's default DATA_ROOT_SEGMENTS.
var unraidSegments = []string{"appdata"}

// svcWithMount builds a Service with only the host data mount configured,
// which is all toContainerPath needs.
func svcWithMount() *Service {
	return &Service{cfg: config.Config{
		HostSourceRoot: "/mnt",
		HostMountRoot:  "/host/user",
		// config.Load always sets this, so a test that bypasses it has to.
		DataRootSegments: unraidSegments,
	}}
}

func TestToContainerPath(t *testing.T) {
	s := svcWithMount()
	cases := []struct {
		name string
		host string
		want string
		ok   bool
	}{
		{"appdata under /mnt", "/mnt/user/appdata/foo", "/host/user/user/appdata/foo", true},
		{"vm disk under /mnt", "/mnt/cache/vms/win11/vdisk1.img", "/host/user/cache/vms/win11/vdisk1.img", true},
		{"source root exactly", "/mnt", "/host/user", true},
		{"nvram under /etc/libvirt is NOT reachable via the mount", "/etc/libvirt/qemu/nvram/x_VARS.fd", "", false},
		{"unreachable etc path", "/etc/passwd", "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := s.toContainerPath(tc.host)
			if ok != tc.ok || got != tc.want {
				t.Fatalf("toContainerPath(%q) = (%q,%v), want (%q,%v)", tc.host, got, ok, tc.want, tc.ok)
			}
		})
	}
}

// Host Data mounted from the host's / is the only mount that also covers
// Docker's data root on most hosts.
func TestAHostRootOfSlashMapsEveryPath(t *testing.T) {
	s := &Service{cfg: config.Config{HostSourceRoot: "/", HostMountRoot: "/host/root"}}
	cases := []struct{ host, container string }{
		{"/var/lib/docker/volumes/x/_data", "/host/root/var/lib/docker/volumes/x/_data"},
		{"/mnt/user/appdata/plex", "/host/root/mnt/user/appdata/plex"},
		{"/", "/host/root"},
	}
	for _, tc := range cases {
		if got, ok := s.toContainerPath(tc.host); !ok || got != tc.container {
			t.Errorf("toContainerPath(%q) = (%q,%v), want (%q,true)", tc.host, got, ok, tc.container)
		}
		if got := s.toHostPath(tc.container); got != tc.host {
			t.Errorf("toHostPath(%q) = %q, want %q", tc.container, got, tc.host)
		}
	}
}

func TestAHostRootOfSlashNamesHostPathsInMessages(t *testing.T) {
	s := &Service{cfg: config.Config{HostSourceRoot: "/", HostMountRoot: "/host/root"}}
	msg := "cannot read /host/root/var/lib/docker/volumes/x/_data/db"
	want := "cannot read /var/lib/docker/volumes/x/_data/db"
	if got := s.hostPathsIn(msg); got != want {
		t.Fatalf("hostPathsIn = %q, want %q", got, want)
	}
}

func TestEveryPathIsUnderTheRootFolder(t *testing.T) {
	if !isUnderAny("/var/lib/docker", []string{"/"}) {
		t.Fatal(`isUnderAny("/var/lib/docker", ["/"]) = false, want true`)
	}
	if isUnderAny("/mnt/userdata", []string{"/mnt/user"}) {
		t.Fatal(`isUnderAny("/mnt/userdata", ["/mnt/user"]) = true, want false`)
	}
}

// The router decodes "%2f" and "%2e%2e", so an unchecked container or VM name
// could carry "../" into the template and XML files.
func TestValidResourceName(t *testing.T) {
	valid := []string{"plex", "Windows-11", "ubuntu_test", "a.b-c_1", "X"}
	for _, n := range valid {
		if !validResourceName(n) {
			t.Errorf("expected %q to be valid", n)
		}
	}
	invalid := []string{
		"", "..", "../../etc", "a/b", `a\b`, "a..b", "-rf", ".hidden",
		"a/../b", "with space", "nul\x00byte", "..%2f", // %2f stays literal here; the decoded "/" form is "a/b" above
	}
	for _, n := range invalid {
		if validResourceName(n) {
			t.Errorf("expected %q to be REJECTED", n)
		}
	}
}
