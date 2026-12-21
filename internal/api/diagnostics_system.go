package api

import (
	"bufio"
	"context"
	"errors"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
)

// diagMountWait bounds the free-space probe of one mount: a network share
// whose server is gone can hold statfs for minutes, and a stuck host is often
// why the bundle is being written.
const diagMountWait = 2 * time.Second

// diagMountCap bounds the mount list on a host that mounts a share per user.
const diagMountCap = 200

// pseudoFS are the filesystems that hold no data anyone backs up.
var pseudoFS = []string{
	"autofs", "binfmt_misc", "bpf", "cgroup", "cgroup2", "configfs", "debugfs", "devpts",
	"devtmpfs", "fusectl", "hugetlbfs", "mqueue", "nsfs", "proc", "pstore", "securityfs",
	"sysfs", "tracefs",
}

type diagSystem struct {
	OS                string          `json:"os"`
	Arch              string          `json:"arch"`
	Distro            string          `json:"distro,omitempty"`
	Kernel            string          `json:"kernel,omitempty"`
	Platform          string          `json:"platform"`
	HostVersion       string          `json:"hostVersion,omitempty"`
	CPUModel          string          `json:"cpuModel,omitempty"`
	CPUs              int             `json:"cpus"`
	MemTotalBytes     int64           `json:"memTotalBytes,omitempty"`
	MemAvailableBytes int64           `json:"memAvailableBytes,omitempty"`
	SwapTotalBytes    int64           `json:"swapTotalBytes,omitempty"`
	SwapFreeBytes     int64           `json:"swapFreeBytes,omitempty"`
	HostCPUBusyNow    *float64        `json:"hostCpuBusyPercentNow,omitempty"`
	ContainerCPUNow   *float64        `json:"containerCpuPercentNow,omitempty"`
	Container         diagContainer   `json:"container"`
	Cgroup            diagCgroup      `json:"cgroup"`
	Interfaces        []diagInterface `json:"interfaces"`
	Mounts            []diagMount     `json:"mounts"`
}

type diagContainer struct {
	// Runtime is docker, podman, kubernetes, or none outside a container.
	Runtime     string   `json:"runtime"`
	NetworkMode string   `json:"networkMode,omitempty"`
	Networks    []string `json:"networks,omitempty"`
}

// diagCgroup holds the container's limits as the kernel words them, "max"
// for none.
type diagCgroup struct {
	Version       int               `json:"version,omitempty"`
	CPULimit      float64           `json:"cpuLimit"`
	CPUMax        string            `json:"cpuMax,omitempty"`
	MemoryMax     string            `json:"memoryMax,omitempty"`
	MemoryHigh    string            `json:"memoryHigh,omitempty"`
	MemoryCurrent string            `json:"memoryCurrent,omitempty"`
	PidsMax       string            `json:"pidsMax,omitempty"`
	PidsCurrent   string            `json:"pidsCurrent,omitempty"`
	CPUStat       map[string]string `json:"cpuStat,omitempty"`
}

type diagInterface struct {
	Name      string   `json:"name"`
	Up        bool     `json:"up"`
	MTU       int      `json:"mtu"`
	Addresses []string `json:"addresses"`
}

type diagMount struct {
	Path       string `json:"path"`
	FSType     string `json:"fsType"`
	TotalBytes uint64 `json:"totalBytes,omitempty"`
	FreeBytes  uint64 `json:"freeBytes,omitempty"`
	// Error says why the room is missing, such as a share that did not
	// answer in time.
	Error string `json:"error,omitempty"`
}

