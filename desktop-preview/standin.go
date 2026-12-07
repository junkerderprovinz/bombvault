package main

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"
)

const (
	minute = int64(60)
	hour   = 60 * minute
	day    = 24 * hour
)

// recorded holds what a fresh BombVault answers to the requests the staging
// leaves to the server, by path.
//
//go:embed recorded.json
var recordedJSON []byte

type folder struct {
	ID, Name, Path, Dir string
	Files               []string
}

var folders = []folder{
	{"d0c5", "Documents", `C:\Users\anna\Documents`, "/C/Users/anna/Documents", []string{
		"Steuer/2025/Belege.pdf",
		"Steuer/2025/Erklaerung.pdf",
		"Steuer/2024/Bescheid.pdf",
		"Vertraege/Mietvertrag.pdf",
		"Vertraege/Stromvertrag.pdf",
		"Bewerbung/Lebenslauf.docx",
		"Bewerbung/Anschreiben.docx",
		"Haushaltsbuch.xlsx",
		"Rezepte/Apfelstrudel.txt",
	}},
	{"9107", "Pictures", `C:\Users\anna\Pictures`, "/C/Users/anna/Pictures", []string{
		"2026/Urlaub Gardasee/IMG_2041.jpg",
		"2026/Urlaub Gardasee/IMG_2042.jpg",
		"2026/Geburtstag Oma/IMG_1873.jpg",
		"2025/Weihnachten/IMG_0912.jpg",
		"Scans/Pass.png",
	}},
	{"de57", "Desktop", `C:\Users\anna\Desktop`, "/C/Users/anna/Desktop", []string{
		"Notizen.txt",
		"Praesentation Q4.pptx",
		"Screenshot 2026-12-01.png",
	}},
}

// dirs is the folder tree of this computer for the restore target picker.
var dirs = map[string][]string{
	"":                       {"C", "D"},
	"C":                      {"Users"},
	"C/Users":                {"anna", "Public"},
	"C/Users/anna":           {"Desktop", "Documents", "Downloads", "Pictures"},
	"C/Users/anna/Downloads": {"Wiederhergestellt"},
	"D":                      {"Archiv"},
}

// standIn answers the main window in place of the service, from memory, for
// what the app's staging leaves to it, and knows how the laptop runs, so a
// reload keeps a first start that is done and a server that was joined.
type standIn struct {
	mu sync.Mutex
	// first, alone, member or planned, as the app's staging names them.
	mode string
}

func newStandIn() *standIn {
	return &standIn{mode: "first"}
}

func (s *standIn) setMode(mode string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.mode = mode
}

var setRoute = regexp.MustCompile(`^/api/files/sets/([^/]+)/(snapshots|files|restore|restore-files)$`)

func (s *standIn) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	answer := func(body any) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(body)
	}
	switch path := r.URL.Path; {
	case path == "/api/preview/mode":
		s.mu.Lock()
		mode := s.mode
		s.mu.Unlock()
		answer(map[string]any{"mode": mode})

	case path == "/api/preview/started":
		s.mu.Lock()
		if s.mode == "first" {
			s.mode = "alone"
		}
		s.mu.Unlock()
		answer(map[string]any{"ok": true})

	case path == "/api/preview/joined":
		s.setMode("member")
		answer(map[string]any{"ok": true})

	case path == "/api/preview/left":
		s.setMode("alone")
		answer(map[string]any{"ok": true})

	case setRoute.MatchString(path):
		m := setRoute.FindStringSubmatch(path)
		switch m[2] {
		case "snapshots":
			answer(map[string]any{"ok": true, "snapshots": snapshots()})
		case "files":
			list, root := files(m[1])
			answer(map[string]any{"ok": true, "files": list, "root": root})
		default:
			answer(map[string]any{"ok": true, "started": true, "target": ""})
		}

	case path == "/api/browse":
		at := r.URL.Query().Get("path")
		list := []map[string]string{}
		for _, name := range dirs[at] {
			p := name
			if at != "" {
				p = at + "/" + name
			}
			list = append(list, map[string]string{"name": name, "path": p})
		}
		answer(map[string]any{"ok": true, "root": "/", "path": at, "dirs": list, "status": "ok", "truncated": false})

	case path == "/api/progress":
		stream(w, r)

	case r.Method == http.MethodGet && recorded[path] != nil:
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(recorded[path])

	default:
		// Whatever else the app asks or changes needs no more than a yes.
		answer(map[string]any{"ok": true})
	}
}

var recorded = func() map[string]json.RawMessage {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(recordedJSON, &m); err != nil {
		panic(err)
	}
	return m
}()

// stream keeps the app's progress feed open with nothing running, so it does
// not retry in a loop.
func stream(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	flusher, _ := w.(http.Flusher)
	tick := time.NewTicker(15 * time.Second)
	defer tick.Stop()
	for {
		_, _ = w.Write([]byte(": idle\n\n"))
		if flusher != nil {
			flusher.Flush()
		}
		select {
		case <-r.Context().Done():
			return
		case <-tick.C:
		}
	}
}

func snapshots() []map[string]any {
	now := time.Now()
	out := make([]map[string]any, 6)
	for i := range out {
		out[i] = map[string]any{
			"id":       fmt.Sprintf("%xb3d5f7a9c1e3f5a7b9d1e3f5a7b9c1d3", 0x7e2a91c0+i*4099),
			"time":     now.Add(-time.Duration(2*hour+int64(i)*day) * time.Second).UTC().Format(time.RFC3339),
			"paths":    []string{"/C/Users/anna"},
			"tags":     []string{},
			"hostname": "Arbeitslaptop",
		}
	}
	return out
}

func files(id string) ([]map[string]any, string) {
	for _, f := range folders {
		if f.ID != id {
			continue
		}
		out := []map[string]any{}
		seen := map[string]bool{}
		for _, rel := range f.Files {
			parts := strings.Split(rel, "/")
			for i := 1; i < len(parts); i++ {
				d := strings.Join(parts[:i], "/")
				if !seen[d] {
					seen[d] = true
					out = append(out, map[string]any{"path": f.Dir + "/" + d, "type": "dir", "size": 0})
				}
			}
			out = append(out, map[string]any{"path": f.Dir + "/" + rel, "type": "file", "size": 120_000 + len(rel)*7_919})
		}
		return out, f.Dir
	}
	return []map[string]any{}, ""
}
