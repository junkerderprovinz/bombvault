package api

import (
	"context"
	"fmt"
	"net/http"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/spike"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

// Above these an idle instance is not idle any more.
const (
	idleCPUPercent = 50
	manyGoroutines = 2000
	manyOpenFiles  = 1000
)

// The summary counts failures among the newest summaryRunsWindow runs and
// lists the summaryTopCount busiest functions.
const (
	summaryRunsWindow = 50
	summaryTopCount   = 10
)

// diagFacts is what the summary is written from, gathered once for the
// bundle and its members alike.
type diagFacts struct {
	cpu      cpuReading
	system   diagSystem
	process  diagProcess
	tools    diagTools
	state    diagState
	settings store.Settings
	// runs are the newest runs with their errors scrubbed.
	runs        []runView
	runsErr     error
	spikeChecks any
	spikeOK     bool
}

func (h *Handler) gatherFacts(ctx context.Context, window time.Duration) diagFacts {
	f := diagFacts{cpu: measureCPU(window)}
	f.system = h.systemDiagnostics(ctx, f.cpu)
	f.process = processDiagnostics(f.cpu)
	f.tools = h.toolsDiagnostics(ctx)

	h.spikeMu.RLock()
	ran := h.spikeRan
	f.spikeChecks, f.spikeOK = h.spikeChecks, h.spikeAllOK
	h.spikeMu.RUnlock()
	if !ran {
		f.spikeChecks, f.spikeOK = h.runSpikeAndCache()
	}

	f.settings, _ = h.store.GetSettings()
	runs, err := h.store.ListRuns(200)
	f.runsErr = err
	for i := range runs {
		runs[i].Error = scrubSecrets(shareableRunError(runs[i].Kind, runs[i].Error))
	}
	f.runs = h.runViews(runs)
	for i := range f.runs {
		f.runs[i].StartedViaLabel = ""
	}
	f.state = h.stateDiagnostics(ctx, f.settings, runs)
	return f
}

// summaryText is summary.md: what a person pastes into the issue, short
// enough to read there and plain enough to need no file.
func (f diagFacts) summaryText() string {
	var b strings.Builder
	line := func(format string, a ...any) { fmt.Fprintf(&b, "- "+format+"\n", a...) }
	sys, proc := f.system, f.process

	b.WriteString("## BombVault diagnostics\n\n")
	line("Version: %s (%s, %s/%s)", Version, proc.GoVersion, runtime.GOOS, runtime.GOARCH)
	line("Platform: %s", joinSet(sys.Platform, sys.HostVersion, prefixed("kernel ", sys.Kernel)))
	line("Hardware: %d CPUs%s, %s memory, %s available", sys.CPUs, prefixed(", ", sys.CPUModel), bytesText(sys.MemTotalBytes), bytesText(sys.MemAvailableBytes))
	line("Container: %s", f.containerText())
	line("Uptime: %s", time.Duration(proc.UptimeSeconds*int64(time.Second)))
	line("CPU now, over %s: BombVault %s, its container %s, the whole host %s", f.cpu.Window, percentText(f.cpu.ProcessPercent), percentText(f.cpu.ContainerPercent), percentText(f.cpu.HostBusyPercent))
	line("Memory now: %s resident, Go heap %s, %s GC cycles", bytesText(proc.RSSBytes), bytesText(int64(proc.Runtime["/memory/classes/heap/objects:bytes"])), strconv.FormatFloat(proc.Runtime["/gc/cycles/total:gc-cycles"], 'f', 0, 64))
	line("Goroutines: %d, threads %d, open files %d, GOMAXPROCS %d", proc.Goroutines, proc.Threads, proc.OpenFiles, proc.GOMAXPROCS)
	line("Jobs running: %d", f.state.Jobs.Running)
	line("Failed runs: %s", f.failedRunsText())
	line("Docker: %s", f.dockerText())
	line("Backup locations: %s", f.locationsText())
	line("Pairing: %s", f.groupText())
	line("mDNS: %s", either(f.state.MDNS.Running, "announcing", "off"))

	b.WriteString("\n### Where the CPU time goes\n\n")
	if len(f.cpu.Top) == 0 {
		b.WriteString(strings.SplitN(cpuTopText(f.cpu), "\n", 2)[1])
	} else {
		b.WriteString("```\n")
		top := f.cpu
		top.Top = top.Top[:min(summaryTopCount, len(top.Top))]
		b.WriteString(cpuTopText(top))
		b.WriteString("```\n")
	}

	b.WriteString("\n### What looks wrong\n\n")
	wrong := f.wrongs()
	if len(wrong) == 0 {
		b.WriteString("Nothing stands out.\n")
	}
	for _, w := range wrong {
		b.WriteString("- " + w + "\n")
	}
	return b.String()
}

func (f diagFacts) containerText() string {
	c, cg := f.system.Container, f.system.Cgroup
	if c.Runtime == "none" {
		return "none"
	}
	cpu := "no CPU limit"
	if cg.CPULimit > 0 {
		cpu = "CPU limit " + strconv.FormatFloat(cg.CPULimit, 'f', -1, 64)
	}
	mem := "no memory limit"
	if cg.MemoryMax != "" && cg.MemoryMax != "max" {
		if n, err := strconv.ParseInt(cg.MemoryMax, 10, 64); err == nil {
			mem = "memory limit " + bytesText(n)
		}
	}
	return joinSet(c.Runtime, prefixed("network ", c.NetworkMode), cpu, mem)
}

func (f diagFacts) failedRunsText() string {
	if f.runsErr != nil {
		return "unknown, " + scrubSecrets(f.runsErr.Error())
	}
	failed, newest := 0, ""
	for i, r := range f.runs {
		if i == summaryRunsWindow {
			break
		}
		if r.Status != "failed" {
			continue
		}
		failed++
		if newest == "" {
			newest = fmt.Sprintf(", the newest on %s: %s %s: %s",
				time.Unix(r.StartedAt, 0).Format("2006-01-02 15:04"), r.Kind, r.Target, firstLine(r.Error))
		}
	}
	return fmt.Sprintf("%d of the last %d%s", failed, min(summaryRunsWindow, len(f.runs)), newest)
}

func (f diagFacts) dockerText() string {
	d := f.tools.Docker
	if !d.Reachable {
		return "not reachable, " + d.Error
	}
	return fmt.Sprintf("reachable, %d containers", d.Containers)
}

func (f diagFacts) locationsText() string {
	checked, reached := 0, 0
	for _, loc := range f.state.Locations {
		for _, r := range loc.Repos {
			if r.Checked {
				checked++
			}
			if r.Reachable {
				reached++
			}
		}
	}
	return fmt.Sprintf("%d of %d checked answer", reached, checked)
}

func (f diagFacts) groupText() string {
	g := f.state.Group
	if !g.Active {
		return "off"
	}
	return fmt.Sprintf("on, relay %s, %d members, %d in reach", either(g.RelayConnected, "connected", "not connected"), g.Members, g.InReach)
}

// wrongs are the readings that stand out, each as a sentence.
func (f diagFacts) wrongs() []string {
	var out []string
	if p := f.cpu.ProcessPercent; p != nil && *p >= idleCPUPercent && f.state.Jobs.Running == 0 {
		out = append(out, fmt.Sprintf("BombVault used %s CPU while no job ran.", percentText(p)))
	}
	if p := f.cpu.HostBusyPercent; p != nil && *p >= 90 {
		out = append(out, fmt.Sprintf("The host's CPUs were %s busy.", percentText(p)))
	}
	if n := f.process.Goroutines; n >= manyGoroutines {
		out = append(out, fmt.Sprintf("%d goroutines run, far more than an idle instance needs.", n))
	}
	if n := f.process.OpenFiles; n >= manyOpenFiles {
		out = append(out, fmt.Sprintf("%d files are open.", n))
	}
	if limit, err := strconv.ParseInt(f.system.Cgroup.MemoryMax, 10, 64); err == nil && limit > 0 {
		if used, err := strconv.ParseInt(f.system.Cgroup.MemoryCurrent, 10, 64); err == nil && used*10 >= limit*9 {
			out = append(out, fmt.Sprintf("The container uses %s of its %s memory limit.", bytesText(used), bytesText(limit)))
		}
	}
	if n, _ := strconv.ParseInt(f.system.Cgroup.CPUStat["nr_throttled"], 10, 64); n > 0 {
		out = append(out, fmt.Sprintf("The CPU limit held the container back %d times.", n))
	}
	if !f.spikeOK {
		out = append(out, "The host check failed: "+failedChecks(f.spikeChecks)+".")
	}
	if !f.tools.Docker.Reachable {
		out = append(out, "Docker does not answer.")
	}
	if f.tools.Restic == nil {
		out = append(out, "restic did not say its version.")
	}
	if f.state.Group.Active && !f.state.Group.RelayConnected {
		out = append(out, "The pairing is on, but the relay is not connected.")
	}
	if f.state.MDNS.Error != "" {
		out = append(out, "mDNS failed: "+f.state.MDNS.Error)
	}
	// A folder nothing was written to yet is missing on every new install.
	backedUp := slices.ContainsFunc(f.runs, func(r runView) bool { return r.Status == "success" })
	for _, loc := range f.state.Locations {
		for _, r := range loc.Repos {
			if r.Checked && !r.Reachable && (backedUp || r.Error != errNoFolder.Error()) {
				out = append(out, fmt.Sprintf("The backup location %s cannot be reached: %s.", r.Location, r.Error))
			}
		}
	}
	if f.cpu.ProfileErr != "" {
		out = append(out, "No CPU profile: "+f.cpu.ProfileErr)
	}
	return out
}

func failedChecks(checks any) string {
	list, ok := checks.([]spike.Check)
	if !ok {
		return "see spike.json"
	}
	var names []string
	for _, c := range list {
		if !c.OK && !c.BestEffort {
			names = append(names, c.Name)
		}
	}
	if len(names) == 0 {
		return "see spike.json"
	}
	return strings.Join(names, ", ")
}

func percentText(p *float64) string {
	if p == nil {
		return "unknown"
	}
	return strconv.FormatFloat(*p, 'f', 1, 64) + " %"
}

func bytesText(n int64) string {
	if n <= 0 {
		return "unknown"
	}
	const unit = 1024
	if n < unit {
		return strconv.FormatInt(n, 10) + " B"
	}
	div, exp := int64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	return strconv.FormatFloat(float64(n)/float64(div), 'f', 1, 64) + " " + "KMGTPE"[exp:exp+1] + "iB"
}

func either(on bool, yes, no string) string {
	if on {
		return yes
	}
	return no
}

func prefixed(prefix, s string) string {
	if s == "" {
		return ""
	}
	return prefix + s
}

// joinSet joins the parts that are not empty with commas.
func joinSet(parts ...string) string {
	var out []string
	for _, p := range parts {
		if p != "" {
			out = append(out, p)
		}
	}
	return strings.Join(out, ", ")
}

func firstLine(s string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(s), "\n")
	return line
}

// handleDiagnosticsSummary answers with summary.md alone, over a shorter CPU
// window, for the copy button beside the download.
// GET /api/diagnostics/summary
func (h *Handler) handleDiagnosticsSummary(w http.ResponseWriter, r *http.Request) {
	if !h.requireSignIn(w, r, "copying the diagnostics summary") {
		return
	}
	f := h.gatherFacts(r.Context(), diagSummaryWindow)
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"summary": f.summaryText()}))
}
