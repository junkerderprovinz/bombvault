package api

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	_ "embed"
	"encoding/pem"
	"errors"
	"fmt"
	"io/fs"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/junkerderprovinz/parleyport/kit/fortress"

	"github.com/junkerderprovinz/bombvault/internal/config"
)

// brandArt is the brand ASCII art from banner.txt, which is copied from
// .github/assets/banner-raw.txt at build time.
//
//go:embed banner.txt
var brandArt string

// Server serves the API and the embedded SPA over HTTP or HTTPS.
type Server struct {
	cfg     config.Config
	handler http.Handler
	// waiting is set on the page that asks for the key.
	waiting bool
	// BeforeShutdown runs when Run starts to stop, before it waits for the
	// requests still open: work a request waits on has to end first.
	BeforeShutdown func()
}

// NewServer returns a Server for the API router and the SPA in spaFS, and for
// the tabs of the members opened through the fortress unless tabs is nil.
// securityHeaders wraps the rest, so the compression layer below it cannot
// drop or reorder the security headers. The tabs stay outside: the kit sets
// their headers, and the frame they show must not be refused.
func NewServer(cfg config.Config, spaFS fs.FS, apiRouter, tabs http.Handler) *Server {
	pages := securityHeaders(refuseDotSegments(withCompression(NewSPAHandler(spaFS, apiRouter))))
	if tabs == nil {
		return &Server{cfg: cfg, handler: pages}
	}
	return &Server{cfg: cfg, handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, fortress.OpenPath) {
			tabs.ServeHTTP(w, r)
			return
		}
		pages.ServeHTTP(w, r)
	})}
}

// Handler is what the server answers every request with.
func (s *Server) Handler() http.Handler { return s.handler }

// refuseDotSegments answers 400 to a path that holds "." or ".." once decoded,
// so that the routes and every check in front of them read the same address.
func refuseDotSegments(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for part := range strings.SplitSeq(r.URL.Path, "/") {
			if part == "." || part == ".." {
				writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "the path has a dot segment in it"})
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// securityHeaders sets baseline security headers on every response.
//
// The only inline script the CSP allows is the theme boot script in
// web/index.html, by its hash rather than 'unsafe-inline'. It sets data-theme
// before first paint so the page does not flash the wrong theme while the
// bundle loads. style-src needs 'unsafe-inline' for React style props, and
// img-src and font-src allow data: for flag-icons and inlined assets.
//
// GET /widget is meant to be framed by other dashboards, so it gets its own CSP
// with frame-ancestors * and no X-Frame-Options. Every other path, including
// the widget's /api/widget/data feed, is sent with DENY.
//
// The About card's give windows are the one place the app reaches another
// origin: Buy Me a Coffee's widget as a frame, and PayPal's SDK, which loads
// its script, frames its buttons and card form, and calls home. The SDK draws
// a placeholder of its buttons in a blank frame of this page, which inherits
// this policy, so the two logos on it need img-src. Nothing loads before
// somebody opens its window.
//
// The remote window frames another instance's pages from this same origin.
//
// A page another member opened through the fortress is framed by the bar of
// that member's tab, at the same address, so it may be framed there.
func securityHeaders(next http.Handler) http.Handler {
	const paypalHosts = "https://www.paypal.com https://*.paypal.com https://*.paypalobjects.com"

	// TestThemeBootScriptCSPHashMatches fails when this hash does not match the
	// inline script in web/index.html, whitespace included.
	const csp = "default-src 'self'; " +
		"script-src 'self' 'sha256-8j+KlWlHJBdOqdPKZHgUGR3XLkG3wJUK1oOqNmjUxCc=' " + paypalHosts + "; " +
		"style-src 'self' 'unsafe-inline'; " +
		"img-src 'self' data: https://www.paypalobjects.com; " +
		"font-src 'self' data:; " +
		"connect-src 'self' " + paypalHosts + "; " +
		"frame-src 'self' " + paypalHosts + " https://buymeacoffee.com; " +
		"object-src 'none'; " +
		"base-uri 'self'; "

	// The widget is a single page with inline style and script that only
	// fetches /api/widget/data.
	const widgetCSP = "default-src 'none'; " +
		"script-src 'unsafe-inline'; " +
		"style-src 'unsafe-inline'; " +
		"connect-src 'self'; " +
		"object-src 'none'; " +
		"base-uri 'none'; " +
		"form-action 'none'; " +
		"frame-ancestors *"

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		switch {
		case r.URL.Path == "/widget":
			w.Header().Set("Content-Security-Policy", widgetCSP)
		case openedPage(r):
			w.Header().Set("Content-Security-Policy", csp+"frame-ancestors 'self'")
		default:
			w.Header().Set("X-Frame-Options", "DENY")
			w.Header().Set("Content-Security-Policy", csp+"frame-ancestors 'none'")
		}
		next.ServeHTTP(w, r)
	})
}

// httpShutdownGrace bounds how long Run waits for in-flight requests on
// shutdown. Backups are cancelled by Service.BeginShutdown once Run is back,
// and an SSE progress stream never closes on its own, so a long grace would
// only delay every stop.
const httpShutdownGrace = 3 * time.Second

