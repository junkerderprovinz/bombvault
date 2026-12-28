package androidapps

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// recordsClass is the program in the app's APK that reads and writes the
// messages, calls, contacts and calendars through Android's own providers.
const recordsClass = "bombvault.halleluja.design.Records"

// RecordParts are the messages, calls, contacts and calendars of the phone,
// which Android hands out through its providers.
var RecordParts = []Part{PartMessages, PartCalls, PartContacts, PartCalendar}

// accountParts are the records that accounts on the phone can hold too.
var accountParts = []Part{PartContacts, PartCalendar}

// phoneParts belong to the phone itself. Each goes by its own name where an
// app's package would stand, and no real package has a name without a dot.
var phoneParts = append([]Part{PartWifi}, RecordParts...)

var phoneLabels = map[Part]string{PartWifi: "Wi-Fi", PartMessages: "SMS", PartCalls: "Call log", PartContacts: "Contacts", PartCalendar: "Calendar"}

// PhoneApp stands in for an app where part of the phone itself goes through the
// same run, versions and keep rule as an app's parts.
func PhoneApp(part Part) App { return App{Package: string(part), Label: phoneLabels[part]} }

// OfPhone is whether pkg names a part of the phone itself instead of an app.
func OfPhone(pkg string) bool { return slices.Contains(phoneParts, Part(pkg)) }

// ParseRecords turns names into the parts they stand for.
func ParseRecords(names []string) ([]Part, error) { return parseRecords(names, RecordParts) }

// ParseAccounts is ParseRecords for the records a backup reads from accounts too.
func ParseAccounts(names []string) ([]Part, error) { return parseRecords(names, accountParts) }

func parseRecords(names []string, known []Part) ([]Part, error) {
	var out []Part
	for _, n := range names {
		if !slices.Contains(known, Part(n)) {
			return nil, fmt.Errorf("unknown records %q", n)
		}
		if !slices.Contains(out, Part(n)) {
			out = append(out, Part(n))
		}
	}
	return out, nil
}

func (e *Engine) backupRecords(ctx context.Context, part Part) (PartResult, error) {
	dir, err := os.MkdirTemp(e.Scratch, "records-")
	if err != nil {
		return PartResult{}, err
	}
	defer os.RemoveAll(dir) //nolint:errcheck // scratch space
	file := filepath.Join(dir, "export.json")
	n, err := e.records(ctx, "export", part, file)
	if err != nil {
		return PartResult{}, err
	}
	if n == 0 {
		return PartResult{Skipped: true}, nil
	}
	body, err := os.ReadFile(file) //nolint:gosec // G304: the file the helper just wrote into the engine's scratch folder
	if err != nil {
		return PartResult{}, err
	}
	return e.backupScratchFile(ctx, filepath.Join(e.Scratch, "records"), string(part)+".json", body, Tags(string(part), part))
}

// restoreRecords adds what the phone does not have yet and changes nothing that
// is there.
func (e *Engine) restoreRecords(ctx context.Context, part Part, snapshot string) error {
	body, err := e.restoreScratchFile(ctx, snapshot, string(part)+".json")
	if err != nil {
		return err
	}
	dir, err := os.MkdirTemp(e.Scratch, "records-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir) //nolint:errcheck // scratch space
	file := filepath.Join(dir, "import.json")
	if err := os.WriteFile(file, body, 0o600); err != nil {
		return err
	}
	_, err = e.records(ctx, "import", part, file)
	return err
}

// records exports records to file or imports them from it and returns how many
// were read or added. The helper prints that number as its last line.
func (e *Engine) records(ctx context.Context, verb string, part Part, file string) (int, error) {
	if e.RecordsSocket != "" {
		return e.askApp(ctx, verb, part, file)
	}
	args := []string{"-Djava.class.path=" + e.APK, "/system/bin", recordsClass, verb, string(part), file}
	if slices.Contains(e.Accounts, part) {
		args = append(args, "accounts")
	}
	out, err := e.Runner.Run(ctx, sysBin+"app_process", args...)
	if err != nil {
		return 0, err
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	n, err := strconv.Atoi(strings.TrimSpace(lines[len(lines)-1]))
	if err != nil {
		return 0, fmt.Errorf("the helper did not say how many %s it found", phoneLabels[part])
	}
	return n, nil
}

// askApp is records on a phone without root, where only the Android app itself
// holds the permissions for them.
func (e *Engine) askApp(ctx context.Context, verb string, part Part, file string) (int, error) {
	conn, err := new(net.Dialer).DialContext(ctx, "unix", e.RecordsSocket)
	if err != nil {
		return 0, fmt.Errorf("the app cannot be reached: %w", err)
	}
	defer conn.Close() //nolint:errcheck // the answer is read or lost by then
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()

	var answer struct {
		Count *int   `json:"count"`
		Error string `json:"error"`
	}
	err = json.NewEncoder(conn).Encode(map[string]any{"verb": verb, "kind": string(part), "file": file, "accounts": slices.Contains(e.Accounts, part)})
	if err == nil {
		err = json.NewDecoder(conn).Decode(&answer)
	}
	switch {
	case err != nil && ctx.Err() != nil:
		return 0, ctx.Err()
	case err != nil:
		return 0, fmt.Errorf("the app did not answer: %w", err)
	case answer.Error != "":
		return 0, errors.New(answer.Error)
	case answer.Count == nil:
		return 0, fmt.Errorf("the app did not say how many %s it found", phoneLabels[part])
	}
	return *answer.Count, nil
}
