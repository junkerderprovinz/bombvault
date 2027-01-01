package api

import (
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/config"
	"github.com/junkerderprovinz/bombvault/internal/dockercli"
	"github.com/junkerderprovinz/bombvault/internal/progress"
	"github.com/junkerderprovinz/bombvault/internal/schedule"
	"github.com/junkerderprovinz/bombvault/internal/spike"
	"github.com/junkerderprovinz/bombvault/internal/store"
	"github.com/junkerderprovinz/parleyport/kit/mqttha"
	"github.com/junkerderprovinz/parleyport/kit/signin"
)

// Handler bundles the JSON API dependencies and builds the router.
type Handler struct {
	cfg       config.Config
	store     *store.Repo
	docker    dockercli.Docker
	svc       *Service
	scheduler *schedule.Scheduler
	probes    []spike.Probe
	progress  *progress.Store // optional; nil = SSE progress endpoint streams nothing
	// routes are the ones the host adds, behind the same gates as the rest.
	routes map[string]http.Handler
	// containersLastRun / vmsLastRun drive the everyN due-gates in
	// ReloadWithDueChecks for their respective domains.
	containersLastRun schedule.LastRunFunc
	vmsLastRun        schedule.LastRunFunc
	flashLastRun      schedule.LastRunFunc
	configLastRun     schedule.LastRunFunc
	filesLastRun      schedule.LastRunFunc
	zfsLastRun        schedule.LastRunFunc
	everythingLastRun schedule.LastRunFunc

	// Cached host-integration check, warmed once at startup so the dashboard
	// shows the result list instantly. Guarded by spikeMu; refreshed on POST.
	spikeMu     sync.RWMutex
	spikeChecks any
	spikeAllOK  bool
	spikeRan    bool

	copies copiesRun

	// auth is the kit's sign-in, opened by OpenSignIn. The reset code it
	// logs goes to resetOut, stdout itself and not the logger: the logger
	// feeds the log ring, the ring is copied into the diagnostics bundle, and
	// a bundle gets attached to bug reports.
	auth     *signin.Auth
	public   atomic.Pointer[url.URL]
	resetOut io.Writer
	// windows are the keys of the windows on other instances.
	windows windowKeys
	// ownWays keeps the end of a reset apart from an OAuth grant on its
	// way: the end holds it to write, the consent and the code exchange hold
	// it to read.
	ownWays sync.RWMutex

	// login brute-force throttle: timestamps of recent failed logins, keyed by
	// client IP (see loginClientKey) so one source locking itself out can't also
	// lock out every other client — including the legitimate operator logging in
	// from a different address. A single shared counter would let an
	// unauthenticated caller with no credentials permanently deny the real
	// password from anywhere else.
	//
	// This genuinely fixes that for BombVault's default deployment — direct
	// exposure or bridge networking, where each client's real address reaches
	// RemoteAddr unmodified: an attacker's failures on one IP no longer touch
	// the operator's bucket on another. It does NOT help the OTHER documented
	// topology, remote access behind a reverse proxy (docs/configuration.md):
	// every request the proxy forwards shares the proxy's address in
	// RemoteAddr, so every client behind that proxy — attacker and operator
	// alike — still lands in one shared bucket, same as the single global
	// counter this replaces. See loginClientKey's doc comment (handlers.go)
	// for the full reasoning and why trusting a forwarded-for header to fix
	// that isn't safe here.
	loginMu    sync.Mutex
	loginFails map[string][]time.Time
	// loginSweepCalls counts loginThrottled calls since the last full sweep of
	// loginFails (see loginSweepEvery/sweepLoginFailsLocked in handlers.go) —
	// bounds the map's total memory even under a flood of one-off keys that
	// are each queried exactly once. Guarded by loginMu, like loginFails.
	loginSweepCalls int

	// mcp holds the MCP endpoint's transport, its per-key budget and the
	// counters /metrics reports. mountMCP creates one when NewHandler did not.
	mcp *mcpState

	// ha is the MQTT link to Home Assistant, created by Router.
	ha *mqttha.Bridge

	// mdns is the running network announcement, if any.
	mdns mdnsState
}

// NewHandler constructs the API handler.
func NewHandler(
	cfg config.Config,
	st *store.Repo,
	d dockercli.Docker,
	svc *Service,
	scheduler *schedule.Scheduler,
	probes []spike.Probe,
) *Handler {
	h := &Handler{
		cfg:       cfg,
		store:     st,
		docker:    d,
		svc:       svc,
		scheduler: scheduler,
		probes:    probes,
		resetOut:  os.Stdout,
		// Same gate queries main.go wires for the initial reload. A settings
		// save re-arms the scheduler through this handler, so a divergence here
		// would mean the gates changed meaning the first time a user pressed a
		// switch. See main.go's own comment for why each is what it is.
		containersLastRun: schedule.ContainersDueGate(st),
		vmsLastRun:        schedule.VMsDueGate(st),
		flashLastRun:      schedule.LastRunFunc(st.LastSuccessfulFlashBackup),
		configLastRun:     schedule.LastRunFunc(st.LastSuccessfulConfigBackup),
		filesLastRun:      schedule.FilesDueGate(st),
		zfsLastRun:        schedule.ZFSDueGate(st, zfsReplicaGate(svc)),
		everythingLastRun: schedule.LastRunFunc(st.LastEverythingPass),
		// Initialized explicitly rather than relying on every loginFails call
		// site happening to only read-or-delete a nil map without ever
		// assigning into it directly (recordLoginFail lazily allocates too,
		// but only because it has to for zero-value *Handler in tests — a
		// future edit that assigns into loginFails elsewhere without that
		// same nil-check would panic).
		loginFails: make(map[string][]time.Time),
		mcp:        newMCPState(),
	}
	if svc != nil {
		svc.peerActivity = h.activity
		svc.peerSession = h.phoneSession
		svc.pageSession = h.phoneSessionCookie
	}
	return h
}

// SetProgress wires the live-progress store the SSE endpoint streams from (the
// same store the service publishes backup/restore percentages to). Called from
// main; must be set before Router() so the route reflects it.
func (h *Handler) SetProgress(p *progress.Store) { h.progress = p }

// Handle adds a route of the host, such as the desktop app's rescue stick
// page, before Router builds the mux.
func (h *Handler) Handle(pattern string, handler http.Handler) {
	if h.routes == nil {
		h.routes = map[string]http.Handler{}
	}
	h.routes[pattern] = handler
}

// mountHostRoutes registers the routes Handle added.
func (h *Handler) mountHostRoutes(mux *http.ServeMux) {
	for pattern, handler := range h.routes {
		mux.Handle(pattern, handler)
	}
}

