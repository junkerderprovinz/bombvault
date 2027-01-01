package api

import (
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/junkerderprovinz/parleyport/kit/signin"

	"github.com/junkerderprovinz/bombvault/internal/store"
)

// routeBuilders are the functions that register routes from a table or a
// constant of another package: the public API and the fortress status, which
// gate themselves on their own tokens, and the routes members call over the
// group channel and the router of a node, which never pass authGate, and the
// kit's sign-in, which decides itself who may call what, and the routes of
// the host, which a paired session never reaches.
var routeBuilders = []string{"mountAPIV1", "registerFortress", "peerMux", "NodeRouter", "mountSignIn", "mountHostRoutes"}

// registeredRoutes reads every pattern the package registers on a mux from
// its source.
func registeredRoutes(t *testing.T) []string {
	t.Helper()
	fset := token.NewFileSet()
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	var parsed []*ast.File
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		src, err := os.ReadFile(name) //nolint:gosec // a source file of this package
		if err != nil {
			t.Fatal(err)
		}
		f, err := parser.ParseFile(fset, name, src, 0)
		if err != nil {
			t.Fatal(err)
		}
		parsed = append(parsed, f)
	}
	return routesIn(t, fset, parsed)
}

// isServeMux reports whether a type expression is *http.ServeMux.
func isServeMux(e ast.Expr) bool {
	star, ok := e.(*ast.StarExpr)
	if !ok {
		return false
	}
	sel, ok := star.X.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	pkg, ok := sel.X.(*ast.Ident)
	return ok && pkg.Name == "http" && sel.Sel.Name == "ServeMux"
}

// isNewServeMux reports whether an expression is a call to http.NewServeMux.
func isNewServeMux(e ast.Expr) bool {
	call, ok := e.(*ast.CallExpr)
	if !ok {
		return false
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	pkg, ok := sel.X.(*ast.Ident)
	return ok && pkg.Name == "http" && sel.Sel.Name == "NewServeMux"
}

// muxNames are the names a function holds a *http.ServeMux under: its
// parameters and variables of that type, and the struct fields of the files.
func muxNames(fn *ast.FuncDecl, fields map[string]bool) map[string]bool {
	names := maps.Clone(fields)
	for _, p := range fn.Type.Params.List {
		if isServeMux(p.Type) {
			for _, n := range p.Names {
				names[n.Name] = true
			}
		}
	}
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.AssignStmt:
			for i, rhs := range x.Rhs {
				if id, ok := x.Lhs[i].(*ast.Ident); ok && isNewServeMux(rhs) {
					names[id.Name] = true
				}
			}
		case *ast.ValueSpec:
			for i, n := range x.Names {
				if isServeMux(x.Type) || (i < len(x.Values) && isNewServeMux(x.Values[i])) {
					names[n.Name] = true
				}
			}
		}
		return true
	})
	return names
}

// routesIn reads the patterns registered on any *http.ServeMux in files: a
// string literal, or a literal joined to a string constant of the files.
func routesIn(t *testing.T, fset *token.FileSet, files []*ast.File) []string {
	t.Helper()
	consts := map[string]ast.Expr{}
	fields := map[string]bool{}
	for _, f := range files {
		ast.Inspect(f, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.GenDecl:
				if x.Tok != token.CONST {
					return true
				}
				for _, spec := range x.Specs {
					vs := spec.(*ast.ValueSpec)
					for i, n := range vs.Names {
						if i < len(vs.Values) {
							consts[n.Name] = vs.Values[i]
						}
					}
				}
			case *ast.Field:
				if isServeMux(x.Type) {
					for _, n := range x.Names {
						fields[n.Name] = true
					}
				}
			}
			return true
		})
	}
	var value func(ast.Expr) (string, bool)
	value = func(e ast.Expr) (string, bool) {
		switch x := e.(type) {
		case *ast.BasicLit:
			s, err := strconv.Unquote(x.Value)
			return s, err == nil
		case *ast.Ident:
			if c, ok := consts[x.Name]; ok {
				return value(c)
			}
			return "", false
		case *ast.BinaryExpr:
			a, okA := value(x.X)
			b, okB := value(x.Y)
			return a + b, okA && okB && x.Op == token.ADD
		}
		return "", false
	}
	var out []string
	for _, f := range files {
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			muxes := muxNames(fn, fields)
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok || len(call.Args) != 2 {
					return true
				}
				sel, ok := call.Fun.(*ast.SelectorExpr)
				if !ok || (sel.Sel.Name != "HandleFunc" && sel.Sel.Name != "Handle") {
					return true
				}
				var recv string
				switch x := sel.X.(type) {
				case *ast.Ident:
					recv = x.Name
				case *ast.SelectorExpr:
					recv = x.Sel.Name
				}
				if !muxes[recv] {
					return true
				}
				pattern, ok := value(call.Args[0])
				if !ok {
					if !slices.Contains(routeBuilders, fn.Name.Name) {
						t.Errorf("%s: %s registers a route this test cannot read", fset.Position(call.Pos()), fn.Name.Name)
					}
					return true
				}
				out = append(out, pattern)
				return true
			})
		}
	}
	slices.Sort(out)
	return out
}

