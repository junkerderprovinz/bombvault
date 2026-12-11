package bootdrill

import (
	"context"
	"encoding/xml"
	"errors"
	"os"
	"os/exec"
	"path"
	"runtime"
	"slices"
	"strings"
)

// Why a host cannot run a start test.
var (
	ErrNotLinux   = errors.New("start tests run on Linux only")
	ErrNoKVM      = errors.New("this host offers no KVM to virtual machines")
	ErrNoQEMU     = errors.New("QEMU is not installed here")
	ErrNoFirmware = errors.New("no UEFI firmware for virtual machines (OVMF) is installed")
	ErrNoLibvirt  = errors.New("libvirt does not answer")
)

// Firmware is a UEFI firmware for virtual machines: its code, and the
// variables a new machine starts with.
type Firmware struct {
	Code string
	Vars string
}

// firmwares are where the distributions put OVMF without Secure Boot,
// Debian and Ubuntu first, then Unraid, Fedora and Arch.
var firmwares = []Firmware{
	{"/usr/share/OVMF/OVMF_CODE_4M.fd", "/usr/share/OVMF/OVMF_VARS_4M.fd"},
	{"/usr/share/OVMF/OVMF_CODE.fd", "/usr/share/OVMF/OVMF_VARS.fd"},
	{"/usr/share/qemu/ovmf-x64/OVMF_CODE-pure-efi.fd", "/usr/share/qemu/ovmf-x64/OVMF_VARS-pure-efi.fd"},
	{"/usr/share/edk2/ovmf/OVMF_CODE.fd", "/usr/share/edk2/ovmf/OVMF_VARS.fd"},
	{"/usr/share/edk2/x64/OVMF_CODE.4m.fd", "/usr/share/edk2/x64/OVMF_VARS.4m.fd"},
	{"/usr/share/edk2-ovmf/x64/OVMF_CODE.fd", "/usr/share/edk2-ovmf/x64/OVMF_VARS.fd"},
}

var qemuBinaries = []string{"qemu-system-x86_64", "qemu-kvm", "/usr/libexec/qemu-kvm"}

// host is what local detection looks at, so tests can stand in for it.
type host struct {
	goos     string
	openRW   func(name string) error
	lookPath func(file string) (string, error)
	exists   func(name string) bool
}

func thisHost() host {
	return host{
		goos: runtime.GOOS,
		openRW: func(name string) error {
			f, err := os.OpenFile(name, os.O_RDWR, 0) //nolint:gosec // G304: a fixed device path
			if err == nil {
				err = f.Close()
			}
			return err
		},
		lookPath: exec.LookPath,
		exists: func(name string) bool {
			fi, err := os.Stat(name)
			return err == nil && fi.Mode().IsRegular()
		},
	}
}

// Local returns a runner that starts machines with QEMU on this computer, or
// why it cannot.
func Local() (*QEMU, error) { return localOn(thisHost()) }

func localOn(h host) (*QEMU, error) {
	if h.goos != "linux" {
		return nil, ErrNotLinux
	}
	if h.openRW("/dev/kvm") != nil {
		return nil, ErrNoKVM
	}
	bin := ""
	for _, b := range qemuBinaries {
		if p, err := h.lookPath(b); err == nil {
			bin = p
			break
		}
	}
	if bin == "" {
		return nil, ErrNoQEMU
	}
	i := slices.IndexFunc(firmwares, func(f Firmware) bool { return h.exists(f.Code) && h.exists(f.Vars) })
	if i < 0 {
		return nil, ErrNoFirmware
	}
	return &QEMU{Bin: bin, Firmware: firmwares[i]}, nil
}

// domainCaps is the part of libvirt's domain capabilities the start test
// needs.
type domainCaps struct {
	Domain string `xml:"domain"`
	OS     struct {
		Loader struct {
			Supported string     `xml:"supported,attr"`
			Values    []string   `xml:"value"`
			Enums     []capsEnum `xml:"enum"`
		} `xml:"loader"`
	} `xml:"os"`
}

type capsEnum struct {
	Name   string   `xml:"name,attr"`
	Values []string `xml:"value"`
}

// NewLibvirt returns a runner that starts machines through libvirt, or why
// it cannot. hostPath maps a path of this process to the same file on the
// libvirt host.
func NewLibvirt(ctx context.Context, v Virsh, hostPath func(string) (string, error)) (*Libvirt, error) {
	raw, err := v.DomainCapabilities(ctx)
	if err != nil {
		msg := strings.ToLower(err.Error())
		if strings.Contains(msg, "kvm") || strings.Contains(msg, "virttype") {
			return nil, ErrNoKVM
		}
		return nil, errors.Join(ErrNoLibvirt, err)
	}
	fw, err := firmwareOf(raw)
	if err != nil {
		return nil, err
	}
	return &Libvirt{Virsh: v, Firmware: fw, HostPath: hostPath}, nil
}

// firmwareOf picks the OVMF without Secure Boot that libvirt offers.
func firmwareOf(raw string) (Firmware, error) {
	var c domainCaps
	if err := xml.Unmarshal([]byte(raw), &c); err != nil {
		return Firmware{}, errors.Join(ErrNoLibvirt, err)
	}
	if c.Domain != "" && c.Domain != "kvm" {
		return Firmware{}, ErrNoKVM
	}
	pflash := slices.ContainsFunc(c.OS.Loader.Enums, func(e capsEnum) bool {
		return e.Name == "type" && slices.Contains(e.Values, "pflash")
	})
	if c.OS.Loader.Supported != "yes" || !pflash {
		return Firmware{}, ErrNoFirmware
	}
	offered := c.OS.Loader.Values
	for _, f := range firmwares {
		if slices.Contains(offered, f.Code) {
			return f, nil
		}
	}
	for _, code := range offered {
		base := path.Base(code)
		if !strings.Contains(base, "CODE") || strings.Contains(base, "secboot") || strings.Contains(base, ".ms.") || strings.Contains(base, "snakeoil") {
			continue
		}
		return Firmware{Code: code, Vars: path.Join(path.Dir(code), strings.Replace(base, "CODE", "VARS", 1))}, nil
	}
	return Firmware{}, ErrNoFirmware
}
