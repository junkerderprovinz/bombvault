package rescuemedia

import (
	"encoding/json"
	"net/http"
)

// Patterns are the routes Handler serves.
var Patterns = []string{
	"GET /api/disks/rescue-media",
	"POST /api/disks/rescue-media/download",
	"POST /api/disks/rescue-media/write",
	"GET /api/disks/rescue-media/job",
	"POST /api/disks/rescue-media/save",
}

// Handler serves the routes of the rescue stick page and hands everything
// else to next.
func (m *Media) Handler(next http.Handler) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/disks/rescue-media", func(w http.ResponseWriter, r *http.Request) {
		v, err := m.Status(r.Context())
		reply(w, err, map[string]any{"media": v})
	})
	mux.HandleFunc("POST /api/disks/rescue-media/download", func(w http.ResponseWriter, _ *http.Request) {
		err := m.StartDownload()
		reply(w, err, map[string]any{"job": m.Job()})
	})
	mux.HandleFunc("POST /api/disks/rescue-media/write", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Stick    string `json:"stick"`
			Keyboard string `json:"keyboard"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil {
			reply(w, err, nil)
			return
		}
		err := m.StartWrite(r.Context(), body.Stick, Settings{Keyboard: body.Keyboard})
		reply(w, err, map[string]any{"job": m.Job()})
	})
	mux.HandleFunc("GET /api/disks/rescue-media/job", func(w http.ResponseWriter, _ *http.Request) {
		reply(w, nil, map[string]any{"job": m.Job()})
	})
	mux.HandleFunc("POST /api/disks/rescue-media/save", func(w http.ResponseWriter, r *http.Request) {
		p, err := m.SaveCopy(r.Context())
		reply(w, err, map[string]any{"path": p})
	})
	mux.Handle("/", next)
	return mux
}

func reply(w http.ResponseWriter, err error, body map[string]any) {
	if body == nil {
		body = map[string]any{}
	}
	body["ok"] = err == nil
	if err != nil {
		body["error"] = err.Error()
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(body)
}