func TestRoutesAreFoundOnAMuxOfAnyName(t *testing.T) {
	const src = `package api

type server struct{ routes *http.ServeMux }

func a() {
	m := http.NewServeMux()
	m.HandleFunc("GET /a", nil)
}

func b(r *http.ServeMux) { r.Handle("GET /b", nil) }

func (s *server) c() {
	var inner *http.ServeMux
	inner.HandleFunc("GET /c", nil)
	s.routes.HandleFunc("GET /d", nil)
}
`
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "routes.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := routesIn(t, fset, []*ast.File{f}), []string{"GET /a", "GET /b", "GET /c", "GET /d"}; !slices.Equal(got, want) {
		t.Fatalf("routes = %v, want %v", got, want)
	}
}

// pairedRefused are the routes the session of a paired phone is refused on
// purpose. A route that is on neither this list nor pairedRoutes fails
// TestEveryRouteIsDecidedForAPairedSession, so whoever adds one decides.
var pairedRefused = []string{
	// App backups of this phone belong to the phone itself, never to another
	// phone paired with it.
	"DELETE /api/android/templates/{id}",
	"GET /api/android/apps",
	"GET /api/android/icons/{name}",
	"GET /api/android/runs",
	"GET /api/android/versions",
	"GET /api/android/removed",
	"GET /api/android/status",
	"GET /api/android/templates",
	"POST /api/android/apps/backup",
	"POST /api/android/apps/restore",
	"POST /api/android/templates",
	"POST /api/android/templates/{id}/run",
	"PUT /api/android/templates/{id}",
	"GET /api/android/apps/{pkg}/versions",
	"GET /api/android/labels",
	"PATCH /api/android/versions/{id}",
	"PATCH /api/android/backup",
	"GET /api/android/check",
	"POST /api/android/check",
	"PUT /api/android/check",
	"POST /api/android/templates/preview",
	"POST /api/android/versions/{id}/restore",
	"PUT /api/android/apps/{pkg}/labels",
	"GET /api/android/wifi",
	"POST /api/android/wifi/backup",
	"POST /api/android/wifi/restore",
	"GET /api/android/storage",
	"POST /api/android/storage/login",
	"GET /api/android/backups",
	"GET /api/android/cleanup",
	"POST /api/android/cancel",
	"POST /api/android/cleanup",
	"POST /api/android/connect",
	"GET /api/android/signin",
	"POST /api/android/signin",
	"DELETE /api/android/signin",
	"PUT /api/android/choices",
	"POST /api/android/move/look",
	"GET /api/android/move",
	"POST /api/android/move",
	"POST /api/encryption/codes",
	// The address passkeys and sign-in services go by, tokens, MCP keys and
	// OAuth. The sign-in itself refuses a phone what it may not do there.
	"GET /api/address",
	"PUT /api/address",
	"DELETE /api/mcp/keys/{id}",
	"DELETE /api/tokens/{id}",
	"DELETE /api/widget/token",
	"GET /api/mcp/certificate",
	"GET /api/mcp/keys",
	"GET /api/mcp/keys/{id}/activity",
	"GET /api/oauth/authorize",
	"GET /api/tokens",
	"GET /api/tokens/{id}/activity",
	"PATCH /api/mcp/keys/{id}",
	"PATCH /api/tokens/{id}",
	"POST /api/mcp/certificate/names",
	"POST /api/mcp/keys",
	"POST /api/mcp/keys/{id}/revoke",
	"POST /api/mcp/keys/{id}/rotate",
	"POST /api/oauth/authorize",
	"POST /api/tokens",
	"POST /api/tokens/{id}/revoke",
	"POST /api/tokens/{id}/rotate",
	"POST /api/widget/token",
	"PUT /api/mcp/oauth",
	// The backup key, the recovery kit, deposits and the emergency.
	"DELETE /api/emergency",
	"DELETE /api/group/deposits/{owner}",
	"GET /api/backup-key",
	"GET /api/emergency",
	"GET /api/emergency/deposits",
	"GET /api/emergency/offsite-entries",
	"GET /api/group/deposits",
	"GET /api/recovery-kit",
	"POST /api/emergency/adopt",
	"POST /api/emergency/attach",
	"POST /api/emergency/finish",
	"POST /api/emergency/group",
	"POST /api/emergency/offsite-entries",
	"POST /api/emergency/offsite-open",
	"POST /api/emergency/read",
	"POST /api/emergency/sign-ins",
	"POST /api/emergency/try-again",
	"POST /api/emergency/undo",
	"POST /api/group/deposit/renew",
	"POST /api/group/deposits/releases/{id}",
	"POST /api/recovery-kit/ack",
	"POST /api/checks/decision",
	"POST /api/recovery-kit/read",
	// The server's own snapshots: reading them reaches the host, and every
	// action changes it.
	"GET /api/host-snapshots",
	"GET /api/host-snapshots/plans",
	"POST /api/host-snapshots/create",
	"POST /api/host-snapshots/rename",
	"POST /api/host-snapshots/hold",
	"POST /api/host-snapshots/estimate",
	"POST /api/host-snapshots/delete",
	"POST /api/host-snapshots/where",
	"POST /api/host-snapshots/free",
	"POST /api/host-snapshots/plans",
	"PUT /api/host-snapshots/plans/{id}",
	"DELETE /api/host-snapshots/plans/{id}",
	"POST /api/host-snapshots/plans/{id}/run",
	// Joining and changing the group and the fortress, roles, receivers, pull sources and ZFS replication peers.
	"DELETE /api/fleet/peers/{id}",
	"DELETE /api/fortress",
	"DELETE /api/fortress/members/{id}",
	"GET /api/fortress",
	"GET /api/fortress/members/{id}/status",
	"DELETE /api/group",
	"DELETE /api/group/members/{id}",
	"DELETE /api/group/members/{id}/key",
	"DELETE /api/group/members/{id}/roles/{role}",
	"DELETE /api/group/phrase/show",
	"DELETE /api/pull/sources/{id}",
	"DELETE /api/receiver/repos/{id}",
	"DELETE /api/receiver/server",
	"DELETE /api/receiver/server/logins/{id}",
	"DELETE /api/shared-repo",
	"DELETE /api/shared-repo/members/{id}",
	"POST /api/foreign/vm-pools",
	"GET /api/shared-repo",
	"GET /api/shared-repo/others",
	"POST /api/shared-repo",
	"POST /api/shared-repo/check",
	"POST /api/shared-repo/joins/{id}/allow",
	"POST /api/shared-repo/joins/{id}/refuse",
	"POST /api/shared-repo/offers/{id}/join",
	"POST /api/shared-repo/offers/{id}/leave",
	"POST /api/shared-repo/others/open",
	"POST /api/shared-repo/own-copies",
	"DELETE /api/zfs/replica/servers/{id}",
	"GET /api/fleet/mesh-offers",
	"GET /api/pull/sources",
	"GET /api/receiver/repos",
	"GET /api/receiver/repos/{id}/inventory",
	"GET /api/receiver/server",
	"GET /api/receiver/server/template",
	"GET /api/zfs/receive/{slot}/members/{member}/send",
	"GET /api/zfs/receive/{slot}/points",
	"GET /api/zfs/replica/key",
	"GET /api/zfs/replica/local-pools",
	"PATCH /api/zfs/receive/requests/{id}",
	"PATCH /api/zfs/replica/servers/{id}",
	"POST /api/fleet/mesh-offers/{id}/accept",
	"POST /api/fleet/mesh-offers/{id}/decline",
	"POST /api/fleet/peers/{id}/check/{domain}",
	"POST /api/fleet/peers/{id}/mesh-offer",
	"POST /api/fortress/join",
	"POST /api/fortress/open/{id}",
	"POST /api/fortress/phrase",
	"POST /api/fortress/phrase/show",
	"POST /api/fortress/rejoin",
	"POST /api/fortress/step-out",
	"POST /api/group/join",
	// The first start of the desktop app belongs to the person at the
	// computer.
	"GET /api/desktop/start",
	"POST /api/desktop/start",
	"POST /api/group/members/{id}/window",
	"GET /api/group/members/{id}/phone-plan",
	"PUT /api/group/members/{id}/phone-plan",
	"DELETE /api/group/members/{id}/phone-plan",
	"POST /api/group/members/{id}/approve",
	"POST /api/group/members/{id}/refuse",
	"POST /api/group/phrase",
	"POST /api/group/phrase/show",
	"POST /api/group/roles/requests/{id}",
	"POST /api/offsite/group-receivers/{id}/login",
	"POST /api/pull/sources",
	"POST /api/pull/sources/{id}/open",
	"POST /api/pull/sources/{id}/test",
	"POST /api/receiver/repos",
	"POST /api/receiver/repos/{id}/check",
	"POST /api/receiver/server",
	"POST /api/receiver/server/check",
	"POST /api/zfs/receive/requests/{id}",
	"POST /api/zfs/receive/{slot}/members/{member}/abort",
	"POST /api/zfs/replica/servers",
	"POST /api/zfs/replica/servers/test",
	"POST /api/zfs/replica/servers/{id}/forget-host-key",
	"POST /api/zfs/replica/servers/{id}/test",
	"PUT /api/fleet/peers/{id}",
	"PUT /api/fortress/permissions",
	"PUT /api/group/members/{id}/roles/{role}",
	"PUT /api/group/relay",
	"PUT /api/pull/sources/{id}",
	"PUT /api/receiver/repos/{id}",
	"PUT /api/receiver/server/host",
	"PUT /api/shared-repos/{id}/upkeep",
	"POST /api/shared-repos/{id}/take-back",
	"POST /api/shared-repos/{id}/upkeep/run",
	"POST /api/shared-repos/{id}/former/{host}/forget",
	"PUT /api/zfs/receive/{slot}/members/{member}",
	// Storage locations, their connections and sign-ins, and where entries are placed.
	"DELETE /api/cloud/creds-sets/note",
	"DELETE /api/cloud/creds-sets/{id}",
	"DELETE /api/offsite/destinations/{id}",
	"DELETE /api/offsite/targets/{id}",
	"DELETE /api/rclone/{name}",
	"DELETE /api/repos/{id}",
	"DELETE /api/settings/primary-remote/{domain}",
	"GET /api/cloud",
	"GET /api/cloud/creds-sets",
	"GET /api/offsite/destinations/{id}/erasure",
	"GET /api/offsite/destinations/{id}/removal",
	"GET /api/offsite/targets/{id}/direct",
	"GET /api/offsite/targets/{id}/move",
	"GET /api/offsite/{domain}/deploy-snippet",
	"GET /api/placement/default/{domain}/apply",
	"GET /api/placement/default/{domain}/confirm",
	"GET /api/placement/defaults",
	"GET /api/placement/new-target-preview",
	"GET /api/placement/options",
	"GET /api/rclone",
	"GET /api/settings/primary-remote/{domain}",
	"GET /api/storage/locations/{id}/erasure",
	"GET /api/storage/locations/{id}/keep/preview",
	"GET /api/storage/locations/{id}/removal",
	"PATCH /api/repos/{id}",
	"POST /api/cloud",
	"POST /api/cloud/creds-sets",
	"POST /api/cloud/creds-sets/{id}/default",
	"POST /api/cloud/creds-sets/{id}/test",
	"POST /api/encryption/detect",
	"POST /api/offsite/destinations",
	"POST /api/offsite/destinations/{id}/adopt/{target}",
	"POST /api/offsite/destinations/{id}/domains/{domain}",
	"POST /api/offsite/destinations/{id}/erasure",
	"POST /api/offsite/destinations/{id}/primary/{domain}",
	"POST /api/offsite/destinations/{id}/removal",
	"POST /api/offsite/drafts/check",
	"POST /api/offsite/drafts/folders",
	"POST /api/offsite/drafts/install-key",
	"POST /api/offsite/drafts/mkdir",
	"POST /api/offsite/rclone-remote",
	"POST /api/offsite/targets",
	"POST /api/offsite/targets/{id}/direct/test",
	"POST /api/offsite/targets/{id}/move",
	"POST /api/offsite/targets/{id}/tamper-test",
	"POST /api/offsite/targets/{id}/test",
	"POST /api/offsite/{domain}/tamper-test",
	"POST /api/offsite/{domain}/test",
	"POST /api/placement/default/{domain}/apply",
	"POST /api/placement/default/{domain}/confirm",
	"POST /api/placement/default/{domain}/preview",
	"POST /api/placement/exclude",
	"POST /api/rclone",
	"POST /api/repos",
	"POST /api/repos/{id}/connect",
	"POST /api/settings/primary-remote/{domain}/tamper-test",
	"POST /api/settings/primary-remote/{domain}/test",
	"POST /api/storage/locations/{id}/check",
	"POST /api/storage/locations/{id}/erasure",
	"POST /api/storage/locations/{id}/keep/apply",
	"POST /api/storage/locations/{id}/removal",
	"POST /api/storage/locations/{id}/start-over",
	"PUT /api/offsite/destinations/{id}",
	"PUT /api/offsite/destinations/{id}/connection",
	"PUT /api/offsite/targets/{id}",
	"PUT /api/placement/default/{domain}",
	"PUT /api/settings/primary-remote/{domain}",
	"PUT /api/storage/locations/{id}/name",
	"PUT /api/storage/locations/{id}/keep",
	"PUT /api/storage/locations/{id}/risk-accepted",
	"PUT /api/storage/sections/{domain}/local",
	"PUT /api/zfs/replica/only",
	"POST /api/storage/own-folders",
	"POST /api/storage/own-folders/preview",
	// Settings, notifications, integrations, discovery and the settings backup,
	// and the imports, which read host folders the phone does not look into or
	// create storage locations and sign-ins.
	"GET /api/config/snapshots",
	"GET /api/homeassistant",
	"GET /api/mdns",
	"GET /api/notify",
	"GET /api/encryption",
	"GET /api/settings/copies",
	"GET /api/settings/export",
	"GET /api/settings/idle",
	"GET /api/settings/streaming",
	"GET /api/vm/ssh",
	"POST /api/config/restore",
	"POST /api/import/appdata-backup",
	"POST /api/import/appdata-backup/scan",
	"POST /api/import/tools",
	"POST /api/import/tools/preview",
	"POST /api/notify",
	"POST /api/notify/test",
	"POST /api/settings/import",
	"POST /api/spike",
	"POST /api/vm/ssh/test",
	"POST /api/zfs/check",
	"PUT /api/anomalies/items/{targetId}/prefs",
	"PUT /api/homeassistant",
	"PUT /api/mdns",
	"PUT /api/settings",
	"PUT /api/settings/idle",
	"PUT /api/settings/streaming",
	// Downloads and exports of what is backed up but a database dump, and the
	// diagnostics bundle.
	"GET /api/containers/{name}/appexports/{id}/download",
	"POST /api/containers/{name}/appexports/{id}/import",
	"GET /api/diagnostics",
	"GET /api/flash/download",
	"POST /api/containers/{name}/export",
	"POST /api/items/{domain}/{name}/export",
	"POST /api/items/{domain}/{name}/export/preview",
	"POST /api/vms/{name}/export",
	// Changing an image set, copying files out of an image into a folder,
	// mounting or downloading a whole image, and planning or starting a
	// restore or a clone that writes a whole disk or a partition.
	"DELETE /api/disks/mounts/{id}",
	"DELETE /api/disks/sets/{id}",
	"GET /api/disks/clone/{id}",
	"GET /api/disks/images/{id}/download",
	"GET /api/disks/mounts",
	"POST /api/disks/clone",
	"POST /api/disks/clone/plan",
	"POST /api/disks/clone/{id}/cancel",
	"POST /api/disks/images/{id}/extract",
	"POST /api/disks/images/{id}/mount",
	"POST /api/disks/imager/install",
	// The protected folder of the desktop app: its state, its setup after the
	// administrator prompt and its delete test belong to the computer itself.
	"GET /api/desktop/vault",
	"POST /api/desktop/vault/install",
	"POST /api/desktop/vault/test",
	"POST /api/desktop/vault/free",
	"POST /api/disks/restore",
	"POST /api/disks/restore/partition",
	"POST /api/disks/restore/partition/plan",
	"POST /api/disks/restore/partition/targets",
	"POST /api/disks/restore/plan",
	"POST /api/disks/sets",
	"PUT /api/disks/sets/{id}",
	// Changing, deleting and pruning entries and their backups.
	"DELETE /api/containers/{name}",
	"DELETE /api/containers/{name}/alias/{old}",
	"DELETE /api/containers/{name}/backups",
	"DELETE /api/containers/{name}/dbimport-kept/{stamp}",
	"DELETE /api/files/sets/{id}",
	"DELETE /api/files/sets/{id}/backups",
	"DELETE /api/items/{domain}/{name}/offsite/{target}/removal",
	"DELETE /api/items/{domain}/{name}/removal",
	"DELETE /api/items/{domain}/{name}/timeline/{key}",
	"DELETE /api/snapshots/{domain}/{id}",
	"DELETE /api/vms/{name}",
	"DELETE /api/vms/{name}/alias/{old}",
	"DELETE /api/vms/{name}/backups",
	"DELETE /api/zfs/datasets/{id}",
	"DELETE /api/zfs/datasets/{id}/backups",
	"DELETE /api/zfs/datasets/{id}/safety-snapshots",
	"GET /api/containers/{name}/excludes/suggest",
	"GET /api/files/programs/icon",
	"GET /api/files/sets/preset",
	"GET /api/items/{domain}/{name}/offsite/{target}/removal",
	"GET /api/items/{domain}/{name}/removal",
	"GET /api/items/{domain}/{name}/timeline/{key}/delete",
	"PATCH /api/containers/{name}",
	"PATCH /api/files/sets/{id}",
	"PATCH /api/vms/{name}",
	"PATCH /api/zfs/datasets/{id}",
	"PATCH /api/zfs/datasets/{id}/replica",
	"POST /api/browse/mkdir",
	"POST /api/containers/schedule-include",
	"POST /api/containers/{name}/excludes/preview",
	"POST /api/containers/{name}/tag",
	"POST /api/containers/{name}/takeover",
	"POST /api/files/sets",
	"POST /api/items/{domain}/{name}/placement/preview",
	"POST /api/prune/{domain}",
	"GET /api/repair",
	"POST /api/repair/{domain}",
	"DELETE /api/repair/{domain}",
	"POST /api/unlock/{domain}",
	"POST /api/vms/schedule-include",
	"POST /api/vms/{name}/takeover",
	"POST /api/zfs/datasets",
	"POST /api/zfs/datasets/{id}/probe",
	"POST /api/zfs/datasets/{id}/replica/take-over",
	"POST /api/zfs/excludes/preview",
	"PUT /api/containers/backup-order",
	"PUT /api/vms/backup-order",
	// Ending the hold a finding settled on a paired phone keeps, which lets
	// the old backups be pruned.
	"POST /api/anomalies/release",
	// The servers home runs backups on, which hold a root shell on each.
	"GET /api/nodes",
	"GET /api/nodes/candidates",
	"POST /api/nodes",
	"POST /api/nodes/{id}/replace",
	"DELETE /api/nodes/{id}",
	"POST /api/nodes/{id}/placement",
	"PUT /api/nodes/{id}/schedule",
	"PUT /api/nodes/{id}/copy-onward",
	"PUT /api/nodes/{id}/planned",
	"GET /api/nodes/routes",
	"POST /api/nodes/{id}/compose",
	"GET /api/nodes/{id}/api/{path...}",
	"POST /api/nodes/{id}/api/{path...}",
	"PATCH /api/nodes/{id}/api/{path...}",
	"PUT /api/receiver/node-address",
	// This instance as a node, which the server that plans it holds a root
	// shell on.
	"GET /api/node/home",
}

