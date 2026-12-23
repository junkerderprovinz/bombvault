package api

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"log/slog"
	"math"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/secret"
	"github.com/junkerderprovinz/bombvault/internal/store"
	"github.com/junkerderprovinz/parleyport/kit/mqttha"
)

// Home Assistant finds BombVault through MQTT discovery, so the whole link is
// a broker connection: sensors read the same status the dashboard shows, and
// a domain's button starts that domain the way POST /api/v1/backups does,
// under the start limits every caller outside the web interface shares.

var (
	mqttHostRe   = regexp.MustCompile(`^[A-Za-z0-9._:-]{1,253}$`)
	mqttPrefixRe = regexp.MustCompile(`^[A-Za-z0-9_-]+(/[A-Za-z0-9_-]+)*$`)

	errMQTTHost   = errors.New("enter the broker's host name or IP address")
	errMQTTPort   = errors.New("the port is a number from 1 to 65535")
	errMQTTPrefix = errors.New("the topic prefix takes letters, digits, dashes, underscores and slashes between them")
)

func (h *Handler) newHomeAssistantBridge() *mqttha.Bridge {
	return mqttha.New(haSource{h}, slog.Default().With("part", "homeassistant"))
}

// haDomains are the backup domains in the order Home Assistant lists them.
var haDomains = []string{"containers", "vms", "files", "zfs", "flash", "config"}

var haDomainTitles = map[string]string{
	"containers": "Containers",
	"vms":        "VMs",
	"files":      "Files",
	"zfs":        "ZFS",
	"flash":      "Flash",
	"config":     "Config",
}

// haDomainState is what the sensors of one domain show.
type haDomainState struct {
	LastBackup time.Time
	LastResult string
	FreeBytes  *int64
}

// haReading is one reading of everything the sensors show. Domains holds the
// switched-on domains only, and they are the ones that get entities.
type haReading struct {
	Status    string
	Running   string
	Anomalies int
	NextRun   time.Time
	Domains   map[string]haDomainState
}

// haSource is BombVault as the Home Assistant bridge reads and presses it.
type haSource struct{ h *Handler }

// Read describes the device. The objects keep the names, and so the
// unique_ids, they had before the bridge moved to the kit.
func (src haSource) Read(ctx context.Context) (mqttha.Reading, error) {
	h := src.h
	st, err := h.haState(ctx)
	if err != nil {
		return mqttha.Reading{}, err
	}
	buttons := false
	if s, err := h.store.GetMQTTSettings(); err == nil {
		buttons = s.Buttons
	}
	r := mqttha.Reading{
		Device: h.haDevice(),
		Entities: []mqttha.Entity{
			{Kind: mqttha.Sensor, Key: "status", Name: "Status", Icon: "mdi:shield-check", Options: []string{"ok", "warning", "overdue", "failed", "off"}},
			{Kind: mqttha.Sensor, Key: "running", Name: "Running job", Icon: "mdi:progress-clock"},
			{Kind: mqttha.Sensor, Key: "anomalies", Name: "Open anomalies", Icon: "mdi:alert-circle-outline", StateClass: "measurement"},
			{Kind: mqttha.Sensor, Key: "next_run", Name: "Next scheduled backup", DeviceClass: "timestamp"},
		},
		Values: map[string]any{"status": st.Status, "running": st.Running, "anomalies": st.Anomalies, "next_run": st.NextRun},
	}
	for _, d := range haDomains {
		ds, on := st.Domains[d]
		if !on {
			continue
		}
		title := haDomainTitles[d]
		r.Entities = append(r.Entities,
			mqttha.Entity{Kind: mqttha.Sensor, Key: d + "_last_backup", Name: title + " last backup", DeviceClass: "timestamp"},
			mqttha.Entity{Kind: mqttha.Sensor, Key: d + "_last_result", Name: title + " last result", Icon: "mdi:check-circle-outline"},
			mqttha.Entity{Kind: mqttha.Sensor, Key: d + "_free_space", Name: title + " repository free space", DeviceClass: "data_size", StateClass: "measurement", Unit: "GB",
				Fields: map[string]any{"suggested_display_precision": 1}},
		)
		r.Values[d+"_last_backup"] = ds.LastBackup
		if ds.LastResult != "" {
			r.Values[d+"_last_result"] = ds.LastResult
		}
		// MQTT sensors ignore suggested_unit_of_measurement, so the value
		// goes out in GB.
		if ds.FreeBytes != nil {
			r.Values[d+"_free_space"] = math.Round(float64(*ds.FreeBytes)/1e8) / 10
		}
		if buttons {
			r.Entities = append(r.Entities, mqttha.Entity{Kind: mqttha.Button, Key: d + "_backup", Name: "Back up " + strings.ToLower(title), Icon: "mdi:backup-restore",
				Command: "backup/" + d})
		}
	}
	return r, nil
}

