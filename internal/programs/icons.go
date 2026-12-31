package programs

import (
	"bytes"
	"debug/pe"
	"encoding/binary"
	"encoding/xml"
	"errors"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const (
	// maxPicture is what an icon may weigh, and maxSide its width and height.
	maxPicture = 1 << 20
	maxSide    = 1024
	// maxIconFile is for a file that holds several sizes of one icon.
	maxIconFile = 8 << 20
)

var errNoIcon = errors.New("no icon that can be read")

// IconFile is where a program's icon is. In an .exe or .dll index counts its
// icons from zero, and a negative one is the number of a resource.
type IconFile struct {
	Path  string
	Index int
}

// Picture is an icon as a browser shows it.
type Picture struct {
	Type string
	Data []byte
}

// HasIcon reports whether the program comes with an icon to try.
func (p Program) HasIcon() bool { return p.IconFile.Path != "" }

// Icon reads the program's own icon.
func (p Program) Icon() (Picture, error) {
	switch strings.ToLower(filepath.Ext(p.IconFile.Path)) {
	case ".png":
		return pictureFrom(p.IconFile.Path, maxPicture, pngPicture)
	case ".svg":
		return pictureFrom(p.IconFile.Path, maxPicture, svgPicture)
	case ".ico":
		return pictureFrom(p.IconFile.Path, maxIconFile, icoPicture)
	case ".icns":
		return pictureFrom(p.IconFile.Path, maxIconFile, icnsPicture)
	case ".exe", ".dll":
		return exePicture(p.IconFile)
	}
	return Picture{}, errNoIcon
}

func pictureFrom(file string, limit int64, read func([]byte) (Picture, error)) (Picture, error) {
	raw, err := readRegular(file, limit)
	if err != nil {
		return Picture{}, err
	}
	return read(raw)
}

func pngPicture(raw []byte) (Picture, error) {
	if len(raw) > maxPicture {
		return Picture{}, errNoIcon
	}
	size, err := png.DecodeConfig(bytes.NewReader(raw))
	if err != nil || size.Width > maxSide || size.Height > maxSide {
		return Picture{}, errNoIcon
	}
	return Picture{"image/png", raw}, nil
}

// svgPicture refuses a drawing that could do more than show itself. The page
// shows it as an image, where nothing in it runs, but its address can be
// opened on its own.
func svgPicture(raw []byte) (Picture, error) {
	dec := xml.NewDecoder(bytes.NewReader(raw))
	drawn := false
	for {
		token, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return Picture{}, errNoIcon
		}
		switch t := token.(type) {
		case xml.Directive:
			if bytes.Contains(t, []byte("ENTITY")) {
				return Picture{}, errNoIcon
			}
		case xml.StartElement:
			name := strings.ToLower(t.Name.Local)
			if !drawn && name != "svg" {
				return Picture{}, errNoIcon
			}
			drawn = true
			if name == "script" || name == "foreignobject" || slices.ContainsFunc(t.Attr, runsSomething) {
				return Picture{}, errNoIcon
			}
		}
	}
	if !drawn {
		return Picture{}, errNoIcon
	}
	return Picture{"image/svg+xml", raw}, nil
}

func runsSomething(a xml.Attr) bool {
	return strings.HasPrefix(strings.ToLower(a.Name.Local), "on") ||
		strings.HasPrefix(strings.ToLower(strings.TrimSpace(a.Value)), "javascript:")
}

// icnsPicture takes the PNG closest to what a tile needs. Older icons hold
// pixels in a form of Apple's own only.
func icnsPicture(raw []byte) (Picture, error) {
	if len(raw) < 8 || string(raw[:4]) != "icns" {
		return Picture{}, errNoIcon
	}
	held := map[string][]byte{}
	for rest := raw[8:]; len(rest) >= 8; {
		size := binary.BigEndian.Uint32(rest[4:])
		if size < 8 || uint64(size) > uint64(len(rest)) {
			break
		}
		held[string(rest[:4])] = rest[8:size]
		rest = rest[size:]
	}
	for _, kind := range []string{"ic07", "ic13", "ic08", "ic12", "ic14", "ic09", "ic11"} {
		if pic, err := pngPicture(held[kind]); err == nil {
			return pic, nil
		}
	}
	return Picture{}, errNoIcon
}

