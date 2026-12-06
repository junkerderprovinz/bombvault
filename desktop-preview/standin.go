package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"
)

// The situations the window can lead with, in the order the tray menu lists
// them. "unpaired" is the computer before its pairing code was pasted.
var situations = []string{"unpaired", "ok", "running", "failed", "never", "battery", "metered", "paused", "unreachable"}

const (
	minute = int64(60)
	hour   = 60 * minute
	day    = 24 * hour
)

// sampleCode looks like a code home hands out. The window checks only its
// prefix and length, and the stand-in takes any code that passes.
const sampleCode = "bvnode1.eyJob21lIjoiaHR0cHM6Ly90b3dlci5sb2NhbDo4NDQzIiwibmFtZSI6IkFyYmVpdHNsYXB0b3AiLCJwcmV2aWV3Ijp0cnVlfQ"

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

// standIn answers the window's requests in place of the node service, from
// memory, so every screen can be reached without a home to pair with.
type standIn struct {
	mu        sync.Mutex
	situation string
	// pause is nil while not paused, and holds 0 for a pause until resumed.
	pause *int64
}

func newStandIn() *standIn {
	return &standIn{situation: "unpaired"}
}

func (s *standIn) current() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.situation
}

// pick switches to one of situations. Paused starts a pause of 45 minutes, any
// other choice ends a pause.
func (s *standIn) pick(name string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.situation = name
	s.pause = nil
	if name == "paused" {
		until := time.Now().Unix() + 45*minute
		s.pause = &until
	}
}

type deskFolder struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Path       string `json:"path"`
	LastBackup int64  `json:"lastBackup"`
}

type deskState struct {
	Home        *home        `json:"home,omitempty"`
	Computer    computer     `json:"computer"`
	LastBackup  *lastBackup  `json:"lastBackup,omitempty"`
	NextAt      int64        `json:"nextAt"`
	Running     *running     `json:"running,omitempty"`
	Waiting     string       `json:"waiting,omitempty"`
	PausedUntil *int64       `json:"pausedUntil,omitempty"`
	Folders     []deskFolder `json:"folders"`
}

type home struct {
	Name   string `json:"name"`
	Online bool   `json:"online"`
}

type computer struct {
	Name string `json:"name"`
	OS   string `json:"os"`
}

type lastBackup struct {
	At int64 `json:"at"`
	OK bool  `json:"ok"`
}

type running struct {
	StartedAt int64   `json:"startedAt"`
	Done      float64 `json:"done"`
}

func (s *standIn) state() deskState {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().Unix()
	which := s.situation
	st := deskState{
		Computer: computer{Name: "Arbeitslaptop", OS: "Windows 11"},
		NextAt:   now + 5*hour,
	}
	for i, f := range folders {
		last := now - 26*hour - int64(i)*40
		if which == "never" {
			last = 0
		}
		st.Folders = append(st.Folders, deskFolder{f.ID, f.Name, f.Path, last})
	}
	if which == "unpaired" {
		return st
	}
	st.Home = &home{Name: "tower", Online: which != "unreachable"}
	if which != "never" {
		st.LastBackup = &lastBackup{At: now - 26*hour, OK: which != "failed"}
	}
	if s.pause != nil {
		st.Waiting = "paused"
		st.PausedUntil = s.pause
		return st
	}
	switch which {
	case "ok":
		st.LastBackup = &lastBackup{At: now - 2*hour, OK: true}
		for i := range st.Folders {
			st.Folders[i].LastBackup = now - 2*hour
		}
	case "running":
		st.Running = &running{StartedAt: now - 4*minute, Done: 0.42}
	case "battery", "metered", "unreachable":
		st.Waiting = which
		st.NextAt = now - 20*minute
	}
	return st
}

var setRoute = regexp.MustCompile(`^/api/files/sets/([^/]+)/(snapshots|files|restore|restore-files)$`)

func (s *standIn) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	answer := func(body any) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(body)
	}
	var in map[string]any
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&in)
	}

	switch path := r.URL.Path; {
	case path == "/api/desk/state":
		answer(s.state())

	case path == "/api/desk/pair":
		code, _ := in["code"].(string)
		switch {
		case strings.Contains(code, "used"):
			answer(map[string]any{"ok": false, "code": "pair-code-used"})
		case strings.Contains(code, "away"):
			answer(map[string]any{"ok": false, "code": "pair-home-unreachable"})
		default:
			// Long enough for the window's busy ring to show.
			time.Sleep(900 * time.Millisecond)
			s.mu.Lock()
			if s.situation == "unpaired" {
				s.situation = "battery"
			}
			s.mu.Unlock()
			answer(map[string]any{"ok": true, "state": s.state()})
		}

	case path == "/api/desk/pause":
		how, _ := in["pause"].(string)
		s.mu.Lock()
		switch how {
		case "off":
			s.pause = nil
			if s.situation == "paused" {
				s.situation = "ok"
			}
		case "hour":
			until := time.Now().Unix() + hour
			s.pause = &until
		case "tomorrow":
			t := time.Now().AddDate(0, 0, 1)
			until := time.Date(t.Year(), t.Month(), t.Day(), 7, 0, 0, 0, t.Location()).Unix()
			s.pause = &until
		default:
			var open int64
			s.pause = &open
		}
		s.mu.Unlock()
		answer(map[string]any{"ok": true, "state": s.state()})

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

	case path == "/api/browse/mkdir":
		answer(map[string]any{"ok": true})

	default:
		http.NotFound(w, r)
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
