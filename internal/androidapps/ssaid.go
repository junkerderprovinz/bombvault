package androidapps

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// abxMagic starts the binary XML Android 12 and later write their settings in.
var abxMagic = []byte("ABX\x00")

var ssaidValueRe = regexp.MustCompile(`^[0-9a-fA-F]{1,64}$`)

type ssaidDoc struct {
	XMLName  xml.Name       `xml:"settings"`
	Attrs    []xml.Attr     `xml:",any,attr"`
	Settings []ssaidSetting `xml:"setting"`
}

type ssaidSetting struct {
	Attrs []xml.Attr `xml:",any,attr"`
}

func (s ssaidSetting) get(name string) string {
	for _, a := range s.Attrs {
		if a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}

func (s *ssaidSetting) set(name, value string) {
	for i, a := range s.Attrs {
		if a.Name.Local == name {
			s.Attrs[i].Value = value
			return
		}
	}
	s.Attrs = append(s.Attrs, xml.Attr{Name: xml.Name{Local: name}, Value: value})
}

func parseSSAID(raw []byte) (*ssaidDoc, error) {
	var doc ssaidDoc
	if err := xml.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("settings_ssaid.xml: %w", err)
	}
	return &doc, nil
}

func (d *ssaidDoc) value(pkg string) string {
	for _, s := range d.Settings {
		if s.get("package") == pkg {
			return s.get("value")
		}
	}
	return ""
}

// put gives pkg the value under its current user id. An app that had no
// entry yet gets one with the next free id.
func (d *ssaidDoc) put(pkg string, uid int, value string) {
	for i := range d.Settings {
		if d.Settings[i].get("package") == pkg {
			d.Settings[i].set("name", strconv.Itoa(uid))
			d.Settings[i].set("value", value)
			return
		}
	}
	next := 1
	for _, s := range d.Settings {
		if id, err := strconv.Atoi(s.get("id")); err == nil && id >= next {
			next = id + 1
		}
	}
	attr := func(name, value string) xml.Attr { return xml.Attr{Name: xml.Name{Local: name}, Value: value} }
	d.Settings = append(d.Settings, ssaidSetting{Attrs: []xml.Attr{
		attr("id", strconv.Itoa(next)), attr("name", strconv.Itoa(uid)), attr("value", value), attr("package", pkg),
		attr("defaultValue", value), attr("defaultSysSet", "true"), attr("tag", "null"),
	}})
}

func (d *ssaidDoc) bytes() ([]byte, error) {
	body, err := xml.MarshalIndent(d, "", "  ")
	if err != nil {
		return nil, err
	}
	return append([]byte("<?xml version='1.0' encoding='UTF-8' standalone='yes' ?>\n"), append(body, '\n')...), nil
}

// ssaidPath is where Android keeps the device IDs of the user whose shared
// storage is storage, user 0 unless the path names another.
func ssaidPath(storage string) string {
	user := "0"
	if rest, ok := strings.CutPrefix(strings.TrimRight(storage, "/"), "/storage/emulated/"); ok && rest != "" && strings.Trim(rest, "0123456789") == "" {
		user = rest
	}
	return "/data/system/users/" + user + "/settings_ssaid.xml"
}

func (e *Engine) ssaidFile() string {
	if e.SSAIDFile != "" {
		return e.SSAIDFile
	}
	return ssaidPath(e.Storage)
}

// loadSSAID reads the device ID file as plain XML, converting the binary
// form first. binary tells the caller which form to write back.
func (e *Engine) loadSSAID(ctx context.Context) (doc *ssaidDoc, binary bool, err error) {
	raw, err := os.ReadFile(e.ssaidFile())
	if err != nil {
		return nil, false, err
	}
	if !bytes.HasPrefix(raw, abxMagic) {
		doc, err = parseSSAID(raw)
		return doc, false, err
	}
	dir, err := os.MkdirTemp(e.Scratch, "ssaid-")
	if err != nil {
		return nil, true, err
	}
	defer os.RemoveAll(dir) //nolint:errcheck // scratch space
	in, out := filepath.Join(dir, "in.abx"), filepath.Join(dir, "out.xml")
	if err := os.WriteFile(in, raw, 0o600); err != nil {
		return nil, true, err
	}
	if _, err := e.Runner.Run(ctx, sysBin+"abx2xml", in, out); err != nil {
		return nil, true, err
	}
	plain, err := os.ReadFile(out) //nolint:gosec // G304: the file abx2xml just wrote into the engine's scratch folder
	if err != nil {
		return nil, true, err
	}
	doc, err = parseSSAID(plain)
	return doc, true, err
}

