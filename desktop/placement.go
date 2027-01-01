package main

import (
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"os"
	"runtime"
	"sync"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/lockbox"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// placeSettles is how long the window has to rest before its place is saved,
// so dragging it writes the file once.
const placeSettles = 500 * time.Millisecond

// placement is where the main window was left. Size and position are those it
// returns to when it is no longer maximised.
type placement struct {
	X int `json:"x"`
	Y int `json:"y"`
	// Placed is whether X and Y were ever known.
	Placed    bool `json:"placed"`
	Width     int  `json:"width"`
	Height    int  `json:"height"`
	Maximised bool `json:"maximised"`
}

// placeFile keeps the main window's placement between starts.
type placeFile struct {
	path string

	mu    sync.Mutex
	saved placement
}

// openPlaceFile reads the placement at path. Without a readable one the window
// opens at its default size.
func openPlaceFile(path string) *placeFile {
	f := &placeFile{path: path}
	raw, err := os.ReadFile(path) //nolint:gosec // G304: a file of the app's own data folder
	if errors.Is(err, fs.ErrNotExist) {
		return f
	}
	var p placement
	if err == nil {
		err = json.Unmarshal(raw, &p)
	}
	if err != nil {
		log.Printf("could not read where the window was left: %v", err)
		return f
	}
	f.saved = p
	return f
}

// opening is where the main window opens.
func (f *placeFile) opening() placement {
	f.mu.Lock()
	defer f.mu.Unlock()
	p := f.saved
	if p.Width <= 0 || p.Height <= 0 {
		p.Width, p.Height = mainWidth, mainHeight
	}
	p.Width, p.Height = max(p.Width, mainMinWidth), max(p.Height, mainMinHeight)
	return p
}

// keep saves where the main window was left. Without placed only its size is
// known.
func (f *placeFile) keep(at application.Rect, maximised, placed bool) {
	if at.Width <= 0 || at.Height <= 0 {
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	p := f.saved
	p.Maximised = maximised
	if !maximised {
		p.Width, p.Height = at.Width, at.Height
		if placed {
			p.X, p.Y, p.Placed = at.X, at.Y, true
		}
	}
	if p == f.saved {
		return
	}
	raw, err := json.Marshal(p)
	if err == nil {
		err = lockbox.Replace(f.path, raw, 0o600)
	}
	if err != nil {
		log.Printf("could not save where the window was left: %v", err)
		return
	}
	f.saved = p
}

// apply puts p into the options of a window that is still to be made.
func (p placement) apply(o *application.WebviewWindowOptions) {
	o.Width, o.Height = p.Width, p.Height
	if p.Placed {
		o.InitialPosition, o.X, o.Y = application.WindowXY, p.X, p.Y
	}
	if runtime.GOOS != "linux" {
		return
	}
	if p.Placed {
		// Without a screen Wails counts from the corner of the current monitor,
		// and the saved position counts from the corner of the whole desktop.
		o.Screen = &application.Screen{}
	}
	if p.Maximised {
		o.StartState = application.WindowStateMaximised
	}
}

// fitted is p on screens with these work areas. A window too large for its
// screen is made smaller and centred, and so is one without enough title bar
// on any screen to drag it by.
func (p placement) fitted(areas []application.Rect) placement {
	// A window snapped to the edge reaches past it with its invisible frame.
	const bar, grip, frame = 40, 120, 20
	if len(areas) == 0 {
		return p
	}
	home, found := areas[0], false
	for _, a := range areas {
		across := min(p.X+p.Width, a.X+a.Width) - max(p.X, a.X)
		if p.Placed && across >= grip && p.Y > a.Y-frame && p.Y+bar <= a.Y+a.Height {
			home, found = a, true
			break
		}
	}
	fits := p.Width <= home.Width+frame && p.Height <= home.Height+frame
	if fits && (found || !p.Placed) {
		return p
	}
	p.Width, p.Height = min(p.Width, home.Width), min(p.Height, home.Height)
	p.X, p.Y = home.X+(home.Width-p.Width)/2, home.Y+(home.Height-p.Height)/2
	p.Placed = true
	return p
}

// placeWhenRunning has a window that shows at once brought back as soon as the
// system can name its screens. One that starts hidden waits for showMain.
func (t *tray) placeWhenRunning() {
	if runtime.GOOS == "linux" {
		// The screens are not known yet when Linux reports the start.
		t.main.OnWindowEvent(events.Linux.WindowLoadFinished, func(*application.WindowEvent) { t.bringBack() })
		return
	}
	t.app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) { t.bringBack() })
}

// bringBack finishes once what the options cannot do before the program runs.
// It fits the window to the screens there are, and maximises on Windows and
// macOS, where Wails would move a window that starts maximised off its
// screen's corner.
func (t *tray) bringBack() {
	if t.broughtBack.Swap(true) {
		return
	}
	p := t.opening
	if p.Maximised && runtime.GOOS == "linux" {
		return
	}
	var areas []application.Rect
	for _, s := range t.app.Screen.GetAll() {
		areas = append(areas, s.WorkArea)
	}
	// On macOS a new window gets its title bar on top of the height asked for.
	if fit := p.fitted(areas); fit != p || p.Placed && runtime.GOOS == "darwin" {
		t.main.SetSize(fit.Width, fit.Height)
		t.main.SetPosition(fit.X, fit.Y)
	}
	if p.Maximised {
		t.main.Maximise()
	}
}

// followWindow saves the main window's place whenever it has changed.
func (t *tray) followWindow() {
	placed := true
	if runtime.GOOS == "linux" {
		_, wayland := gdkWaylandSocket(os.Getenv)
		placed = !wayland
	}
	w := t.main
	settle := time.AfterFunc(placeSettles, func() {
		if w.IsVisible() && !w.IsMinimised() && !w.IsFullscreen() {
			t.place.keep(w.Bounds(), w.IsMaximised(), placed)
		}
	})
	for _, e := range []events.WindowEventType{
		events.Common.WindowDidMove, events.Common.WindowDidResize,
		events.Common.WindowMaximise, events.Common.WindowUnMaximise,
	} {
		w.OnWindowEvent(e, func(*application.WindowEvent) { settle.Reset(placeSettles) })
	}
}
