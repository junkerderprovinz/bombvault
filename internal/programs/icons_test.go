package programs

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func pngOf(t *testing.T, side int) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewNRGBA(image.Rect(0, 0, side, side))); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func iconAt(t *testing.T, name string, data []byte) Program {
	t.Helper()
	file := filepath.Join(t.TempDir(), name)
	write(t, file, string(data))
	return Program{IconFile: IconFile{Path: file}}
}

// bitmap is a picture in the form an .ico has besides PNG.
func bitmap() []byte {
	data := make([]byte, 40+16)
	data[0] = 40
	return data
}

// ico holds the pictures, the first one 16 pixels wide and each next twice
// as wide as the one before.
func ico(pictures ...[]byte) []byte {
	out := []byte{0, 0, 1, 0, byte(len(pictures)), 0} //nolint:gosec // G115: a few bytes of the test
	at := 6 + 16*len(pictures)
	for i, data := range pictures {
		out = append(out, byte(16<<i), byte(16<<i), 0, 0, 1, 0, 32, 0)
		out = binary.LittleEndian.AppendUint32(out, uint32(len(data))) //nolint:gosec // G115: a few bytes of the test
		out = binary.LittleEndian.AppendUint32(out, uint32(at))        //nolint:gosec // G115: a few bytes of the test
		at += len(data)
	}
	for _, data := range pictures {
		out = append(out, data...)
	}
	return out
}

// exeWith is a Windows program with one icon that holds picture.
func exeWith(picture []byte) []byte {
	const base, header = 0x1000, 64 + 24 + 40
	le := binary.LittleEndian
	folder := func(entries ...uint32) []byte {
		out := make([]byte, 16)
		le.PutUint16(out[14:], uint16(len(entries)/2)) //nolint:gosec // G115: a few bytes of the test
		for _, e := range entries {
			out = le.AppendUint32(out, e)
		}
		return out
	}
	const groupSize = 20
	group := []byte{0, 0, 1, 0, 1, 0, 32, 32, 0, 0, 1, 0, 32, 0}
	group = le.AppendUint32(group, uint32(len(picture))) //nolint:gosec // G115: a few bytes of the test
	group = le.AppendUint16(group, 7)
	// Where each part starts: five folders and two entries, then the content.
	const pictures, groups, pictureLangs, groupLangs, pictureEntry, groupEntry, content = 32, 56, 80, 104, 128, 144, 160
	res := folder(resourceIcon, pictures|inFolder, resourceIconGroup, groups|inFolder)
	res = append(res, folder(7, pictureLangs|inFolder)...)
	res = append(res, folder(1, groupLangs|inFolder)...)
	res = append(res, folder(1033, pictureEntry)...)
	res = append(res, folder(1033, groupEntry)...)
	size := uint32(len(picture)) //nolint:gosec // G115: a few bytes of the test
	for _, e := range [][2]uint32{{base + content, size}, {base + content + size, groupSize}} {
		res = le.AppendUint32(res, e[0])
		res = le.AppendUint32(res, e[1])
		res = append(res, make([]byte, 8)...)
	}
	res = append(append(res, picture...), group...)

	exe := make([]byte, header)
	copy(exe, "MZ")
	le.PutUint32(exe[0x3c:], 64)
	copy(exe[64:], "PE\x00\x00")
	le.PutUint16(exe[68:], 0x8664)
	le.PutUint16(exe[70:], 1)
	section := exe[88:]
	copy(section, ".rsrc")
	le.PutUint32(section[8:], uint32(len(res))) //nolint:gosec // G115: a few bytes of the test
	le.PutUint32(section[12:], base)
	le.PutUint32(section[16:], uint32(len(res))) //nolint:gosec // G115: a few bytes of the test
	le.PutUint32(section[20:], header)
	return append(exe, res...)
}

func TestTheIconOfAProgramIsReadInEveryForm(t *testing.T) {
	small, large := pngOf(t, 32), pngOf(t, 128)
	icns := []byte("icns\x00\x00\x00\x00")
	for _, c := range []struct {
		kind string
		data []byte
	}{{"it32", []byte("old pixels")}, {"ic11", small}, {"ic07", large}} {
		icns = append(icns, c.kind...)
		icns = binary.BigEndian.AppendUint32(icns, uint32(8+len(c.data))) //nolint:gosec // G115: a few bytes of the test
		icns = append(icns, c.data...)
	}
	for name, c := range map[string]struct {
		data []byte
		kind string
		want []byte
	}{
		"a.png":    {small, "image/png", small},
		"a.svg":    {[]byte(`<svg xmlns="http://www.w3.org/2000/svg"><path d="M0 0"/></svg>`), "image/svg+xml", nil},
		"a.icns":   {icns, "image/png", large},
		"a.ico":    {ico(small, large), "image/png", large},
		"b.ico":    {ico(bitmap()), "image/x-icon", ico(bitmap())},
		"a.exe":    {exeWith(large), "image/png", large},
		"odd.exe":  {exeWith(bitmap()), "image/x-icon", nil},
		"none.exe": {[]byte("MZ and nothing more"), "", nil},
	} {
		pic, err := iconAt(t, name, c.data).Icon()
		if (err != nil) != (c.kind == "") || pic.Type != c.kind || (c.want != nil && !bytes.Equal(pic.Data, c.want)) {
			t.Errorf("%s: %q with %d bytes, %v", name, pic.Type, len(pic.Data), err)
		}
	}
}

