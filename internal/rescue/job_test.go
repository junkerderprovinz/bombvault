package rescue

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/diskimage/linuxdisk"
)

func TestARestoreJobCarriesItsNotesByCodeToTheScreen(t *testing.T) {
	b, err := json.Marshal(JobView{ID: "j", Phase: "done", Notes: []linuxdisk.Note{{Code: linuxdisk.NoteFirmwareFallback, Text: "fallback"}}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"notes":[{"code":"firmware-fallback","text":"fallback"}]`) {
		t.Errorf("job reads %s", b)
	}
	b, _ = json.Marshal(JobView{ID: "j", Phase: "write"})
	if strings.Contains(string(b), "notes") {
		t.Errorf("a job without notes reads %s", b)
	}
}
