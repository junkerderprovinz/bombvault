package desktop

import (
	"encoding/xml"
	"strings"
)

const reasonLimit = 300

// eventMessage is the text of the one event wevtutil printed as XML.
func eventMessage(raw []byte) string {
	var ev struct {
		Data []string `xml:"EventData>Data"`
	}
	if err := xml.Unmarshal(raw, &ev); err != nil || len(ev.Data) == 0 {
		return ""
	}
	return reasonText(ev.Data[0])
}

// reasonText fits an error into the one short line the interface shows.
func reasonText(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > reasonLimit {
		return string(r[:reasonLimit-1]) + "…"
	}
	return s
}