// An entry is this long in an .ico and in the resources of a program, which
// name the picture by number instead of by its place in the file.
const (
	entryInFile    = 16
	entryInProgram = 14
)

// iconSize is one entry of an icon.
type iconSize struct {
	side, bits int
	// head is the entry without what says where its picture is.
	head []byte
	at   uint32
}

// iconSizes reads the entries behind the header of an icon, the largest first
// and of two the one with more colours.
func iconSizes(raw []byte, entry int) []iconSize {
	if len(raw) < 6 || binary.LittleEndian.Uint16(raw[2:]) != 1 {
		return nil
	}
	count := min(int(binary.LittleEndian.Uint16(raw[4:])), 64, (len(raw)-6)/entry)
	var out []iconSize
	for i := range count {
		e := raw[6+i*entry:][:entry]
		size := iconSize{side: int(e[0]), bits: int(binary.LittleEndian.Uint16(e[6:])), head: e[:12]}
		// A side of 256 is written as zero.
		if size.side == 0 {
			size.side = 256
		}
		if entry == entryInFile {
			size.at = binary.LittleEndian.Uint32(e[12:])
		} else {
			size.at = uint32(binary.LittleEndian.Uint16(e[12:]))
		}
		out = append(out, size)
	}
	slices.SortStableFunc(out, func(a, b iconSize) int { return (b.side<<8 | b.bits) - (a.side<<8 | a.bits) })
	return out
}

// picture is the entry as an icon of its own, or the PNG it holds.
func (e iconSize) picture(data []byte) (Picture, error) {
	if pic, err := pngPicture(data); err == nil {
		return pic, nil
	}
	if len(data) < 40 || len(data) > maxPicture || binary.LittleEndian.Uint32(data) != 40 {
		return Picture{}, errNoIcon
	}
	out := append([]byte{0, 0, 1, 0, 1, 0}, e.head[:8]...)
	out = binary.LittleEndian.AppendUint32(out, uint32(len(data))) //nolint:gosec // G115: at most maxPicture
	out = binary.LittleEndian.AppendUint32(out, 6+entryInFile)
	return Picture{"image/x-icon", append(out, data...)}, nil
}

func icoPicture(raw []byte) (Picture, error) {
	for _, e := range iconSizes(raw, entryInFile) {
		from, size := uint64(e.at), uint64(binary.LittleEndian.Uint32(e.head[8:]))
		if from+size > uint64(len(raw)) {
			continue
		}
		if pic, err := e.picture(raw[from : from+size]); err == nil {
			return pic, nil
		}
	}
	return Picture{}, errNoIcon
}

// The kinds of resources that make up an icon: its pictures, and the group
// that lists them by number.
const (
	resourceIcon      = 3
	resourceIconGroup = 14
)

func exePicture(icon IconFile) (Picture, error) {
	info, err := os.Stat(icon.Path)
	if err != nil {
		return Picture{}, err
	}
	if !info.Mode().IsRegular() {
		return Picture{}, errNoIcon
	}
	f, err := os.Open(icon.Path)
	if err != nil {
		return Picture{}, err
	}
	defer func() { _ = f.Close() }()
	exe, err := pe.NewFile(f)
	if err != nil {
		return Picture{}, errNoIcon
	}
	section := exe.Section(".rsrc")
	if section == nil {
		return Picture{}, errNoIcon
	}
	res := resources{section, section.VirtualAddress}
	groups := res.kind(resourceIconGroup)
	if len(groups) == 0 {
		return Picture{}, errNoIcon
	}
	group := groups[0]
	for i, g := range groups {
		if i == icon.Index || (icon.Index < 0 && int64(g.id) == -int64(icon.Index)) {
			group = g
		}
	}
	pictures := res.kind(resourceIcon)
	for _, e := range iconSizes(res.data(group), entryInProgram) {
		at := slices.IndexFunc(pictures, func(p resource) bool { return p.id == e.at })
		if at < 0 {
			continue
		}
		if pic, err := e.picture(res.data(pictures[at])); err == nil {
			return pic, nil
		}
	}
	return Picture{}, errNoIcon
}

// resources reads the resource tree of a Windows program: folders by kind,
// then by number or name, then by language.
type resources struct {
	raw  io.ReaderAt
	base uint32
}

type resource struct{ id, at uint32 }

