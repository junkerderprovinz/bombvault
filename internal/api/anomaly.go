package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"maps"
	"slices"
	"strings"

	"github.com/junkerderprovinz/bombvault/internal/store"
)

// The service API of anomaly detection. It serves the findings and the items
// behind them, and it is where a user closes an episode. The backend sends
// numbers and ids; the sentence a reader sees is built in the frontend.

// anomalyActionLimit caps one bulk action, so a filter that matched everything
// cannot turn into an unbounded transaction.
const anomalyActionLimit = 500

// newDataCeilingFactor is the headroom an accepted amount of new data keeps, so
// a series that repeats it at roughly the same size stays quiet.
const newDataCeilingFactor = 1.25

var (
	errNotAnAnomalyItem     = errors.New("not a backed-up item")
	errUnknownSensitivity   = errors.New("unknown sensitivity preset")
	errUnknownNotifyMin     = errors.New("unknown notification minimum")
	errUnknownAnomalyScope  = errors.New("unknown scope kind")
	errUnknownAnomalyFamily = errors.New("unknown expectation family")
)

// AnomalyView is one finding with everything the page needs to write a sentence
// about it.
type AnomalyView struct {
	ID         string `json:"id"`
	Detector   string `json:"detector"`
	Metric     string `json:"metric"`
	Severity   string `json:"severity"`
	State      string `json:"state"`
	ScopeKind  string `json:"scopeKind"`
	ScopeID    string `json:"scopeId"`
	TargetID   string `json:"targetId"`
	Domain     string `json:"domain"`
	Name       string `json:"name"`
	Part       string `json:"part"`
	TargetName string `json:"targetName"`
	RunID      string `json:"runId"`
	LastRunID  string `json:"lastRunId"`
	LastRunAt  int64  `json:"lastRunAt"`
	// FirstRunAt is when the backup the finding began on started. FirstSeenAt
	// is when BombVault noticed, which for a history read back after an
	// upgrade can be days later.
	FirstRunAt int64 `json:"firstRunAt,omitempty"`
	// LastGood is the backup to restore from after a loss of data, absent on
	// every finding that is not about one.
	LastGood *RestorePointRef `json:"lastGood,omitempty"`
	// FlaggedSnapshots are the backups a data-loss finding was raised and last
	// seen on, the ones a restore should not pick.
	FlaggedSnapshots []string `json:"flaggedSnapshots,omitempty"`

	Observed  float64 `json:"observed"`
	Expected  float64 `json:"expected"`
	Threshold float64 `json:"threshold"`

	Samples     int            `json:"samples"`
	Sensitivity string         `json:"sensitivity"`
	Details     map[string]any `json:"details"`
	Occurrences int            `json:"occurrences"`

	FirstSeenAt int64 `json:"firstSeenAt"`
	LastSeenAt  int64 `json:"lastSeenAt"`
	RecoveredAt int64 `json:"recoveredAt"`
	ResolvedAt  int64 `json:"resolvedAt"`
	AckedAt     int64 `json:"ackedAt"`
	ClearedAt   int64 `json:"clearedAt"`

	AckNote       string `json:"ackNote"`
	NotifiedAt    int64  `json:"notifiedAt"`
	Expectable    bool   `json:"expectable"`
	RetentionHeld bool   `json:"retentionHeld"`
	StillPresent  bool   `json:"stillPresent"`
}

// RestorePointRef names one backup precisely enough to restore it.
type RestorePointRef struct {
	RunID      string `json:"runId"`
	SnapshotID string `json:"snapshotId"`
	At         int64  `json:"at"`
}

// backupTakenAt is the time a run's backup goes by: the one its restore point
// carries, close to the snapshot time the backup list shows. The run's start
// comes before the container is stopped and its dump written.
func backupTakenAt(startedAt, finishedAt int64) int64 {
	if finishedAt > 0 {
		return finishedAt
	}
	return startedAt
}