func (h *Handler) systemDiagnostics(ctx context.Context, cpu cpuReading) diagSystem {
	out := diagSystem{
		OS:              runtime.GOOS,
		Arch:            runtime.GOARCH,
		Distro:          osRelease(),
		Kernel:          readTrimmed(filepath.Join(procDir, "sys", "kernel", "osrelease")),
		Platform:        string(h.svc.platformFn().Kind()),
		HostVersion:     unraidVersion(h.cfg.FlashDir),
		CPUs:            runtime.NumCPU(),
		HostCPUBusyNow:  cpu.HostBusyPercent,
		ContainerCPUNow: cpu.ContainerPercent,
		Container:       h.containerDiagnostics(ctx),
		Cgroup:          cgroupDiagnostics(cpu.CPULimit),
		Interfaces:      interfaceDiagnostics(),
		Mounts:          mountDiagnostics(),
	}
	out.CPUModel, out.CPUs = cpuModel(out.CPUs)
	mem := meminfo()
	out.MemTotalBytes, out.MemAvailableBytes = mem["MemTotal"], mem["MemAvailable"]
	out.SwapTotalBytes, out.SwapFreeBytes = mem["SwapTotal"], mem["SwapFree"]
	return out
}

func readTrimmed(path string) string {
	b, err := os.ReadFile(path) //nolint:gosec // G304: fixed files below /proc, /sys and /etc
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// osRelease is the pretty name of the system the binary runs on: the image's
// own inside a container.
func osRelease() string {
	for _, line := range strings.Split(readTrimmed("/etc/os-release"), "\n") {
		if v, ok := strings.CutPrefix(line, "PRETTY_NAME="); ok {
			return strings.Trim(v, `"`)
		}
	}
	return ""
}

// unraidVersion reads the release from the head of the flash drive's
// changes.txt, "# Version 7.4.1 2026-12-01".
func unraidVersion(flash string) string {
	if flash == "" {
		return ""
	}
	f, err := os.Open(filepath.Join(flash, "changes.txt")) //nolint:gosec // G304: a fixed file on the mounted flash
	if err != nil {
		return ""
	}
	defer f.Close() //nolint:errcheck // read-only handle
	sc := bufio.NewScanner(f)
	if !sc.Scan() {
		return ""
	}
	if v, ok := strings.CutPrefix(sc.Text(), "# Version "); ok {
		if version, _, _ := strings.Cut(v, " "); version != "" {
			return "Unraid " + version
		}
	}
	return ""
}

// cpuModel names the processor and counts the CPUs /proc/cpuinfo lists,
// falling back to fallback where it lists none.
func cpuModel(fallback int) (string, int) {
	model, n := "", 0
	for _, line := range strings.Split(readTrimmed(filepath.Join(procDir, "cpuinfo")), "\n") {
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		switch strings.TrimSpace(key) {
		case "processor":
			n++
		case "model name", "Hardware", "Model":
			if model == "" {
				model = strings.TrimSpace(value)
			}
		}
	}
	if n == 0 {
		n = fallback
	}
	return model, n
}

// meminfo reads /proc/meminfo in bytes.
func meminfo() map[string]int64 {
	out := map[string]int64{}
	for _, line := range strings.Split(readTrimmed(filepath.Join(procDir, "meminfo")), "\n") {
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		f := strings.Fields(value)
		if len(f) == 0 {
			continue
		}
		if n, err := strconv.ParseInt(f[0], 10, 64); err == nil {
			out[key] = n << 10
		}
	}
	return out
}

func (h *Handler) containerDiagnostics(ctx context.Context) diagContainer {
	out := diagContainer{Runtime: "none"}
	switch {
	case fileExists("/.dockerenv"):
		out.Runtime = "docker"
	case fileExists("/run/.containerenv"):
		out.Runtime = "podman"
	case strings.Contains(readTrimmed(filepath.Join(procDir, "self", "cgroup")), "kubepods"):
		out.Runtime = "kubernetes"
	}
	if out.Runtime == "none" {
		return out
	}
	ictx, cancel := context.WithTimeout(ctx, dockerAskTimeout)
	defer cancel()
	name := h.svc.selfContainerName(ictx)
	if name == "" {
		return out
	}
	in, err := h.svc.docker.Inspect(ictx, name)
	if err != nil {
		return out
	}
	out.NetworkMode = in.HostConfig.NetworkMode
	for _, n := range in.Networks {
		out.Networks = append(out.Networks, n.Name)
	}
	return out
}

func cgroupDiagnostics(limit float64) diagCgroup {
	out := diagCgroup{CPULimit: limit}
	read := func(name string) string { return readTrimmed(filepath.Join(cgroupDir, name)) }
	if fileExists(filepath.Join(cgroupDir, "cgroup.controllers")) {
		out.Version = 2
		out.CPUMax, out.MemoryMax, out.MemoryHigh = read("cpu.max"), read("memory.max"), read("memory.high")
		out.MemoryCurrent, out.PidsMax, out.PidsCurrent = read("memory.current"), read("pids.max"), read("pids.current")
		if stat := read("cpu.stat"); stat != "" {
			out.CPUStat = map[string]string{}
			for _, line := range strings.Split(stat, "\n") {
				if k, v, ok := strings.Cut(line, " "); ok {
					out.CPUStat[k] = v
				}
			}
		}
		return out
	}
	if quota := read("cpu/cpu.cfs_quota_us"); quota != "" {
		out.Version = 1
		out.CPUMax = quota + " " + read("cpu/cpu.cfs_period_us")
		out.MemoryMax, out.MemoryCurrent = read("memory/memory.limit_in_bytes"), read("memory/memory.usage_in_bytes")
		out.PidsMax, out.PidsCurrent = read("pids/pids.max"), read("pids/pids.current")
	}
	return out
}

func interfaceDiagnostics() []diagInterface {
	out := []diagInterface{}
	list, err := net.Interfaces()
	if err != nil {
		return out
	}
	for _, ifi := range list {
		row := diagInterface{Name: ifi.Name, Up: ifi.Flags&net.FlagUp != 0, MTU: ifi.MTU, Addresses: []string{}}
		if addrs, err := ifi.Addrs(); err == nil {
			for _, a := range addrs {
				row.Addresses = append(row.Addresses, shownAddress(a.String()))
			}
		}
		out = append(out, row)
	}
	return out
}

// shownAddress keeps an address of the local network as it is and hides a
// public one behind its family and prefix length: on a host with a public
// address it would say whose machine the bundle comes from.
func shownAddress(cidr string) string {
	p, err := netip.ParsePrefix(cidr)
	if err != nil {
		return "unreadable"
	}
	a := p.Addr()
	if a.IsPrivate() || a.IsLoopback() || a.IsLinkLocalUnicast() || a.IsUnspecified() {
		return cidr
	}
	family := "public IPv6"
	if a.Is4() || a.Is4In6() {
		family = "public IPv4"
	}
	return family + "/" + strconv.Itoa(p.Bits())
}

func mountDiagnostics() []diagMount {
	out := []diagMount{}
	table, ok := mountTable()
	if !ok {
		return out
	}
	for path, fsType := range table {
		// Docker binds its own files below /etc, and /dev holds devices.
		if slices.Contains(pseudoFS, fsType) || strings.HasPrefix(path, "/etc/") || path == "/dev" || strings.HasPrefix(path, "/dev/") {
			continue
		}
		out = append(out, diagMount{Path: path, FSType: fsType})
	}
	slices.SortFunc(out, func(a, b diagMount) int { return strings.Compare(a.Path, b.Path) })
	out = out[:min(len(out), diagMountCap)]
	for i := range out {
		room, err := statWithin(out[i].Path, diagMountWait)
		if err != nil {
			out[i].Error = scrubSecrets(err.Error())
			continue
		}
		out[i].TotalBytes, out[i].FreeBytes = room.Total, room.Free
	}
	return out
}

// statWithin measures the filesystem at path, giving up after wait. A probe
// that is still stuck then is left behind.
func statWithin(path string, wait time.Duration) (diskStatResult, error) {
	type answer struct {
		room diskStatResult
		err  error
	}
	done := make(chan answer, 1)
	go func() {
		room, err := diskStat(path)
		done <- answer{room, err}
	}()
	select {
	case a := <-done:
		return a.room, a.err
	case <-time.After(wait):
		return diskStatResult{}, errMountSilent
	}
}

var errMountSilent = errors.New("the filesystem did not answer in time")
