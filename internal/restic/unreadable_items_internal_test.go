package restic

import (
	"encoding/json"
	"fmt"
	"runtime"
	"strings"
	"testing"
)

func TestTheSkippedFilesAreNamedUpToALimitAndCounted(t *testing.T) {
	var lines []string
	for i := range maxUnreadableItems + 2 {
		lines = append(lines, fmt.Sprintf(`{"message_type":"error","error":{"message":"open /data/f%d: permission denied"},"during":"archival","item":"/data/f%d"}`, i, i))
	}
	lines = append(lines, lines[0], "Warning: at least one source file could not be read")

	got := unreadableItems(strings.Join(lines, "\n"))
	if !strings.Contains(got, "/data/f0") || !strings.Contains(got, fmt.Sprintf("/data/f%d", maxUnreadableItems-1)) {
		t.Fatalf("reason = %q, want the first files named", got)
	}
	if strings.Contains(got, fmt.Sprintf("/data/f%d", maxUnreadableItems)) || !strings.HasSuffix(got, "(+2 more)") {
		t.Fatalf("reason = %q, want the rest counted", got)
	}
	if unreadableItems("Warning: at least one source file could not be read") != "" {
		t.Fatal("a stderr without error objects named files")
	}
}

// restic 0.20.0 on Windows passes over a name that ends in a dot or a space.
// Its message names the file without that ending, behind the long path
// prefix, in the language of Windows.
func TestAFileTheScanPassedOverIsNamedAsItIs(t *testing.T) {
	for _, c := range []struct{ msg, item, virtual string }{
		{
			msg:     `GetFileAttributesEx \\?\C:\Users\Anna\src\endet mit punkt: Das System kann die angegebene Datei nicht finden.`,
			item:    `C:\Users\Anna\src\endet mit punkt.`,
			virtual: "/C/Users/Anna/src/endet mit punkt.",
		},
		{
			msg:     `GetFileAttributesEx \\?\C:\Users\Anna\src\endet mit leer: Das System kann die angegebene Datei nicht finden.`,
			item:    `C:\Users\Anna\src\endet mit leer `,
			virtual: "/C/Users/Anna/src/endet mit leer ",
		},
	} {
		var e restoreJSONError
		e.MessageType, e.Error.Message, e.During, e.Item = "error", c.msg, "scan", c.item
		line, err := json.Marshal(e)
		if err != nil {
			t.Fatal(err)
		}
		want := c.item
		if runtime.GOOS == "windows" {
			want = c.virtual
		}
		if got := unreadableItems(string(line)); got != want {
			t.Errorf("reason = %q, want %q", got, want)
		}
	}
}

func TestTheFilesInUseAreSplitOffTheOtherSkippedFiles(t *testing.T) {
	for _, c := range []struct {
		unreadable string
		inUse      []string
		rest       string
	}{
		{"open /data/a: permission denied", nil, "open /data/a: permission denied"},
		{"/C/x/a.db" + inUseSuffix + "; open /data/b: permission denied (+2 more)", []string{"/C/x/a.db"}, "open /data/b: permission denied (+2 more)"},
		{"/C/x/a.db" + inUseSuffix + "; /C/x/b.db" + inUseSuffix, []string{"/C/x/a.db", "/C/x/b.db"}, ""},
		{"/C/x/a.db" + inUseSuffix + " (+1 more)", []string{"/C/x/a.db"}, "(+1 more)"},
	} {
		inUse, rest := FilesInUse(c.unreadable)
		if strings.Join(inUse, "|") != strings.Join(c.inUse, "|") || rest != c.rest {
			t.Errorf("FilesInUse(%q) = %q, %q, want %q, %q", c.unreadable, inUse, rest, c.inUse, c.rest)
		}
	}
}