// AnomalyPage is one page of findings and the cursor that continues it.
type AnomalyPage struct {
	Anomalies  []AnomalyView `json:"anomalies"`
	NextCursor string        `json:"nextCursor"`
}

// AnomalyOpenCounts is how many findings of each severity are open.
type AnomalyOpenCounts struct {
	Critical int `json:"critical"`
	Warning  int `json:"warning"`
	Info     int `json:"info"`
}

// AnomalyBackfillSummary is how far the one-off read of the repositories' own
// history has come.
type AnomalyBackfillSummary struct {
	Slots          int `json:"slots"`
	Done           int `json:"done"`
	Failed         int `json:"failed"`
	Filled         int `json:"filled"`
	WithoutSummary int `json:"withoutSummary"`
}

// AnomalySummary is the small figure set the sidebar, the dashboard card and
// the settings page poll. It is served from memory.
type AnomalySummary struct {
	Enabled           bool                   `json:"enabled"`
	Ready             bool                   `json:"ready"`
	Generation        int64                  `json:"generation"`
	Open              AnomalyOpenCounts      `json:"open"`
	RecoveredCritical int                    `json:"recoveredCritical"`
	LearningItems     int                    `json:"learningItems"`
	RetentionHeld     int                    `json:"retentionHeld"`
	EvalErrors        int                    `json:"evalErrors"`
	NotifyMuted       bool                   `json:"notifyMuted"`
	Backfill          AnomalyBackfillSummary `json:"backfill"`
	UnmeasuredVolumes []string               `json:"unmeasuredVolumes"`
}

// AnomalyLearning is how much history each family of rules has behind it.
type AnomalyLearning struct {
	Samples  int  `json:"samples"`
	Needed   int  `json:"needed"`
	NewData  int  `json:"newData"`
	Source   int  `json:"source"`
	Duration int  `json:"duration"`
	NoData   bool `json:"noData"`
}

// AnomalyTypical are an item's usual figures, null per field while the rule
// behind it is still learning.
type AnomalyTypical struct {
	SourceBytes  *int64 `json:"sourceBytes"`
	NewDataBytes *int64 `json:"newDataBytes"`
	ResticMS     *int64 `json:"resticMs"`
}

// AnomalySeriesLearning is the learning state of a series that has one set of
// rules rather than all of them.
type AnomalySeriesLearning struct {
	Samples int `json:"samples"`
	Needed  int `json:"needed"`
}

// AnomalySeriesTypical are the usual figures of such a series.
type AnomalySeriesTypical struct {
	SourceBytes *int64 `json:"sourceBytes"`
	ResticMS    *int64 `json:"resticMs"`
}

// AnomalySeriesInfo is a series that belongs to an item without being its own
// item: the database dumps of a container, or one dataset of a ZFS tree.
type AnomalySeriesInfo struct {
	Part          string                `json:"part"`
	Learning      AnomalySeriesLearning `json:"learning"`
	Typical       AnomalySeriesTypical  `json:"typical"`
	Open          AnomalyOpenCounts     `json:"open"`
	RetentionHeld bool                  `json:"retentionHeld"`
}

// AnomalyExpectationView is one thing a user declared normal for a series.
type AnomalyExpectationView struct {
	Family    string  `json:"family"`
	ScopeKind string  `json:"scopeKind"`
	Part      string  `json:"part"`
	SinceAt   int64   `json:"sinceAt"`
	Ceiling   float64 `json:"ceiling"`
	UpdatedAt int64   `json:"updatedAt"`
}

// AnomalyPrefsPatch is a change to one item's preferences. A field the caller
// did not send keeps its stored value; an empty one follows the global setting.
type AnomalyPrefsPatch struct {
	Sensitivity *string `json:"sensitivity"`
	NotifyMin   *string `json:"notifyMin"`
}

func (p AnomalyPrefsPatch) applyTo(stored store.ItemPrefs) store.ItemPrefs {
	if p.Sensitivity != nil {
		stored.Sensitivity = *p.Sensitivity
	}
	if p.NotifyMin != nil {
		stored.NotifyMin = *p.NotifyMin
	}
	return stored
}