// Run serves HTTPS with a self-signed certificate, or plain HTTP when
// cfg.HTTPOnly is set, until the listener fails or ctx is cancelled. On
// cancellation it shuts down gracefully, and the resulting ErrServerClosed is
// a clean stop, not an error.
func (s *Server) Run(ctx context.Context) error {
	var srv *http.Server
	var serve func() error

	if s.cfg.HTTPOnly {
		addr := net.JoinHostPort(s.cfg.BindHost, strconv.Itoa(s.cfg.Port))
		srv = &http.Server{
			Addr:              addr,
			Handler:           s.handler,
			ReadHeaderTimeout: 15 * time.Second,
		}
		printBanner()
		s.printReady("HTTP", s.cfg.Port)
		serve = srv.ListenAndServe
	} else {
		certPath, keyPath, err := EnsureSelfSigned(s.cfg.DataDir)
		if err != nil {
			return fmt.Errorf("server: ensure cert: %w", err)
		}
		if err := loadServedCertificate(certPath, keyPath); err != nil {
			return fmt.Errorf("server: load cert: %w", err)
		}
		addr := net.JoinHostPort(s.cfg.BindHost, strconv.Itoa(s.cfg.HTTPSPort))
		srv = &http.Server{
			Addr:              addr,
			Handler:           s.handler,
			ReadHeaderTimeout: 15 * time.Second,
			TLSConfig:         servedTLSConfig(),
			ErrorLog:          newHandshakeLogger(),
		}
		printBanner()
		s.printReady("HTTPS", s.cfg.HTTPSPort)
		serve = func() error { return srv.ListenAndServeTLS("", "") }
	}

	errCh := make(chan error, 1)
	go func() { errCh <- serve() }()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		if s.BeforeShutdown != nil {
			s.BeforeShutdown()
		}
		shutCtx, cancel := context.WithTimeout(context.Background(), httpShutdownGrace)
		defer cancel()
		if err := srv.Shutdown(shutCtx); err != nil {
			return fmt.Errorf("server: shutdown: %w", err)
		}
		if err := <-errCh; err != nil && !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	}
}

// EnsureSelfSigned creates a self-signed P-256 certificate under dataDir/certs
// on first boot and reuses it afterwards. It returns the certificate and key
// paths; the key file is written 0600.
func EnsureSelfSigned(dataDir string) (certPath, keyPath string, err error) {
	certDir := filepath.Join(dataDir, "certs")
	if mkErr := os.MkdirAll(certDir, 0o700); mkErr != nil {
		return "", "", fmt.Errorf("create certs dir: %w", mkErr)
	}
	certPath = filepath.Join(certDir, "cert.pem")
	keyPath = filepath.Join(certDir, "key.pem")

	if fileExists(certPath) && fileExists(keyPath) {
		return certPath, keyPath, nil
	}

	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return "", "", fmt.Errorf("generate key: %w", err)
	}

	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return "", "", fmt.Errorf("generate serial: %w", err)
	}

	now := time.Now()
	tmpl := x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: "bombvault", Organization: []string{"BombVault"}},
		NotBefore:             now.Add(-1 * time.Hour),
		NotAfter:              now.AddDate(10, 0, 0),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:              []string{"localhost"},
		IPAddresses:           []net.IP{net.IPv4(127, 0, 0, 1), net.IPv6loopback},
		BasicConstraintsValid: true,
	}

	der, err := x509.CreateCertificate(rand.Reader, &tmpl, &tmpl, &priv.PublicKey, priv)
	if err != nil {
		return "", "", fmt.Errorf("create certificate: %w", err)
	}

	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	if wErr := os.WriteFile(certPath, certPEM, 0o644); wErr != nil { //nolint:gosec // G306: a self-signed server certificate is public, not a secret
		return "", "", fmt.Errorf("write cert: %w", wErr)
	}

	keyDER, err := x509.MarshalECPrivateKey(priv)
	if err != nil {
		return "", "", fmt.Errorf("marshal key: %w", err)
	}
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})
	if wErr := os.WriteFile(keyPath, keyPEM, 0o600); wErr != nil {
		return "", "", fmt.Errorf("write key: %w", wErr)
	}

	return certPath, keyPath, nil
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

const (
	bannerName     = "bombvault"
	bannerSubtitle = "Backup & disaster recovery for Docker containers and KVM/libvirt VMs"
)

// Version is the build version, set with
// -ldflags "-X github.com/junkerderprovinz/bombvault/internal/api.Version=vX.Y.Z".
// Unstamped builds report "dev".
var Version = "dev"

// versionTag formats Version to follow the app name in the log: " vX.Y.Z", or
// " (dev)" for an unstamped build.
func versionTag() string {
	if Version == "" || Version == "dev" {
		return " (dev)"
	}
	return " " + Version
}

// printBanner prints the brand art and the app line in the same layout as
// print-banner.sh in the other container images:
//
//	<blank>
//	<brand ASCII art>
//	<blank>
//	  bombvault vX.Y.Z · Backup & disaster recovery for Docker containers and KVM/libvirt VMs
//	<blank>
func printBanner() {
	art := strings.TrimRight(brandArt, "\n")
	fmt.Println()
	fmt.Println(art)
	fmt.Println()
	fmt.Println("  " + bannerName + versionTag() + " · " + bannerSubtitle)
	fmt.Println()
}

// printReady prints the ready line in the format the other container images
// use, to stdout like the banner. It is the last output before the server
// starts listening.
func (s *Server) printReady(scheme string, port int) {
	if s.waiting {
		fmt.Printf("  BOMBVAULT%s waits for your password - Open the WebUI now (%s %d)\n\n", versionTag(), scheme, port)
		return
	}
	fmt.Println(readyLine(scheme, port, s.cfg.Mode == config.ModeNode))
	fmt.Println()
}

// readyLine is the ready line. A node has no web interface to open, home
// tells it what to do.
func readyLine(scheme string, port int, node bool) string {
	next := fmt.Sprintf("Open the WebUI now (%s %d)", scheme, port)
	if node {
		next = "Running as a node, home gives the orders"
	}
	return fmt.Sprintf("  \033[0;32m✓ BOMBVAULT%s IS READY\033[0m - %s", versionTag(), next)
}
