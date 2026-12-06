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

// The ways the laptop can run, in the order the tray menu lists them. First is
// the first start, before the person chose to run alone or join a server.
var modes = []string{"first", "alone", "member", "planned"}

// The situations the tray window can lead with, in menu order.
var situations = []string{"ok", "running", "failed", "never", "battery", "metered", "paused", "unreachable"}

const (
	minute = int64(60)
	hour   = 60 * minute
	day    = 24 * hour
)

// samplePhrase is twelve words with a valid checksum, as the server's Add node
// window shows them. The stand-in takes any phrase the window lets through.
const samplePhrase = "orbit velvet canyon timber lemon harvest river embark pilot meadow copper anchor"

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

// setup is what the first start offers when the laptop runs alone.
var setup = map[string]any{
	"folders": []map[string]any{
		{"name": "Documents", "path": `C:\Users\anna\Documents`, "picked": true},
		{"name": "Pictures", "path": `C:\Users\anna\Pictures`, "picked": true},
		{"name": "Desktop", "path": `C:\Users\anna\Desktop`, "picked": true},
		{"name": "Music", "path": `C:\Users\anna\Music`, "picked": false},
		{"name": "Videos", "path": `C:\Users\anna\Videos`, "picked": false},
	},
	"targets": []map[string]any{
		{"id": "disk-e", "kind": "disk", "name": "Backup-Platte (E:)", "detail": `E:\ · 1,8 TB frei`},
		{"id": "share-nas", "kind": "share", "name": "NAS im Netzwerk", "detail": `\\nas\backup`},
	},
	"time": "12:30",
}

// standIn answers both windows in place of the service, from memory, so every
// screen can be reached without a server. Every change calls changed with
// "tray", "main" or "menu" for where it came from, so the other windows
// can follow.
type standIn struct {
	mu        sync.Mutex
	mode      string
	situation string
	// pause is nil while not paused, and holds 0 for a pause until resumed.
	pause *int64

	open    func()
	changed func(by string)
}

func newStandIn() *standIn {
	return &standIn{mode: "first", situation: "battery", open: func() {}, changed: func(string) {}}
}

func (s *standIn) current() (mode, situation string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.mode, s.situation
}

func (s *standIn) setMode(mode, by string) {
	s.mu.Lock()
	s.mode = mode
	s.mu.Unlock()
	s.changed(by)
}

// pick switches to one of situations. Paused starts a pause of 45 minutes, any
// other choice ends a pause.
func (s *standIn) pick(name string) {
	s.mu.Lock()
	s.situation = name
	s.pause = nil
	if name == "paused" {
		until := time.Now().Unix() + 45*minute
		s.pause = &until
	}
	s.mu.Unlock()
	s.changed("menu")
}

type deskFolder struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Path       string `json:"path"`
	LastBackup int64  `json:"lastBackup"`
}

type deskState struct {
	Mode        string       `json:"mode,omitempty"`
	Home        *home        `json:"home,omitempty"`
	Target      *target      `json:"target,omitempty"`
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
	Plans  bool   `json:"plans"`
}

type target struct {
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
	st := deskState{Computer: computer{Name: "Arbeitslaptop", OS: "Windows 11"}, Folders: []deskFolder{}}
	if s.mode == "first" {
		return st
	}
	reach := which != "unreachable"
	st.NextAt = now + 5*hour
	for i, f := range folders {
		last := now - 26*hour - int64(i)*40
		if which == "never" {
			last = 0
		}
		st.Folders = append(st.Folders, deskFolder{f.ID, f.Name, f.Path, last})
	}
	if s.mode == "alone" {
		st.Mode = "alone"
		st.Target = &target{Name: "Backup-Platte (E:)", Online: reach}
	} else {
		st.Mode = "member"
		st.Home = &home{Name: "tower", Online: reach, Plans: s.mode == "planned"}
		if s.mode == "member" {
			st.Target = &target{Name: "Backup-Platte (E:)", Online: reach}
		}
	}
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
	// Long enough for the window's busy ring to show.
	slow := func() { time.Sleep(900 * time.Millisecond) }

	switch path := r.URL.Path; {
	case path == "/api/desk/state":
		answer(s.state())

	case path == "/api/desk/setup":
		answer(setup)

	case path == "/api/desk/alone":
		slow()
		s.setMode("alone", "tray")
		answer(map[string]any{"ok": true, "state": s.state()})

	case path == "/api/desk/join":
		slow()
		s.setMode("member", "tray")
		answer(map[string]any{"ok": true, "state": s.state()})

	case path == "/api/desk/open":
		s.open()
		answer(map[string]any{"ok": true})

	case path == "/api/preview/joined":
		s.setMode("member", "main")
		answer(map[string]any{"ok": true})

	case path == "/api/preview/left":
		s.setMode("alone", "main")
		answer(map[string]any{"ok": true})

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