// Router returns the API mux with Go 1.22 method+path patterns. All routes are
// under /api/.  The entire mux is wrapped with authGate so that when
// authentication is enabled every request (other than the public allow-listed
// paths) requires a valid session cookie.
func (h *Handler) Router() http.Handler {
	if h.auth == nil && h.store != nil {
		if err := h.openSignIn(); err != nil {
			log.Printf("api: the sign-in did not open: %v", err)
			return signInBroken()
		}
	}
	mux := http.NewServeMux()

	if mcpShipped {
		h.mountMCP(mux)
	}

	// The public API (api_v1.go) gates itself on its own tokens, like /mcp,
	// and is allow-listed in authGate. The token routes below manage those
	// tokens and stay session-protected.
	h.mountAPIV1(mux)
	// The fortress status gates itself the same way, on an API token or a
	// signed-in browser, and is allow-listed in authGate too.
	h.registerFortress(mux)
	mux.HandleFunc("GET /api/tokens", h.handleListAPITokens)
	mux.HandleFunc("POST /api/tokens", h.handleCreateAPIToken)
	mux.HandleFunc("PATCH /api/tokens/{id}", h.handleUpdateMCPKey)
	mux.HandleFunc("POST /api/tokens/{id}/rotate", h.handleRotateMCPKey)
	mux.HandleFunc("POST /api/tokens/{id}/revoke", h.handleRevokeMCPKey)
	mux.HandleFunc("DELETE /api/tokens/{id}", h.handlePurgeMCPKey)
	mux.HandleFunc("GET /api/tokens/{id}/activity", h.handleMCPKeyActivity)

	// Home Assistant over MQTT (homeassistant.go). Session-protected: the
	// settings carry the broker password.
	if h.ha == nil {
		h.ha = h.newHomeAssistantBridge()
	}
	mux.HandleFunc("GET /api/homeassistant", h.handleGetHomeAssistant)
	mux.HandleFunc("PUT /api/homeassistant", h.handleSetHomeAssistant)
	mux.HandleFunc("GET /api/mdns", h.handleGetMDNS)
	mux.HandleFunc("PUT /api/mdns", h.handleSetMDNS)
	// The servers this instance runs backups on, which hold a root shell on
	// each, so these stay with a person signed in here.
	mux.HandleFunc("GET /api/nodes", h.handleListNodes)
	mux.HandleFunc("GET /api/nodes/candidates", h.handleNodeCandidates)
	mux.HandleFunc("POST /api/nodes", h.handleAddNode)
	mux.HandleFunc("POST /api/nodes/{id}/replace", h.handleReplaceNode)
	mux.HandleFunc("DELETE /api/nodes/{id}", h.handleReleaseNode)
	mux.HandleFunc("POST /api/nodes/{id}/placement", h.handlePlaceNode)
	mux.HandleFunc("PUT /api/nodes/{id}/schedule", h.handleNodeSchedule)
	mux.HandleFunc("PUT /api/nodes/{id}/copy-onward", h.handleNodeCopyOnward)
	mux.HandleFunc("PUT /api/nodes/{id}/planned", h.handleNodePlanned)
	mux.HandleFunc("GET /api/nodes/routes", h.handleNodeRoutes)
	mux.HandleFunc("POST /api/nodes/{id}/compose", h.handleNodeCompose)
	mux.HandleFunc("GET /api/nodes/{id}/api/{path...}", h.handleNodeAPI)
	mux.HandleFunc("POST /api/nodes/{id}/api/{path...}", h.handleNodeAPI)
	mux.HandleFunc("PATCH /api/nodes/{id}/api/{path...}", h.handleNodeAPI)
	mux.HandleFunc("PUT /api/receiver/node-address", h.handleSetReceiverNodeAddress)
	// This instance as a node: whom it belongs to.
	mux.HandleFunc("GET /api/node/home", h.handleNodeHome)

	// Public / auth endpoints — also allow-listed inside authGate.
	mux.HandleFunc("GET /api/health", h.handleHealth)
	mux.HandleFunc("GET /api/auth", h.handleAuthStatus)
	// A paired phone signs out here. The kit's sign-in answers under
	// /api/signin/v1/ and /signin/ and checks who may call what itself.
	mux.HandleFunc("POST /api/logout", h.handleLogout)
	h.mountSignIn(mux)
	mux.HandleFunc("GET /api/address", h.handleGetPublicAddress)
	mux.HandleFunc("PUT /api/address", h.handleSetPublicAddress)

	// Opt-in Prometheus scrape endpoint. NOT under /api so it never collides with
	// the JSON routes; it bypasses the session authGate (allow-listed there) and
	// is gated by its own settings (enabled flag + optional bearer token) inside
	// the handler instead.
	mux.HandleFunc("GET /metrics", h.handleMetrics)

	// Embeddable dashboard widget (mini activity log for iframes). The page +
	// its feed follow the /metrics pattern: allow-listed in authGate (an iframe
	// can't carry the session cookie) and self-gated on the stored widget token
	// inside the handlers — no token stored = 403, fail closed. The token
	// management endpoints stay session-protected like every other /api route.
	mux.HandleFunc("GET /widget", h.handleWidgetPage)
	mux.HandleFunc("GET /api/widget/data", h.handleWidgetData)
	mux.HandleFunc("POST /api/widget/token", h.handleWidgetTokenGenerate)
	mux.HandleFunc("DELETE /api/widget/token", h.handleWidgetTokenDisable)

	// The pairing group. A member's direct call and the relay's socket,
	// bridge and Yggdrasil link carry no session, so they are on authGate's
	// allowlist and gate themselves: the call on the group's signing and
	// sealing keys, the relay's paths on the group's relay key and the serve
	// switch. What a member may ask once inside is peerRoutes in group.go, not
	// this router.
	mux.HandleFunc("POST /api/group/call", h.handleGroupCall)
	mux.HandleFunc("GET "+relayConnectPath, h.handleRelayConnect)
	mux.HandleFunc("GET "+relayBridgePath, h.handleRelayBridge)
	mux.HandleFunc("GET "+relayYggPath, h.handleRelayYggdrasil)
	mux.HandleFunc("GET /api/group", h.handleGroup)
	mux.HandleFunc("POST /api/group/phrase", h.handleGroupCreate)
	mux.HandleFunc("POST /api/group/phrase/show", h.handleGroupShow)
	mux.HandleFunc("DELETE /api/group/phrase/show", h.handleGroupHide)
	mux.HandleFunc("POST /api/group/join", h.handleGroupJoin)
	mux.HandleFunc("DELETE /api/group", h.handleGroupLeave)
	mux.HandleFunc("GET /api/android/status", h.handleAndroidStatus)
	mux.HandleFunc("GET /api/android/apps", h.handleAndroidApps)
	mux.HandleFunc("GET /api/android/icons/{name}", h.handleAndroidIcon)
	mux.HandleFunc("POST /api/android/apps/backup", h.handleAndroidBackup)
	mux.HandleFunc("POST /api/android/cancel", h.handleAndroidCancel)
	mux.HandleFunc("POST /api/android/apps/restore", h.handleAndroidRestore)
	mux.HandleFunc("GET /api/android/runs", h.handleAndroidRuns)
	mux.HandleFunc("GET /api/android/templates", h.handleAndroidTemplates)
	mux.HandleFunc("POST /api/android/templates", h.handleSaveAndroidTemplate)
	mux.HandleFunc("POST /api/android/templates/preview", h.handleAndroidTemplatePreview)
	mux.HandleFunc("GET /api/android/apps/{pkg}/versions", h.handleAndroidVersions)
	mux.HandleFunc("GET /api/android/versions", h.handleAndroidVersions)
	mux.HandleFunc("GET /api/android/removed", h.handleAndroidRemoved)
	mux.HandleFunc("PUT /api/android/apps/{pkg}/labels", h.handleAndroidSetLabels)
	mux.HandleFunc("GET /api/android/labels", h.handleAndroidLabels)
	mux.HandleFunc("PATCH /api/android/versions/{id}", h.handleAndroidVersionPatch)
	mux.HandleFunc("POST /api/android/versions/{id}/restore", h.handleAndroidVersionRestore)
	mux.HandleFunc("PUT /api/android/templates/{id}", h.handleSaveAndroidTemplate)
	mux.HandleFunc("DELETE /api/android/templates/{id}", h.handleDeleteAndroidTemplate)
	mux.HandleFunc("POST /api/android/templates/{id}/run", h.handleRunAndroidTemplate)
	mux.HandleFunc("GET /api/android/wifi", h.handleAndroidWifi)
	mux.HandleFunc("POST /api/android/wifi/backup", h.handleAndroidWifiBackup)
	mux.HandleFunc("POST /api/android/wifi/restore", h.handleAndroidWifiRestore)
	mux.HandleFunc("GET /api/android/storage", h.handleAndroidStorage)
	mux.HandleFunc("POST /api/android/storage/login", h.handleAndroidStorageLogin)
	mux.HandleFunc("GET /api/android/backups", h.handleAndroidBackups)
	mux.HandleFunc("GET /api/android/cleanup", h.handleAndroidCleanup)
	mux.HandleFunc("POST /api/android/cleanup", h.handleStartAndroidCleanup)
	mux.HandleFunc("PATCH /api/android/backup", h.handleAndroidBackupPatch)
	mux.HandleFunc("GET /api/android/check", h.handleAndroidCheck)
	mux.HandleFunc("POST /api/android/check", h.handleStartAndroidCheck)
	mux.HandleFunc("PUT /api/android/check", h.handleSetAndroidCheck)
	mux.HandleFunc("GET /api/android/signin", h.handleSignIn)
	mux.HandleFunc("POST /api/android/signin", h.handleStartSignIn)
	mux.HandleFunc("DELETE /api/android/signin", h.handleCancelSignIn)
	mux.HandleFunc("POST /api/android/connect", h.handleAndroidConnect)
	mux.HandleFunc("PUT /api/android/choices", h.handleAndroidChoices)
	mux.HandleFunc("POST /api/android/move/look", h.handleAndroidMoveLook)
	mux.HandleFunc("GET /api/android/move", h.handleAndroidMove)
	mux.HandleFunc("POST /api/android/move", h.handleStartAndroidMove)
	mux.HandleFunc("GET /api/desktop/start", h.handleDesktopStart)
	mux.HandleFunc("POST /api/desktop/start", h.handleFinishDesktopStart)
	mux.HandleFunc("DELETE /api/group/members/{id}", h.handleRemoveMember)
	mux.HandleFunc("DELETE /api/group/members/{id}/key", h.handleForgetMemberKey)
	mux.HandleFunc("PUT /api/group/relay", h.handleGroupRelay)
	mux.HandleFunc("POST /api/group/members/{id}/window", h.handleWindowOpen)
	mux.HandleFunc("POST /api/group/members/{id}/approve", h.handleApproveMember)
	mux.HandleFunc("POST /api/group/members/{id}/refuse", h.handleRefuseMember)
	mux.HandleFunc("GET /api/group/members/{id}/repos", h.handleMemberRepos)
	mux.HandleFunc("GET /api/group/members/{id}/about", h.handleMemberAbout)
	mux.HandleFunc("GET /api/group/members/{id}/phone-plan", h.handleMemberPhonePlan)
	mux.HandleFunc("PUT /api/group/members/{id}/phone-plan", h.handleWantPhonePlan)
	mux.HandleFunc("DELETE /api/group/members/{id}/phone-plan", h.handleWithdrawPhonePlan)
	mux.HandleFunc("GET /api/system/about", h.handleAbout)
	h.registerRoleRoutes(mux)
	h.registerFortressMembership(mux)

	// Protected endpoints.
	mux.HandleFunc("GET /api/containers", h.handleListContainers)
	mux.HandleFunc("GET /api/containers/{name}", h.handleGetContainer)
	mux.HandleFunc("POST /api/containers/backup-all", h.handleBackupAll)
	mux.HandleFunc("POST /api/containers/schedule-include", h.handleScheduleIncludeAll)
	mux.HandleFunc("GET /api/containers/backup-order", h.handleGetBackupOrder)
	mux.HandleFunc("PUT /api/containers/backup-order", h.handleSetBackupOrder)
	mux.HandleFunc("GET /api/vms/backup-order", h.handleGetVmBackupOrder)
	mux.HandleFunc("PUT /api/vms/backup-order", h.handleSetVmBackupOrder)
	mux.HandleFunc("POST /api/containers/{name}/backup", h.handleBackup)
	mux.HandleFunc("GET /api/containers/{name}/snapshots", h.handleSnapshots)
	mux.HandleFunc("POST /api/containers/{name}/restore", h.handleRestore)
	mux.HandleFunc("POST /api/restore/cancel", h.handleRestoreCancel)
	mux.HandleFunc("POST /api/restore/check", h.handleRestoreCheck)
	mux.HandleFunc("POST /api/restore/batches", h.handleRestoreBatchCreate)
	mux.HandleFunc("GET /api/restore/batches/{id}", h.handleRestoreBatchGet)
	mux.HandleFunc("GET /api/restore/batches/for-run/{runId}", h.handleRestoreBatchForRun)
	mux.HandleFunc("PUT /api/restore/batches/{id}/items/{idx}", h.handleRestoreBatchItem)
	mux.HandleFunc("POST /api/restore/batches/{id}/retry", h.handleRestoreBatchRetry)
	mux.HandleFunc("POST /api/backup/cancel", h.handleBackupCancel)
	mux.HandleFunc("POST /api/stacks/{project}/restore", h.handleRestoreStack)
	mux.HandleFunc("GET /api/stacks/{project}/dir", h.handleStackDir)
	mux.HandleFunc("GET /api/containers/{name}/mounts", h.handleContainerMounts)
	mux.HandleFunc("POST /api/containers/{name}/excludes/preview", h.handleExcludesPreview)
	mux.HandleFunc("GET /api/containers/{name}/excludes/suggest", h.handleExcludesSuggest)
	mux.HandleFunc("GET /api/breakdown", h.handleSizeBreakdown)
	mux.HandleFunc("POST /api/containers/{name}/export", h.handleExportContainer)
	mux.HandleFunc("GET /api/containers/{name}/files", h.handleListFiles)
	mux.HandleFunc("POST /api/containers/{name}/restore-files", h.handleRestoreFiles)
	mux.HandleFunc("POST /api/containers/{name}/restore-to", h.handleRestoreContainerTo)
	mux.HandleFunc("GET /api/containers/{name}/dbdumps", h.handleListDBDumps)
	mux.HandleFunc("GET /api/containers/{name}/dbdumps/{id}/download", h.handleDownloadDBDump)
	mux.HandleFunc("POST /api/containers/{name}/dbdumps/{id}/save", h.handleSaveDBDumpTo)
	mux.HandleFunc("POST /api/containers/{name}/dbdumps/{id}/import", h.handleImportDBDump)
	mux.HandleFunc("DELETE /api/containers/{name}/dbimport-kept/{stamp}", h.handleRemoveKeptDataDir)
	mux.HandleFunc("GET /api/containers/{name}/appexports/{id}/download", h.handleDownloadAppExport)
	mux.HandleFunc("POST /api/containers/{name}/appexports/{id}/import", h.handleImportAppExport)
	mux.HandleFunc("GET /api/containers/{name}/diff", h.handleDiff)
	mux.HandleFunc("POST /api/containers/{name}/tag", h.handleTagSnapshot)
	mux.HandleFunc("DELETE /api/containers/{name}/backups", h.handleDeleteBackups)
	mux.HandleFunc("DELETE /api/containers/{name}", h.handleForgetContainer)
	mux.HandleFunc("POST /api/containers/{name}/takeover", h.handleTakeOverContainer)
	mux.HandleFunc("DELETE /api/containers/{name}/alias/{old}", h.handleUnlinkContainerAlias)
	mux.HandleFunc("PATCH /api/containers/{name}", h.handlePatchContainer)
	mux.HandleFunc("GET /api/settings", h.handleGetSettings)
	mux.HandleFunc("PUT /api/settings", h.handlePutSettings)
	// Separate from /api/settings on purpose: that one is a full-object replace
	// over ~86 fields, and a theme toggle must not have to send the whole
	// configuration back. See displayprefs.go.
	mux.HandleFunc("GET /api/display-prefs", h.handleGetDisplayPrefs)
	mux.HandleFunc("PUT /api/display-prefs", h.handlePutDisplayPrefs)
	// Portable settings export / import (a JSON file to move a configuration
	// between instances; no live link). The credentialed export is the recovery
	// kit's class of payload, so where a password is set a paired phone's
	// session does not reach it (requireSignIn).
	mux.HandleFunc("GET /api/settings/export", h.handleExportSettings)
	mux.HandleFunc("GET /api/settings/copies", h.handleSettingsCopies)
	mux.HandleFunc("GET /api/encryption", h.handleGetEncryption)
	mux.HandleFunc("POST /api/encryption/codes", h.handleNewKeyCodes)
	// The support bundle, on neither authGate allowlist and behind
	// requireSignIn inside the handler like the recovery kit.
	mux.HandleFunc("GET /api/diagnostics", h.handleDiagnostics)
	mux.HandleFunc("POST /api/settings/import", h.handleImportSettings)
	mux.HandleFunc("GET /api/recovery-kit", h.handleRecoveryKit)
	mux.HandleFunc("GET /api/backup-key", h.handleBackupKey)
	mux.HandleFunc("POST /api/recovery-kit/read", h.handleReadRecoveryKit)
	mux.HandleFunc("GET /api/emergency", h.handleEmergencyState)
	mux.HandleFunc("GET /api/emergency/offsite-entries", h.handleEmergencyOffsiteEntries)
	mux.HandleFunc("POST /api/emergency/offsite-entries", h.handleEmergencyOffsiteAdopt)
	mux.HandleFunc("POST /api/emergency/offsite-open", h.handleEmergencyOffsiteOpen)
	mux.HandleFunc("DELETE /api/emergency", h.handleEmergencyCancel)
	mux.HandleFunc("POST /api/emergency/undo", h.handleEmergencyUndo)
	mux.HandleFunc("POST /api/emergency/read", h.handleEmergencyRead)
	mux.HandleFunc("POST /api/emergency/adopt", h.handleEmergencyAdopt)
	mux.HandleFunc("POST /api/emergency/sign-ins", h.handleEmergencySignIns)
	mux.HandleFunc("POST /api/emergency/try-again", h.handleEmergencyTryAgain)
	mux.HandleFunc("POST /api/emergency/attach", h.handleEmergencyAttach)
	mux.HandleFunc("POST /api/emergency/finish", h.handleEmergencyFinish)
	mux.HandleFunc("POST /api/recovery-kit/ack", h.handleRecoveryKitAck)
	mux.HandleFunc("GET /api/rclone", h.handleRcloneInfo)
	mux.HandleFunc("POST /api/rclone", h.handleSetRclone)
	mux.HandleFunc("DELETE /api/rclone/{name}", h.handleRemoveRcloneRemote)
	mux.HandleFunc("GET /api/cloud", h.handleGetCloud)
	mux.HandleFunc("POST /api/cloud", h.handleSetCloud)
	mux.HandleFunc("GET /api/cloud/creds-sets", h.handleGetCloudCredSets)
	mux.HandleFunc("POST /api/cloud/creds-sets", h.handleSetCloudCredSets)
	mux.HandleFunc("DELETE /api/cloud/creds-sets/note", h.handleDismissSignInsNote)
	mux.HandleFunc("POST /api/cloud/creds-sets/{id}/default", h.handleMakeDefaultSignIn)
	mux.HandleFunc("POST /api/cloud/creds-sets/{id}/test", h.handleTestSignIn)
	mux.HandleFunc("DELETE /api/cloud/creds-sets/{id}", h.handleRemoveSignIn)
	mux.HandleFunc("GET /api/notify", h.handleGetNotify)
	mux.HandleFunc("POST /api/notify", h.handleSetNotify)
	mux.HandleFunc("POST /api/notify/test", h.handleTestNotify)
	mux.HandleFunc("GET /api/release-notes", h.handleReleaseNotes)
	mux.HandleFunc("GET /api/release-notes/versions", h.handleReleaseVersions)
	mux.HandleFunc("GET /api/schedule/next", h.handleScheduleNext)
	mux.HandleFunc("GET /api/schedule/waiting", h.handleScheduleWaiting)
	mux.HandleFunc("POST /api/check/{domain}", h.handleCheck)
	mux.HandleFunc("POST /api/verify/{domain}", h.handleRunDrill)
	mux.HandleFunc("GET /api/verify", h.handleDrills)
	mux.HandleFunc("GET /api/checks/items", h.handleItemChecks)
	mux.HandleFunc("POST /api/checks/decision", h.handleDecideChecks)
	mux.HandleFunc("POST /api/checks/probe/{id}", h.handleProbeItem)
	mux.HandleFunc("POST /api/checks/starttest/{id}", h.handleStartTest)
	mux.HandleFunc("POST /api/unlock/{domain}", h.handleUnlock)
	mux.HandleFunc("POST /api/prune/{domain}", h.handlePrune)
	mux.HandleFunc("GET /api/repair", h.handleRepairs)
	mux.HandleFunc("POST /api/repair/{domain}", h.handleStartRepair)
	mux.HandleFunc("DELETE /api/repair/{domain}", h.handleStopRepair)
	// What the prune above WOULD remove, without removing it. Read-only, so a
	// GET: no CSRF token needed, and it answers while a backup is running.
	mux.HandleFunc("GET /api/retention/preview/{domain}", h.handleRetentionPreview)
	mux.HandleFunc("DELETE /api/snapshots/{domain}/{id}", h.handleDeleteSnapshot)
	// Off-site target CRUD (multi-off-site). The literal "targets" segment is more
	// specific than "{domain}", so these never collide with the per-domain routes.
	// Named repositories (#204): the locations an individual container, VM or
	// folder set can be pointed at instead of its domain's own. Written down
	// once here, picked per item, so ten containers are not ten typed bucket
	// paths. See internal/api/named_repos_crud.go.
	mux.HandleFunc("GET /api/repos", h.handleListNamedRepos)
	mux.HandleFunc("POST /api/repos", h.handleCreateNamedRepo)
	mux.HandleFunc("PATCH /api/repos/{id}", h.handleUpdateNamedRepo)
	mux.HandleFunc("DELETE /api/repos/{id}", h.handleDeleteNamedRepo)
	mux.HandleFunc("POST /api/repos/{id}/connect", h.handleConnectRepo)
	mux.HandleFunc("GET /api/offsite/targets", h.handleListOffsiteTargets)
	mux.HandleFunc("POST /api/offsite/targets", h.handleCreateOffsiteTarget)
	mux.HandleFunc("PUT /api/offsite/targets/{id}", h.handleUpdateOffsiteTarget)
	mux.HandleFunc("DELETE /api/offsite/targets/{id}", h.handleDeleteOffsiteTarget)
	mux.HandleFunc("POST /api/offsite/targets/{id}/test", h.handleTestOffsiteTarget)
	mux.HandleFunc("POST /api/offsite/targets/{id}/tamper-test", h.handleTamperTestOffsiteTarget)
	mux.HandleFunc("GET /api/offsite/targets/{id}/direct", h.handleGetDirectRepo)
	mux.HandleFunc("POST /api/offsite/targets/{id}/direct/test", h.handleTestDirectLocation)
	mux.HandleFunc("GET /api/offsite/targets/{id}/move", h.handleSectionMovePreview)
	mux.HandleFunc("POST /api/offsite/targets/{id}/move", h.handleMoveSection)
	mux.HandleFunc("GET /api/offsite/providers", h.handleOffsiteProviders)
	mux.HandleFunc("POST /api/offsite/drafts/check", h.handleCheckDraft)
	mux.HandleFunc("POST /api/offsite/drafts/folders", h.handleDraftFolders)
	mux.HandleFunc("POST /api/offsite/drafts/mkdir", h.handleDraftMakeFolder)
	mux.HandleFunc("POST /api/offsite/drafts/install-key", h.handleInstallDraftKey)
	mux.HandleFunc("GET /api/offsite/destinations", h.handleListDestinations)
	mux.HandleFunc("POST /api/offsite/destinations", h.handleCreateDestination)
	mux.HandleFunc("PUT /api/offsite/destinations/{id}", h.handleUpdateDestination)
	mux.HandleFunc("PUT /api/offsite/destinations/{id}/connection", h.handleUpdateDestinationConnection)
	mux.HandleFunc("DELETE /api/offsite/destinations/{id}", h.handleDeleteDestination)
	mux.HandleFunc("GET /api/offsite/destinations/{id}/removal", h.handleDestinationRemovalPreview)
	mux.HandleFunc("POST /api/offsite/destinations/{id}/removal", h.handleRemoveDestination)
	mux.HandleFunc("GET /api/offsite/destinations/{id}/erasure", h.handleDestinationErasurePreview)
	mux.HandleFunc("POST /api/offsite/destinations/{id}/erasure", h.handleEraseDestination)
	mux.HandleFunc("POST /api/offsite/destinations/{id}/domains/{domain}", h.handleDestinationForDomain)
	mux.HandleFunc("POST /api/offsite/destinations/{id}/adopt/{target}", h.handleAdoptIntoDestination)
	mux.HandleFunc("POST /api/offsite/destinations/{id}/primary/{domain}", h.handlePrimaryFromDestination)
	// The receivers other members of the group run, offered as destinations.
	// The login route reveals a password and is gated inside the handler.
	mux.HandleFunc("GET /api/offsite/group-receivers", h.handleListGroupReceivers)
	mux.HandleFunc("POST /api/offsite/group-receivers/{id}/login", h.handleGroupReceiverLogin)
	mux.HandleFunc("GET /api/placement/defaults", h.handleListPlacementDefaults)
	mux.HandleFunc("POST /api/placement/default/{domain}/preview", h.handlePreviewPlacementDefault)
	mux.HandleFunc("PUT /api/placement/default/{domain}", h.handlePutPlacementDefault)
	mux.HandleFunc("GET /api/placement/default/{domain}/apply", h.handleApplyDefaultPreview)
	mux.HandleFunc("POST /api/placement/default/{domain}/apply", h.handleApplyDefault)
	mux.HandleFunc("GET /api/placement/default/{domain}/confirm", h.handleConfirmPreview)
	mux.HandleFunc("POST /api/placement/default/{domain}/confirm", h.handleConfirmDefault)
	mux.HandleFunc("GET /api/placement/new-target-preview", h.handleNewTargetPreview)
	mux.HandleFunc("POST /api/placement/exclude", h.handlePlacementExclude)
	mux.HandleFunc("GET /api/placement/options", h.handlePlacementOptions)
	mux.HandleFunc("POST /api/offsite/{domain}", h.handleReplicateOffsite)
	// Primary-target probe; the per-target one is the /targets/{id}/test route above.
	mux.HandleFunc("POST /api/offsite/{domain}/test", h.handleTestOffsite)
	mux.HandleFunc("GET /api/offsite/{domain}/deploy-snippet", h.handleDeploySnippet)
	mux.HandleFunc("POST /api/offsite/{domain}/tamper-test", h.handleTamperTest)
	// Remote-primary safety settings (issue #152): a domain's own backup path
	// (Settings.<Domain>Path, edited on the Storage tab) may itself be a remote
	// restic repo — these configure the same safety net (bandwidth limits,
	// append-only, growth budget) an off-site DESTINATION gets, reusing the
	// off-site target schema with role="primary" (see internal/api/primary_remote.go).
	// Distinct from the /api/offsite/... routes above: a "primary" row is never a
	// replication destination and is never reachable through them.
	mux.HandleFunc("GET /api/settings/idle", h.handleGetIdle)
	mux.HandleFunc("PUT /api/settings/idle", h.handleSetIdle)
	mux.HandleFunc("GET /api/settings/streaming", h.handleGetStreaming)
	mux.HandleFunc("PUT /api/settings/streaming", h.handleSetStreaming)
	mux.HandleFunc("GET /api/settings/primary-remote/{domain}", h.handleGetPrimaryRemote)
	mux.HandleFunc("PUT /api/settings/primary-remote/{domain}", h.handleSetPrimaryRemote)
	mux.HandleFunc("DELETE /api/settings/primary-remote/{domain}", h.handleDeletePrimaryRemote)
	mux.HandleFunc("POST /api/settings/primary-remote/{domain}/test", h.handleTestPrimaryRemote)
	mux.HandleFunc("POST /api/settings/primary-remote/{domain}/tamper-test", h.handlePrimaryRemoteTamperTest)
	mux.HandleFunc("GET /api/spike", h.handleSpikeCached)
	mux.HandleFunc("POST /api/spike", h.handleSpikeFresh)
	mux.HandleFunc("GET /api/versions", h.handleVersions)
	mux.HandleFunc("POST /api/update-check", h.handleUpdateCheck)
	mux.HandleFunc("POST /api/discover", h.handleDiscover)
	// Read-only probe of the configured repos that ALSO applies a DEFINITE
	// result to Settings.EncryptionEnabled — POST, not GET, because of that
	// write. Behind authGate like every other settings-mutating route.
	mux.HandleFunc("POST /api/encryption/detect", h.handleDetectEncryption)
	mux.HandleFunc("GET /api/runs", h.handleRuns)
	mux.HandleFunc("POST /api/runs/ack", h.handleAckRuns)
	mux.HandleFunc("GET /api/status", h.handleStatus)
	// What nothing backs up. The status route above is per domain and cannot
	// answer it: a container nobody ever added is absent from every list it has.
	mux.HandleFunc("GET /api/coverage", h.handleCoverage)

	// What the backup history says about itself: the findings, the items they
	// are about, and what the user decided about them.
	mux.HandleFunc("GET /api/anomalies", h.handleAnomalies)
	mux.HandleFunc("GET /api/anomalies/summary", h.handleAnomalySummary)
	mux.HandleFunc("GET /api/anomalies/items", h.handleAnomalyItems)
	mux.HandleFunc("GET /api/anomalies/{id}", h.handleAnomaly)
	mux.HandleFunc("GET /api/anomalies/{id}/changes", h.handleAnomalyChanges)
	mux.HandleFunc("POST /api/anomalies/acknowledge", h.handleAcknowledgeAnomalies)
	mux.HandleFunc("POST /api/anomalies/expected", h.handleAnomaliesExpected)
	mux.HandleFunc("POST /api/anomalies/release", h.handleReleaseAnomalyHolds)
	mux.HandleFunc("GET /api/anomalies/items/{targetId}/series", h.handleAnomalyItemSeries)
	mux.HandleFunc("PUT /api/anomalies/items/{targetId}/prefs", h.handleAnomalyItemPrefs)
	mux.HandleFunc("PUT /api/anomalies/items/{targetId}/sensitivity", h.handleAnomalyItemSensitivity)
	mux.HandleFunc("DELETE /api/anomalies/items/{targetId}/expectations/{family}", h.handleForgetAnomalyExpectation)
	// An SMB or WebDAV destination from a form instead of a hand-written rclone
	// config.
	mux.HandleFunc("POST /api/offsite/rclone-remote", h.handleAddRcloneRemote)
	mux.HandleFunc("GET /api/history", h.handleHistory)
	mux.HandleFunc("GET /api/stats", h.handleStats)
	mux.HandleFunc("GET /api/storage/locations", h.handleListStorageLocations)
	mux.HandleFunc("GET /api/storage/locations/{id}", h.handleGetStorageLocation)
	mux.HandleFunc("PUT /api/storage/locations/{id}/name", h.handleRenameStorageLocation)
	mux.HandleFunc("PUT /api/storage/locations/{id}/keep", h.handleSaveFolderCard)
	mux.HandleFunc("GET /api/storage/locations/{id}/keep/preview", h.handleLocationKeepPreview)
	mux.HandleFunc("POST /api/storage/locations/{id}/keep/apply", h.handleApplyLocationKeep)
	mux.HandleFunc("PUT /api/storage/locations/{id}/risk-accepted", h.handleAcceptDeleteRisk)
	mux.HandleFunc("GET /api/storage/locations/{id}/removal", h.handleLocationRemovalPreview)
	mux.HandleFunc("POST /api/storage/locations/{id}/removal", h.handleRemoveLocation)
	mux.HandleFunc("POST /api/storage/locations/{id}/start-over", h.handleStartOverAtLocation)
	mux.HandleFunc("POST /api/storage/locations/{id}/check", h.handleCheckStorageLocation)
	mux.HandleFunc("GET /api/storage/locations/{id}/erasure", h.handleLocationErasurePreview)
	mux.HandleFunc("POST /api/storage/locations/{id}/erasure", h.handleEraseLocation)
	mux.HandleFunc("PUT /api/storage/sections/{domain}/local", h.handleSetSectionLocal)
	mux.HandleFunc("POST /api/storage/own-folders/preview", h.handleOwnFolderPreview)
	mux.HandleFunc("POST /api/storage/own-folders", h.handleMoveOwnFolders)
	mux.HandleFunc("GET /api/browse", h.handleBrowse)
	mux.HandleFunc("POST /api/browse/mkdir", h.handleMkdir)
	mux.HandleFunc("GET /api/progress", h.handleProgress)

	// VM endpoints.
	mux.HandleFunc("GET /api/vms", h.handleListVMs)
	mux.HandleFunc("GET /api/vms/{name}", h.handleGetVM)
	mux.HandleFunc("POST /api/vms/discover", h.handleDiscoverVMs)
	mux.HandleFunc("POST /api/vms/schedule-include", h.handleVMScheduleIncludeAll)
	mux.HandleFunc("POST /api/vms/backup-all", h.handleBackupVMsAll)
	mux.HandleFunc("POST /api/vms/{name}/backup", h.handleBackupVM)
	mux.HandleFunc("GET /api/vms/{name}/snapshots", h.handleSnapshotsVM)
	mux.HandleFunc("POST /api/vms/{name}/restore", h.handleRestoreVM)
	mux.HandleFunc("POST /api/vms/{name}/export", h.handleExportVM)
	mux.HandleFunc("DELETE /api/vms/{name}/backups", h.handleDeleteBackupsVM)
	mux.HandleFunc("DELETE /api/vms/{name}", h.handleForgetVM)
	mux.HandleFunc("POST /api/vms/{name}/takeover", h.handleTakeOverVM)
	mux.HandleFunc("DELETE /api/vms/{name}/alias/{old}", h.handleUnlinkVMAlias)
	mux.HandleFunc("PATCH /api/vms/{name}", h.handlePatchVM)
	mux.HandleFunc("GET /api/vm/ssh", h.handleVMSSHInfo)
	mux.HandleFunc("POST /api/vm/ssh/test", h.handleVMSSHTest)

	// "Backup Everything" (a 6th, independent pseudo-domain manual trigger that
	// runs containers/vms/flash/files/config in sequence, see
	// internal/api/everything.go). Response shape mirrors POST
	// /api/containers/backup-all.
	mux.HandleFunc("POST /api/backup-everything", h.handleBackupEverything)
	mux.HandleFunc("POST /api/backup/selection", h.handleBackupSelection)

	// Flash endpoints (singleton domain — the Unraid USB).
	mux.HandleFunc("POST /api/flash/backup", h.handleBackupFlash)
	mux.HandleFunc("GET /api/flash/snapshots", h.handleSnapshotsFlash)
	mux.HandleFunc("GET /api/flash/download", h.handleDownloadFlash)
	mux.HandleFunc("GET /api/flash/plugins", h.handleFlashPlugins)
	mux.HandleFunc("POST /api/flash/plugins/restore", h.handleRestoreFlashPlugin)
	mux.HandleFunc("POST /api/import/appdata-backup/scan", h.handleScanAppdataBackup)
	mux.HandleFunc("POST /api/import/appdata-backup", h.handleImportAppdataBackup)
	mux.HandleFunc("POST /api/import/tools/preview", h.handleToolImportPreview)
	mux.HandleFunc("POST /api/import/tools", h.handleToolImport)

	// Config endpoints (singleton domain — BombVault's own /config self-backup).
	mux.HandleFunc("POST /api/config/backup", h.handleBackupConfig)
	mux.HandleFunc("GET /api/config/snapshots", h.handleSnapshotsConfig)
	mux.HandleFunc("POST /api/config/restore", h.handleRestoreConfig)

	// Files endpoints (the files domain — named host folders backed up as file
	// sets, #62).
	mux.HandleFunc("GET /api/files", h.handleListFileSets)
	// Read-only "Host system config" preset suggestion (Task 7 of the
	// platform-expansion plan; the files domain's flash-domain analogue on
	// generic/TrueNAS hosts). "preset" is a literal segment, not a {id}
	// value, so it never collides with the PATCH/DELETE
	// /api/files/sets/{id} routes below.
	mux.HandleFunc("GET /api/files/sets/preset", h.handleFileSetPreset)
	mux.HandleFunc("GET /api/files/programs/icon", h.handleProgramIcon)
	mux.HandleFunc("POST /api/files/sets", h.handleCreateFileSet)
	mux.HandleFunc("PATCH /api/files/sets/{id}", h.handlePatchFileSet)
	mux.HandleFunc("DELETE /api/files/sets/{id}", h.handleDeleteFileSet)
	mux.HandleFunc("DELETE /api/files/sets/{id}/backups", h.handleDeleteBackupsFileSet)
	mux.HandleFunc("POST /api/files/sets/{id}/backup", h.handleBackupFileSet)
	mux.HandleFunc("POST /api/files/backup-all", h.handleBackupFilesAll)
	mux.HandleFunc("GET /api/files/sets/{id}/snapshots", h.handleSnapshotsFileSet)
	mux.HandleFunc("GET /api/files/sets/{id}/files", h.handleListSnapshotFilesFileSet)
	mux.HandleFunc("POST /api/files/sets/{id}/restore", h.handleRestoreFileSet)
	mux.HandleFunc("POST /api/files/sets/{id}/restore-files", h.handleRestoreFileSetFiles)
	mux.HandleFunc("POST /api/files/discover", h.handleDiscoverFiles)
	h.registerDiskRoutes(mux)
	h.registerVaultRoutes(mux)

	// Placement of one container, VM or file set.
	mux.HandleFunc("POST /api/items/{domain}/{name}/placement/preview", h.handlePreviewItemPlacement)
	mux.HandleFunc("GET /api/items", h.handleListItems)
	mux.HandleFunc("GET /api/search/files", h.handleFileSearch)
	mux.HandleFunc("GET /api/items/{kind}/{key}", h.handleGetItem)
	mux.HandleFunc("PUT /api/items/{kind}/{key}/declined", h.handleDeclineBackup)
	mux.HandleFunc("PUT /api/items/{kind}/{key}/included", h.handleSetIncluded)
	mux.HandleFunc("GET /api/items/{domain}/{name}/offsite/{target}/removal", h.handleOffsiteRemovalPreview)
	mux.HandleFunc("DELETE /api/items/{domain}/{name}/offsite/{target}/removal", h.handleOffsiteRemoval)
	mux.HandleFunc("GET /api/items/{domain}/{name}/removal", h.handleEverywhereRemovalPreview)
	mux.HandleFunc("DELETE /api/items/{domain}/{name}/removal", h.handleEverywhereRemoval)
	mux.HandleFunc("GET /api/items/{domain}/{name}/timeline", h.handleTimeline)
	mux.HandleFunc("GET /api/items/{domain}/{name}/timeline/{key}/delete", h.handleTimelineDeletePreview)
	mux.HandleFunc("DELETE /api/items/{domain}/{name}/timeline/{key}", h.handleTimelineDelete)
	mux.HandleFunc("POST /api/items/{domain}/{name}/tag", h.handleTagBackup)
	mux.HandleFunc("GET /api/items/{domain}/{name}/diff", h.handleDiffBackups)
	mux.HandleFunc("POST /api/items/{domain}/{name}/export/preview", h.handleExportPreview)
	mux.HandleFunc("POST /api/items/{domain}/{name}/export", h.handleExportBackup)
	h.registerHostSnapshotRoutes(mux)
	// ZFS endpoints (the zfs domain: a dataset and the datasets below it, read
	// from one recursive snapshot).
	mux.HandleFunc("GET /api/zfs", h.handleListZFSDatasets)
	mux.HandleFunc("GET /api/zfs/connection", h.handleZFSConnection)
	mux.HandleFunc("GET /api/zfs/host", h.handleZFSHostDatasets)
	mux.HandleFunc("POST /api/zfs/check", h.handleZFSCheck)
	mux.HandleFunc("POST /api/zfs/datasets", h.handleCreateZFSDatasets)
	mux.HandleFunc("PATCH /api/zfs/datasets/{id}", h.handlePatchZFSDataset)
	mux.HandleFunc("DELETE /api/zfs/datasets/{id}", h.handleDeleteZFSDataset)
	mux.HandleFunc("DELETE /api/zfs/datasets/{id}/backups", h.handleDeleteBackupsZFSDataset)
	mux.HandleFunc("GET /api/zfs/datasets/{id}/safety-snapshots", h.handleListZFSSafetySnapshots)
	mux.HandleFunc("DELETE /api/zfs/datasets/{id}/safety-snapshots", h.handleDeleteZFSSafetySnapshot)
	mux.HandleFunc("GET /api/zfs/runs/{runId}/members", h.handleZFSRunMembers)
	mux.HandleFunc("POST /api/zfs/excludes/preview", h.handlePreviewZFSExcludes)
	mux.HandleFunc("POST /api/zfs/datasets/{id}/backup", h.handleBackupZFSDataset)
	mux.HandleFunc("POST /api/zfs/backup-all", h.handleBackupZFSAll)
	mux.HandleFunc("POST /api/zfs/datasets/{id}/probe", h.handleProbeZFSDataset)
	mux.HandleFunc("POST /api/zfs/datasets/{id}/sweep", h.handleSweepZFSDataset)
	mux.HandleFunc("GET /api/zfs/datasets/{id}/restore-points", h.handleZFSRestorePoints)
	mux.HandleFunc("GET /api/zfs/datasets/{id}/files", h.handleListSnapshotFilesZFS)
	mux.HandleFunc("POST /api/zfs/datasets/{id}/restore", h.handleRestoreZFS)
	mux.HandleFunc("POST /api/zfs/discover", h.handleDiscoverZFS)
	h.registerZFSReplicaRoutes(mux)
	h.registerZFSReceiveRoutes(mux)

	// Foreign-repo read-only session endpoints (restore from ANOTHER BombVault
	// instance's repo, #61). Sessions are in-memory with a TTL — never persisted
	// to Settings. AuthGate-protected like every other /api route (the public
	// allowlist stays exactly as is).
	mux.HandleFunc("POST /api/foreign/open", h.handleForeignOpen)
	mux.HandleFunc("POST /api/foreign/close", h.handleForeignClose)
	mux.HandleFunc("POST /api/foreign/restore", h.handleForeignRestore)
	mux.HandleFunc("POST /api/foreign/files", h.handleForeignFiles)
	mux.HandleFunc("POST /api/foreign/container-warnings", h.handleForeignContainerWarnings)
	mux.HandleFunc("POST /api/foreign/vm-pools", h.handleForeignVMPools)

	// Receiver dashboard (read-only): register + monitor immutable off-site repos
	// this box RECEIVES copies into. Gated behind the receiverEnabled settings flag
	// in the SPA; the endpoints stay session-protected like every other /api route.
	// The literal path segments are more specific than any {id}, so no collision.
	mux.HandleFunc("GET /api/receiver/repos", h.handleListReceiverRepos)
	mux.HandleFunc("POST /api/receiver/repos", h.handleCreateReceiverRepo)
	mux.HandleFunc("PUT /api/receiver/repos/{id}", h.handleUpdateReceiverRepo)
	mux.HandleFunc("DELETE /api/receiver/repos/{id}", h.handleDeleteReceiverRepo)
	mux.HandleFunc("GET /api/receiver/repos/{id}/inventory", h.handleReceiverInventory)
	mux.HandleFunc("POST /api/receiver/repos/{id}/check", h.handleReceiverCheck)
	// The append-only rest-server this box runs for its group. Setting it up
	// starts a container and answers with its password.
	mux.HandleFunc("GET /api/receiver/server", h.handleGetReceiver)
	mux.HandleFunc("POST /api/receiver/server", h.handleSetUpReceiver)
	mux.HandleFunc("POST /api/receiver/server/check", h.handleCheckReceiver)
	mux.HandleFunc("PUT /api/receiver/server/host", h.handleSetReceiverAddress)
	mux.HandleFunc("DELETE /api/receiver/server", h.handleForgetReceiver)
	mux.HandleFunc("DELETE /api/receiver/server/logins/{id}", h.handleRevokeReceiverLogin)
	mux.HandleFunc("GET /api/receiver/server/template", h.handleReceiverTemplate)
	h.mountSharedRepo(mux)
	// The upkeep of the shared repositories this box is in: the owner's rules
	// and passes, and what a member hears of them.
	mux.HandleFunc("GET /api/shared-repos/upkeep", h.handleSharedUpkeep)
	mux.HandleFunc("PUT /api/shared-repos/{id}/upkeep", h.handlePutSharedUpkeep)
	mux.HandleFunc("POST /api/shared-repos/{id}/upkeep/run", h.handleRunSharedUpkeep)
	mux.HandleFunc("POST /api/shared-repos/{id}/former/{host}/forget", h.handleForgetSharedFormer)

	// Pull sources (#227): repositories belonging to OTHER instances that this
	// box fetches snapshots out of. Session-protected like every other /api
	// route, and gated behind the pullEnabled settings flag in the SPA.
	//
	// These are the only routes in the app that take a foreign repository as the
	// SOURCE of data that lands on this disk, which is why every one of them goes
	// through a read-only open before it writes anything down.
	mux.HandleFunc("GET /api/pull/sources", h.handleListPullSources)
	mux.HandleFunc("POST /api/pull/sources", h.handleCreatePullSource)
	mux.HandleFunc("PUT /api/pull/sources/{id}", h.handleUpdatePullSource)
	mux.HandleFunc("DELETE /api/pull/sources/{id}", h.handleDeletePullSource)
	mux.HandleFunc("POST /api/pull/sources/{id}/test", h.handleTestPullSource)
	mux.HandleFunc("POST /api/pull/sources/{id}/run", h.handleRunPullSource)
	mux.HandleFunc("POST /api/pull/sources/{id}/open", h.handleOpenPulledCopy)
	mux.HandleFunc("GET /api/shared-repo/others", h.handleSharedOthers)
	mux.HandleFunc("POST /api/shared-repo/others/open", h.handleOpenSharedOther)
	mux.HandleFunc("POST /api/shared-repos/{id}/take-back", h.handleTakeBackSharedRepo)

	// Fleet view (read-only): the members of this instance's pairing group,
	// polled over the group for their protection status. Gated behind the
	// fleetEnabled settings flag in the SPA.
	mux.HandleFunc("GET /api/fleet/peers", h.handleListFleetPeers)
	mux.HandleFunc("PUT /api/fleet/peers/{id}", h.handleUpdateFleetPeer)
	mux.HandleFunc("DELETE /api/fleet/peers/{id}", h.handleDeleteFleetPeer)
	mux.HandleFunc("POST /api/fleet/peers/{id}/poll", h.handleFleetPeerPoll)
	mux.HandleFunc("POST /api/fleet/peers/{id}/check/{domain}", h.handleFleetPeerCheck)

	// Mesh off-site: review offers members sent this box (accept turns one
	// into a named credential set and an off-site target) and offer this
	// box's own storage to a member.
	mux.HandleFunc("GET /api/fleet/mesh-offers", h.handleListMeshOffers)
	mux.HandleFunc("POST /api/fleet/mesh-offers/{id}/accept", h.handleAcceptMeshOffer)
	mux.HandleFunc("POST /api/fleet/mesh-offers/{id}/decline", h.handleDeclineMeshOffer)
	mux.HandleFunc("POST /api/fleet/peers/{id}/mesh-offer", h.handleProposeMeshOffer)

	h.mountHostRoutes(mux)

	// csrfGate OUTSIDE authGate: a cross-site write is refused before any auth
	// decision, which matters most in exactly the case authGate does not cover —
	// trusted-LAN mode, where it is a deliberate pass-through (see csrfGate).
	return h.windowFront(csrfGate(h.offeredOnly(mux, h.authGate(mux))))
}