// Press backs up the domain of a button.
func (src haSource) Press(ctx context.Context, key string) error {
	domain, ok := strings.CutSuffix(key, "_backup")
	if !ok || haDomainTitles[domain] == "" {
		return fmt.Errorf("no button %q", key)
	}
	if got := src.h.haStart(ctx, domain); got != "started" {
		return errors.New(got)
	}
	return nil
}

// haConfig turns the stored settings into a bridge configuration. A password
// the APP_KEY no longer opens is left out, and the broker's refusal says the
// rest. The id and the topic root are what BombVault announced under before.
func (h *Handler) haConfig(s store.MQTTSettings) mqttha.Config {
	var password string
	if len(s.PasswordEnc) > 0 {
		plain, err := secret.Decrypt(h.cfg.AppKey, s.PasswordEnc)
		if err != nil {
			log.Printf("homeassistant: the stored broker password cannot be read: %v", err)
		} else {
			password = string(plain)
		}
	}
	return mqttha.Config{
		Enabled: s.Enabled,
		Broker: mqttha.Broker{
			Host:     strings.Trim(s.Host, "[]"),
			Port:     s.Port,
			Username: s.Username,
			Password: password,
			TLS:      s.TLS,
		},
		ID:    "bombvault_" + s.NodeID,
		Topic: s.Prefix + "/" + s.NodeID,
	}
}

func (h *Handler) haDevice() mqttha.Device {
	name := "BombVault"
	if s, err := h.store.GetSettings(); err == nil && s.InstanceName != "" {
		name = "BombVault (" + scrubRepoLocation(s.InstanceName) + ")"
	}
	return mqttha.Device{Name: name, Manufacturer: "BombVault", Model: "BombVault", Version: Version}
}

// haState reads what the sensors show. The overall status is the worst of the
// switched-on domains: failed for a failed last backup, overdue and warning as
// the overview names the lateness, ok for one that is current. One that is not
// scheduled or still waits for its first run counts for nothing, as on the
// overview, so with nothing backed up yet the status stays off.
func (h *Handler) haState(ctx context.Context) (haReading, error) {
	settings, err := h.store.GetSettings()
	if err != nil {
		return haReading{}, err
	}
	statuses, err := h.svc.domainStatusFrom(settings)
	if err != nil {
		return haReading{}, err
	}
	st := haReading{Status: "off", Domains: map[string]haDomainState{}}
	for _, d := range statuses {
		if !d.Enabled {
			continue
		}
		ds := haDomainState{LastResult: h.lastBackupResult(d.Domain)}
		if d.LastSuccess > 0 {
			ds.LastBackup = time.Unix(d.LastSuccess, 0)
		}
		for _, c := range h.svc.repoCapacities(d.Domain) {
			if c.Primary {
				ds.FreeBytes = c.Free
			}
		}
		st.Domains[d.Domain] = ds
		status := d.Status
		switch {
		case ds.LastResult == "failed":
			status = "failed"
		case status == "warn":
			status = "warning"
		}
		if haSeverity[status] > haSeverity[st.Status] {
			st.Status = status
		}
	}
	st.Running = h.haRunning()
	open := h.svc.AnomalySummary(ctx).Open
	st.Anomalies = open.Critical + open.Warning + open.Info
	if h.scheduler != nil {
		for _, next := range h.scheduler.NextRuns() {
			if next.Job == "backup" && (st.NextRun.IsZero() || next.Next.Before(st.NextRun)) {
				st.NextRun = next.Next
			}
		}
	}
	return st, nil
}

// haSeverity ranks the overall states. A domain status the sensor has no
// state for, such as never, ranks with off.
var haSeverity = map[string]int{"off": 0, "ok": 1, "warning": 2, "overdue": 3, "failed": 4}

