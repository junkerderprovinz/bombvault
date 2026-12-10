package diskimage

import (
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var (
	kernel32            = windows.NewLazySystemDLL("kernel32.dll")
	procGetFirmwareType = kernel32.NewProc("GetFirmwareType")
	cfgmgr32            = windows.NewLazySystemDLL("cfgmgr32.dll")
	procCMLocateDevNode = cfgmgr32.NewProc("CM_Locate_DevNodeW")
	procCMGetParent     = cfgmgr32.NewProc("CM_Get_Parent")
	procCMGetDeviceID   = cfgmgr32.NewProc("CM_Get_Device_IDW")
)

// systemFacts records what boot repair and the restore warnings need about
// the running Windows, for the disk it runs from: version, firmware, Secure
// Boot, the storage driver it boots through and where WinRE lives.
func systemFacts(parts []Partition, iface string) map[string]string {
	f := map[string]string{"os": "windows", "running": "true"}
	v := windows.RtlGetVersion()
	build := fmt.Sprintf("%d.%d.%d", v.MajorVersion, v.MinorVersion, v.BuildNumber)
	if k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows NT\CurrentVersion`, registry.QUERY_VALUE); err == nil {
		if ubr, _, err := k.GetIntegerValue("UBR"); err == nil {
			build += "." + strconv.FormatUint(ubr, 10)
		}
		for key, name := range map[string]string{"windows.edition": "EditionID", "windows.product": "ProductName", "windows.release": "DisplayVersion"} {
			if s, _, err := k.GetStringValue(name); err == nil {
				f[key] = s
			}
		}
		_ = k.Close()
	}
	f["windows.build"] = build
	if p, ok := f["windows.product"]; ok {
		f["windows.product"] = productName(p, v.BuildNumber)
	}
	f["firmware"] = firmware()
	if f["firmware"] == "uefi" {
		f["secureboot"] = "off"
		if k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Control\SecureBoot\State`, registry.QUERY_VALUE); err == nil {
			if on, _, err := k.GetIntegerValue("UEFISecureBootEnabled"); err == nil && on == 1 {
				f["secureboot"] = "on"
			}
			_ = k.Close()
		}
	}
	if d := bootDriver(iface); d != "" {
		f["bootdriver"] = d
	}
	for _, p := range parts {
		switch p.Role {
		case RoleSystem:
			f["windows.partition"] = strconv.Itoa(p.Index)
			if p.BitLocker {
				f["bitlocker"] = "on"
			}
		case RoleESP:
			f["esp.partition"] = strconv.Itoa(p.Index)
		}
	}
	if f["firmware"] == "uefi" {
		f["bcd"] = `\EFI\Microsoft\Boot\BCD`
	} else {
		f["bcd"] = `\Boot\BCD`
	}
	dir, _ := windows.GetSystemWindowsDirectory()
	if b, err := os.ReadFile(filepath.Join(dir, "System32", "Recovery", "ReAgent.xml")); err == nil { //nolint:gosec // G304: a fixed file under the Windows folder
		for k, v := range reAgentFacts(b, parts) {
			f[k] = v
		}
	}
	return f
}

func firmware() string {
	var t uint32
	if r, _, _ := procGetFirmwareType.Call(uintptr(unsafe.Pointer(&t))); r == 0 { //nolint:gosec // G103: out parameter
		return ""
	}
	switch t {
	case 1:
		return "bios"
	case 2:
		return "uefi"
	}
	return ""
}

// reAgentFacts reads where WinRE lives from ReAgent.xml: the folder on the
// recovery partition, that partition by its offset, and whether WinRE is on.
func reAgentFacts(b []byte, parts []Partition) map[string]string {
	var doc struct {
		Location struct {
			Path   string `xml:"path,attr"`
			Offset string `xml:"offset,attr"`
		} `xml:"WinreLocation"`
		BCD struct {
			ID string `xml:"id,attr"`
		} `xml:"WinreBCD"`
		State struct {
			State string `xml:"state,attr"`
		} `xml:"InstallState"`
	}
	if xml.Unmarshal(b, &doc) != nil {
		return nil
	}
	f := map[string]string{"winre": "off"}
	if doc.State.State == "1" {
		f["winre"] = "on"
	}
	if doc.Location.Path != "" {
		f["winre.path"] = doc.Location.Path
	}
	if doc.BCD.ID != "" {
		f["winre.bcd"] = doc.BCD.ID
	}
	if off, err := strconv.ParseInt(doc.Location.Offset, 10, 64); err == nil && off > 0 {
		for _, p := range parts {
			if p.Start == off {
				f["winre.partition"] = strconv.Itoa(p.Index)
			}
		}
	}
	return f
}

// bootDriver names the service of the controller the disk hangs off, such
// as stornvme, storahci or iaStorVD: Windows only boots on other hardware
// when the driver that hardware needs starts at boot.
func bootDriver(iface string) string {
	inst := instanceID(iface)
	if inst == "" {
		return ""
	}
	p, err := windows.UTF16PtrFromString(inst)
	if err != nil {
		return ""
	}
	var node, parent uint32
	if r, _, _ := procCMLocateDevNode.Call(uintptr(unsafe.Pointer(&node)), uintptr(unsafe.Pointer(p)), 0); r != 0 { //nolint:gosec // G103: out parameter
		return ""
	}
	if r, _, _ := procCMGetParent.Call(uintptr(unsafe.Pointer(&parent)), uintptr(node), 0); r != 0 { //nolint:gosec // G103: out parameter
		return ""
	}
	buf := make([]uint16, 512)
	if r, _, _ := procCMGetDeviceID.Call(uintptr(parent), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), 0); r != 0 { //nolint:gosec // G103: out buffer
		return ""
	}
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Enum\`+windows.UTF16ToString(buf), registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer k.Close() //nolint:errcheck // read-only key
	s, _, _ := k.GetStringValue("Service")
	return s
}

// instanceID turns a device interface path such as
// \\?\scsi#disk&ven_x#4&1&0&0#{guid} into the device instance ID
// SCSI\DISK&VEN_X\4&1&0&0 it was made from.
func instanceID(iface string) string {
	s := strings.TrimPrefix(iface, `\\?\`)
	i := strings.LastIndex(s, "#{")
	if i < 0 {
		return ""
	}
	return strings.ReplaceAll(s[:i], "#", `\`)
}

// productName corrects the ProductName of Windows 11, which the registry
// still calls Windows 10.
func productName(name string, build uint32) string {
	if build >= 22000 {
		return strings.Replace(name, "Windows 10", "Windows 11", 1)
	}
	return name
}