// AnomalyItem is one backed-up item on the Items tab: what it usually does,
// what it has learned, and the settings it follows.
type AnomalyItem struct {
	TargetID           string                   `json:"targetId"`
	Domain             string                   `json:"domain"`
	Name               string                   `json:"name"`
	Scheduled          bool                     `json:"scheduled"`
	Sensitivity        string                   `json:"sensitivity"`
	Effective          string                   `json:"effective"`
	NotifyMin          string                   `json:"notifyMin"`
	EffectiveNotifyMin string                   `json:"effectiveNotifyMin"`
	Learning           AnomalyLearning          `json:"learning"`
	Typical            AnomalyTypical           `json:"typical"`
	Dump               *AnomalySeriesInfo       `json:"dump"`
	Datasets           []AnomalySeriesInfo      `json:"datasets"`
	Open               AnomalyOpenCounts        `json:"open"`
	RetentionHeld      bool                     `json:"retentionHeld"`
	SelectionSince     int64                    `json:"selectionSince"`
	Expectations       []AnomalyExpectationView `json:"expectations"`
}

// anomalyFamilies maps a metric to the expectation a user can record about it.
// A metric that is not in here cannot be marked as expected; new_data_full is,
// with no expectation to write, because a first full upload is information and
// happens once.
var anomalyFamilies = map[string]string{
	metricNewData:            familyNewData,
	metricNewDataRewrite:     familyNewData,
	metricNewDataFull:        "",
	metricSourceBytesShrink:  familySourceBytesDown,
	metricSourceBytesGrowth:  familySourceBytesUp,
	metricSourceFilesShrink:  familySourceFilesDown,
	metricDumpBytesShrink:    familyDumpBytesDown,
	metricDumpBytesGrowth:    familyDumpBytesUp,
	metricDurationSlower:     familyDuration,
	metricDumpDurationSlower: familyDumpDuration,
}

// holdingMetrics are the critical findings that pause deleting old backups of
// their series: the three ways a source can lose data, the run that rewrote
// most of it, and a database file that is backed up broken.
var holdingMetrics = []string{
	metricSourceBytesShrink, metricSourceFilesShrink, metricDumpBytesShrink, metricNewDataRewrite,
	metricSQLiteDamaged,
}

// ListAnomalies serves one page of findings, each with the name and the flags
// the page needs next to the row's own figures.
func (s *Service) ListAnomalies(ctx context.Context, f store.AnomalyFilter) (AnomalyPage, error) {
	rows, cursor, err := s.store.ListAnomalies(f)
	if err != nil {
		return AnomalyPage{}, err
	}
	settings, err := s.store.GetSettings()
	if err != nil {
		return AnomalyPage{}, err
	}
	items, err := s.readAnomalyItems(settings)
	if err != nil {
		return AnomalyPage{}, err
	}
	points, err := s.lastGoodPoints(rows)
	if err != nil {
		return AnomalyPage{}, err
	}
	starts, err := s.firstRunStarts(rows)
	if err != nil {
		return AnomalyPage{}, err
	}
	page := AnomalyPage{Anomalies: make([]AnomalyView, 0, len(rows)), NextCursor: cursor}
	targets := s.offsiteTargetNames(rows)
	for _, row := range rows {
		page.Anomalies = append(page.Anomalies, anomalyViewOf(row, items, targets, points, starts, settings))
	}
	return page, ctx.Err()
}