// lastBackupResult is how a domain's last round of backups ended, or "" before
// the first one: "failed" when any entry's newest finished backup failed, as the
// overview reads it, or else how the newest of them ended. One entry that fails
// is not hidden by the neighbour that finished after it.
func (h *Handler) lastBackupResult(domain string) string {
	ids, err := h.mcpDomainTargetIDs(domain)
	if err != nil {
		return ""
	}
	stamps, err := h.store.LatestBackupsByTarget()
	if err != nil {
		return ""
	}
	result, newest := "", int64(0)
	for _, id := range ids {
		stamp, found := stamps[id]
		if !found {
			continue
		}
		if stamp.LastRunStatus == "failed" {
			return "failed"
		}
		if stamp.LastRunAt >= newest {
			result, newest = stamp.LastRunStatus, stamp.LastRunAt
		}
	}
	return result
}

// haRunning names what runs now in one short line, "idle" when nothing does.
func (h *Handler) haRunning() string {
	items := h.svc.ActivitySnapshot().Items
	if len(items) == 0 {
		return "idle"
	}
	slices.SortFunc(items, func(a, b ActivityItem) int {
		return cmp.Or(cmp.Compare(a.Domain, b.Domain), cmp.Compare(a.Item, b.Item))
	})
	// A whole-domain run reports its domain and no item.
	first := items[0]
	line := fmt.Sprintf("%s: %s %d%%", cmp.Or(first.Item, first.Domain), first.Phase, int(first.Percent))
	if len(items) > 1 {
		line += fmt.Sprintf(" (+%d)", len(items)-1)
	}
	return line
}

// haStart backs up a domain for a button press, through the same tool and
// limits as an API start. The permission is the buttons switch as it is
// stored now.
func (h *Handler) haStart(ctx context.Context, domain string) string {
	s, err := h.store.GetMQTTSettings()
	if err != nil {
		return "unavailable"
	}
	ctx = withMCPCaller(ctx, mcpCaller{
		Via:             viaMQTT,
		Label:           "Home Assistant",
		CanStartBackups: s.Buttons,
		ClientAddr:      "mqtt",
	})
	res, err := callMCPTool(h, ctx, (*Handler).toolStartDomainBackup, map[string]any{"domain": domain})
	if err != nil {
		return "failed: " + err.Error()
	}
	if res.IsError {
		return mcpErrorCodeOf(res)
	}
	return "started"
}

// StartIntegrations opens the fortress this install is a member of, connects
// to the Home Assistant broker and starts the network announcement, each when
// it is switched on. The announcement probes
// its names for a second or so, which the boot does not wait for.
func (h *Handler) StartIntegrations() {
	if err := h.svc.OpenFortress(fortressSource{h}, h.fortressToolsAction()); err != nil {
		log.Printf("fortress: %v", err)
	}
	if on, err := h.store.MDNSEnabled(); err != nil {
		log.Printf("mdns: read the switch: %v", err)
	} else if on {
		go h.applyMDNS(true)
	}
	s, err := h.store.GetMQTTSettings()
	if err != nil {
		log.Printf("homeassistant: could not read the settings: %v", err)
		return
	}
	if s.Enabled {
		if err := h.ha.Apply(h.haConfig(s)); err != nil {
			log.Printf("homeassistant: %v", err)
		}
	}
}

// StopIntegrations closes the fortress, marks BombVault unavailable in Home
// Assistant, sends the mDNS goodbye and disconnects both.
func (h *Handler) StopIntegrations() {
	h.svc.CloseFortress()
	h.ha.Close()
	h.stopMDNS()
}

type homeAssistantView struct {
	Enabled     bool          `json:"enabled"`
	Host        string        `json:"host"`
	Port        int           `json:"port"`
	Username    string        `json:"username"`
	PasswordSet bool          `json:"passwordSet"`
	TLS         bool          `json:"tls"`
	Prefix      string        `json:"prefix"`
	Buttons     bool          `json:"buttons"`
	NodeID      string        `json:"nodeId"`
	Status      mqttha.Status `json:"status"`
}

func (h *Handler) homeAssistantView(s store.MQTTSettings) homeAssistantView {
	return homeAssistantView{
		Enabled:     s.Enabled,
		Host:        s.Host,
		Port:        s.Port,
		Username:    s.Username,
		PasswordSet: len(s.PasswordEnc) > 0,
		TLS:         s.TLS,
		Prefix:      s.Prefix,
		Buttons:     s.Buttons,
		NodeID:      s.NodeID,
		Status:      h.ha.Status(),
	}
}