// readSSAID is the device ID Android keeps for pkg, "" when it keeps none.
func (e *Engine) readSSAID(ctx context.Context, pkg string) (string, error) {
	doc, _, err := e.loadSSAID(ctx)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return doc.value(pkg), nil
}

type ssaidEntry struct {
	pkg, label, value string
	uid               int
}

// queueSSAID remembers the device ID of an app for WriteSSAID. An app that is
// not installed is skipped, since an ID only makes sense for the app it was
// made for.
func (e *Engine) queueSSAID(ctx context.Context, app App, value string) {
	label := displayName(app)
	if !ssaidValueRe.MatchString(value) {
		e.note("%s: the backup holds no valid device ID, so it was left alone", label)
		return
	}
	uid, installed := e.installedUID(ctx, app)
	if !installed {
		e.note("%s: the device ID was not restored because the app is not installed", label)
		return
	}
	e.ssaid = append(e.ssaid, ssaidEntry{pkg: app.Package, label: label, value: value, uid: uid})
}

// WriteSSAID puts every device ID queued by the restores of this run into the
// system's file in one go and returns how many it wrote. Android keeps the
// values in memory, so they only hold once RestartInterface has run.
func (e *Engine) WriteSSAID(ctx context.Context) (int, error) {
	entries := e.ssaid
	e.ssaid = nil
	if len(entries) == 0 {
		return 0, nil
	}
	doc, binary, err := e.loadSSAID(ctx)
	if err != nil {
		return 0, fmt.Errorf("reading the device IDs: %w", err)
	}
	for _, en := range entries {
		doc.put(en.pkg, en.uid, en.value)
	}
	body, err := doc.bytes()
	if err != nil {
		return 0, err
	}
	if binary {
		if body, err = e.toBinary(ctx, body); err != nil {
			return 0, fmt.Errorf("writing the device IDs: %w", err)
		}
	}
	// The file is rewritten in place so its owner and security label stay.
	if err := os.WriteFile(e.ssaidFile(), body, 0o600); err != nil {
		return 0, fmt.Errorf("writing the device IDs: %w", err)
	}
	return len(entries), nil
}

func (e *Engine) toBinary(ctx context.Context, plain []byte) ([]byte, error) {
	dir, err := os.MkdirTemp(e.Scratch, "ssaid-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir) //nolint:errcheck // scratch space
	in, out := filepath.Join(dir, "in.xml"), filepath.Join(dir, "out.abx")
	if err := os.WriteFile(in, plain, 0o600); err != nil {
		return nil, err
	}
	if _, err := e.Runner.Run(ctx, sysBin+"xml2abx", in, out); err != nil {
		return nil, err
	}
	return os.ReadFile(out) //nolint:gosec // G304: the file xml2abx just wrote into the engine's scratch folder
}

// RestartInterface restarts the Android runtime, which reloads the device IDs
// from the file. Restarting the zygote service through init's own control
// property works on every version from Android 11 to 16 for any root, without
// a tool of one root manager, and init starts the service again by itself, so
// the phone cannot be left without an interface when the engine dies with the
// apps it shares a process group with. The call comes last in a run for the
// same reason.
func (e *Engine) RestartInterface(ctx context.Context) error {
	if _, err := e.Runner.Run(ctx, sysBin+"setprop", "ctl.restart", "zygote"); err != nil {
		return fmt.Errorf("restarting the Android interface: %w", err)
	}
	return nil
}
