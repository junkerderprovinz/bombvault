package api

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/ageseal"
	"github.com/junkerderprovinz/bombvault/internal/notify"
	"github.com/junkerderprovinz/bombvault/internal/redact"
	"github.com/junkerderprovinz/bombvault/internal/restic"
	"github.com/junkerderprovinz/bombvault/internal/schedule"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

// settingsExportSchema is the envelope version emitted by the export and the only
// version the import accepts. Bump it (and widen the import's accepted set) when a
// breaking change lands in the exported shape.
const settingsExportSchema = 1

// exportCredentials carries the DECRYPTED off-site backend secrets so the export
// file is portable to an instance with a DIFFERENT APP_KEY. It is present only
// when the export was requested with ?includeCredentials=true, and the import
// RE-ENCRYPTS each value with the local key before storing. It never carries the
// APP_KEY itself, the derived restic repo passwords, the login password hash, or
// the session epoch — those are instance-local and are always preserved on import.
type exportCredentials struct {
	// Cloud is the default sign-in's keys in cleartext. A file from before
	// sign-ins were one list carries only this, as its shared credentials.
	Cloud CloudCreds `json:"cloud"`
	// SignIns are the saved sign-ins in cleartext, the default marked.
	SignIns []CloudCredSet `json:"signIns,omitempty"`
	// Rclone is the full decrypted rclone config (INI text).
	Rclone string `json:"rclone"`
	// Notify is the notification config in cleartext (SMTP password / Matrix token
	// included).
	Notify notify.Config `json:"notify"`
	// MQTTPassword is the password for the Home Assistant broker.
	MQTTPassword string `json:"mqttPassword,omitempty"`
}

// settingsExport is the portable configuration envelope written by the export and
// consumed by the import. Settings is the same user-facing view the SPA edits
// (secrets blanked, auth/session/managed fields excluded); OffsiteTargets is the
// non-secret off-site DESTINATION list; Credentials is present only when secrets
// were requested. It intentionally carries NOTHING about backup repositories,
// snapshots or run history — the import touches none of those.
// NamedRepos is the per-item repository list (#204): the locations individual
// containers, VMs and folder sets are pointed at instead of their domain's own.
// They belong in the portable file for the same reason the off-site destinations
// do - they are configuration, not backup data - and leaving them out was worse
// than an omission: an item's own repo column holds the ID of one of these rows,
// so a file that carried the items' choices but not the rows they name would
// rebuild an instance whose items point at repositories that do not exist.
type settingsExport struct {
	SchemaVersion  int                 `json:"schemaVersion"`
	ExportedAt     string              `json:"exportedAt"`
	AppVersion     string              `json:"appVersion"`
	Settings       settingsView        `json:"settings"`
	OffsiteTargets []offsiteTargetView `json:"offsiteTargets"`
	NamedRepos     []offsiteTargetView `json:"namedRepos,omitempty"`
	// Destinations are the off-site destinations set up once for every domain.
	// The block is written even empty, so a file without it (an older build)
	// leaves this instance's destinations alone.
	Destinations []offsiteTargetView `json:"destinations"`
	// PlacementDefaults and CopyRules carry each domain's placement default and
	// its copy rules. Always present, even empty, so the import can tell a
	// missing block (an older file, leave the table alone) from an empty one
	// (replace it with nothing); see importedPlacement.
	PlacementDefaults []placementDefaultExport `json:"placementDefaults"`
	CopyRules         []copyRuleExport         `json:"copyRules"`
	Credentials       *exportCredentials       `json:"credentials,omitempty"`
	// BackupKey is the key of this install's backups. It only ever stands in a
	// file that is locked with a password.
	BackupKey string `json:"backupKey,omitempty"`
	// Streaming and Idle are the "Streaming first" and "Idle before backup"
	// cards, absent from files written before they existed.
	Streaming *streamingView `json:"streaming,omitempty"`
	Idle      *idleView      `json:"idle,omitempty"`
	// HomeAssistant and MDNSEnabled are nil in a file from a build without
	// them, and the import then leaves this instance's own settings alone.
	HomeAssistant *homeAssistantExport `json:"homeAssistant,omitempty"`
	MDNSEnabled   *bool                `json:"mdnsEnabled,omitempty"`
	// ZFSReplica is nil in a file from a build without the replica.
	ZFSReplica *zfsReplicaExport `json:"zfsReplica,omitempty"`
	// predatesZFS is set when the file carries no zfsEnabled key: it comes from
	// a build without the ZFS domain, so its empty ZFS fields say nothing about
	// the ZFS setup of the instance it is applied to.
	predatesZFS bool
	// predatesYearly and targetsPredate say the same of the yearly rule and
	// of the destinations' yearly rule and compression.
	predatesYearly      bool
	targetsPredate      targetKeysMissing
	carriesDestinations bool
}

// targetKeysMissing names the destination settings a file does not carry.
type targetKeysMissing struct{ yearly, compression bool }

func (e *settingsExport) UnmarshalJSON(b []byte) error {
	type plain settingsExport
	if err := json.Unmarshal(b, (*plain)(e)); err != nil {
		return err
	}
	var probe struct {
		Settings       map[string]json.RawMessage   `json:"settings"`
		OffsiteTargets []map[string]json.RawMessage `json:"offsiteTargets"`
		Destinations   json.RawMessage              `json:"destinations"`
		// Files from 10.9.5 and before carry both rates in Mbit/s.
		Streaming struct {
			ThresholdMbit *int `json:"thresholdMbit"`
		} `json:"streaming"`
		Idle struct {
			NetMbit *int `json:"netMbit"`
		} `json:"idle"`
	}
	if err := json.Unmarshal(b, &probe); err != nil {
		return err
	}
	e.carriesDestinations = probe.Destinations != nil
	if mbit := probe.Streaming.ThresholdMbit; mbit != nil {
		e.Streaming.ThresholdKiB = kibFromMbit(*mbit)
	}
	if mbit := probe.Idle.NetMbit; mbit != nil {
		e.Idle.NetKiB = kibFromMbit(*mbit)
	}
	_, hasZFS := probe.Settings["zfsEnabled"]
	e.predatesZFS = !hasZFS
	_, hasYearly := probe.Settings["retentionKeepYearly"]
	e.predatesYearly = !hasYearly
	for _, t := range probe.OffsiteTargets {
		_, yearly := t["retentionKeepYearly"]
		_, compression := t["compression"]
		e.targetsPredate.yearly = e.targetsPredate.yearly || !yearly
		e.targetsPredate.compression = e.targetsPredate.compression || !compression
	}
	return nil
}

// kibFromMbit turns megabits a second into KiB/s.
func kibFromMbit(mbit int) int {
	return int(math.Round(float64(mbit) * 125000 / 1024))
}

// buildSettingsView returns the export's settings block: the user-facing view with
// the per-instance state fields (recovery-kit ack, registry-auth list) cleared, so
// the file carries only the portable configuration. Secrets (metrics/widget tokens)
// are already blanked by toView, and auth/session/encrypted-blob fields are not part
// of settingsView at all.
func buildSettingsView(s store.Settings) settingsView {
	v := toView(s)
	v.RecoveryKitAck = false // per-instance dashboard-nag state, not portable config
	v.RegistryAuths = nil    // secret token blobs are out of scope for the portable file
	// The Backup Everything hook commands are host-local and are never installed
	// by an import (mergeImportedSettings), so carrying them would only leak what
	// they contain — typically a dead-man's-switch ping whose URL IS its secret
	// (https://hc-ping.com/<uuid>) — into a file that gets mailed around.
	v.EverythingPreHook = ""
	v.EverythingPostHook = ""
	return v
}

// redactedLocationMarker replaces the "user:pass@" userinfo of a repo location on
// the plain export path (scrubRepoLocation). The import recognises it, so a
// location that arrives redacted can never overwrite a working one
// (importedLocation).
const redactedLocationMarker = redactedValue + "@"

// redactedValue stands in for a parameter value of an rclone connection
// string the same way.
const redactedValue = redact.Marker

// scrubRepoLocation strips the credentials out of a restic repo location, or
// out of a name somebody typed one into, and leaves scheme, host, bucket and
// path. scrubSecrets would not do: it takes a location for a path and leaves
// nothing of it.
func scrubRepoLocation(loc string) string { return redact.MaskCredentials(loc) }

// locationRedacted reports whether a repo location reached the import with its
// embedded credential already stripped by a plain export.
func locationRedacted(loc string) bool {
	return strings.Contains(loc, redactedValue)
}

// redactExportLocations strips URL-embedded credentials out of every repo
// location the envelope carries: the five per-domain BACKUP PATHS, the five
// per-domain off-site locations, and each off-site target's or named
// repository's repo.
//
// The backup paths belong here for a reason that is easy to miss, because they
// are called paths: a domain path may itself BE a restic remote. resolveRepo
// hands "b2:…", "s3:…", "sftp:…", "rest:…" and "rclone:…" to restic verbatim
// (see itemRepoPath's note in service.go), and restic accepts
// rest:https://user:pass@host:8000/repo. So a primary location can carry a live
// password exactly the way an off-site one can. It was scrubbed on the off-site
// half from the start and not on this one, which put a password into the file
// that is explicitly meant to be portable: mailed to someone, pasted into a
// forum thread, attached to a support request.
//
// Applied to the PLAIN export only. The credentialed variant already hands out
// every stored secret in the clear, so scrubbing
// there would leave the one export that is meant to be a complete, portable copy
// as the only one that is not.
func redactExportLocations(exp *settingsExport) {
	exp.Settings.ContainersPath = scrubRepoLocation(exp.Settings.ContainersPath)
	exp.Settings.VMsPath = scrubRepoLocation(exp.Settings.VMsPath)
	exp.Settings.FlashPath = scrubRepoLocation(exp.Settings.FlashPath)
	exp.Settings.ConfigPath = scrubRepoLocation(exp.Settings.ConfigPath)
	exp.Settings.FilesPath = scrubRepoLocation(exp.Settings.FilesPath)
	exp.Settings.ZFSPath = scrubRepoLocation(exp.Settings.ZFSPath)
	exp.Settings.ContainersOffsite = scrubRepoLocation(exp.Settings.ContainersOffsite)
	exp.Settings.VMsOffsite = scrubRepoLocation(exp.Settings.VMsOffsite)
	exp.Settings.FlashOffsite = scrubRepoLocation(exp.Settings.FlashOffsite)
	exp.Settings.ConfigOffsite = scrubRepoLocation(exp.Settings.ConfigOffsite)
	exp.Settings.FilesOffsite = scrubRepoLocation(exp.Settings.FilesOffsite)
	exp.Settings.ZFSOffsite = scrubRepoLocation(exp.Settings.ZFSOffsite)
	exp.Settings.FlashZipExportPath = scrubRepoLocation(exp.Settings.FlashZipExportPath)
	for i := range exp.OffsiteTargets {
		exp.OffsiteTargets[i].Repo = scrubRepoLocation(exp.OffsiteTargets[i].Repo)
	}
	for i := range exp.NamedRepos {
		exp.NamedRepos[i].Repo = scrubRepoLocation(exp.NamedRepos[i].Repo)
	}
	for i := range exp.Destinations {
		exp.Destinations[i].Repo = scrubRepoLocation(exp.Destinations[i].Repo)
	}
}