// sessionRoutes are the registered routes that need a session.
func sessionRoutes(t *testing.T) []string {
	t.Helper()
	var out []string
	for _, r := range registeredRoutes(t) {
		path := r
		if _, p, ok := strings.Cut(r, " "); ok {
			path = p
		}
		if !authGatePublicPath(path) {
			out = append(out, r)
		}
	}
	return out
}

func TestEveryRouteIsDecidedForAPairedSession(t *testing.T) {
	routes := sessionRoutes(t)
	for _, r := range routes {
		allowed, refused := pairedRoutes[r], slices.Contains(pairedRefused, r)
		switch {
		case allowed && refused:
			t.Errorf("%s is both allowed and refused to a paired phone", r)
		case !allowed && !refused:
			t.Errorf("%s is neither allowed nor refused to a paired phone: add it to pairedRoutes or to pairedRefused", r)
		}
	}
	for r := range pairedRoutes {
		if !slices.Contains(routes, r) {
			t.Errorf("pairedRoutes lists %s, which is no route", r)
		}
	}
	for _, r := range pairedRefused {
		if !slices.Contains(routes, r) {
			t.Errorf("pairedRefused lists %s, which is no route", r)
		}
	}
}

// requestFor is a request that matches pattern, with every wildcard filled.
func requestFor(pattern string) *http.Request {
	method, path, _ := strings.Cut(pattern, " ")
	path = regexp.MustCompile(`\{[^}]+\}`).ReplaceAllString(path, "abc")
	r := httptest.NewRequest(method, path, strings.NewReader("{}"))
	r.Header.Set("Content-Type", "application/json")
	return r
}

