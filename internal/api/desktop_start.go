package api

import (
	"errors"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"

	"github.com/junkerderprovinz/bombvault/internal/paths"
	"github.com/junkerderprovinz/bombvault/internal/platform"
)

// desktopStartFile, in the data folder, marks the desktop app's first start
// as behind this computer.
const desktopStartFile = "desktop-start-done"

func (s *Service) onDesktop() bool {
	return s.platformFn().Kind() == platform.KindDesktop
}

// ensureFilesTarget creates the folder a files restore writes into. A server's
// lies on a share, where the operator's non-root SMB user has to read what root
// restored, while a desktop's can be a private folder and keeps its mode.
func (s *Service) ensureFilesTarget(dir string) error {
	if s.onDesktop() {
		return paths.EnsureDir(dir)
	}
	return paths.EnsureDirReadable(dir)
}

// handleDesktopStart says whether the desktop app's first start, set up or
// skipped, is behind this computer. A server has none.
// GET /api/desktop/start
func (h *Handler) handleDesktopStart(w http.ResponseWriter, _ *http.Request) {
	done := true
	if h.svc.onDesktop() {
		_, err := os.Stat(filepath.Join(h.cfg.DataDir, desktopStartFile))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			writeJSON(w, http.StatusOK, failEnvelope(err))
			return
		}
		done = err == nil
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "done": done})
}

// handleFinishDesktopStart puts the first start behind this computer.
// POST /api/desktop/start
func (h *Handler) handleFinishDesktopStart(w http.ResponseWriter, _ *http.Request) {
	if err := os.WriteFile(filepath.Join(h.cfg.DataDir, desktopStartFile), nil, 0o600); err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(nil))
}