// redactedLocations names the repo-location slots in a file whose credential the
// exporting instance stripped, for the log line an apply writes.
func redactedLocations(exp settingsExport) []string {
	var out []string
	for _, f := range []struct{ name, loc string }{
		{"containersOffsite", exp.Settings.ContainersOffsite},
		{"vmsOffsite", exp.Settings.VMsOffsite},
		{"flashOffsite", exp.Settings.FlashOffsite},
		{"configOffsite", exp.Settings.ConfigOffsite},
		{"filesOffsite", exp.Settings.FilesOffsite},
		{"zfsOffsite", exp.Settings.ZFSOffsite},
	} {
		if locationRedacted(f.loc) {
			out = append(out, f.name)
		}
	}
	for _, tv := range exp.OffsiteTargets {
		if !locationRedacted(tv.Repo) {
			continue
		}
		name := strings.TrimSpace(tv.Name)
		if name == "" {
			name = strings.TrimSpace(tv.ID)
		}
		out = append(out, "off-site target "+name)
	}
	for _, tv := range exp.NamedRepos {
		if !locationRedacted(tv.Repo) {
			continue
		}
		name := strings.TrimSpace(tv.Name)
		if name == "" {
			name = strings.TrimSpace(tv.ID)
		}
		out = append(out, "repository "+name)
	}
	for _, tv := range exp.Destinations {
		if locationRedacted(tv.Repo) {
			out = append(out, "destination "+strings.TrimSpace(tv.Name))
		}
	}
	return out
}

// handleExportSettings streams the portable settings/off-site/credentials envelope
// as a downloadable JSON attachment. GET /api/settings/export, with an optional
// X-Settings-Password header. The body is never logged.
//
// The plain export carries no secret: toView blanks the metrics/widget tokens,
// buildSettingsView drops the registry-auth list and the hook commands, and
// redactExportLocations strips the "user:pass@" a repo location can carry inside
// its own URL. With all three closed the plain file is served behind the
// session authGate like every other /api route.
//
// The credentialed export is a different animal: it hands out the decrypted S3
// keys, the restic-REST password, the whole rclone config, the SMTP password and
// the Matrix access token. That is the recovery kit's class of payload, so it
// takes the recovery kit's gate: a paired phone's session does not reach it.
// The password of the sign-in locks every export, and the exportCredentials
// setting says whether the credentials go in, which takes a sign-in from
// moments ago. Without a password the file is plain and carries none. An older
// client's X-Settings-Password locks the file in its place and takes the
// credentials along, and its includeCredentials=true only asks for the gate.
func (h *Handler) handleExportSettings(w http.ResponseWriter, r *http.Request) {
	s, err := h.store.GetSettings()
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	password := r.Header.Get(settingsPasswordHeader)
	withCredentials := password != ""
	var seal func([]byte) ([]byte, error)
	if password != "" {
		seal = func(body []byte) ([]byte, error) { return lockSettings(body, password) }
	} else {
		locks, err := h.svc.exportLocks()
		if err != nil {
			writeJSON(w, http.StatusOK, failEnvelope(err))
			return
		}
		if len(locks) > 0 {
			seal = func(body []byte) ([]byte, error) { return lockSettingsWith(body, locks) }
			withCredentials = s.ExportCredentials
		}
		if withCredentials && !h.fresh(w, r, "exporting settings with credentials") {
			return
		}
	}
	if (withCredentials || truthy(r.URL.Query().Get("includeCredentials"))) && !h.requirePerson(w, r, "exporting settings with credentials") {
		return
	}

	exp, err := h.buildExport(s, withCredentials)
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	body, err := exportFile(exp, seal)
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}

	filename := "bombvault-settings-" + time.Now().Format("2006-01-02") + ".json"
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	w.WriteHeader(http.StatusOK)
	if _, wErr := w.Write(body); wErr != nil { //nolint:gosec // G705: an attachment, and the password only keys the age cipher around it
		// Without the body, which with credentials holds the decrypted off-site
		// secrets.
		log.Printf("api: settings export: write failed: %v", wErr)
	}
}

// buildExport collects the settings an export carries, with the stored
// credentials and the backup key where withCredentials asks for them.
func (h *Handler) buildExport(s store.Settings, withCredentials bool) (settingsExport, error) {
	targets, err := h.store.ListOffsiteTargets()
	if err != nil {
		return settingsExport{}, err
	}
	namedRepos, err := h.store.ListNamedRepos()
	if err != nil {
		return settingsExport{}, err
	}
	destinations, err := h.store.ListDestinations()
	if err != nil {
		return settingsExport{}, err
	}
	traffic, err := h.store.TrafficSettings()
	if err != nil {
		return settingsExport{}, err
	}
	defaults, err := h.store.ListPlacementDefaults()
	if err != nil {
		return settingsExport{}, err
	}
	rules, err := h.store.ListCopyRules()
	if err != nil {
		return settingsExport{}, err
	}

	exp := settingsExport{
		SchemaVersion:     settingsExportSchema,
		ExportedAt:        time.Now().UTC().Format(time.RFC3339),
		AppVersion:        Version,
		Settings:          buildSettingsView(s),
		OffsiteTargets:    offsiteTargetsToViews(targets),
		NamedRepos:        offsiteTargetsToViews(namedRepos),
		Destinations:      append([]offsiteTargetView{}, offsiteTargetsToViews(destinations)...),
		PlacementDefaults: placementDefaultsToExport(defaults),
		CopyRules:         copyRulesToExport(rules),
		Streaming:         streamingToView(traffic),
		Idle:              idleToView(traffic),
	}
	// The skip lists of an upgraded database can still name removed targets,
	// and an import elsewhere refuses a skip it cannot resolve.
	dropStaleSkips(&exp)
	if err := h.exportIntegrations(&exp); err != nil {
		return settingsExport{}, err
	}
	if err := h.exportZFSReplica(&exp); err != nil {
		return settingsExport{}, err
	}

	if withCredentials {
		creds, err := h.collectCredentials(s)
		if err != nil {
			return settingsExport{}, err
		}
		exp.Credentials = creds
		h.exportBackupKey(&exp)
	} else {
		// No credentials block — so the file must not smuggle one out inside a
		// repo URL either.
		redactExportLocations(&exp)
	}
	return exp, nil
}

// exportFile is the file of an export, locked by seal unless that is nil.
func exportFile(exp settingsExport, seal func([]byte) ([]byte, error)) ([]byte, error) {
	body, err := json.MarshalIndent(exp, "", "  ")
	if err != nil || seal == nil {
		return body, err
	}
	return seal(body)
}

// collectCredentials decrypts the stored off-site backend secrets into a portable
// (cleartext) credentials block. Called only on an includeCredentials export.
func (h *Handler) collectCredentials(s store.Settings) (*exportCredentials, error) {
	cloud, err := h.svc.decodeCloud(s)
	if err != nil {
		return nil, fmt.Errorf("read cloud credentials: %w", err)
	}
	signIns, err := h.svc.decodeCloudCredSets(s)
	if err != nil {
		return nil, fmt.Errorf("read the saved sign-ins: %w", err)
	}
	rclone, err := h.svc.currentRcloneConf()
	if err != nil {
		return nil, fmt.Errorf("read rclone config: %w", err)
	}
	notifyConf, err := h.svc.NotifyConfig()
	if err != nil {
		return nil, fmt.Errorf("read notification config: %w", err)
	}
	mqttPassword, err := h.brokerPassword()
	if err != nil {
		return nil, err
	}
	return &exportCredentials{Cloud: cloud, SignIns: signIns, Rclone: rclone, Notify: notifyConf, MQTTPassword: mqttPassword}, nil
}

// importSummary is the preview payload: what an apply WOULD change, without writing.
type importSummary struct {
	SchemaVersion     int            `json:"schemaVersion"`
	ExportedAt        string         `json:"exportedAt"`
	AppVersion        string         `json:"appVersion"`
	OffsiteTargets    int            `json:"offsiteTargets"`
	NamedRepos        int            `json:"namedRepos"`
	Destinations      *int           `json:"destinations"`
	PlacementDefaults *int           `json:"placementDefaults"`
	CopyRules         *int           `json:"copyRules"`
	NewTargets        []newTargetRow `json:"newTargets"`
	// LeftOut are the file's links to targets and repositories that are gone.
	LeftOut     []leftOut           `json:"leftOut"`
	Credentials importCredsPresence `json:"credentials"`
	// BackupKey is "same" or "replace" when the file brings a backup key, never
	// the key itself.
	BackupKey      string   `json:"backupKey,omitempty"`
	SettingsGroups []string `json:"settingsGroups"`
}

// importCredsPresence reports which credential kinds the file carries (never the
// values). All false when the file has no credentials block.
type importCredsPresence struct {
	Present bool `json:"present"`
	Cloud   bool `json:"cloud"`
	Rclone  bool `json:"rclone"`
	Notify  bool `json:"notify"`
	MQTT    bool `json:"mqtt"`
}