// inFolder marks an offset that leads to another folder.
const inFolder = 1 << 31

func (r resources) read(at uint32, n int) []byte {
	buf := make([]byte, n)
	if _, err := r.raw.ReadAt(buf, int64(at)); err != nil {
		return nil
	}
	return buf
}

func (r resources) folder(at uint32) []resource {
	head := r.read(at, 16)
	if head == nil {
		return nil
	}
	count := min(int(binary.LittleEndian.Uint16(head[12:]))+int(binary.LittleEndian.Uint16(head[14:])), 4096)
	raw := r.read(at+16, count*8)
	var out []resource
	for i := 0; i+8 <= len(raw); i += 8 {
		out = append(out, resource{binary.LittleEndian.Uint32(raw[i:]), binary.LittleEndian.Uint32(raw[i+4:])})
	}
	return out
}

// kind lists the resources of a kind, each in its first language.
func (r resources) kind(kind uint32) []resource {
	kinds := r.folder(0)
	at := slices.IndexFunc(kinds, func(k resource) bool { return k.id == kind && k.at&inFolder != 0 })
	if at < 0 {
		return nil
	}
	var out []resource
	for _, item := range r.folder(kinds[at].at &^ inFolder) {
		if item.at&inFolder == 0 {
			continue
		}
		if languages := r.folder(item.at &^ inFolder); len(languages) > 0 && languages[0].at&inFolder == 0 {
			out = append(out, resource{item.id, languages[0].at})
		}
	}
	return out
}

func (r resources) data(item resource) []byte {
	entry := r.read(item.at, 16)
	if entry == nil {
		return nil
	}
	at, size := binary.LittleEndian.Uint32(entry), binary.LittleEndian.Uint32(entry[4:])
	if at < r.base || size > maxPicture {
		return nil
	}
	return r.read(at-r.base, int(size))
}

// themeSizes are the folders of an icon theme, the best for a tile first.
var themeSizes = []string{"scalable", "256x256", "128x128", "512x512", "96x96", "64x64", "48x48", "32x32"}

// launcherIcon is the file a launcher's Icon stands for: a path, or a name in
// the theme every desktop falls back to.
func (s system) launcherIcon(l launcher) IconFile {
	if filepath.IsAbs(l.icon) {
		return existing(l.icon)
	}
	if !oneName(l.icon) {
		return IconFile{}
	}
	for _, dir := range s.data {
		for _, size := range themeSizes {
			for _, ext := range []string{".svg", ".png"} {
				if icon := existing(filepath.Join(dir, "icons", "hicolor", size, "apps", l.icon+ext)); icon.Path != "" {
					return icon
				}
			}
		}
		for _, ext := range []string{".svg", ".png", ""} {
			if icon := existing(filepath.Join(dir, "pixmaps", l.icon+ext)); icon.Path != "" {
				return icon
			}
		}
	}
	return IconFile{}
}

func existing(file string) IconFile {
	if info, err := os.Stat(file); err != nil || !info.Mode().IsRegular() {
		return IconFile{}
	}
	return IconFile{Path: file}
}

// bundleIcon is the icon in the app of that name.
func (s system) bundleIcon(name string) IconFile {
	for _, dir := range s.bundles {
		for _, app := range folderNames(dir) {
			called, ok := strings.CutSuffix(app, ".app")
			if !ok || fold(called) != fold(name) {
				continue
			}
			if icon := iconIn(filepath.Join(dir, app), name); icon.Path != "" {
				return icon
			}
		}
	}
	return IconFile{}
}

// iconIn is the icon in an app. Its Info.plist may leave out which file that
// is, so the name decides.
func iconIn(bundle, name string) IconFile {
	inside := filepath.Join(bundle, "Contents", "Resources")
	entries, err := os.ReadDir(inside)
	if err != nil {
		return IconFile{}
	}
	var icons []string
	for _, e := range entries {
		own, ok := strings.CutSuffix(e.Name(), ".icns")
		if !ok {
			continue
		}
		if fold(own) == fold(name) || slices.Contains([]string{"appicon", "icon", "app", "electron"}, fold(own)) {
			return existing(filepath.Join(inside, e.Name()))
		}
		icons = append(icons, e.Name())
	}
	if len(icons) == 1 {
		return existing(filepath.Join(inside, icons[0]))
	}
	return IconFile{}
}
