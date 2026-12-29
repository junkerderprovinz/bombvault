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

// backupRecords backs up everything the export leaves in the folder of its
// file, which for messages includes their pictures.
func (e *Engine) backupRecords(ctx context.Context, part Part) (PartResult, error) {
	dir := filepath.Join(e.Scratch, "records")
	// A run that was killed leaves its files behind.
	if err := os.RemoveAll(dir); err != nil {
		return PartResult{}, err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return PartResult{}, err
	}
	defer os.RemoveAll(dir) //nolint:errcheck // scratch space
	moved, err := e.records(ctx, "export", part, filepath.Join(dir, string(part)+".json"))
	if err != nil {
		return PartResult{}, err
	}
	if *moved.Count == 0 {
		return PartResult{Skipped: true}, nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return PartResult{}, err
	}
	files := make([]string, len(entries))
	for i, entry := range entries {
		files[i] = filepath.Join(dir, entry.Name())
	}
	res, err := e.Repo.Backup(ctx, files, Tags(string(part), part), nil)
	if err != nil {
		return PartResult{}, err
	}
	return PartResult{Snapshot: res.SnapshotID, Bytes: res.Bytes, Unread: moved.Unread}, nil
}

// restoreRecords adds what the phone does not have yet and changes nothing that
// is there.
func (e *Engine) restoreRecords(ctx context.Context, part Part, snapshot string) error {
	return e.withRestored(ctx, snapshot, string(part)+".json", func(file string) error {
		moved, err := e.records(ctx, "import", part, file)
		if err == nil && moved.Unread > 0 {
			e.note("%s: attachments missing in the backup: %d", phoneLabels[part], moved.Unread)
		}
		return err
	})
}

// movedRecords is what the helper or the app answers.
type movedRecords struct {
	// Count is how many records were read or added.
	Count *int `json:"count"`
	// Unread is how many attachments of them the phone could not read when
	// they were backed up.
	Unread int `json:"unread"`
	// Missing is how many bytes the phone has too few for the attachments.
	Missing int64  `json:"missing"`
	Error   string `json:"error"`
}

// NoRoomError is a phone without the space to lay down the attachments of its
// messages for the backup.
type NoRoomError struct {
	// Missing is how many bytes more it takes.
	Missing int64
}

func (e NoRoomError) Error() string {
	return fmt.Sprintf("the phone has no room for the attachments of the messages, %d MB more is needed", (e.Missing+999_999)/1_000_000)
}

func (m movedRecords) err() error {
	if m.Missing > 0 {
		return NoRoomError{m.Missing}
	}
	if m.Error != "" {
		return errors.New(m.Error)
	}
	return nil
}

// records exports records to file or imports them from it. The helper answers
// with its last line.
func (e *Engine) records(ctx context.Context, verb string, part Part, file string) (movedRecords, error) {
	if e.RecordsSocket != "" {
		return e.askApp(ctx, verb, part, file)
	}
	args := []string{"-Djava.class.path=" + e.APK, "/system/bin", recordsClass, verb, string(part), file}
	if slices.Contains(e.Accounts, part) {
		args = append(args, "accounts")
	}
	out, err := e.Runner.Run(ctx, sysBin+"app_process", args...)
	if err != nil {
		return movedRecords{}, err
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	var moved movedRecords
	err = json.Unmarshal([]byte(lines[len(lines)-1]), &moved)
	if failed := moved.err(); failed != nil {
		return movedRecords{}, failed
	}
	if err != nil || moved.Count == nil {
		return movedRecords{}, fmt.Errorf("the helper did not say how many %s it found", phoneLabels[part])
	}
	return moved, nil
}

// askApp is records on a phone without root, where only the Android app itself
// holds the permissions for them.
func (e *Engine) askApp(ctx context.Context, verb string, part Part, file string) (movedRecords, error) {
	conn, err := new(net.Dialer).DialContext(ctx, "unix", e.RecordsSocket)
	if err != nil {
		return movedRecords{}, fmt.Errorf("the app cannot be reached: %w", err)
	}
	defer conn.Close() //nolint:errcheck // the answer is read or lost by then
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()

	var moved movedRecords
	err = json.NewEncoder(conn).Encode(map[string]any{"verb": verb, "kind": string(part), "file": file, "accounts": slices.Contains(e.Accounts, part)})
	if err == nil {
		err = json.NewDecoder(conn).Decode(&moved)
	}
	switch {
	case err != nil && ctx.Err() != nil:
		return movedRecords{}, ctx.Err()
	case err != nil:
		return movedRecords{}, fmt.Errorf("the app did not answer: %w", err)
	case moved.err() != nil:
		return movedRecords{}, moved.err()
	case moved.Count == nil:
		return movedRecords{}, fmt.Errorf("the app did not say how many %s it found", phoneLabels[part])
	}
	return moved, nil
}