// handleImportSettings validates a settings-export file and, with ?apply=true,
// writes it. POST /api/settings/import (body = the export JSON).
//
//   - apply=false / ?preview (the default): VALIDATE the file and return a summary
//     of what WOULD change, writing nothing.
//   - apply=true: validate, RE-ENCRYPT any credentials with THIS instance's APP_KEY
//     and write the settings + off-site targets + credentials.
//
// It never touches backup repositories, snapshots or run history. A missing
// credentials block leaves the existing off-site secrets untouched (they are not
// wiped). An unsupported schemaVersion or a malformed file is rejected with a clear
// error.
func (h *Handler) handleImportSettings(w http.ResponseWriter, r *http.Request) {
	exp, ok := decodeExport(w, r)
	if !ok {
		return
	}
	if err := validateExport(exp, h.cfg.HostMountRoot, h.cfg.HostSourceRoot); err != nil {
		importFail(w, err)
		return
	}
	if err := h.rejectImportCollisions(exp); err != nil {
		importFail(w, err)
		return
	}
	dropped, err := h.dropStaleLinks(&exp)
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	if err := h.checkImportedPlacement(exp); err != nil {
		placementFail(w, err, nil)
		return
	}

	apply := truthy(r.URL.Query().Get("apply"))
	if !apply {
		summary := summarizeExport(exp)
		summary.BackupKey = h.importBackupKey(exp)
		summary.NewTargets = h.svc.importNewTargets(r.Context(), exp)
		summary.LeftOut = dropped
		writeJSON(w, http.StatusOK, okEnvelope(map[string]any{
			"preview": true,
			"summary": summary,
		}))
		return
	}

	if !h.staysHome(w, r, func() (bool, error) { return h.importTravels(exp) }) {
		return
	}
	if h.importBackupKey(exp) == importKeyReplace && !h.requirePerson(w, r, "taking over a backup key") {
		return
	}
	adopt, err := h.checkImportedBackupKey(r.Context(), exp)
	if err != nil {
		importFail(w, err)
		return
	}
	if err := h.applyImport(r.Context(), exp); err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	if adopt != nil {
		if err := h.svc.storeAdoption(adopt); err != nil {
			writeJSON(w, http.StatusOK, failEnvelope(err))
			return
		}
		log.Print("api: settings import: took over the backup key of the file")
	}
	for _, l := range dropped {
		log.Printf("api: settings import: left out the %s section's link to %q, which is gone", l.Domain, l.ID) //nolint:gosec // G706: the section passed checkImportedPlacement and the id is %q-quoted
	}
	summary := summarizeExport(exp)
	summary.LeftOut = dropped
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{
		"applied": true,
		"summary": summary,
	}))
}

// decodeExport reads the request body as a settingsExport. Unlike decodeBody it
// tolerates unknown (future) fields so a newer file with the same schemaVersion is
// not rejected outright, but it still rejects a syntactically malformed body.
func decodeExport(w http.ResponseWriter, r *http.Request) (settingsExport, bool) {
	var exp settingsExport
	// decodeBody's twin needs decodeBody's guard. This is the most powerful write
	// in the API — it replaces the entire configuration — and having its own copy
	// of the decode logic is exactly how it came to be missing the check the
	// ordinary settings PUT has.
	if !crossOriginGuard(w, r) {
		return exp, false
	}
	if r.Body == nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": "missing request body"})
		return exp, false
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4<<20) // 4 MiB — a config file, not a data blob
	body, err := io.ReadAll(r.Body)
	if err != nil {
		importFail(w, &importProblem{code: "import-unreadable", msg: "malformed import file: expected a BombVault settings-export JSON"})
		return exp, false
	}
	if settingsLocked(body) {
		if body, err = unlockSettings(body, r.Header.Get(settingsPasswordHeader)); err != nil {
			importFail(w, err)
			return exp, false
		}
	}
	if err := json.NewDecoder(bytes.NewReader(body)).Decode(&exp); err != nil {
		if err == io.EOF {
			importFail(w, &importProblem{code: "import-unreadable", msg: "empty import file"})
			return exp, false
		}
		importFail(w, &importProblem{code: "import-unreadable", msg: "malformed import file: expected a BombVault settings-export JSON"})
		return exp, false
	}
	return exp, true
}

// rejectImportCollisions is the half of the import validation that needs the
// running service: whether two locations in the file name the SAME repository.
// It returns nil when the file passes.
//
// Kept apart from validateExport because that one is deliberately a pure
// function over the file, while this has to resolve every location. What it
// enforces is exactly what the two write paths enforce: a named repository may
// not sit on a domain's own repository, on a domain's off-site destination, on
// an off-site target row, or on another named repository.
//
// Checked against the state the apply LEAVES BEHIND, not against the file's own
// two halves. Those are not the same thing, and assuming they were left the hole
// this guard was written to close. There are THREE shapes, and modelling only
// the first two left a third of the hole open:
//
//   - a file with no namedRepos block writes the settings and leaves the
//     instance's existing rows in place (applyImport only calls
//     replaceNamedRepos when the block is non-empty), so an imported domain path
//     can land on a stored repository nobody checked it against;
//   - a row the file DOES carry that is IN USE here keeps its current location,
//     because the move goes through SetNamedRepoLocationIfUnused, so the
//     location the file names is not the location that ends up stored;
//   - a stored row the file does NOT carry that is in use here is KEPT, because
//     the delete goes through DeleteNamedRepoIfUnused. It survives the apply
//     just as much as the file's own rows do, and nothing was checking the
//     file's five domain paths against it.
//
// An import used to be the one write path that could install a collision the
// forms refuse, and it surfaced at that repository's first backup - or, worse,
// quietly, as a repository whose append-only flag and credentials answered for a
// domain that never set them.
func (h *Handler) rejectImportCollisions(exp settingsExport) error {
	// One repository that will exist after the apply, with the name to call it by
	// in the refusal - the file's rows are numbered as the operator sees them,
	// and a row that only exists here has no number in the file to give.
	type repoRow struct {
		label, loc, name string
		row              int
	}
	// COPIED, never aliased. exp.NamedRepos is a slice of value structs, so
	// writing through the slice header would edit the caller's export - and
	// handleImportSettings hands that same export on to summarizeExport and
	// applyImport, where a pinned location silently suppresses the apply's own
	// "its location was NOT moved" notice. A validator must not rewrite the
	// document it validates.
	rows := make([]repoRow, 0, len(exp.NamedRepos))
	stored, sErr := h.store.ListNamedRepos()
	if sErr != nil {
		return errImportCheck
	}
	storedByID := make(map[string]store.OffsiteTarget, len(stored))
	for _, r := range stored {
		storedByID[r.ID] = r
	}
	switch {
	case len(exp.NamedRepos) == 0:
		for _, r := range stored {
			rows = append(rows, repoRow{label: fmt.Sprintf("the repository %q already set up here", scrubSafeName(h.svc.repoName(r))), loc: r.Repo, name: h.svc.repoName(r)})
		}
	default:
		inFile := make(map[string]bool, len(exp.NamedRepos))
		for i, tv := range exp.NamedRepos {
			id := strings.TrimSpace(tv.ID)
			inFile[id] = true
			loc := tv.Repo
			if cur, ok := storedByID[id]; ok && id != "" {
				// A row the apply cannot move keeps the location it has. Validating the
				// one the file asks for would pass a check the stored state then fails.
				n, cErr := h.store.ItemsUsingNamedRepo(id)
				if cErr != nil {
					// Refused rather than guessed. Pinning the location on a read error
					// validates a location the apply may not write - it would move an
					// unused row the guard had just decided to leave alone - and the
					// response would still say applied.
					return errImportCheck
				}
				if n != 0 {
					loc = cur.Repo
				} else {
					// An UNUSED row does move - but not necessarily to what the file
					// says. A location that arrived REDACTED (a plain export from an
					// instance whose location carried a credential) is not written over
					// a working one; importedLocation keeps the stored value there, and
					// the guard has to validate the same thing the apply will store.
					// Otherwise this checks "rest:https://[redacted]@host/repo" for
					// collisions while the instance keeps its real location, which is
					// the one that could actually collide.
					loc = importedLocation(cur.Repo, tv.Repo)
				}
			}
			rows = append(rows, repoRow{label: fmt.Sprintf("repository #%d", i+1), loc: loc, row: i + 1})
		}
		// …and the rows the apply KEEPS because they are in use and the file does
		// not carry them.
		for _, r := range stored {
			if inFile[r.ID] {
				continue
			}
			n, cErr := h.store.ItemsUsingNamedRepo(r.ID)
			if cErr != nil {
				return errImportCheck
			}
			if n != 0 {
				rows = append(rows, repoRow{label: fmt.Sprintf("the repository %q already set up here", scrubSafeName(h.svc.repoName(r))), loc: r.Repo, name: h.svc.repoName(r)})
			}
		}
	}
	resolve := func(loc string) (string, bool) {
		loc = strings.TrimSpace(loc)
		if loc == "" {
			return "", false
		}
		out, err := h.svc.resolveRepo(loc)
		if err != nil {
			return "", false // validateExport already refused what cannot resolve
		}
		return out, true
	}
	type place struct{ label, loc, key string }
	var occupied []place
	s := exp.Settings
	offsite := exp.OffsiteTargets
	if exp.predatesZFS {
		// The apply keeps this instance's ZFS locations, so those are the ones
		// a repository in the file must not land on.
		cur, err := h.store.GetSettings()
		if err != nil {
			return errImportCheck
		}
		s.ZFSPath, s.ZFSOffsite = cur.ZFSPath, cur.ZFSOffsite
		targets, err := h.store.ListOffsiteTargets()
		if err != nil {
			return errImportCheck
		}
		for _, t := range targets {
			if t.Domain == zfsDomain {
				offsite = append(slices.Clip(offsite), offsiteTargetView{Repo: t.Repo})
			}
		}
	}
	for _, p := range []place{
		{"the Containers path", s.ContainersPath, "path:containers"}, {"the VMs path", s.VMsPath, "path:vms"},
		{"the Flash path", s.FlashPath, "path:flash"}, {"the Config path", s.ConfigPath, "path:config"},
		{"the Folders path", s.FilesPath, "path:files"},
		{"the ZFS datasets path", s.ZFSPath, "path:zfs"},
		{"the Containers off-site destination", s.ContainersOffsite, "offsite:containers"},
		{"the VMs off-site destination", s.VMsOffsite, "offsite:vms"},
		{"the Flash off-site destination", s.FlashOffsite, "offsite:flash"},
		{"the Config off-site destination", s.ConfigOffsite, "offsite:config"},
		{"the Folders off-site destination", s.FilesOffsite, "offsite:files"},
		{"the ZFS datasets off-site destination", s.ZFSOffsite, "offsite:zfs"},
	} {
		if loc, ok := resolve(p.loc); ok {
			occupied = append(occupied, place{p.label, loc, p.key})
		}
	}
	for _, tv := range offsite {
		if loc, ok := resolve(tv.Repo); ok {
			occupied = append(occupied, place{"an off-site destination", loc, "target"})
		}
	}
	for i, a := range occupied {
		for _, b := range occupied[i+1:] {
			if repoLocationsOverlap(a.loc, b.loc) && !sameRepoLocation(a.loc, b.loc) {
				log.Printf("api: settings import: %s lies inside or around %s; imported anyway so older files still load", a.label, b.label) //nolint:gosec // G706: the labels are fixed text
			}
		}
	}
	if len(rows) == 0 {
		return nil
	}
	seen := make([]string, 0, len(rows))
	for _, row := range rows {
		loc, ok := resolve(row.loc)
		if !ok {
			continue
		}
		for _, p := range occupied {
			if sameRepoLocation(p.loc, loc) {
				return collision(row.row, row.name, p.key, fmt.Sprintf("%s is at %s; a repository has to be a different place", row.label, p.label))
			}
			if repoLocationsOverlap(p.loc, loc) {
				log.Printf("api: settings import: %s lies inside or around %s; imported anyway so older files still load", row.label, p.label) //nolint:gosec // G706: the labels are fixed text around %q-quoted names
			}
		}
		for _, other := range seen {
			if sameRepoLocation(other, loc) {
				return collision(row.row, row.name, "", fmt.Sprintf("%s names the same place as an earlier one; two rows over one repository would give every question about it two answers", row.label))
			}
			if repoLocationsOverlap(other, loc) {
				log.Printf("api: settings import: %s lies inside or around an earlier repository; imported anyway so older files still load", row.label) //nolint:gosec // G706: the label is fixed text around a %q-quoted name
			}
		}
		seen = append(seen, loc)
	}
	return nil
}

