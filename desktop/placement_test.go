package main

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"
)

func placeFileIn(t *testing.T) string {
	t.Helper()
	return filepath.Join(t.TempDir(), "window.json")
}

func TestTheMainWindowOpensWhereItWasLeft(t *testing.T) {
	path := placeFileIn(t)
	f := openPlaceFile(path)
	if p := f.opening(); p != (placement{Width: mainWidth, Height: mainHeight}) {
		t.Fatalf("a first start opens at %+v, want the default", p)
	}
	f.keep(application.Rect{X: 40, Y: 60, Width: 1400, Height: 900}, false, true)
	if p := openPlaceFile(path).opening(); p != (placement{X: 40, Y: 60, Placed: true, Width: 1400, Height: 900}) {
		t.Errorf("the next start opens at %+v", p)
	}
}

func TestAMaximisedWindowKeepsTheSizeItReturnsTo(t *testing.T) {
	path := placeFileIn(t)
	f := openPlaceFile(path)
	f.keep(application.Rect{X: 40, Y: 60, Width: 1400, Height: 900}, false, true)
	f.keep(application.Rect{X: -8, Y: -8, Width: 2576, Height: 1416}, true, true)
	want := placement{X: 40, Y: 60, Placed: true, Width: 1400, Height: 900, Maximised: true}
	if p := openPlaceFile(path).opening(); p != want {
		t.Errorf("the next start opens at %+v, want %+v", p, want)
	}
}

func TestAWindowMaximisedOnTheFirstStartReturnsToTheDefaultSize(t *testing.T) {
	path := placeFileIn(t)
	openPlaceFile(path).keep(application.Rect{X: -8, Y: -8, Width: 2576, Height: 1416}, true, true)
	want := placement{Width: mainWidth, Height: mainHeight, Maximised: true}
	if p := openPlaceFile(path).opening(); p != want {
		t.Errorf("the next start opens at %+v, want %+v", p, want)
	}
}

// Wayland tells no program where its window is.
func TestAWindowWithoutAKnownPositionKeepsItsSize(t *testing.T) {
	path := placeFileIn(t)
	openPlaceFile(path).keep(application.Rect{Width: 1400, Height: 900}, false, false)
	if p := openPlaceFile(path).opening(); p != (placement{Width: 1400, Height: 900}) {
		t.Errorf("the next start opens at %+v, want 1400x900 and no position", p)
	}
}

func TestAWindowThatReportsNoSizeLeavesTheSavedPlaceAlone(t *testing.T) {
	path := placeFileIn(t)
	f := openPlaceFile(path)
	f.keep(application.Rect{X: 40, Y: 60, Width: 1400, Height: 900}, false, true)
	f.keep(application.Rect{}, false, true)
	if p := openPlaceFile(path).opening(); p != (placement{X: 40, Y: 60, Placed: true, Width: 1400, Height: 900}) {
		t.Errorf("the next start opens at %+v", p)
	}
}

func TestABrokenPlaceFileOpensTheDefaultSize(t *testing.T) {
	for name, body := range map[string]string{
		"empty":         "",
		"cut off":       `{"x":40,"y":60,"placed":true,"width":14`,
		"a wrong type":  `{"x":40,"y":60,"placed":true,"width":"wide","height":900}`,
		"negative size": `{"width":-5,"height":900}`,
	} {
		path := placeFileIn(t)
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		if p := openPlaceFile(path).opening(); p != (placement{Width: mainWidth, Height: mainHeight}) {
			t.Errorf("%s: opens at %+v, want the default", name, p)
		}
	}
}

func TestTheMainWindowNeverOpensBelowItsLeastSize(t *testing.T) {
	path := placeFileIn(t)
	if err := os.WriteFile(path, []byte(`{"width":100,"height":50}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if p := openPlaceFile(path).opening(); p.Width != mainMinWidth || p.Height != mainMinHeight {
		t.Errorf("opens at %dx%d, want %dx%d", p.Width, p.Height, mainMinWidth, mainMinHeight)
	}
}

func TestSavingThePlaceLeavesNoOtherFileBehind(t *testing.T) {
	path := placeFileIn(t)
	f := openPlaceFile(path)
	f.keep(application.Rect{X: 40, Y: 60, Width: 1400, Height: 900}, false, true)
	f.keep(application.Rect{X: 50, Y: 60, Width: 1400, Height: 900}, false, true)
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != filepath.Base(path) {
		t.Errorf("the folder holds %v, want the place file alone", entries)
	}
}

func TestTheMainWindowOpensOnTheScreensThereAre(t *testing.T) {
	left := application.Rect{Width: 1920, Height: 1040}
	right := application.Rect{X: 1920, Width: 1920, Height: 1040}
	small := application.Rect{Width: 1024, Height: 728}
	at := func(x, y, w, h int) placement {
		return placement{X: x, Y: y, Placed: true, Width: w, Height: h}
	}
	centred := at(410, 130, 1100, 780)
	for name, tc := range map[string]struct {
		from  placement
		areas []application.Rect
		want  placement
	}{
		"the only screen":             {at(100, 100, 1100, 780), []application.Rect{left}, at(100, 100, 1100, 780)},
		"the second screen":           {at(2000, 100, 1100, 780), []application.Rect{left, right}, at(2000, 100, 1100, 780)},
		"the second screen unplugged": {at(2000, 100, 1100, 780), []application.Rect{left}, centred},
		"snapped to the left half":    {at(-7, 0, 974, 1047), []application.Rect{left}, at(-7, 0, 974, 1047)},
		"title bar above the screen":  {at(100, -200, 1100, 780), []application.Rect{left}, centred},
		"only a sliver to grab":       {at(1900, 100, 1100, 780), []application.Rect{left}, centred},
		"larger than the screen":      {at(0, 0, 1900, 1000), []application.Rect{small}, at(0, 0, 1024, 728)},
		"first start, small screen":   {placement{Width: 1100, Height: 780}, []application.Rect{small}, at(0, 0, 1024, 728)},
		"first start":                 {placement{Width: 1100, Height: 780}, []application.Rect{left}, placement{Width: 1100, Height: 780}},
		"no screen named":             {at(2000, 100, 1100, 780), nil, at(2000, 100, 1100, 780)},
	} {
		if got := tc.from.fitted(tc.areas); got != tc.want {
			t.Errorf("%s: %+v, want %+v", name, got, tc.want)
		}
	}
}

func TestTheWindowOptionsCarryThePlace(t *testing.T) {
	o := mainWindow(false)
	placement{X: 40, Y: 60, Placed: true, Width: 1400, Height: 900, Maximised: true}.apply(&o)
	if o.InitialPosition != application.WindowXY || o.X != 40 || o.Y != 60 || o.Width != 1400 || o.Height != 900 {
		t.Errorf("opens %dx%d at %d,%d (%v), want 1400x900 at 40,60", o.Width, o.Height, o.X, o.Y, o.InitialPosition)
	}
	onLinux := runtime.GOOS == "linux"
	if (o.Screen != nil) != onLinux || (o.StartState == application.WindowStateMaximised) != onLinux {
		t.Errorf("screen %v, start state %v: want both set on Linux alone", o.Screen, o.StartState)
	}
}

func TestAWindowWithoutAPositionIsCentred(t *testing.T) {
	o := mainWindow(false)
	placement{Width: 1400, Height: 900}.apply(&o)
	if o.InitialPosition != application.WindowCentered || o.Screen != nil {
		t.Errorf("opens at position %v on screen %v, want it centred", o.InitialPosition, o.Screen)
	}
}