func TestAnIconThatCouldDoHarmIsLeftOut(t *testing.T) {
	const open = `<svg xmlns="http://www.w3.org/2000/svg">`
	for name, data := range map[string][]byte{
		"script.svg":  []byte(open + `<script>alert(1)</script></svg>`),
		"handler.svg": []byte(`<svg xmlns="http://www.w3.org/2000/svg" onload="alert(1)"/>`),
		"link.svg":    []byte(open + `<a href=" javascript:alert(1)"/></svg>`),
		"html.svg":    []byte(open + `<foreignObject/></svg>`),
		"entity.svg":  []byte(`<!DOCTYPE svg [<!ENTITY a "aaaa">]>` + open + `</svg>`),
		"page.svg":    []byte(`<html><svg/></html>`),
		"secret.svg":  []byte("root:x:0:0"),
		"secret.png":  []byte("root:x:0:0"),
		"wide.png":    pngOf(t, maxSide+1),
		"heavy.png":   append(pngOf(t, 16), make([]byte, maxPicture)...),
		"notes.txt":   pngOf(t, 16),
		"short.ico":   {0, 0, 1, 0, 9, 0, 1},
	} {
		if pic, err := iconAt(t, name, data).Icon(); err == nil {
			t.Errorf("%s is shown as %s", name, pic.Type)
		}
	}
	folder := filepath.Join(t.TempDir(), "a.png")
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := (Program{IconFile: IconFile{Path: folder}}).Icon(); err == nil {
		t.Error("a folder passes for an icon")
	}
}

func TestADamagedProgramHasNoIcon(t *testing.T) {
	whole := exeWith(bitmap())
	for cut := range whole {
		if _, err := iconAt(t, "a.exe", whole[:cut]).Icon(); err == nil {
			t.Fatalf("an icon out of the first %d bytes of %d", cut, len(whole))
		}
	}
	for at := range whole {
		broken := bytes.Clone(whole)
		broken[at] = 0xff
		_, _ = iconAt(t, "a.exe", broken).Icon()
	}
}

func TestALauncherNamesItsIcon(t *testing.T) {
	s := desktop(t)
	themed := filepath.Join(s.data[0], "icons", "hicolor", "256x256", "apps", "kitty.png")
	write(t, themed, "x")
	write(t, filepath.Join(s.data[0], "icons", "hicolor", "48x48", "apps", "kitty.png"), "x")
	own := filepath.Join(s.home, "own.png")
	write(t, own, "x")
	for icon, want := range map[string]string{
		"kitty": themed, own: own, "missing": "", "": "", "../../../../../own": "", filepath.Join(s.home, "gone.png"): "",
	} {
		if got := s.launcherIcon(launcher{icon: icon}); got.Path != want {
			t.Errorf("Icon=%s is %q, want %q", icon, got.Path, want)
		}
	}
	write(t, filepath.Join(s.config, "kitty", "kitty.conf"), "x")
	s.launch(t, "kitty", "Name=kitty", "Icon=kitty")
	if p, ok := among(s.find(), "list:kitty"); !ok || p.IconFile.Path != themed {
		t.Errorf("kitty comes with %q", p.IconFile.Path)
	}
}

func TestAnAppOnAMacBringsItsIcon(t *testing.T) {
	s := computer(t, "darwin")
	s.bundles = []string{filepath.Join(s.home, "Applications")}
	resources := filepath.Join(s.bundles[0], "VLC.app", "Contents", "Resources")
	write(t, filepath.Join(resources, "document.icns"), "x")
	write(t, filepath.Join(resources, "VLC.icns"), "x")
	if got := s.bundleIcon("VLC").Path; got != filepath.Join(resources, "VLC.icns") {
		t.Errorf("VLC comes with %q", got)
	}
	if err := os.Remove(filepath.Join(resources, "VLC.icns")); err != nil {
		t.Fatal(err)
	}
	if got := s.bundleIcon("VLC").Path; got != filepath.Join(resources, "document.icns") {
		t.Errorf("the only icon is %q", got)
	}
}

func TestAnIconIsReadFromADriveAlone(t *testing.T) {
	file := filepath.Join(t.TempDir(), "a.ico")
	write(t, file, "x")
	if got := entryIcon(file + ",2"); onDrive(file) && got != (IconFile{file, 2}) {
		t.Errorf("%s,2 leads to %+v", file, got)
	}
	for _, line := range []string{`\\?\` + file, `\\.\` + file, "icons.go", ""} {
		if got := entryIcon(line); got.Path != "" {
			t.Errorf("%s leads to %s", line, got.Path)
		}
	}
}