// validateExport checks the envelope is a supported, structurally-sane export.
// Returns a user-facing error string, or "" when valid.
//
// Every check here is one the SETTINGS SAVE also enforces, and that is the whole
// contract: an import must not be able to persist a row the UI's own save path
// then refuses. The SPA always PUTs the full settings object, so a single field
// this let through but handlePutSettings rejects blocks EVERY later save from
// EVERY card — including the card that would fix it. The everyN guard below was
// the first field to be shared for that reason; the path and DR-target guards
// are now shared the same way, through the same functions handlePutSettings
// calls, so extending one cannot leave the other behind.
func validateExport(exp settingsExport, mountRoot, sourceRoot string) error {
	if exp.SchemaVersion != settingsExportSchema {
		return &importProblem{code: "import-version", row: exp.SchemaVersion, msg: fmt.Sprintf("unsupported schemaVersion %d (this build reads version %d)", exp.SchemaVersion, settingsExportSchema)}
	}
	// Off-site targets must each map to a valid domain + non-empty repo. Validate
	// against the same contract the CRUD endpoints enforce, so a bad file is
	// rejected before any write.
	for i, tv := range exp.OffsiteTargets {
		t := tv.toStoreTarget()
		if _, err := restic.ParseCompression(t.Compression); err != nil {
			return rowProblem("import-row-compression", importPartTarget, i, nil, "off-site target #%d: %s", i+1, err)
		}
		if err := restic.CheckConnections(t.Connections); err != nil {
			return rowProblem("import-row-connections", importPartTarget, i, nil, "off-site target #%d: %s", i+1, err)
		}
		if msg := validateOffsiteTargetInput(t); msg != "" {
			return rowProblem("import-row-invalid", importPartTarget, i, nil, "off-site target #%d: %s", i+1, msg)
		}
		if err := restic.CheckLocation(t.Repo); err != nil {
			return rowProblem("import-row-location", importPartTarget, i, err, "off-site target #%d: %s", i+1, err)
		}
	}
	// Named repositories (#204) carry NO domain - that is the point of them, an
	// item picks one regardless of its domain - so they are checked against their
	// own requirements rather than the off-site contract.
	//
	// What this loop enforces: a name, and every refusal in
	// staticNamedRepoRefusals (non-empty location, no unprefixed rclone remote, a
	// local path inside the mount root). Those need nothing but the string, so
	// they are shared verbatim with the create form and cannot drift from it.
	//
	// The collision refusals, which need the running service to resolve every
	// location, are next door in rejectImportCollisions and run on the same
	// request. They are separate because this function is pure over the file and
	// those are not, not because the import is allowed to skip them.
	for i, tv := range exp.NamedRepos {
		if strings.TrimSpace(tv.Name) == "" && strings.TrimSpace(tv.CompanionOf) == "" {
			return rowProblem("import-row-name", importPartRepository, i, nil, "repository #%d: needs a name", i+1)
		}
		loc := strings.TrimSpace(tv.Repo)
		// The SAME refusals the create form applies, not a hand-copied subset.
		// Mirroring two of four here is how the import became the one write path
		// that accepted what the form rejects; the shared check below cannot drift
		// from the form because it IS the form's.
		if err := staticNamedRepoRefusals(loc, mountRoot, sourceRoot); err != nil {
			return rowProblem("import-row-location", importPartRepository, i, err, "repository #%d (%s): %s", i+1, tv.Name, scrubError(err))
		}
		if _, err := restic.ParseCompression(tv.Compression); err != nil {
			return rowProblem("import-row-compression", importPartRepository, i, nil, "repository #%d (%s): %s", i+1, tv.Name, err)
		}
		if err := restic.CheckConnections(tv.Connections); err != nil {
			return rowProblem("import-row-connections", importPartRepository, i, nil, "repository #%d (%s): %s", i+1, tv.Name, err)
		}
	}
	for i, tv := range exp.Destinations {
		if strings.TrimSpace(tv.Name) == "" {
			return rowProblem("import-row-name", importPartDestination, i, nil, "destination #%d: needs a name", i+1)
		}
		if strings.TrimSpace(tv.Repo) == "" {
			return rowProblem("import-row-location", importPartDestination, i, errLocationNeeded, "destination #%d (%s): needs a location", i+1, tv.Name)
		}
		if err := restic.CheckLocation(tv.Repo); err != nil {
			return rowProblem("import-row-location", importPartDestination, i, err, "destination #%d (%s): %s", i+1, tv.Name, err)
		}
		if _, err := restic.ParseCompression(tv.Compression); err != nil {
			return rowProblem("import-row-compression", importPartDestination, i, nil, "destination #%d (%s): %s", i+1, tv.Name, err)
		}
		if err := restic.CheckConnections(tv.Connections); err != nil {
			return rowProblem("import-row-connections", importPartDestination, i, nil, "destination #%d (%s): %s", i+1, tv.Name, err)
		}
	}
	// Every schedule cadence in the imported settings must parse (same grammar the
	// settings save enforces), so an apply cannot install an un-runnable schedule.
	for _, cad := range exportCadences(exp.Settings) {
		if _, err := schedule.ParseCadence(cad); err != nil {
			return &importProblem{code: "import-schedule", msg: "invalid schedule in settings: " + scrubError(err)}
		}
	}
	// …and must respect the SAME everyN restriction the settings save enforces
	// (#166). Without this, an imported "containersOffsiteSchedule": "everyN 3
	// 04:00" would persist happily and then make EVERY later settings save fail
	// from any card: the UI always PUTs the full settings object, so one poisoned
	// field blocks the whole Schedules tab. One guard, both write paths — which
	// also means the drills/tamper-test/digest cadences that everyN now genuinely
	// supports import exactly where a UI-set one is accepted, with no second list
	// left to drift out of step.
	if msg := rejectEveryNSchedules(exp.Settings); msg != "" {
		return &importProblem{code: "import-schedule", msg: "invalid schedule in settings: " + msg}
	}
	// Repo locations. Without this an imported `containersPath` of
	// "/mnt/user/backups" — absolute rather than the required relative subpath,
	// which is exactly what a file produced on a box with a different mount root
	// carries — persisted happily and then made every later settings save fail
	// with "invalid backup path: must be a relative subpath under the mount root".
	// The user could not change ANY setting, including the path itself, without
	// editing the database.
	if err := rejectInvalidSettingsPaths(exp.Settings, mountRoot, sourceRoot); err != nil {
		return &importProblem{code: "import-path", cause: err, msg: "invalid path in settings: " + scrubError(err)}
	}
	if err := rejectOptionLikeSettingsLocations(exp.Settings, store.Settings{}); err != nil {
		return &importProblem{code: "import-path", cause: err, msg: "invalid path in settings: " + scrubError(err)}
	}
	// The DR-drill targets, which had the same asymmetry: validated on PUT,
	// unchecked on import.
	if msg := rejectInvalidSettingsNames(exp.Settings); msg != "" {
		key := "drDrillTargetVm"
		if dt := strings.TrimSpace(exp.Settings.DRDrillTarget); dt != "" && !validResourceName(dt) {
			key = "drDrillTarget"
		}
		return settingProblem(key, "invalid settings: "+msg)
	}
	// The two anomaly presets, through the guard the save uses, so an import
	// cannot persist a value the Settings page then refuses to save.
	if msg := rejectInvalidAnomalySettings(exp.Settings); msg != "" {
		key := "anomalyNotifyMin"
		if p := exp.Settings.AnomalySensitivity; p != "" && !slices.Contains(anomalyPresets, Sensitivity(p)) {
			key = "anomalySensitivity"
		}
		return settingProblem(key, "invalid settings: "+msg)
	}
	if msg := rejectInvalidOwnRetention("ownRetention", exp.Settings.OwnRetention); msg != "" {
		return settingProblem("ownRetention", "invalid settings: "+msg)
	}
	if msg := rejectInvalidOwnRetention("ownOffsiteRetention", exp.Settings.OwnOffsiteRetention); msg != "" {
		return settingProblem("ownOffsiteRetention", "invalid settings: "+msg)
	}
	if msg := rejectInvalidCompression(exp.Settings.Compression); msg != "" {
		return settingProblem("compression", "invalid settings: "+msg)
	}
	if key, msg := rejectInvalidCopyPlan(exp.Settings); msg != "" {
		return settingProblem(key, "invalid settings: "+msg)
	}
	if _, err := ageseal.ParseRecipients(exp.Settings.ExportAgeRecipients); err != nil {
		return settingProblem("exportAgeRecipients", "invalid settings: "+err.Error())
	}
	if exp.Streaming != nil {
		if err := validateStreaming(*exp.Streaming); err != nil {
			return settingProblem("streaming", "invalid streaming settings: "+err.Error())
		}
	}
	if exp.Idle != nil {
		if err := validateIdle(*exp.Idle); err != nil {
			return settingProblem("idle", "invalid idle settings: "+err.Error())
		}
	}
	if err := zfsReplicaRefusal(exp); err != nil {
		return err
	}
	return integrationsRefusal(exp)
}

