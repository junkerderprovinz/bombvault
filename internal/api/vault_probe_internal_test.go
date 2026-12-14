package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	restserver "github.com/restic/rest-server"

	"github.com/junkerderprovinz/bombvault/internal/vault"
)

func probeServer(t *testing.T, h http.Handler) TamperVerdict {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	resp, err := http.Post(srv.URL+"/files/?create=true", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	v, err := probeAppendOnly(context.Background(), srv.Client(), srv.URL+"/files", "", "")
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestTheVaultPassesTheTamperProbe(t *testing.T) {
	h, err := vault.Handler(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if v := probeServer(t, h); !v.Testable || !v.Protected {
		t.Fatalf("the vault's server = %+v, want protected", v)
	}
}

// A server that takes deletes has to fail the same probe, or passing it says
// nothing.
func TestAServerThatTakesDeletesFailsTheTamperProbe(t *testing.T) {
	h, err := restserver.NewHandler(&restserver.Server{Path: t.TempDir(), NoAuth: true})
	if err != nil {
		t.Fatal(err)
	}
	if v := probeServer(t, h); v.Protected {
		t.Fatalf("a plain rest-server = %+v, want not protected", v)
	}
}