// lastGoodPoints resolves the runs a data-loss finding points at, the good one
// before it and the ones it was seen on, so a row carries the snapshots a
// restore needs and not only run ids.
func (s *Service) lastGoodPoints(rows []store.Anomaly) (map[string]store.RestorePoint, error) {
	var ids []string
	datasets := map[string][]string{}
	for _, row := range rows {
		if row.LastGoodRunID == "" {
			continue
		}
		for _, id := range []string{row.LastGoodRunID, row.RunID, row.LastRunID} {
			switch {
			case id == "":
			case row.ScopeKind == anomalyScopeZFSDS:
				if !slices.Contains(datasets[row.ScopeID], id) {
					datasets[row.ScopeID] = append(datasets[row.ScopeID], id)
				}
			case !slices.Contains(ids, id):
				ids = append(ids, id)
			}
		}
	}
	out := map[string]store.RestorePoint{}
	if len(ids) > 0 {
		points, err := s.store.RestorePoints(ids)
		if err != nil {
			return nil, err
		}
		maps.Copy(out, points)
	}
	for dataset, runIDs := range datasets {
		points, err := s.store.DatasetRestorePoints(dataset, runIDs)
		if err != nil {
			return nil, err
		}
		for runID, p := range points {
			out[restorePointKey(anomalyScopeZFSDS, dataset, runID)] = p
		}
	}
	return out, nil
}