// settingProblem is a value of the file's settings under key that this
// version does not accept.
func settingProblem(key, msg string) error {
	return &importProblem{code: "import-setting", name: key, msg: msg}
}

// exportCadences lists every schedule string carried in a settings view. It must
// stay in step with the parse-validation loop in handlePutSettings — a cadence
// missing here imports without ever being checked for grammar.
func exportCadences(v settingsView) []string {
	return []string{
		v.ContainersSchedule, v.VMsSchedule, v.FlashSchedule, v.ConfigSchedule, v.FilesSchedule, v.ZFSSchedule,
		v.ContainersOffsiteSchedule, v.VMsOffsiteSchedule, v.FlashOffsiteSchedule, v.ConfigOffsiteSchedule, v.FilesOffsiteSchedule,
		v.ZFSOffsiteSchedule,
		v.DrillsSchedule, v.TamperTestSchedule, v.DigestSchedule, v.EverythingSchedule,
	}
}

// summarizeExport builds the preview/summary payload for a validated export.
func summarizeExport(exp settingsExport) importSummary {
	return importSummary{
		SchemaVersion:     exp.SchemaVersion,
		ExportedAt:        exp.ExportedAt,
		AppVersion:        exp.AppVersion,
		OffsiteTargets:    len(exp.OffsiteTargets),
		NamedRepos:        len(exp.NamedRepos),
		Destinations:      destinationCount(exp),
		PlacementDefaults: countIfPresent(exp.PlacementDefaults),
		CopyRules:         countIfPresent(exp.CopyRules),
		NewTargets:        []newTargetRow{},
		Credentials:       credsPresence(exp.Credentials),
		SettingsGroups:    exportGroups(exp),
	}
}

// destinationCount is nil for a file without a destinations block.
func destinationCount(exp settingsExport) *int {
	if !exp.carriesDestinations {
		return nil
	}
	n := len(exp.Destinations)
	return &n
}

// exportGroups is settingsGroups plus the blocks the file carries beside the
// settings view. The streaming and idle cards are named only when they depart
// from how they ship, which was at 2 and 1 Mbit/s up to 10.9.5; the
// integrations name themselves (integrationGroups).
func exportGroups(exp settingsExport) []string {
	groups := settingsGroups(exp.Settings)
	if v := exp.Streaming; v != nil {
		d := store.DefaultTrafficSettings()
		if v.Enabled || !v.MediaServersAuto || (v.ThresholdKiB != d.StreamThresholdKiB && v.ThresholdKiB != kibFromMbit(2)) || v.LimitKiB != d.StreamLimitKiB || v.HoldMin != d.StreamHoldMin {
			groups = append(groups, "streaming")
		}
	}
	if v := exp.Idle; v != nil {
		d := store.DefaultTrafficSettings()
		if v.CPUPct != d.IdleCPUPct || (v.NetKiB != d.IdleNetKiB && v.NetKiB != kibFromMbit(1)) || v.QuietMin != d.IdleQuietMin {
			groups = append(groups, "idle")
		}
	}
	groups = append(groups, zfsReplicaGroups(exp)...)
	return append(groups, integrationGroups(exp)...)
}

// credsPresence reports which credential kinds the file carries.
func credsPresence(c *exportCredentials) importCredsPresence {
	if c == nil {
		return importCredsPresence{}
	}
	return importCredsPresence{
		Present: true,
		Cloud:   cloudCredsMeaningful(c.Cloud) || len(c.SignIns) > 0,
		Rclone:  strings.TrimSpace(c.Rclone) != "",
		Notify:  notifyMeaningful(c.Notify),
		MQTT:    c.MQTTPassword != "",
	}
}

// settingsGroups names the setting groups the imported view carries a value for,
// so the preview can tell the user which areas an apply would populate. It is
// descriptive only — an apply writes the whole settings block regardless.
func settingsGroups(v settingsView) []string {
	var groups []string
	add := func(name string, on bool) {
		if on {
			groups = append(groups, name)
		}
	}
	// The dump switch counts when it is off, the mirror image of the flags
	// above: it is on by default, so switching it off is what an apply imposes.
	add("domains", v.ContainersEnabled || v.VMsEnabled || v.FlashEnabled || v.ConfigEnabled || v.FilesEnabled || v.ZFSEnabled ||
		v.ContainersPath != "" || v.VMsPath != "" || v.FlashPath != "" || v.ConfigPath != "" || v.FilesPath != "" || v.ZFSPath != "" ||
		(v.DBDumpsEnabled != nil && !*v.DBDumpsEnabled))
	add("schedules", v.ContainersSchedule != "" || v.VMsSchedule != "" || v.FlashSchedule != "" ||
		v.ConfigSchedule != "" || v.FilesSchedule != "" || v.ZFSSchedule != "")
	// The whole-server pass is its own area, not part of "schedules": it is the
	// one setting an apply can switch ON for a box that never ran it, so the
	// preview has to name it.
	add("everything", v.EverythingSchedule != "")
	add("retention", v.RetentionKeepLast > 0 || v.RetentionKeepDaily > 0 || v.RetentionKeepWeekly > 0 || v.RetentionKeepMonthly > 0 || v.RetentionKeepYearly > 0 ||
		v.OffsiteRetentionKeepLast > 0 || v.OffsiteRetentionKeepDaily > 0 || v.OffsiteRetentionKeepWeekly > 0 || v.OffsiteRetentionKeepMonthly > 0 ||
		v.OffsiteRetentionKeepYearly > 0 || len(v.OwnRetention) > 0 || len(v.OwnOffsiteRetention) > 0)
	add("offsite", v.ContainersOffsite != "" || v.VMsOffsite != "" || v.FlashOffsite != "" || v.ConfigOffsite != "" ||
		v.FilesOffsite != "" || v.ZFSOffsite != "" || (v.NoOffsiteByChoice != nil && *v.NoOffsiteByChoice))
	add("drills", v.DrillsEnabled || v.DrillsSchedule != "" || v.OffsiteDrillsEnabled || v.StartTestEnabled)
	add("digest", v.DigestEnabled || v.DigestSchedule != "")
	add("monitoring", v.MetricsEnabled || v.WidgetTokenSet)
	add("language", v.DefaultLanguage != "")
	// Named only when the file departs from the defaults, so importing a file
	// that leaves detection as it ships says nothing about it.
	add("anomalies", (v.AnomalyEnabled != nil && !*v.AnomalyEnabled) ||
		(v.AnomalyRetentionHold != nil && !*v.AnomalyRetentionHold) ||
		(v.AnomalySensitivity != "" && v.AnomalySensitivity != string(sensBalanced)) ||
		(v.AnomalyNotifyMin != "" && v.AnomalyNotifyMin != "critical"))
	add("exportEncryption", v.ExportEncryptEnabled || v.ExportAgeRecipients != "")
	return groups
}