func TestAPairedSessionReachesTheListedRoutesAndIsRefusedTheRest(t *testing.T) {
	in := newInstance(t, "attic", strings.Repeat("b2", 32))
	hash, epoch, _ := in.h.phoneSigning()
	paired := listedPhoneSession(t, in.st, in.appKey, hash, epoch)
	full := in.session

	// The gate is what decides, so every route answers from a handler that
	// does nothing.
	mux := http.NewServeMux()
	routes := sessionRoutes(t)
	for _, r := range routes {
		mux.HandleFunc(r, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	}
	gate := in.h.authGate(mux)
	for _, r := range routes {
		for _, session := range []string{paired, full} {
			req := requestFor(r)
			req.AddCookie(sessionCookieFor(session))
			w := httptest.NewRecorder()
			gate.ServeHTTP(w, req)
			want := http.StatusNoContent
			if session == paired && !pairedRoutes[r] {
				want = http.StatusForbidden
				if !strings.Contains(w.Body.String(), codeOwnLoginNeeded) {
					t.Errorf("%s refused a paired session without the code: %s", r, w.Body.String())
				}
			}
			if w.Code != want {
				t.Errorf("%s with the session of a %s answered %d, want %d", r, map[bool]string{true: "paired phone", false: "person"}[session == paired], w.Code, want)
			}
		}
	}
}

func TestAPairedSessionIsRefusedSomethingOfEveryKindItMayNotDo(t *testing.T) {
	in := newInstance(t, "attic", strings.Repeat("b2", 32))
	hash, epoch, _ := in.h.phoneSigning()
	in.session = listedPhoneSession(t, in.st, in.appKey, hash, epoch)
	for _, route := range []struct {
		method, path string
		body         any
	}{
		{http.MethodPut, signin.APIPrefix + "me/password", map[string]any{"next": "a password of my own"}},
		{http.MethodPost, signin.APIPrefix + "methods/oidc", map[string]any{}},
		{http.MethodPut, "/api/address", map[string]any{"address": "https://elsewhere.example"}},
		{http.MethodPost, "/api/tokens", map[string]any{"label": "mine"}},
		{http.MethodGet, "/api/recovery-kit", nil},
		{http.MethodGet, "/api/backup-key", nil},
		{http.MethodPost, "/api/emergency/read", map[string]any{"key": strings.Repeat("e", 64)}},
		{http.MethodPost, "/api/group/phrase/show", map[string]any{"password": "x"}},
		{http.MethodPost, "/api/fortress/phrase/show", map[string]any{"password": "x"}},
		{http.MethodPost, "/api/receiver/server", map[string]any{}},
		{http.MethodPost, "/api/offsite/targets", map[string]any{"domain": "files", "repo": "/somewhere"}},
		{http.MethodGet, "/api/cloud/creds-sets", nil},
		{http.MethodPut, "/api/settings", map[string]any{}},
		{http.MethodGet, "/api/notify", nil},
		{http.MethodGet, "/api/diagnostics", nil},
		{http.MethodPatch, "/api/containers/nginx", map[string]any{"preHook": "touch /tmp/x"}},
		{http.MethodPost, "/api/prune/files", map[string]any{}},
		{http.MethodPatch, "/api/zfs/replica/servers/abc", map[string]any{"host": "elsewhere.example"}},
		{http.MethodPatch, "/api/zfs/datasets/abc/replica", map[string]any{"target": map[string]any{"kind": "none"}}},
	} {
		code, out := in.do(t, route.method, route.path, route.body)
		if code != http.StatusForbidden || out["code"] != codeOwnLoginNeeded {
			t.Errorf("%s %s with a paired session: %d %v", route.method, route.path, code, out)
		}
	}
	if code, out := in.do(t, http.MethodGet, "/api/status", nil); code != http.StatusOK || out["ok"] != true {
		t.Fatalf("the overview with a paired session: %d %v", code, out)
	}
	if code, _ := in.do(t, http.MethodGet, "/api/no-such-route", nil); code != http.StatusNotFound {
		t.Fatalf("a path no route matches answers %d to a paired session", code)
	}
}

// pairedReads sends every GET route on pairedRoutes through the router with
// the instance's session and returns each answer by route. A wildcard takes
// the value fill gives for the path, and a handler that panics on this bare
// instance answers nothing, which leaks nothing either.
func pairedReads(in *instance, fill func(path string) string) map[string]string {
	wildcard := regexp.MustCompile(`\{[^}]+\}`)
	out := map[string]string{}
	for pattern := range pairedRoutes {
		method, path, _ := strings.Cut(pattern, " ")
		if method != http.MethodGet {
			continue
		}
		path = wildcard.ReplaceAllString(path, fill(path))
		func() {
			defer func() { _ = recover() }()
			req := httptest.NewRequest(method, path, nil)
			req.AddCookie(sessionCookieFor(in.session))
			w := httptest.NewRecorder()
			in.router.ServeHTTP(w, req)
			out[pattern] = w.Body.String()
		}()
	}
	return out
}

func TestAPairedSessionSeesNoLocationOrHookInWhatItReads(t *testing.T) {
	in := newInstance(t, "attic", strings.Repeat("b2", 32))
	const (
		withSignIn = "rest:https://user:s3cr'et@box:8000/files"
		withParams = "rclone::s3,access_key_id=AKIDLEAK,secret_access_key='LEAK,KEY':bucket/vms"
		hook       = "curl -fsS https://hc-ping.com/hooksecret"
	)
	if _, err := in.st.MutateSettings(func(s *store.Settings) error {
		s.FilesPath, s.ZFSPath, s.ContainersPath, s.VMsPath = withSignIn, withSignIn, withSignIn, withParams
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := in.st.CreateOffsiteTarget(store.OffsiteTarget{Domain: "files", Name: "box", Repo: withSignIn, Enabled: true}); err != nil {
		t.Fatal(err)
	}
	named, err := in.st.CreateOffsiteTarget(store.OffsiteTarget{Name: "named", Repo: withParams, Role: "repo", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	set, err := in.st.CreateFileSet(store.FileSet{Name: "docs", Path: "/mnt/user/docs", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	ds, err := in.st.CreateZFSDataset(store.ZFSDataset{Dataset: "tank/data", Enabled: true, HookContainer: "db", PreSnapshot: hook, PostSnapshot: hook})
	if err != nil {
		t.Fatal(err)
	}
	srv, err := in.st.CreateZFSReplicaServer(store.ZFSReplicaServer{Name: "far", Host: "replica-host.leak", User: "replicauser", Port: 2222, Pool: "tank", Root: "tank/replica"})
	if err != nil {
		t.Fatal(err)
	}
	if err := in.st.SetZFSReplicaTarget(ds.ID, store.ZFSReplicaTargetServer, srv.ID); err != nil {
		t.Fatal(err)
	}
	fill := func(path string) string {
		switch {
		case strings.HasPrefix(path, "/api/files/sets/"):
			return set.ID
		case strings.HasPrefix(path, "/api/zfs/datasets/"):
			return ds.ID
		case strings.HasPrefix(path, "/api/storage/locations/"):
			return named.ID
		case strings.HasPrefix(path, "/api/items/"), strings.HasPrefix(path, "/api/retention/"):
			return "files"
		}
		return "abc"
	}
	passwords := []string{"s3cr", "AKIDLEAK", "LEAK,KEY"}
	leaks := append(slices.Clone(passwords), "hooksecret", "replica-host.leak", "replicauser")
	hookSeen, hostSeen := false, false
	for route, body := range pairedReads(in, fill) {
		hookSeen = hookSeen || strings.Contains(body, "hooksecret")
		hostSeen = hostSeen || strings.Contains(body, "replica-host.leak")
		for _, leak := range passwords {
			if strings.Contains(body, leak) {
				t.Errorf("%s answered the person's own session with %q", route, leak)
			}
		}
	}
	if !hookSeen || !hostSeen {
		t.Fatal("the person's own session does not read the hook or the replica server's address anywhere, so this test proves nothing")
	}
	hash, epoch, _ := in.h.phoneSigning()
	in.session = listedPhoneSession(t, in.st, in.appKey, hash, epoch)
	for route, body := range pairedReads(in, fill) {
		for _, leak := range leaks {
			if strings.Contains(body, leak) {
				t.Errorf("%s answered a paired session with %q", route, leak)
			}
		}
	}
}
