package api

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/hostfs"
	"github.com/junkerderprovinz/bombvault/internal/paths"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

const (
	copiesTick  = time.Minute
	copiesRetry = time.Hour
	// copyNameLayout is the name of a copy, with the time it was made in UTC.
	copyNameLayout = "bombvault-auto-20060102-150405.json"
	copyTimeLayout = "15:04"

	maxCopyDays = 365
	maxCopies   = 1000
)

var errCopiesFolder = errors.New("the folder for the automatic backups has to be one BombVault can write to")

// copiesRun is what the automatic copies of the settings remember between two
// looks.
type copiesRun struct {
	mu sync.Mutex
	// checked is when a due look last found nothing new to copy.
	checked time.Time
	// failed is why the last copy under plan could not be written. The next try
	// comes at retryAt.
	plan    store.CopyPlan
	failed  string
	retryAt time.Time
}

// keptCopy is a copy this install wrote that is still in the folder.
type keptCopy struct {
	store.SettingsCopy
	made time.Time
}

// StartSettingsCopies writes the automatic copies of the settings until ctx
// ends.
func (h *Handler) StartSettingsCopies(ctx context.Context) {
	go func() {
		t := time.NewTicker(copiesTick)
		defer t.Stop()
		for {
			h.copySettingsIfDue(time.Now())
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
		}
	}()
}

func (h *Handler) copySettingsIfDue(now time.Time) {
	s, err := h.store.GetSettings()
	if err != nil {
		log.Printf("settings copies: read settings: %v", err)
		return
	}
	if !s.Copies.On {
		return
	}
	run := &h.copies
	run.mu.Lock()
	defer run.mu.Unlock()
	if run.plan == s.Copies && now.Before(run.retryAt) {
		return
	}
	if err := h.copySettings(s, now); err != nil {
		log.Printf("settings copies: %v", err)
		run.plan, run.failed, run.retryAt = s.Copies, scrubError(err), now.Add(copiesRetry)
		return
	}
	run.failed, run.retryAt = "", time.Time{}
}

// copySettings writes a copy when one is due and the setup differs from the
// newest one. The caller holds the lock of h.copies.
func (h *Handler) copySettings(s store.Settings, now time.Time) error {
	dir, kept, err := h.keptCopies(s.Copies.Folder)
	if err != nil {
		return err
	}
	if len(kept) > 0 && now.Before(nextCopy(s.Copies, lastLook(kept, h.copies.checked, now), now.Location())) {
		return nil
	}

	locks, err := h.svc.exportLocks()
	if err != nil {
		return err
	}
	exp, err := h.buildExport(s, len(locks) > 0 && s.ExportCredentials)
	if err != nil {
		return err
	}
	sum, err := h.exportPrint(exp, locks)
	if err != nil {
		return err
	}
	if len(kept) > 0 && kept[0].Print == sum {
		h.copies.checked = now
		h.dropCopies(dir, kept, s.Copies.Keep)
		return nil
	}

	var seal func([]byte) ([]byte, error)
	if len(locks) > 0 {
		seal = func(body []byte) ([]byte, error) { return lockSettingsWith(body, locks) }
	}
	body, err := exportFile(exp, seal)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	name, err := freeCopyName(dir, now)
	if err != nil {
		return err
	}
	// Listed first, so a copy cut short is still one to clean up.
	if err := h.store.AddSettingsCopy(store.SettingsCopy{Name: name, Print: sum}); err != nil {
		return err
	}
	if _, err := publishExport(filepath.Join(dir, name), nil, func(w io.Writer) error {
		_, err := w.Write(body)
		return err
	}); err != nil {
		return err
	}
	h.dropCopies(dir, kept, s.Copies.Keep-1)
	return nil
}

// freeCopyName is the name of a copy made at now, or at the next second no
// file in dir has.
func freeCopyName(dir string, now time.Time) (string, error) {
	for at := now.UTC(); ; at = at.Add(time.Second) {
		name := at.Format(copyNameLayout)
		_, err := os.Lstat(filepath.Join(dir, name))
		if errors.Is(err, fs.ErrNotExist) {
			return name, nil
		}
		if err != nil {
			return "", err
		}
	}
}

// lastLook is when a copy was last made or found unchanged. A copy dated after
// now comes from a clock that was wrong.
func lastLook(kept []keptCopy, checked, now time.Time) time.Time {
	last := checked
	for _, c := range kept {
		if c.made.After(last) && !c.made.After(now) {
			last = c.made
		}
	}
	return last
}

// nextCopy is when the copy after one at last is due.
func nextCopy(p store.CopyPlan, last time.Time, loc *time.Location) time.Time {
	at, _ := time.Parse(copyTimeLayout, p.At)
	y, m, d := last.In(loc).Date()
	return time.Date(y, m, d+p.EveryDays, at.Hour(), at.Minute(), 0, 0, loc)
}

// exportPrint is the same for two exports that differ only in when and by which
// version they were written. It is keyed, since exp can carry passwords.
func (h *Handler) exportPrint(exp settingsExport, locks []exportLock) (string, error) {
	exp.ExportedAt, exp.AppVersion = "", ""
	mac := hmac.New(sha256.New, []byte(h.cfg.AppKey))
	if err := json.NewEncoder(mac).Encode(exp); err != nil {
		return "", err
	}
	for _, l := range locks {
		_, _ = io.WriteString(mac, l.Recipient)
	}
	return hex.EncodeToString(mac.Sum(nil)), nil
}