// applyImport writes a validated export: the settings row, a full replace of the
// off-site targets, and any credentials (re-encrypted with the local APP_KEY). It
// never touches repos, snapshots or run history.
func (h *Handler) applyImport(ctx context.Context, exp settingsExport) (err error) {
	installed, err := h.installedForImport(ctx, exp)
	if err != nil {
		return fmt.Errorf("the settings were not imported: %w", err)
	}
	writeReplica, releaseReplica, err := h.claimImportedZFSReplica(exp)
	if err != nil {
		return fmt.Errorf("the settings were not imported: %w", err)
	}
	defer releaseReplica()

	// Map the imported view onto the CURRENT row, PRESERVING the per-instance
	// fields the file intentionally omits (auth password, session epoch,
	// recovery-kit ack, registry-auth blob) and the encrypted credential blobs
	// (those are updated separately below, only when the file carries them).
	// The merge runs inside MutateSettings' transaction so those preserved
	// fields are read at write time: an import is a slow request (a 4 MiB body,
	// a full validation pass), and a password change or credential save landing
	// in that window must not be reverted by the row this writes back.
	// A hook command in the file is not installed (see mergeImportedSettings for
	// why a settings file may not hand this host a command to run). Say so, so an
	// operator moving to a new box learns that the one part of their Backup
	// Everything setup that did NOT travel is the hook, instead of discovering it
	// the night the dead-man's-switch does not ping.
	if strings.TrimSpace(exp.Settings.EverythingPreHook) != "" || strings.TrimSpace(exp.Settings.EverythingPostHook) != "" {
		log.Print("api: settings import: the file carries Backup Everything pre/post-hook commands — NOT installed. " +
			"A hook is a shell command this host runs, so it is set on the instance, never by an imported file. " +
			"Enter it under Settings, Schedule, Backup Everything if you want it here.")
	}

	// Same deal for a location whose credential the exporting instance stripped:
	// say so, because the operator is the only one who can put the password back.
	if slots := redactedLocations(exp); len(slots) > 0 {
		log.Printf("api: settings import: these repo locations arrived with their embedded credential removed (%s) — "+
			"a plain export never writes a password into a URL. Where this instance already has a location it is KEPT; "+
			"anywhere else the location lands with the marker still in it. Re-enter the credential in the repo URL, "+
			"or export again with credentials included.", strings.Join(slots, ", "))
	}

	var anomalyChanged bool
	if _, err := h.store.MutateSettings(func(cur *store.Settings) error {
		merged := mergeImportedSettings(*cur, exp.Settings, h.svc.sectionRoot())
		if exp.predatesZFS {
			keepZFSSettings(&merged, *cur)
		}
		if exp.predatesYearly {
			merged.RetentionKeepYearly, merged.OffsiteRetentionKeepYearly = cur.RetentionKeepYearly, cur.OffsiteRetentionKeepYearly
		}
		anomalyChanged = anomalySettingsMoved(*cur, merged)
		*cur = merged
		return nil
	}); err != nil {
		return err
	}
	// The row is written from here on, so whichever later step fails, the
	// primary targets and the scheduler still follow what did land.
	defer func() {
		if serr := h.settleImport(); err == nil {
			err = serr
		}
	}()
	if anomalyChanged {
		h.svc.anomalies.settingsChanged()
	}

	// Replace the off-site targets with the imported set (a clean, deterministic
	// round-trip): drop the current rows, then upsert each imported target
	// preserving its id + created_at so the far instance reproduces the source.
	if exp.carriesDestinations {
		if err := h.importDestinations(exp.Destinations); err != nil {
			return err
		}
	}
	if err := h.replaceOffsiteTargets(exp.OffsiteTargets, exp.Settings, exp.predatesZFS, exp.targetsPredate); err != nil {
		return err
	}
	if exp.carriesDestinations {
		keep := make([]string, len(exp.Destinations))
		for i, d := range exp.Destinations {
			keep[i] = strings.TrimSpace(d.ID)
		}
		if err := h.store.DeleteUnusedDestinationsExcept(keep); err != nil {
			return err
		}
	}

	// The placement defaults and copy rules, written here so an imported default
	// already protects the named repository it points at before the delete loop
	// below runs.
	h.svc.placementMu.Lock()
	err = h.store.ImportPlacement(importedPlacement(exp), installed)
	h.svc.placementMu.Unlock()
	if err != nil {
		return err
	}

	// The named repositories (#204) the same way, but ONLY when the file carries
	// them. An older file has no namedRepos block at all, and reading that as "the
	// source had none" would delete the repositories this instance is using and
	// leave every item pointing at an id that no longer exists.
	if len(exp.NamedRepos) > 0 {
		if err := h.replaceNamedRepos(exp.NamedRepos); err != nil {
			return err
		}
	}

	if exp.Streaming != nil || exp.Idle != nil {
		cur, err := h.store.TrafficSettings()
		if err != nil {
			return err
		}
		if exp.Streaming != nil {
			cur = applyStreamingView(cur, *exp.Streaming)
		}
		if exp.Idle != nil {
			cur = applyIdleView(cur, *exp.Idle)
		}
		if err := h.store.SetTrafficSettings(cur); err != nil {
			return err
		}
	}

	// Credentials: present block → re-encrypt each NON-EMPTY kind with the local
	// key. An empty kind (or a missing block) leaves the existing secret untouched
	// — import is additive, it never wipes secrets.
	if exp.Credentials != nil {
		if err := h.applyImportedCredentials(*exp.Credentials); err != nil {
			return err
		}
	}
	if err := h.applyImportedIntegrations(exp); err != nil {
		return err
	}
	return writeReplica()
}

// settleImport mirrors the imported off-site config into the primary off-site
// target rows and re-arms the scheduler, exactly like a settings save, so the
// imported schedules take effect. The scheduler may be absent in a stripped
// test wiring.
func (h *Handler) settleImport() error {
	s, err := h.svc.settleLinkedPrimaries()
	if err != nil {
		return err
	}
	if _, err := h.svc.moveTargetsOffPrimarySlot(s); err != nil {
		return err
	}
	h.svc.syncAllPrimaryOffsiteTargets(s)
	h.svc.removeUnwantedPasswordKeys()
	if h.scheduler != nil {
		if err := h.scheduler.ReloadWithGates(s, h.dueGates()); err != nil {
			return err
		}
	}
	return nil
}

// installedForImport reads the containers and VMs installed on the host when
// the file carries copy rules: a rule on an entry's former name moves to the
// entry only while nothing installed answers to that name.
func (h *Handler) installedForImport(ctx context.Context, exp settingsExport) (store.Installed, error) {
	if exp.CopyRules == nil {
		return store.Installed{}, nil
	}
	containers, err := h.svc.heldContainerNames(ctx)
	if err != nil {
		return store.Installed{}, err
	}
	vms, err := h.svc.heldVMNames(ctx)
	if err != nil {
		return store.Installed{}, err
	}
	return store.Installed{Containers: containers, VMs: vms}, nil
}

// offsiteRepoFromView reads a domain's off-site location straight off the
// export's own settings block, the view-typed twin of offsiteRepoFromSettings.
func offsiteRepoFromView(domain string, v settingsView) string {
	switch domain {
	case "containers":
		return v.ContainersOffsite
	case "vms":
		return v.VMsOffsite
	case "flash":
		return v.FlashOffsite
	case "config":
		return v.ConfigOffsite
	case "files":
		return v.FilesOffsite
	case "zfs":
		return v.ZFSOffsite
	}
	return ""
}

// replaceOffsiteTargets makes the off-site targets the file's set: a target
// the file carries is updated in place and keeps its id, created_at,
// observations and direct repository, one it lacks is deleted. The file's
// sort orders are then settled the way the offsite_targets_primary_slot
// migration settles them, against fileSettings, the file's own off-site fields,
// rather than the merged settings just written: a redacted field can be kept at
// this instance's working location by importedLocation while the row for it
// lands under a fresh id with nothing to keep, so the row's redacted repo would
// never match the merged field and the domain would end up with no row on
// sort_order 0. The file's field and its row were redacted the same way on
// export, so comparing the file against itself always matches. With keepZFS
// the ZFS destinations stay as they are, because the file cannot describe them,
// and a setting the file does not carry keeps the value stored under that id.
func (h *Handler) replaceOffsiteTargets(views []offsiteTargetView, fileSettings settingsView, keepZFS bool, missing targetKeysMissing) error {
	current, err := h.store.ListOffsiteTargets()
	if err != nil {
		return err
	}
	inFile := make(map[string]bool, len(views))
	for _, tv := range views {
		inFile[strings.TrimSpace(tv.ID)] = true
	}
	// Remember each row before any row changes: a location the file carries
	// redacted must not overwrite the working one this instance already has
	// for that id (see importedLocation).
	stored := make(map[string]store.OffsiteTarget, len(current))
	for _, t := range current {
		stored[t.ID] = t
		if inFile[t.ID] || (keepZFS && t.Domain == zfsDomain) {
			continue
		}
		if err := h.store.DeleteOffsiteTarget(t.ID); err != nil {
			return err
		}
	}
	for _, tv := range views {
		t := tv.toStoreTarget()
		t.ID = strings.TrimSpace(tv.ID) // preserve the exported id (empty → store mints one)
		t.CreatedAt = tv.CreatedAt      // preserve the exported timestamp (0 → store stamps now)
		old, known := stored[t.ID]
		t.Repo = importedLocation(old.Repo, t.Repo)
		if known && missing.yearly {
			t.RetentionKeepYearly = old.RetentionKeepYearly
		}
		if known && missing.compression {
			t.Compression = old.Compression
		}
		t.Provider = tv.Provider
		if id := strings.TrimSpace(tv.DestinationID); id != "" {
			if _, ok, err := h.store.GetDestination(id); err != nil {
				return err
			} else if ok {
				t.DestinationID = id
				// A name this version does not know is left out, and the save
				// keeps every setting the row differs in anyway.
				for _, name := range tv.Own {
					if own, err := parseOwnSettings([]string{name}); err == nil {
						t.Own |= own
					}
				}
			}
		}
		save := h.store.UpsertOffsiteTarget
		if known && !sameRepoLocation(old.Repo, t.Repo) {
			save = h.store.MoveOffsiteTarget
		}
		saved, err := save(t)
		if err != nil {
			return err
		}
		if saved.Role != store.RoleOffsite {
			log.Printf("api: settings import: off-site target %q has the id of a named repository here, so the file's copy was left unapplied", t.Name) //nolint:gosec // G706: the name is %q-quoted
			continue
		}
		if err := h.store.SetDeleteRiskAccepted(saved.ID, tv.DeleteRiskAccepted); err != nil {
			return err
		}
	}
	for _, d := range offsiteConfigDomains {
		if keepZFS && d == zfsDomain {
			continue
		}
		if err := h.store.NormalizeOffsiteSortOrder(d, offsiteRepoFromView(d, fileSettings)); err != nil {
			return err
		}
	}
	return nil
}

