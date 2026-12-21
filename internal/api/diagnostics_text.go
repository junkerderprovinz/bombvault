package api

import (
	"strconv"
	"strings"
	"unicode/utf8"
)

// reportBudget keeps the bug report inside one GitHub issue, whose body holds
// 65,536 characters and shares them with the other fields of the bug form.
const reportBudget = 50_000

// partCaps bound each part of the report, so a long one cannot crowd out the
// rest. The log has none: it takes what the others leave, newest lines first.
var partCaps = map[string]int{
	"system.json":    4000,
	"process.json":   6000,
	"cpu-top.txt":    2000,
	"goroutines.txt": 5000,
	"heap.txt":       2000,
	"tools.json":     1000,
	"state.json":     4000,
	"mcp.json":       600,
	"spike.json":     1500,
	"settings.json":  4000,
	"dbdump.json":    1500,
	"zfs.json":       1500,
	"runs.json":      5000,
	"anomalies.json": 1500,
	"scheduler.json": 800,
}

// reportText is the bug report as one text to paste into an issue: the
// summary, then each part folded away under its name, in order.
func reportText(summary string, parts []diagFile) string {
	var b strings.Builder
	b.WriteString(strings.TrimRight(summary, "\n"))
	b.WriteString("\n\n")
	b.WriteString(aboutText())
	var log *diagFile
	for i, p := range parts {
		limit, ok := partCaps[p.Name]
		if !ok {
			log = &parts[i]
			continue
		}
		b.WriteString(folded(p.Name, headOf(string(p.Data), limit)))
	}
	if log != nil {
		room := reportBudget - b.Len() - len(folded(log.Name, ""))
		part := folded(log.Name, tailOf(string(log.Data), room))
		// A fence lengthened by backticks in the log costs a few bytes more.
		if over := b.Len() + len(part) - reportBudget; over > 0 {
			part = folded(log.Name, tailOf(string(log.Data), room-over))
		}
		b.WriteString(part)
	}
	return b.String()
}

// aboutText says what the report is and what it leaves out.
func aboutText() string {
	var b strings.Builder
	b.WriteString("This is a bug report, not a backup of the configuration. Do not restore from it. ")
	b.WriteString("The log holds the recent output of this process and starts empty after a restart, so for a run before it look at the container's log with docker logs.\n\n")
	b.WriteString("Left out on purpose:\n\n")
	for _, s := range diagRemoved() {
		b.WriteString("- " + s + "\n")
	}
	b.WriteString("\n")
	return b.String()
}

// folded is one part, closed until a reader opens it. Its fence is longer
// than any run of backticks inside, so the part cannot end it early.
func folded(name, body string) string {
	fence := "```"
	for strings.Contains(body, fence) {
		fence += "`"
	}
	lang := "text"
	if strings.HasSuffix(name, ".json") {
		lang = "json"
	}
	return "<details><summary>" + name + ": " + diagAbout[name] + "</summary>\n\n" +
		fence + lang + "\n" + body + "\n" + fence + "\n\n</details>\n\n"
}

// headOf keeps the start of s within limit bytes, ending on a whole line.
func headOf(s string, limit int) string {
	if len(s) <= limit {
		return s
	}
	note := "\n[the rest, " + strconv.Itoa(len(s)) + " bytes in all, left out]"
	cut := max(limit-len(note), 0)
	if i := strings.LastIndexByte(s[:cut], '\n'); i > 0 {
		cut = i
	}
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut] + note
}

// tailOf keeps the end of s within room bytes, starting on a whole line.
func tailOf(s string, room int) string {
	if len(s) <= room {
		return s
	}
	const note = "[older lines left out]\n"
	start := len(s) - max(room-len(note), 0)
	if i := strings.IndexByte(s[start:], '\n'); i >= 0 {
		start += i + 1
	}
	for start < len(s) && !utf8.RuneStart(s[start]) {
		start++
	}
	return note + s[start:]
}