// dropCopies deletes the oldest of kept until keep are left.
func (h *Handler) dropCopies(dir string, kept []keptCopy, keep int) {
	for _, c := range kept[min(keep, len(kept)):] {
		err := removeIfThere(filepath.Join(dir, c.Name))
		if err == nil {
			err = h.store.ForgetSettingsCopy(c.Name)
		}
		if err != nil {
			log.Printf("settings copies: delete an old copy: %v", err)
		}
	}
}

// keptCopies returns the path of the plan's folder and the own copies in it,
// newest first.
func (h *Handler) keptCopies(folder string) (string, []keptCopy, error) {
	dir, err := h.copiesFolder(folder)
	if err != nil {
		return "", nil, err
	}
	listed, err := h.store.SettingsCopies()
	if err != nil {
		return "", nil, err
	}
	var kept []keptCopy
	for _, c := range listed {
		if _, err := os.Lstat(filepath.Join(dir, c.Name)); errors.Is(err, fs.ErrNotExist) {
			continue
		} else if err != nil {
			return "", nil, err
		}
		made, err := time.Parse(copyNameLayout, c.Name)
		if err != nil {
			return "", nil, err
		}
		kept = append(kept, keptCopy{SettingsCopy: c, made: made})
	}
	return dir, kept, nil
}

func (h *Handler) defaultCopiesFolder() string {
	return filepath.Join(h.cfg.DataDir, "settings-copies")
}

func (h *Handler) copiesFolder(folder string) (string, error) {
	if folder == "" {
		return h.defaultCopiesFolder(), nil
	}
	p, err := paths.ResolveForWrite(h.cfg.HostMountRoot, folder)
	if err != nil {
		return "", err
	}
	if h.svc.inHostMemory(p) {
		return "", errRepoInHostMemory{}
	}
	return hostfs.Native(p), nil
}

// checkCopiesFolder refuses a folder no copy can be written to, and leaves
// nothing behind in it.
func (h *Handler) checkCopiesFolder(folder string) error {
	dir, err := h.copiesFolder(folder)
	if err == nil {
		err = tryWriting(dir)
	}
	if err != nil {
		return fmt.Errorf("%w: %w", errCopiesFolder, err)
	}
	return nil
}

// tryWriting creates dir and a file in it, and removes both again.
func tryWriting(dir string) error {
	var missing []string
	for d := dir; ; d = filepath.Dir(d) {
		if _, err := os.Lstat(d); !errors.Is(err, fs.ErrNotExist) || d == filepath.Dir(d) {
			break
		}
		missing = append(missing, d)
	}
	defer func() {
		for _, d := range missing {
			_ = os.Remove(d)
		}
	}()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".bombvault-*")
	if err != nil {
		return err
	}
	_ = f.Close()
	return os.Remove(f.Name())
}

// rejectInvalidCopyPlan guards the plan of the automatic copies on both write
// paths and names the setting it refuses. What is absent stays as stored.
func rejectInvalidCopyPlan(v settingsView) (key, msg string) {
	if n := v.CopiesEveryDays; n != nil && (*n < 1 || *n > maxCopyDays) {
		return "copiesEveryDays", fmt.Sprintf("automatic backups run every 1 to %d days", maxCopyDays)
	}
	if n := v.CopiesKeep; n != nil && (*n < 1 || *n > maxCopies) {
		return "copiesKeep", fmt.Sprintf("1 to %d automatic backups can be kept", maxCopies)
	}
	if v.CopiesAt != nil {
		if at, err := time.Parse(copyTimeLayout, *v.CopiesAt); err != nil || at.Format(copyTimeLayout) != *v.CopiesAt {
			return "copiesAt", "the time of the automatic backups is written as HH:MM"
		}
	}
	return "", ""
}

func applyCopyPlan(cur *store.Settings, v settingsView) {
	p := &cur.Copies
	if v.CopiesOn != nil {
		p.On = *v.CopiesOn
	}
	if v.CopiesEveryDays != nil {
		p.EveryDays = *v.CopiesEveryDays
	}
	if v.CopiesAt != nil {
		p.At = *v.CopiesAt
	}
	if v.CopiesKeep != nil {
		p.Keep = *v.CopiesKeep
	}
	if v.CopiesFolder != nil {
		p.Folder = strings.TrimSpace(*v.CopiesFolder)
	}
}

// handleSettingsCopies tells the settings page about the automatic copies: the
// files, newest first, the folder a blank setting stands for, and why the last
// one could not be written.
func (h *Handler) handleSettingsCopies(w http.ResponseWriter, _ *http.Request) {
	type file struct {
		Name string `json:"name"`
		Made string `json:"made"`
	}
	s, err := h.store.GetSettings()
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	run := &h.copies
	run.mu.Lock()
	failed := ""
	if run.plan == s.Copies {
		failed = run.failed
	}
	run.mu.Unlock()

	files := []file{}
	_, kept, err := h.keptCopies(s.Copies.Folder)
	if err != nil && s.Copies.On && failed == "" {
		failed = scrubError(err)
	}
	for _, c := range kept {
		files = append(files, file{Name: c.Name, Made: c.made.Format(time.RFC3339)})
	}
	out := map[string]any{"folder": h.defaultCopiesFolder(), "files": files}
	if failed != "" {
		out["failed"] = failed
	}
	writeJSON(w, http.StatusOK, okEnvelope(out))
}