// importDestinations writes the file's destinations under their own ids, a
// redacted location giving way to the one stored here. A destination whose
// location holds repositories here keeps it, and the log says so. A file
// older than a destination's keep-policy, compression, limits and switches
// says nothing about them: a destination known here keeps its own, a new one
// starts switched on and off the premises.
func (h *Handler) importDestinations(views []offsiteTargetView) error {
	stored, err := h.store.ListDestinations()
	if err != nil {
		return err
	}
	byID := make(map[string]store.OffsiteTarget, len(stored))
	for _, d := range stored {
		byID[d.ID] = d
	}
	ds := make([]store.OffsiteTarget, len(views))
	for i, v := range views {
		id := strings.TrimSpace(v.ID)
		old, known := byID[id]
		d := v.toStoreTarget()
		switch {
		case v.OffPremises != nil:
		case known:
			d = old
		default:
			d = store.OffsiteTarget{Enabled: true, OffPremises: true}
		}
		d.ID, d.Name, d.Repo = id, strings.TrimSpace(v.Name), importedLocation(old.Repo, strings.TrimSpace(v.Repo))
		d.CredsRef, d.StorageClass, d.Connections, d.Immutable = v.CredsRef, strings.ToUpper(strings.TrimSpace(v.StorageClass)), v.Connections, v.Immutable
		d.Provider, d.CreatedAt = v.Provider, v.CreatedAt
		ds[i] = d
	}
	kept, err := h.store.ImportDestinations(ds)
	if err != nil {
		return err
	}
	for i, v := range views {
		if ds[i].ID == "" {
			continue
		}
		if err := h.store.SetDeleteRiskAccepted(ds[i].ID, v.DeleteRiskAccepted); err != nil {
			return err
		}
	}
	if len(kept) > 0 {
		log.Printf("api: settings import: these destinations kept their location here, because repositories already sit under it: %s", strings.Join(kept, ", ")) //nolint:gosec // G706: names of the operator's own destinations
	}
	return nil
}

// replaceNamedRepos does for the per-item repositories (#204) what
// replaceOffsiteTargets does for the destinations: drop the current rows and
// re-insert the imported set, each keeping its id so the items that name it
// still find it.
//
// A repository still IN USE is kept when the file does not carry it. Deleting it
// would put those items silently back on their domain repository and send their
// next backup somewhere else, which is exactly the failure the delete endpoint
// refuses outright; an import must not be the way around that refusal.
//
// A row the file introduces may become a target's direct repository again,
// through importedLink; an existing row keeps its own link no matter what
// the file says, since the upsert below never rewrites companion_of for an
// id that is already stored.
func (h *Handler) replaceNamedRepos(views []offsiteTargetView) error {
	current, err := h.store.ListNamedRepos()
	if err != nil {
		return err
	}
	stored := make(map[string]store.OffsiteTarget, len(current))
	imported := make(map[string]bool, len(views))
	for _, tv := range views {
		imported[strings.TrimSpace(tv.ID)] = true
	}
	for _, t := range current {
		stored[t.ID] = t
		if imported[t.ID] {
			continue // replaced below, id and all
		}
		// The same count-and-delete transaction the DELETE endpoint uses, so the
		// import cannot become the way around its refusal.
		use, dErr := h.store.DeleteNamedRepoIfUnused(t.ID)
		if errors.Is(dErr, store.ErrDirectRepo) {
			log.Printf("api: settings import: repository %q is the direct repository of a target here, so it stays", h.svc.repoName(t)) //nolint:gosec // G706: the name is %q-quoted
			continue
		}
		if dErr != nil {
			return dErr
		}
		if use.InUse() {
			log.Printf("api: settings import: repository %q is not in the imported file but still in use here (items: %d, defaults: %s), so it stays", t.Name, use.Items, strings.Join(use.DefaultDomains, ", ")) //nolint:gosec // G706: the name is %q-quoted
		}
	}
	for _, tv := range views {
		t := tv.toStoreTarget()
		t.Role = store.RoleRepo // toStoreTarget defaults to the off-site role
		t.Domain = ""           // a named repository belongs to no single domain
		t.ID = strings.TrimSpace(tv.ID)
		t.CreatedAt = tv.CreatedAt
		wanted := importedLocation(stored[t.ID].Repo, t.Repo)
		if tv.OffPremises == nil {
			// The file carries no opinion: an id this instance already has keeps
			// its stored mark, a brand new row takes the same default a plain
			// POST would.
			if _, known := stored[t.ID]; known {
				t.OffPremises = stored[t.ID].OffPremises
			} else {
				t.OffPremises = restic.IsRemoteRepo(wanted)
			}
		}
		// The LOCATION is written through the guarded transaction, exactly as the
		// delete half is. Writing it straight through the upsert made an import the
		// way around the refusal the PATCH endpoint exists to enforce: everything
		// already written stays where it is, so a moved location makes the next
		// backup succeed into an empty repository. The rest of the row - name,
		// limits, flags - moves no data and takes the ordinary upsert.
		t.Repo = stored[t.ID].Repo
		if t.Repo == "" {
			t.Repo = wanted // a row this instance does not have yet: nothing to move
		}
		if stored[t.ID].Repo == "" {
			// Only a row this instance does not have yet may claim the target
			// named in its file entry.
			var err error
			if t.CompanionOf, t.CompanionLost, err = h.importedLink(tv.CompanionOf); err != nil {
				return err
			}
			if t.CompanionLost {
				log.Printf("api: settings import: repository %q belonged to a target that is not here; imported as a plain repository", t.Name) //nolint:gosec // G706: the name is %q-quoted
			}
		}
		if t.Name == "" && t.CompanionOf == "" && stored[t.ID].CompanionOf == "" {
			// A plain repository needs a name to be told apart. A direct one whose
			// target the import removed took the target's name then.
			t.Name = cmp.Or(stored[t.ID].Name, scrubRepoLocation(t.Repo))
		}
		saved, err := h.store.UpsertOffsiteTarget(t)
		if err != nil {
			return err
		}
		if saved.Role != store.RoleRepo {
			log.Printf("api: settings import: repository %q has the id of an off-site target here, so the file's copy was left unapplied", t.Name) //nolint:gosec // G706: the name is %q-quoted
		}
		if t.Repo == wanted {
			continue
		}
		// A direct repository keeps its location the way it keeps its other
		// mirrored fields: its target writes there, and the PATCH refuses the
		// same move.
		if stored[t.ID].CompanionOf != "" {
			log.Printf("api: settings import: repository %q takes its location from its target, so the file's %s was not applied", h.svc.repoName(stored[t.ID]), shortRepoName(wanted)) //nolint:gosec // G706: the name is %q-quoted and the location is shortened
			continue
		}
		// The mark describes the location and moves with it; a file that carries
		// one is taken at its word.
		mark := restic.IsRemoteRepo(wanted)
		if tv.OffPremises != nil {
			mark = *tv.OffPremises
		}
		use, mErr := h.store.SetNamedRepoLocationIfUnused(t.ID, wanted, mark)
		if mErr != nil {
			return mErr
		}
		if use.InUse() {
			log.Printf("api: settings import: repository %q is in use here (items: %d, defaults: %s), so its location was NOT moved to the one in the file; the backups already written stay where they are", t.Name, use.Items, strings.Join(use.DefaultDomains, ", ")) //nolint:gosec // G706: the name is %q-quoted
		}
	}
	return nil
}

// importedLocation picks the repo location an apply writes into one slot: the
// file's, unless that one arrived redacted (a plain export from an instance whose
// location carried a credential) AND this instance already has a location there —
// then the working one stays.
//
// Writing "rest:https://[redacted]@host:8000/repo" over a location that works
// would turn importing a settings file into breaking the off-site replication the
// target instance already had running, and it would do it quietly: nothing else in
// the file says a credential was removed. Keeping what is there is the harmless
// direction, the same one mergeImportedSettings takes for the hook commands and
// the credential blobs; applyImport logs which slots it applied to.
//
// A slot this instance has NOTHING in keeps the redacted value instead of being
// left empty. That is deliberate: the marker is visible in Settings and the next
// run fails against a location an operator can repair by typing the password back
// in, whereas a silently blank off-site location is a box that just stops
// replicating and says nothing.
func importedLocation(existing, imported string) string {
	if locationRedacted(imported) && strings.TrimSpace(existing) != "" {
		return existing
	}
	return imported
}

// applyImportedCredentials re-encrypts and stores each non-empty credential kind
// with the local APP_KEY. An empty kind is left untouched (no wipe). The saved
// sign-ins carry the default, so Cloud counts only in a file without them.
func (h *Handler) applyImportedCredentials(c exportCredentials) error {
	switch {
	case len(c.SignIns) > 0:
		if err := h.svc.importSignIns(c.SignIns); err != nil {
			return fmt.Errorf("store the saved sign-ins: %w", err)
		}
	case cloudCredsMeaningful(c.Cloud):
		if err := h.svc.adoptSharedSignIn(c.Cloud); err != nil {
			return fmt.Errorf("store cloud credentials: %w", err)
		}
	}
	if strings.TrimSpace(c.Rclone) != "" {
		if err := h.svc.SetRcloneConf(c.Rclone); err != nil {
			return fmt.Errorf("store rclone config: %w", err)
		}
	}
	if notifyMeaningful(c.Notify) {
		if err := h.svc.SetNotifyConfig(c.Notify); err != nil {
			return fmt.Errorf("store notification config: %w", err)
		}
	}
	return nil
}

// keepZFSSettings puts the instance's own ZFS setup back over a merge from a
// file that predates the domain, which would otherwise switch it off.
func keepZFSSettings(out *store.Settings, existing store.Settings) {
	out.ZFSEnabled = existing.ZFSEnabled
	out.ZFSPath = existing.ZFSPath
	out.ZFSSchedule = existing.ZFSSchedule
	out.ZFSOffsite = existing.ZFSOffsite
	out.ZFSOffsiteSchedule = existing.ZFSOffsiteSchedule
	out.ZFSOffsiteImmutable = existing.ZFSOffsiteImmutable
}

