package rescue

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/diskimage"
	"github.com/junkerderprovinz/bombvault/internal/diskimage/linuxdisk"
	"github.com/junkerderprovinz/bombvault/internal/rescuemedia"
)

// Power switches the computer off or starts it again.
type Power func(ctx context.Context, reboot bool) error

// Handler serves the routes of the rescue screens and hands everything else
// to next, the instance the stick runs. lan is the PIN gate when the screens
// are served on the network, nil when they show on the stick's own screen.
func (s *Service) Handler(next http.Handler, lan *LAN, address string, power Power) http.Handler {
	mux := http.NewServeMux()
	// The screens ask for the status first, so the log tells when they came
	// up, which the boot test of the stick waits for.
	var up sync.Once
	mux.HandleFunc("GET /api/rescue/status", func(w http.ResponseWriter, _ *http.Request) {
		up.Do(func() { log.Printf("rescue: the screens are up") })
		writeJSON(w, map[string]any{"ok": true, "version": s.Version, "lan": lan != nil})
	})
	mux.HandleFunc("GET /api/rescue/lan", func(w http.ResponseWriter, _ *http.Request) {
		if lan == nil {
			writeJSON(w, map[string]any{"ok": false})
			return
		}
		writeJSON(w, map[string]any{"ok": true, "address": address, "pin": lan.PIN()})
	})
	mux.HandleFunc("GET /api/rescue/network", func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Network(r.Context())
		answer(w, err, map[string]any{"network": v})
	})
	mux.HandleFunc("POST /api/rescue/wifi", func(w http.ResponseWriter, r *http.Request) {
		var body struct{ SSID, Password string }
		if !decode(w, r, &body) {
			return
		}
		v, err := s.JoinWifi(r.Context(), body.SSID, body.Password)
		answer(w, err, map[string]any{"network": v})
	})
	mux.HandleFunc("GET /api/rescue/disks", func(w http.ResponseWriter, r *http.Request) {
		disks, err := s.liveDisks(r.Context())
		views := make([]DiskView, 0, len(disks))
		for _, d := range disks {
			views = append(views, d.view)
		}
		answer(w, err, map[string]any{"disks": views})
	})
	mux.HandleFunc("POST /api/rescue/find", func(w http.ResponseWriter, r *http.Request) {
		var body map[string]string
		if !decode(w, r, &body) {
			return
		}
		way := body["way"]
		computers, err := s.Find(r.Context(), way, body)
		if err != nil {
			log.Printf("rescue: find by %s: %v", way, err)
			writeJSON(w, map[string]any{"ok": false, "reason": ReasonOf(err), "error": err.Error(), "computers": []FoundComputer{}})
			return
		}
		writeJSON(w, map[string]any{"ok": true, "computers": computers})
	})
	mux.HandleFunc("POST /api/rescue/open", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Computer, Code string
			Ask            bool
		}
		if !decode(w, r, &body) {
			return
		}
		c, release, err := s.Open(r.Context(), body.Computer, body.Code, body.Ask)
		if err != nil {
			log.Printf("rescue: open the deposit of %s: %v", body.Computer, err)
			writeJSON(w, map[string]any{"ok": false, "reason": ReasonOf(err), "error": err.Error(), "release": release})
			return
		}
		writeJSON(w, map[string]any{"ok": true, "release": release, "computer": c})
	})
	mux.HandleFunc("POST /api/disks/restore/plan", func(w http.ResponseWriter, r *http.Request) {
		var ask RestoreAsk
		if !decode(w, r, &ask) {
			return
		}
		p, err := s.Plan(r.Context(), ask)
		if err != nil {
			writeJSON(w, map[string]any{"ok": false, "reason": planReason(err), "error": err.Error()})
			return
		}
		writeJSON(w, map[string]any{"ok": true, "plan": p})
	})
	mux.HandleFunc("POST /api/disks/restore", func(w http.ResponseWriter, r *http.Request) {
		var ask RestoreAsk
		if !decode(w, r, &ask) {
			return
		}
		j, err := s.Start(r.Context(), ask)
		if err != nil {
			log.Printf("rescue: restore refused: %v", err)
			writeJSON(w, map[string]any{"ok": false, "reason": planReason(err), "error": err.Error()})
			return
		}
		writeJSON(w, map[string]any{"ok": true, "job": j})
	})
	mux.HandleFunc("GET /api/disks/restore/{id}", func(w http.ResponseWriter, r *http.Request) {
		j, ok := s.Job(r.PathValue("id"))
		if !ok {
			writeStatus(w, http.StatusNotFound, map[string]any{"ok": false, "error": "no such restore"})
			return
		}
		writeJSON(w, map[string]any{"ok": true, "job": j})
	})
	mux.HandleFunc("POST /api/disks/clone/plan", func(w http.ResponseWriter, r *http.Request) {
		var ask CloneAsk
		if !decode(w, r, &ask) {
			return
		}
		p, err := s.PlanClone(r.Context(), ask)
		if err != nil {
			writeJSON(w, map[string]any{"ok": false, "reason": planReason(err), "error": err.Error()})
			return
		}
		writeJSON(w, map[string]any{"ok": true, "plan": p})
	})
	mux.HandleFunc("POST /api/disks/clone", func(w http.ResponseWriter, r *http.Request) {
		var ask CloneAsk
		if !decode(w, r, &ask) {
			return
		}
		j, err := s.StartClone(r.Context(), ask)
		if err != nil {
			log.Printf("rescue: clone refused: %v", err)
			writeJSON(w, map[string]any{"ok": false, "reason": planReason(err), "error": err.Error()})
			return
		}
		writeJSON(w, map[string]any{"ok": true, "job": j})
	})
	mux.HandleFunc("GET /api/disks/clone/{id}", func(w http.ResponseWriter, r *http.Request) {
		j, ok := s.Job(r.PathValue("id"))
		if !ok {
			writeStatus(w, http.StatusNotFound, map[string]any{"ok": false, "error": "no such copy"})
			return
		}
		writeJSON(w, map[string]any{"ok": true, "job": j})
	})
	mux.HandleFunc("POST /api/disks/clone/{id}/cancel", func(w http.ResponseWriter, r *http.Request) {
		if !s.CancelJob(r.PathValue("id")) {
			writeStatus(w, http.StatusNotFound, map[string]any{"ok": false, "error": "no such copy"})
			return
		}
		writeJSON(w, map[string]any{"ok": true})
	})
	mux.HandleFunc("POST /api/rescue/backup", func(w http.ResponseWriter, r *http.Request) {
		var ask BackupAsk
		if !decode(w, r, &ask) {
			return
		}
		j, err := s.StartBackup(r.Context(), ask)
		if err != nil {
			log.Printf("rescue: backup refused: %v", err)
			writeJSON(w, map[string]any{"ok": false, "reason": planReason(err), "error": err.Error()})
			return
		}
		writeJSON(w, map[string]any{"ok": true, "job": j})
	})
	mux.HandleFunc("GET /api/rescue/keyboard", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, map[string]any{"ok": true, "layout": Keyboard(s.Root), "layouts": rescuemedia.Keyboards})
	})
	mux.HandleFunc("POST /api/rescue/keyboard", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Layout string `json:"layout"`
		}
		if !decode(w, r, &body) {
			return
		}
		if err := s.SetKeyboard(body.Layout); err != nil {
			writeJSON(w, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		writeJSON(w, map[string]any{"ok": true})
	})
	mux.HandleFunc("GET /api/disks/images/{id}/files", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		files, next, err := s.Files(r.Context(), r.PathValue("id"), q.Get("path"), q.Get("after"))
		if err != nil {
			writeJSON(w, map[string]any{"ok": false, "error": err.Error(), "files": []FileView{}})
			return
		}
		writeJSON(w, map[string]any{"ok": true, "files": files, "next": next})
	})
	mux.HandleFunc("POST /api/disks/images/{id}/extract", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Paths  []string `json:"paths"`
			Target string   `json:"target"`
		}
		if !decode(w, r, &body) {
			return
		}
		n, err := s.Extract(r.Context(), r.PathValue("id"), body.Paths, body.Target)
		if link, ok := errors.AsType[*LinkError](err); ok {
			writeJSON(w, map[string]any{"ok": false, "error": err.Error(), "code": "link-out-of-mount", "at": link.Folder})
			return
		}
		if err != nil {
			log.Printf("rescue: copying files out: %v", err)
			writeJSON(w, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		writeJSON(w, map[string]any{"ok": true, "count": n})
	})
	// A stick plugged in to copy files onto shows up in the folder browser.
	mux.HandleFunc("GET /api/browse", func(w http.ResponseWriter, r *http.Request) {
		if err := s.mountSticks(r.Context()); err != nil {
			log.Printf("rescue: mounting the sticks: %v", err)
		}
		next.ServeHTTP(w, r)
	})
	mux.HandleFunc("POST /api/rescue/power", func(w http.ResponseWriter, r *http.Request) {
		var body struct{ Reboot bool }
		if !decode(w, r, &body) {
			return
		}
		if s.running() {
			writeJSON(w, map[string]any{"ok": false, "error": ErrBusy.Error()})
			return
		}
		writeJSON(w, map[string]any{"ok": true})
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			if err := s.Close(ctx); err != nil {
				log.Printf("rescue: before switching off: %v", err)
			}
			if err := power(ctx, body.Reboot); err != nil {
				log.Printf("rescue: switch off: %v", err)
			}
		}()
	})
	mux.Handle("/", next)
	if lan != nil {
		return lan.Gate(mux)
	}
	return mux
}