// firstRunStarts looks up when the backup each row began on started.
func (s *Service) firstRunStarts(rows []store.Anomaly) (map[string]int64, error) {
	var ids []string
	for _, row := range rows {
		if row.RunID != "" && !slices.Contains(ids, row.RunID) {
			ids = append(ids, row.RunID)
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}
	return s.store.RunStarts(ids)
}

// restorePointKey is where lastGoodPoints files the backup one run left for a
// finding's series. Each dataset of a ZFS run wrote a snapshot of its own,
// and the run row carries only the root's.
func restorePointKey(scopeKind, scopeID, runID string) string {
	if scopeKind == anomalyScopeZFSDS {
		return scopeID + "@" + runID
	}
	return runID
}

// GetAnomaly serves one finding by id.
func (s *Service) GetAnomaly(ctx context.Context, id string) (AnomalyView, bool, error) {
	row, found, err := s.store.GetAnomaly(id)
	if err != nil || !found {
		return AnomalyView{}, found, err
	}
	settings, err := s.store.GetSettings()
	if err != nil {
		return AnomalyView{}, false, err
	}
	items, err := s.readAnomalyItems(settings)
	if err != nil {
		return AnomalyView{}, false, err
	}
	points, err := s.lastGoodPoints([]store.Anomaly{row})
	if err != nil {
		return AnomalyView{}, false, err
	}
	starts, err := s.firstRunStarts([]store.Anomaly{row})
	if err != nil {
		return AnomalyView{}, false, err
	}
	targets := s.offsiteTargetNames([]store.Anomaly{row})
	return anomalyViewOf(row, items, targets, points, starts, settings), true, ctx.Err()
}

// offsiteTargetNames resolves the named off-site targets the given drill rows
// point at, so a failing copy can be named rather than numbered.
func (s *Service) offsiteTargetNames(rows []store.Anomaly) map[string]string {
	if !slices.ContainsFunc(rows, func(a store.Anomaly) bool { return offsiteTargetOf(a) != "" }) {
		return nil
	}
	targets, err := s.store.ListOffsiteTargets()
	if err != nil {
		log.Printf("anomaly: list off-site targets: %v", err)
		return nil
	}
	out := make(map[string]string, len(targets))
	for _, t := range targets {
		out[t.ID] = scrubRepoLocation(t.Name)
	}
	return out
}

// AcknowledgeAnomalies settles the episodes the user has seen and reports how
// many of them were keeping old backups. Settled on a paired phone those
// backups stay kept, otherwise the hold ends.
func (s *Service) AcknowledgeAnomalies(ctx context.Context, ids []string, note string) (changed, skipped, held int, err error) {
	return s.closeAnomalyEpisodes(ctx, ids, note, false)
}

// MarkAnomaliesExpected settles the episodes like AcknowledgeAnomalies and
// records the new level or amount as normal, so the same condition is not
// reported again.
func (s *Service) MarkAnomaliesExpected(ctx context.Context, ids []string, note string) (changed, skipped, held int, err error) {
	return s.closeAnomalyEpisodes(ctx, ids, note, true)
}

func (s *Service) closeAnomalyEpisodes(ctx context.Context, ids []string, note string, expected bool) (int, int, int, error) {
	settings, err := s.store.GetSettings()
	if err != nil {
		return 0, 0, 0, err
	}
	wanted := dedupedIDs(ids)
	skipped := 0
	if len(wanted) > anomalyActionLimit {
		skipped = len(wanted) - anomalyActionLimit
		wanted = wanted[:anomalyActionLimit]
	}

	var closable []store.Anomaly
	for _, id := range wanted {
		row, found, gErr := s.store.GetAnomaly(id)
		switch {
		case gErr != nil:
			return 0, 0, 0, gErr
		case !found || row.State != "open":
			skipped++
		case expected && !anomalyExpectable(row.Metric):
			skipped++
		default:
			closable = append(closable, row)
		}
	}
	if len(closable) == 0 {
		return 0, skipped, 0, ctx.Err()
	}

	release := s.anomalies.lockScopes(anomalyScopesOf(closable))
	defer release()

	// Marked before the close, so a failure in between leaves an open finding
	// with the mark, which holds as it did.
	if pairedContext(ctx) {
		if err := s.store.KeepAnomalyHolds(anomalyIDsOf(closable)); err != nil {
			return 0, 0, 0, err
		}
	}
	now := s.anomalies.nowUnix()
	closeRows := s.store.AcknowledgeAnomalies
	state := "acknowledged"
	if expected {
		closeRows, state = s.store.MarkAnomaliesExpected, "expected"
	}
	closed, cErr := closeRows(anomalyIDsOf(closable), note, now)
	if cErr != nil {
		return 0, 0, 0, cErr
	}
	if expected {
		for _, row := range closed {
			if wErr := s.writeAnomalyExpectation(row, now); wErr != nil {
				return 0, 0, 0, wErr
			}
		}
	}
	log.Printf("anomaly: %d finding(s) %s from the UI: %v", len(closed), state, anomalyIDsOf(closed))

	s.anomalies.markScopesDirty(anomalyScopesOf(closed))
	s.anomalies.refresh()
	return len(closed), skipped + len(closable) - len(closed), heldAmong(closable, closed, settings), ctx.Err()
}

// ReleaseAnomalyHolds ends the holds settled findings kept and returns how many
// it ended.
func (s *Service) ReleaseAnomalyHolds(ctx context.Context, ids []string) (int, error) {
	released, err := s.store.ReleaseAnomalyHolds(dedupedIDs(ids))
	if err != nil {
		return 0, err
	}
	if len(released) > 0 {
		log.Printf("anomaly: the hold of %d settled finding(s) ended from the UI: %v", len(released), anomalyIDsOf(released))
		s.anomalies.markScopesDirty(anomalyScopesOf(released))
		s.anomalies.refresh()
	}
	return len(released), ctx.Err()
}

// heldAmong counts the closed episodes that were pausing retention.
func heldAmong(before, closed []store.Anomaly, settings store.Settings) int {
	n := 0
	for _, row := range before {
		if anomalyHolds(row, settings) && slices.ContainsFunc(closed, func(c store.Anomaly) bool { return c.ID == row.ID }) {
			n++
		}
	}
	return n
}

// writeAnomalyExpectation records what the user just declared normal: a ceiling
// for an amount of new data, and for every other rule the run from which the
// new level counts.
func (s *Service) writeAnomalyExpectation(row store.Anomaly, now int64) error {
	family := anomalyFamilies[row.Metric]
	if family == "" {
		return nil
	}
	e := store.AnomalyExpectation{
		ScopeKind: row.ScopeKind, ScopeID: row.ScopeID, TargetID: row.TargetID,
		Family: family, AnomalyID: row.ID, UpdatedAt: now,
	}
	if family == familyNewData {
		e.Ceiling = newDataCeilingFactor * row.Observed
	} else {
		e.SinceAt = row.LastRunAt
	}
	return s.store.UpsertAnomalyExpectation(e)
}

// AnomalySummary serves the figures the SPA polls, from memory.
func (s *Service) AnomalySummary(context.Context) AnomalySummary {
	return s.anomalies.summary()
}

// AnomalyItems lists the items detection watches: the scheduled ones and those
// with a backup of their own in the last ninety days.
func (s *Service) AnomalyItems(context.Context) ([]AnomalyItem, error) {
	return s.anomalies.itemViews(), nil
}

// SetItemAnomalyPrefs stores one item's overrides. A field the caller left out
// keeps what is stored, an empty one follows the global setting again.
func (s *Service) SetItemAnomalyPrefs(ctx context.Context, targetID string, patch AnomalyPrefsPatch) error {
	items, err := s.anomalyItemRefs()
	if err != nil {
		return err
	}
	if _, known := items[targetID]; !known {
		return fmt.Errorf("%s: %w", targetID, errNotAnAnomalyItem)
	}
	if patch.Sensitivity != nil && *patch.Sensitivity != "" &&
		!slices.Contains(anomalyPresets, Sensitivity(*patch.Sensitivity)) {
		return fmt.Errorf("%s: %w", *patch.Sensitivity, errUnknownSensitivity)
	}
	if patch.NotifyMin != nil && *patch.NotifyMin != "" && !slices.Contains(anomalyNotifyLevels, *patch.NotifyMin) {
		return fmt.Errorf("%s: %w", *patch.NotifyMin, errUnknownNotifyMin)
	}

	scopes := []anomalyScope{
		{Kind: anomalyScopeItem, ID: targetID},
		{Kind: anomalyScopeDump, ID: targetID},
	}
	// Reading, merging and writing under the item's own lock, because the page
	// saves the two controls separately and the second save would otherwise
	// carry a value from before the first one.
	release := s.anomalies.lockScopes(scopes)
	stored, err := s.store.ListItemPrefs()
	if err != nil {
		release()
		return err
	}
	if err := s.store.SetItemPrefs(targetID, patch.applyTo(stored[targetID])); err != nil {
		release()
		return err
	}
	release()

	s.anomalies.markScopesDirty(scopes)
	s.anomalies.refresh()
	return ctx.Err()
}

// ForgetAnomalyExpectation drops one expectation, so its rule watches the
// series again from the next pass on.
func (s *Service) ForgetAnomalyExpectation(ctx context.Context, targetID, scopeKind, part, family string) error {
	if !anomalyFamilyKnown(family) {
		return fmt.Errorf("%s: %w", family, errUnknownAnomalyFamily)
	}
	items, err := s.anomalyItemRefs()
	if err != nil {
		return err
	}
	if _, known := items[targetID]; !known {
		return fmt.Errorf("%s: %w", targetID, errNotAnAnomalyItem)
	}

	scopeID := targetID
	switch scopeKind {
	case anomalyScopeItem, anomalyScopeDump:
	case anomalyScopeZFSDS:
		scopeID = part
	default:
		return fmt.Errorf("%s: %w", scopeKind, errUnknownAnomalyScope)
	}

	scope := anomalyScope{Kind: scopeKind, ID: scopeID}
	release := s.anomalies.lockScopes([]anomalyScope{scope})
	dErr := s.store.DeleteAnomalyExpectation(scopeKind, scopeID, family)
	release()
	if dErr != nil {
		return dErr
	}

	s.anomalies.markScopesDirty([]anomalyScope{scope})
	s.anomalies.refresh()
	return ctx.Err()
}

// StartAnomalyEngine runs the worker that evaluates the history after every
// backup, until ctx is cancelled.
func (s *Service) StartAnomalyEngine(ctx context.Context) {
	s.anomalies.Start(ctx)
}

func anomalyViewOf(row store.Anomaly, items map[string]anomalyItemRef, targets map[string]string,
	points map[string]store.RestorePoint, starts map[string]int64, settings store.Settings) AnomalyView {
	view := AnomalyView{
		ID: row.ID, Detector: row.Detector, Metric: row.Metric,
		Severity: row.Severity, State: row.State,
		ScopeKind: row.ScopeKind, ScopeID: row.ScopeID, TargetID: row.TargetID, Domain: row.Domain,
		Name:  items[row.TargetID].Name,
		RunID: row.RunID, LastRunID: row.LastRunID, LastRunAt: row.LastRunAt, FirstRunAt: starts[row.RunID],
		Observed: row.Observed, Expected: row.Expected, Threshold: row.Threshold,
		Samples: row.Samples, Sensitivity: row.Sensitivity,
		Details: anomalyDetails(row.Details), Occurrences: row.Occurrences,
		FirstSeenAt: row.FirstSeenAt, LastSeenAt: row.LastSeenAt,
		RecoveredAt: row.RecoveredAt, ResolvedAt: row.ResolvedAt,
		AckedAt: row.AckedAt, ClearedAt: row.ClearedAt,
		AckNote: scrubRepoLocation(row.AckNote), NotifiedAt: row.NotifiedAt,
		Expectable:    anomalyExpectable(row.Metric),
		RetentionHeld: anomalyHolds(row, settings),
		StillPresent:  row.ClearedAt == 0 && (row.State == "acknowledged" || row.State == "expected"),
	}
	if row.ScopeKind == anomalyScopeZFSDS {
		view.Part = row.ScopeID
	}
	if p, found := points[restorePointKey(row.ScopeKind, row.ScopeID, row.LastGoodRunID)]; found {
		view.LastGood = &RestorePointRef{RunID: p.RunID, SnapshotID: p.SnapshotID, At: p.At}
		for _, id := range []string{row.RunID, row.LastRunID} {
			if f, ok := points[restorePointKey(row.ScopeKind, row.ScopeID, id)]; ok && !slices.Contains(view.FlaggedSnapshots, f.SnapshotID) {
				view.FlaggedSnapshots = append(view.FlaggedSnapshots, f.SnapshotID)
			}
		}
	}
	view.TargetName = targets[offsiteTargetOf(row)]
	return view
}

// offsiteTargetOf reads the named off-site target out of a drill scope's id.
func offsiteTargetOf(row store.Anomaly) string {
	if row.ScopeKind != anomalyScopeDomain {
		return ""
	}
	_, id, _ := strings.Cut(row.ScopeID, ":offsite:")
	return id
}

// anomalyHolds is the one predicate behind a retention hold, a held badge and
// the count in the summary, so they can never disagree. A finding pauses
// nothing while either switch is off, so the flag must not promise a hold the
// retention pass does not apply.
func anomalyHolds(row store.Anomaly, settings store.Settings) bool {
	return settings.AnomalyEnabled && settings.AnomalyRetentionHold &&
		(row.State == "open" || row.HoldKept) && row.Severity == "critical" &&
		row.RecoveredAt == 0 && slices.Contains(holdingMetrics, row.Metric)
}

func anomalyExpectable(metric string) bool {
	_, ok := anomalyFamilies[metric]
	return ok
}

// anomalyFamilyKnown reports whether a rule writes expectations under this
// name. A stale page that sends another one would delete nothing and be told
// the expectation is gone.
func anomalyFamilyKnown(family string) bool {
	for _, known := range anomalyFamilies {
		if known != "" && known == family {
			return true
		}
	}
	return false
}

func anomalyDetails(raw string) map[string]any {
	var out map[string]any
	if raw != "" {
		_ = json.Unmarshal([]byte(raw), &out)
	}
	if out == nil {
		return map[string]any{}
	}
	return out
}

func anomalyIDsOf(rows []store.Anomaly) []string {
	out := make([]string, len(rows))
	for i, row := range rows {
		out[i] = row.ID
	}
	return out
}

func anomalyScopesOf(rows []store.Anomaly) []anomalyScope {
	var out []anomalyScope
	for _, row := range rows {
		sc := anomalyScope{Kind: row.ScopeKind, ID: row.ScopeID}
		if !slices.Contains(out, sc) {
			out = append(out, sc)
		}
	}
	return out
}

func dedupedIDs(ids []string) []string {
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if id != "" && !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	return out
}
