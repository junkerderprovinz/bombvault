package dockercli_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/dockercli"
)

func TestMissingSocketNamesASocketThatIsNotThere(t *testing.T) {
	sock := filepath.Join(t.TempDir(), "docker.sock")
	t.Setenv("DOCKER_HOST", "unix://"+sock)
	if got := dockercli.MissingSocket(); got != sock {
		t.Fatalf("MissingSocket() = %q, want %q", got, sock)
	}
}

func TestMissingSocketNamesAFolderInPlaceOfTheSocket(t *testing.T) {
	// Docker makes a folder of a bind mount whose host path does not exist.
	sock := filepath.Join(t.TempDir(), "docker.sock")
	if err := os.Mkdir(sock, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DOCKER_HOST", "unix://"+sock)
	if got := dockercli.MissingSocket(); got != sock {
		t.Fatalf("MissingSocket() = %q, want %q", got, sock)
	}
}

func TestMissingSocketIsEmptyWhenTheSocketIsThere(t *testing.T) {
	sock := filepath.Join(t.TempDir(), "docker.sock")
	if err := os.WriteFile(sock, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DOCKER_HOST", "unix://"+sock)
	if got := dockercli.MissingSocket(); got != "" {
		t.Fatalf("MissingSocket() = %q with the socket in place, want empty", got)
	}
}

func TestMissingSocketIsEmptyForANetworkHost(t *testing.T) {
	t.Setenv("DOCKER_HOST", "tcp://192.0.2.1:2375")
	if got := dockercli.MissingSocket(); got != "" {
		t.Fatalf("MissingSocket() = %q for a TCP host, want empty", got)
	}
}
