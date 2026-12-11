package bootdrill

import (
	"bytes"
	"context"
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"text/template"

	"github.com/junkerderprovinz/bombvault/internal/virshcli"
)

// Virsh is what the libvirt runner needs of virshcli.Client.
type Virsh interface {
	DomainCapabilities(ctx context.Context) (string, error)
	Define(ctx context.Context, xmlPath string) error
	Start(ctx context.Context, name string) error
	Destroy(ctx context.Context, name string) error
	Undefine(ctx context.Context, name string) error
	State(ctx context.Context, name string) (string, error)
	Screenshot(ctx context.Context, name string) ([]byte, error)
	WatchReboots(ctx context.Context, name string) (count func() int, stop func(), err error)
}

var _ Virsh = (*virshcli.Client)(nil)

// Libvirt starts machines as libvirt domains, which may live on another
// host than this process.
type Libvirt struct {
	Virsh    Virsh
	Firmware Firmware
	// HostPath maps a path of this process to the same file on the libvirt
	// host.
	HostPath func(string) (string, error)
}

// Name says which kind of runner this is.
func (l *Libvirt) Name() string { return "libvirt" }

// Libvirt's NVMe disks are too new to count on, so a system installed on
// NVMe gets a SATA disk here, which Windows and Linux start from as well.
var domainTemplate = template.Must(template.New("domain").Funcs(template.FuncMap{"x": xmlText}).Parse(`<domain type='kvm'>
  <name>{{x .Name}}</name>
  <title>BombVault start test</title>
  <memory unit='MiB'>{{.MemoryMiB}}</memory>
  <vcpu>{{.CPUs}}</vcpu>
  <os>
    <type arch='x86_64' machine='q35'>hvm</type>
    <loader readonly='yes' type='pflash'>{{x .Code}}</loader>
    <nvram template='{{x .Vars}}'/>
    <boot dev='hd'/>
  </os>
  <features><acpi/><apic/></features>
  <cpu mode='host-passthrough'/>
  <clock offset='utc'/>
  <on_poweroff>destroy</on_poweroff>
  <on_reboot>restart</on_reboot>
  <on_crash>destroy</on_crash>
  <devices>
{{- range $i, $d := .Disks}}
    <disk type='file' device='disk'>
      <driver name='qemu' type='raw'/>
      <source file='{{x $d}}'/>
      <target dev='sd{{index $.Letters $i}}' bus='sata'/>
    </disk>
{{- end}}
    <video><model type='vga'/></video>
  </devices>
</domain>
`))

func xmlText(s string) (string, error) {
	var b bytes.Buffer
	err := xml.EscapeText(&b, []byte(s))
	return b.String(), err
}

// Start defines the domain of s and starts it.
func (l *Libvirt) Start(ctx context.Context, s Spec) (_ Machine, err error) {
	var disks []string
	for _, f := range append([]string{s.Disk}, s.Extra...) {
		disk, err := l.HostPath(f)
		if err != nil {
			return nil, fmt.Errorf("find the disk file on the libvirt host: %w", err)
		}
		disks = append(disks, disk)
	}
	var doc bytes.Buffer
	err = domainTemplate.Execute(&doc, map[string]any{
		"Name": s.Name, "MemoryMiB": s.MemoryMiB, "CPUs": max(s.CPUs, 1),
		"Code": l.Firmware.Code, "Vars": l.Firmware.Vars, "Disks": disks, "Letters": []string{"a", "b", "c", "d", "e", "f"},
	})
	if err != nil {
		return nil, err
	}
	file := filepath.Join(s.Dir, "domain.xml")
	if err := os.WriteFile(file, doc.Bytes(), 0o600); err != nil {
		return nil, err
	}
	m := &libvirtMachine{v: l.Virsh, name: s.Name, file: file}
	if err := l.Virsh.Define(ctx, file); err != nil {
		_ = os.Remove(file)
		return nil, err
	}
	defer func() {
		if err != nil {
			_ = m.Close(context.WithoutCancel(ctx))
		}
	}()
	if m.count, m.stop, err = l.Virsh.WatchReboots(ctx, s.Name); err != nil {
		return nil, err
	}
	if err := l.Virsh.Start(ctx, s.Name); err != nil {
		return nil, err
	}
	return m, nil
}

type libvirtMachine struct {
	v      Virsh
	name   string
	file   string
	count  func() int
	stop   func()
	closed sync.Once
	err    error
}

func (m *libvirtMachine) Resets(context.Context) (int, error) { return m.count(), nil }

func (m *libvirtMachine) Running(ctx context.Context) (bool, error) {
	state, err := m.v.State(ctx, m.name)
	if err != nil {
		return false, err
	}
	return state != "" && state != "shut off" && state != "crashed", nil
}

func (m *libvirtMachine) Screenshot(ctx context.Context) ([]byte, error) {
	return m.v.Screenshot(ctx, m.name)
}

// Close destroys and undefines the domain, which removes its NVRAM too.
func (m *libvirtMachine) Close(ctx context.Context) error {
	m.closed.Do(func() {
		if m.stop != nil {
			m.stop()
		}
		if err := m.v.Destroy(ctx, m.name); err != nil {
			m.err = err
		}
		if err := m.v.Undefine(ctx, m.name); err != nil {
			m.err = err
		}
		_ = os.Remove(m.file)
	})
	return m.err
}
