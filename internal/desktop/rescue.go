package desktop

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/api"
	"github.com/junkerderprovinz/bombvault/internal/boot"
	"github.com/junkerderprovinz/bombvault/internal/conditions"
	"github.com/junkerderprovinz/bombvault/internal/config"
	"github.com/junkerderprovinz/bombvault/internal/dockercli"
	"github.com/junkerderprovinz/bombvault/internal/rescue"
	"github.com/junkerderprovinz/bombvault/internal/restic"
	web "github.com/junkerderprovinz/bombvault/web"
)

// RescueDir is where the stick keeps its instance: in memory, so nothing of
// a rescue is left on the stick or the computer.
const RescueDir = "/run/bombvault"

// efivars is where Linux shows the firmware's variables.
const efivars = "/sys/firmware/efi/efivars"

// secureBoot reports whether the firmware booted the stick with Secure Boot
// on. The variable holds four bytes of attributes and then the state.
func secureBoot(vars string) bool {
	b, err := os.ReadFile(filepath.Join(vars, "SecureBoot-8be4df61-93ca-11d2-aa0d-00e098032b8c")) //nolint:gosec // G304: the firmware variable folder
	return err == nil && len(b) == 5 && b[4] == 1
}

// Rescue is the instance of the rescue stick, which reads backups back onto
// the computer it started.
type Rescue struct {
	core    *boot.Core
	svc     *rescue.Service
	group   rescueGroup
	pages   http.Handler
	endWork context.CancelFunc
}

// OpenRescue starts the rescue instance kept below dir.
func OpenRescue(dir string, t Tools) (*Rescue, error) {
	if secureBoot(efivars) {
		log.Print("rescue: secure boot on")
	} else {
		log.Print("rescue: secure boot off")
	}
	if t.Rclone != "" {
		if err := useRclone(t.Rclone); err != nil {
			return nil, err
		}
	}
	paths := config.NativePaths{
		DataDir:       filepath.Join(dir, "data"),
		KeyFile:       filepath.Join(dir, "app.key"),
		HostMountRoot: "/",
		BackupDir:     filepath.Join(dir, "backups"),
		RestoreDir:    filepath.Join(dir, "restored"),
	}
	cfg, err := config.LoadNative(paths, config.KeyStore{})
	if err != nil {
		return nil, err
	}
	cfg.PlatformOverride = "rescue"
	core, err := boot.Rescue(cfg, t.Restic)
	if err != nil {
		return nil, err
	}
	svc := core.Service
	work, endWork := context.WithCancel(context.Background())
	// The scheduler never starts: the stick backs nothing up, but the
	// settings routes expect one.
	scheduler := boot.FolderScheduler(work, svc, core.Store, conditions.NewGate(conditionPoll))
	svc.StartGroup()

	handler := api.NewHandler(cfg, core.Store, dockercli.Absent{}, svc, scheduler, nil)
	if err := handler.OpenSignIn(); err != nil {
		endWork()
		svc.StopGroup()
		_ = core.Close()
		return nil, fmt.Errorf("open the sign-in: %w", err)
	}
	handler.SetProgress(core.Progress)
	routes := handler.Router()
	group := rescueGroup{svc: svc, routes: routes}
	r := &Rescue{
		core:  core,
		group: group,
		pages: api.NewServer(cfg, web.DistFS(), routes, nil).Handler(),
		svc: rescue.New(rescue.Options{
			Run:     rescue.Exec{},
			Catalog: rescue.ResticCatalog{Restic: *core.Engine, Work: filepath.Join(dir, "work")},
			Group:   group,
			Probe:   prober{core.Engine},
			Work:    filepath.Join(dir, "work"),
			Version: api.Version,
			Screen:  restartScreen,
		}),
		endWork: endWork,
	}
	return r, nil
}

// Handler serves the rescue screens and the instance behind them. lan is the
// PIN gate when they are served on the network, at address.
func (r *Rescue) Handler(lan *rescue.LAN, address string) http.Handler {
	return r.svc.Handler(r.pages, lan, address, powerOff)
}

// Close unmounts what the rescue mounted, leaves the group it joined and
// closes the database.
func (r *Rescue) Close() {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := r.svc.Close(ctx); err != nil {
		log.Printf("rescue: %v", err)
	}
	r.endWork()
	r.core.Service.StopGroup()
	r.core.EndWork()
	if err := r.core.Close(); err != nil {
		log.Printf("closing the database: %v", err)
	}
}