// planReason is the code a refused plan or start answers with.
func planReason(err error) string {
	for _, c := range []struct {
		err  error
		code string
	}{
		{ErrNoImage, "image"}, {ErrNoDisk, "disk"}, {ErrOnStick, "stick"}, {ErrTooSmall, "small"}, {ErrBusy, "busy"}, {ErrBackupBusy, "in-use"},
		{diskimage.ErrTargetChanged, "changed"}, {diskimage.ErrTargetName, "name"}, {diskimage.ErrTargetBoot, "stick"},
		{diskimage.ErrTargetBusy, "in-use"}, {diskimage.ErrCloneSameDisk, "clone-same"}, {diskimage.ErrTargetSmall, "small"}, {linuxdisk.ErrNoZFS, "zfs"}, {ErrTwice, "twice"},
	} {
		if errors.Is(err, c.err) {
			return c.code
		}
	}
	if errors.As(err, new(linuxdisk.PassphraseError)) {
		return "passphrase"
	}
	return "other"
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(v); err != nil {
		writeStatus(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "the request is not valid JSON"})
		return false
	}
	return true
}

func answer(w http.ResponseWriter, err error, ok map[string]any) {
	if err != nil {
		writeJSON(w, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	ok["ok"] = true
	writeJSON(w, ok)
}

func writeJSON(w http.ResponseWriter, v any) { writeStatus(w, http.StatusOK, v) }

func writeStatus(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}
