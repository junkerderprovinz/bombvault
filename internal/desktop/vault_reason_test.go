package desktop

import (
	"strings"
	"testing"
)

func TestTheLatestErrorComesFromTheEventData(t *testing.T) {
	xml := `<Event xmlns="http://schemas.microsoft.com/win/2004/08/events/event"><System><Provider Name="BombVault Vault"/></System>` +
		`<EventData><Data>listen tcp 127.0.0.1:24731: bind: forbidden</Data></EventData></Event>`
	if got := eventMessage([]byte(xml)); got != "listen tcp 127.0.0.1:24731: bind: forbidden" {
		t.Errorf("eventMessage = %q", got)
	}
}

func TestNoEventGivesNoReason(t *testing.T) {
	if got := eventMessage(nil); got != "" {
		t.Errorf("eventMessage of nothing = %q, want empty", got)
	}
	if got := eventMessage([]byte("not xml")); got != "" {
		t.Errorf("eventMessage of junk = %q, want empty", got)
	}
}

func TestAReasonIsShortAndOnOneLine(t *testing.T) {
	got := reasonText("first line\nsecond line\n" + strings.Repeat("x", 500))
	if strings.Contains(got, "\n") || len([]rune(got)) > 300 {
		t.Errorf("reasonText = %d runes with a line break %v", len([]rune(got)), strings.Contains(got, "\n"))
	}
}