func (h *Handler) handleGetHomeAssistant(w http.ResponseWriter, _ *http.Request) {
	s, err := h.store.GetMQTTSettings()
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{
		"settings":         h.homeAssistantView(s),
		"cooldownMinutes":  int(mcpStartCooldown / time.Minute),
		"itemStartsPerDay": mcpItemStartsPerDay,
	}))
}

// handleSetHomeAssistant saves the broker settings and reconnects. A password
// left empty keeps the stored one for the same broker and user (see
// sealBrokerPassword).
func (h *Handler) handleSetHomeAssistant(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Enabled  bool   `json:"enabled"`
		Host     string `json:"host"`
		Port     int    `json:"port"`
		Username string `json:"username"`
		Password string `json:"password"`
		TLS      bool   `json:"tls"`
		Prefix   string `json:"prefix"`
		Buttons  bool   `json:"buttons"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	s, err := h.store.GetMQTTSettings()
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	body.Host = strings.TrimSpace(body.Host)
	body.Prefix = strings.TrimSpace(body.Prefix)
	if code, err := mqttSettingsRefusal(body.Enabled, body.Host, body.Port, body.Prefix); err != nil {
		writeJSON(w, http.StatusOK, codedFailEnvelope(err, code))
		return
	}

	prev := s
	s.Enabled, s.Host, s.Port, s.TLS, s.Prefix, s.Buttons = body.Enabled, body.Host, body.Port, body.TLS, body.Prefix, body.Buttons
	s.Username = strings.TrimSpace(body.Username)
	if err := h.sealBrokerPassword(prev, &s, body.Password); err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	if !h.staysHome(w, r, func() (bool, error) { return brokerLosesTLS(prev, s, body.Password), nil }) {
		return
	}
	if s.NodeID == "" {
		s.NodeID = newNodeID()
	}
	if err := h.store.SaveMQTTSettings(s); err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	out := map[string]any{}
	if err := h.ha.Apply(h.haConfig(s)); err != nil {
		log.Printf("homeassistant: %v", err)
		out["warning"] = "mqtt-remove-failed"
	}
	out["settings"] = h.homeAssistantView(s)
	writeJSON(w, http.StatusOK, okEnvelope(out))
}

// mqttSettingsRefusal says why broker settings cannot be stored, with the code
// the card translates. The settings import applies the same checks.
func mqttSettingsRefusal(enabled bool, host string, port int, prefix string) (string, error) {
	switch {
	case host != "" && !mqttHostRe.MatchString(host), enabled && host == "":
		return "mqtt-host-invalid", errMQTTHost
	case port < 1 || port > 65535:
		return "mqtt-port-invalid", errMQTTPort
	case len(prefix) > 64 || !mqttPrefixRe.MatchString(prefix):
		return "mqtt-prefix-invalid", errMQTTPrefix
	}
	return "", nil
}

// sealBrokerPassword stores password in s, which prev held before the change.
// An empty one keeps the stored password while host, port and user stay the
// same, since sent to another broker or as another user it would reach
// whoever runs that one. An empty user name clears it.
func (h *Handler) sealBrokerPassword(prev store.MQTTSettings, s *store.MQTTSettings, password string) error {
	switch {
	case s.Username == "":
		s.PasswordEnc = nil
	case password == "" && (s.Host != prev.Host || s.Port != prev.Port || s.Username != prev.Username):
		s.PasswordEnc = nil
	case password != "":
		sealed, err := secret.Encrypt(h.cfg.AppKey, []byte(password))
		if err != nil {
			return err
		}
		s.PasswordEnc = sealed
	}
	return nil
}

// brokerLosesTLS reports whether next would send the stored password to the
// broker in the clear, which prev did not.
func brokerLosesTLS(prev, next store.MQTTSettings, typed string) bool {
	return prev.TLS && !next.TLS && typed == "" && len(next.PasswordEnc) > 0
}

// newNodeID names this instance in the topics: short, and random so two
// instances on one broker never meet.
func newNodeID() string {
	buf := make([]byte, 4)
	if _, err := rand.Read(buf); err != nil {
		panic(fmt.Sprintf("newNodeID: %v", err))
	}
	return hex.EncodeToString(buf)
}