// ServeRescueLAN serves the rescue screens over HTTPS on port of every
// network the stick reaches, for a computer whose screen cannot show them.
// The address and the PIN go to console, where the person reads them.
func ServeRescueLAN(ctx context.Context, r *Rescue, port int, console io.Writer) error {
	certPath, keyPath, err := api.EnsureSelfSigned(filepath.Join(RescueDir, "data"))
	if err != nil {
		return err
	}
	cert, err := tls.LoadX509KeyPair(certPath, keyPath)
	if err != nil {
		return err
	}
	address := lanAddress(ctx, port)
	lan := rescue.NewLAN(func(pin string) {
		_, _ = fmt.Fprintf(console, "\nBombVault Rescue\nOpen %s in a browser on another device and enter the PIN %s\n", address, pin)
	})
	ln, err := net.Listen("tcp", fmt.Sprintf(":%d", port))
	if err != nil {
		return err
	}
	log.Printf("rescue: the screens are served at %s", address)
	tln := tls.NewListener(ln, &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12})
	return serve(ctx, tln, r.Handler(lan, address), r.core.Service.EndDetachedWork)
}

// lanAddress waits a minute at most for the network to hand the stick an
// address, which a browser elsewhere then reaches the screens at.
func lanAddress(ctx context.Context, port int) string {
	deadline := time.Now().Add(time.Minute)
	for {
		if ip := firstAddress(); ip != "" || time.Now().After(deadline) || ctx.Err() != nil {
			if ip == "" {
				ip = "this computer's address"
			}
			if port == 443 {
				return "https://" + ip
			}
			return fmt.Sprintf("https://%s:%d", ip, port)
		}
		time.Sleep(2 * time.Second)
	}
}

func firstAddress() string {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return ""
	}
	for _, a := range addrs {
		if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil && !n.IP.IsLoopback() && !n.IP.IsLinkLocalUnicast() {
			return n.IP.String()
		}
	}
	return ""
}

func powerOff(ctx context.Context, reboot bool) error {
	verb := "poweroff"
	if reboot {
		verb = "reboot"
	}
	_, err := rescue.Exec{}.Run(ctx, "systemctl", verb)
	return err
}

// restartScreen starts the screen unit again, which runs cage with the
// keyboard layout picked last.
func restartScreen(ctx context.Context) error {
	_, err := rescue.Exec{}.Run(ctx, "systemctl", "restart", "bombvault-rescue.service")
	return err
}

type prober struct{ r *restic.Restic }

func (p prober) Opens(ctx context.Context, repo string, m restic.Mode) error {
	return p.r.RepoOpensErr(ctx, repo, m)
}

// rescueGroup reaches the key deposits of a group. Joining and leaving go
// through the instance's own routes, where the steps around them live.
type rescueGroup struct {
	svc    *api.Service
	routes http.Handler
}

func (g rescueGroup) call(ctx context.Context, method, path string, body any) error {
	var in io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		in = bytes.NewReader(raw)
	}
	req := httptest.NewRequestWithContext(ctx, method, path, in)
	req.Header.Set("Content-Type", "application/json")
	req.Host = "localhost"
	req.RemoteAddr = "127.0.0.1:1"
	rec := httptest.NewRecorder()
	g.routes.ServeHTTP(rec, req)
	var out struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		return fmt.Errorf("%s %s: %d", method, path, rec.Code)
	}
	if !out.OK {
		return errors.New(out.Error)
	}
	return nil
}

func (g rescueGroup) Join(ctx context.Context, phrase string) error {
	return g.call(ctx, http.MethodPost, "/api/group/join", map[string]string{"phrase": phrase})
}

func (g rescueGroup) Leave(ctx context.Context) error {
	return g.call(ctx, http.MethodDelete, "/api/group", nil)
}

func (g rescueGroup) Deposits(ctx context.Context) ([]rescue.Deposit, error) {
	offered, _ := g.svc.OfferedDeposits(ctx)
	out := make([]rescue.Deposit, 0, len(offered))
	for _, d := range offered {
		out = append(out, rescue.Deposit{MemberID: d.MemberID, MemberName: d.MemberName, OwnerID: d.OwnerID, OwnerName: d.OwnerName, Newest: d.Newest})
	}
	return out, nil
}

func (g rescueGroup) OpenDeposit(ctx context.Context, memberID, ownerID, code string, ask bool) (string, error) {
	return g.svc.EmergencyFromGroup(ctx, memberID, ownerID, code, ask)
}

func (g rescueGroup) ReadKit(ctx context.Context, text, identity string) error {
	return g.svc.ReadEmergencyKit(ctx, text, identity)
}

func (g rescueGroup) Repos(context.Context) ([]rescue.Repo, string, error) {
	repos, name, err := g.svc.EmergencyRepos()
	out := make([]rescue.Repo, 0, len(repos))
	for _, r := range repos {
		out = append(out, rescue.Repo{Name: r.Name, Location: r.Location, Mode: r.Mode})
	}
	return out, name, err
}