// mergeImportedSettings maps the imported view onto a Settings row, keeping the
// per-instance fields the export omits and clamping numeric fields the same way
// the settings save does. Secret tokens (metrics/widget) blanked in the view are
// preserved from the existing row — import never wipes them.
//
// It starts from the EXISTING row and overwrites the portable fields, and that
// direction is the point. It used to build a fresh store.Settings composite
// literal, which silently wrote a zero value into every column nobody had
// remembered to list: applying an import cleared everythingSchedule (the
// whole-server pass, switched off), everythingPostHook (the dead-man's-switch
// ping that proves the pass completed, deleted), the fleet fields and the
// instance name — with no error, and nothing in the preview to hint at it. A
// literal makes forgetting a field a WIPE; starting from the row makes
// forgetting a field a no-op, which is the harmless direction and the only one
// that stays safe as columns are added.
//
// EverythingPreHook / EverythingPostHook are deliberately NOT taken from the
// file. They are shell commands this host executes (HostShell, via `sh -c`), so
// importing them would let a settings file — a thing users mail each other and
// download from forum threads — install an arbitrary command on the box. They
// get the treatment the credential fields get: kept from the instance being
// imported into, never installed by the file. applyImport logs when a file
// carried them so the operator is not left guessing why a hook did not travel.
func mergeImportedSettings(existing store.Settings, v settingsView, root string) store.Settings {
	out := existing

	// Kept from the target instance, and kept by CONSTRUCTION rather than by a
	// line someone has to remember: the login password hash, the session epoch,
	// the recovery-kit acknowledgement, the registry-auth blob, the metrics and
	// widget tokens (the view blanks them, and blank means keep), the fleet
	// token / fleet switch / instance name, the encrypted credential blobs
	// (applyImportedCredentials updates those, and only when the file carries
	// them), and the two Backup Everything hook commands. Every assignment below
	// is a field the file is allowed to set.

	out.EncryptionEnabled = v.EncryptionEnabled
	out.ContainersEnabled = v.ContainersEnabled
	out.VMsEnabled = v.VMsEnabled
	out.FlashEnabled = v.FlashEnabled
	out.ConfigEnabled = v.ConfigEnabled
	out.FilesEnabled = v.FilesEnabled
	out.ZFSEnabled = v.ZFSEnabled
	// Backup paths, via importedLocation for the same reason the off-site
	// locations below use it: a domain path may itself be a restic remote, so a
	// plain export can carry a stripped credential here too. Writing the marker
	// into the live settings would point the domain at a repository nobody can
	// open. A path that is an ordinary subpath is unaffected: it never contains
	// the marker, so importedLocation passes it straight through.
	out.ContainersPath = importedLocation(existing.ContainersPath, v.ContainersPath)
	out.VMsPath = importedLocation(existing.VMsPath, v.VMsPath)
	out.FlashPath = importedLocation(existing.FlashPath, v.FlashPath)
	out.ConfigPath = importedLocation(existing.ConfigPath, v.ConfigPath)
	out.FilesPath = importedLocation(existing.FilesPath, v.FilesPath)
	out.ZFSPath = importedLocation(existing.ZFSPath, v.ZFSPath)
	out.FillSectionPaths(root)
	out.RestoreFolder = v.RestoreFolder
	applyRestoreFolders(&out, v)
	// Off-site locations, via importedLocation: a location the plain export
	// stripped a credential out of never overwrites a working one here.
	out.ContainersOffsite = importedLocation(existing.ContainersOffsite, v.ContainersOffsite)
	out.VMsOffsite = importedLocation(existing.VMsOffsite, v.VMsOffsite)
	out.FlashOffsite = importedLocation(existing.FlashOffsite, v.FlashOffsite)
	out.ConfigOffsite = importedLocation(existing.ConfigOffsite, v.ConfigOffsite)
	out.FilesOffsite = importedLocation(existing.FilesOffsite, v.FilesOffsite)
	out.ZFSOffsite = importedLocation(existing.ZFSOffsite, v.ZFSOffsite)
	out.ContainersOffsiteSchedule = v.ContainersOffsiteSchedule
	out.VMsOffsiteSchedule = v.VMsOffsiteSchedule
	out.FlashOffsiteSchedule = v.FlashOffsiteSchedule
	out.ConfigOffsiteSchedule = v.ConfigOffsiteSchedule
	out.FilesOffsiteSchedule = v.FilesOffsiteSchedule
	out.ZFSOffsiteSchedule = v.ZFSOffsiteSchedule
	out.ContainersSchedule = v.ContainersSchedule
	out.VMsSchedule = v.VMsSchedule
	out.FlashSchedule = v.FlashSchedule
	out.ConfigSchedule = v.ConfigSchedule
	out.FilesSchedule = v.FilesSchedule
	out.ZFSSchedule = v.ZFSSchedule
	// The whole-server pass's cadence. Missing here until now, so an import
	// switched Backup Everything off on the instance it was applied to.
	out.EverythingSchedule = v.EverythingSchedule
	out.FlashZipExportEnabled = v.FlashZipExportEnabled
	out.FlashZipExportPath = importedLocation(existing.FlashZipExportPath, v.FlashZipExportPath)
	out.FlashZipExportKeep = max(0, v.FlashZipExportKeep)
	out.DefaultLanguage = v.DefaultLanguage
	out.RetentionKeepLast = max(0, v.RetentionKeepLast)
	out.RetentionKeepDaily = max(0, v.RetentionKeepDaily)
	out.RetentionKeepWeekly = max(0, v.RetentionKeepWeekly)
	out.RetentionKeepMonthly = max(0, v.RetentionKeepMonthly)
	out.RetentionKeepYearly = max(0, v.RetentionKeepYearly)
	applyOwnRetention(&out, v.OwnRetention)
	applyCompression(&out, v.Compression)
	out.OffsiteRetentionKeepLast = max(0, v.OffsiteRetentionKeepLast)
	out.OffsiteRetentionKeepDaily = max(0, v.OffsiteRetentionKeepDaily)
	out.OffsiteRetentionKeepWeekly = max(0, v.OffsiteRetentionKeepWeekly)
	out.OffsiteRetentionKeepMonthly = max(0, v.OffsiteRetentionKeepMonthly)
	out.OffsiteRetentionKeepYearly = max(0, v.OffsiteRetentionKeepYearly)
	applyOwnOffsiteRetention(&out, v.OwnOffsiteRetention)
	out.OffsiteLimitUpload = max(0, v.OffsiteLimitUpload)
	out.OffsiteLimitDownload = max(0, v.OffsiteLimitDownload)
	out.MetricsEnabled = v.MetricsEnabled
	out.DrillsEnabled = v.DrillsEnabled
	out.DrillsSchedule = v.DrillsSchedule
	out.DrillsSubsetPct = max(1, min(100, v.DrillsSubsetPct))
	out.OffsiteDrillsEnabled = v.OffsiteDrillsEnabled
	out.StartTestEnabled = v.StartTestEnabled
	out.ContainersOffsiteImmutable = v.ContainersOffsiteImmutable
	out.VMsOffsiteImmutable = v.VMsOffsiteImmutable
	out.FlashOffsiteImmutable = v.FlashOffsiteImmutable
	out.ConfigOffsiteImmutable = v.ConfigOffsiteImmutable
	out.FilesOffsiteImmutable = v.FilesOffsiteImmutable
	out.ZFSOffsiteImmutable = v.ZFSOffsiteImmutable
	out.OffsiteGrowthBudgetGB = max(0, v.OffsiteGrowthBudgetGB)
	out.TamperTestSchedule = v.TamperTestSchedule
	out.DRDrillTarget = strings.TrimSpace(v.DRDrillTarget)
	out.DRDrillTargetVM = strings.TrimSpace(v.DRDrillTargetVM)
	out.PruneImageAfterUpdate = v.PruneImageAfterUpdate
	out.ResticCacheMaxMB = max(0, v.ResticCacheMaxMB)
	out.DigestEnabled = v.DigestEnabled
	out.DigestSchedule = v.DigestSchedule
	out.CatchUpMissed = v.CatchUpMissed
	out.WatchdogEnabled = v.WatchdogEnabled
	out.ReconcileUnraidUpdateStatus = v.ReconcileUnraidUpdateStatus
	if v.UpdateContainersAfterBackup != nil {
		out.UpdateContainersAfterBackup = *v.UpdateContainersAfterBackup
	}
	if v.ContainerSnapshots != nil {
		out.ContainerSnapshots = *v.ContainerSnapshots
	}
	if v.StacksTogether != nil {
		out.StacksTogether = *v.StacksTogether
	}
	if v.IncludeNewContainers != nil {
		out.IncludeNewContainers = *v.IncludeNewContainers
	}
	if v.PasswordOpensBackups != nil {
		out.PasswordOpensBackups = *v.PasswordOpensBackups
	}
	out.ExportEncryptEnabled = v.ExportEncryptEnabled
	out.ExportAgeRecipients = strings.TrimSpace(v.ExportAgeRecipients)
	out.ReceiverEnabled = v.ReceiverEnabled
	out.RestartHealthWait = v.RestartHealthWait
	out.RestartHealthTimeoutSec = clampHealthTimeoutSec(v.RestartHealthTimeoutSec)
	// An export written before the switch existed carries no value for it, and
	// taking that as "off" would stop dumping databases on the instance the
	// file is applied to.
	if v.DBDumpsEnabled != nil {
		out.DBDumpsEnabled = *v.DBDumpsEnabled
	}
	if v.AppImportEnabled != nil {
		out.AppImportEnabled = *v.AppImportEnabled
	}
	if v.NoOffsiteByChoice != nil {
		out.NoOffsiteByChoice = *v.NoOffsiteByChoice
	}
	if v.ExportCredentials != nil {
		out.ExportCredentials = *v.ExportCredentials
	}
	applyCopyPlan(&out, v)
	// Same contract as the dump switch, and the same reason: a file written
	// before this version carries none of the four, and reading that as "off"
	// would take detection and the data-loss pause with it.
	applyAnomalySettings(&out, v)

	return out
}

// cloudCredsMeaningful reports whether any cloud credential field is set.
func cloudCredsMeaningful(c CloudCreds) bool {
	return c != CloudCreds{}
}

// notifyMeaningful reports whether a notify config says anything beyond the
// defaults, i.e. whether storing it would do anything (SetNotifyConfig clears one
// that does not).
func notifyMeaningful(c notify.Config) bool {
	return !c.IsDefault()
}

// truthy parses the export/import boolean query flags. Empty (absent) is false;
// "1"/"true"/"yes"/"on" (any case) is true.
func truthy(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}
