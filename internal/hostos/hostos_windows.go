package hostos

import (
	"strconv"
	"strings"

	"golang.org/x/sys/windows/registry"
)

// firstWindows11 is the build Windows 11 starts at. Windows 11 still names
// itself Windows 10 in ProductName.
const firstWindows11 = 22000

func name() string {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows NT\CurrentVersion`, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer k.Close() //nolint:errcheck // read only
	product, _, err := k.GetStringValue("ProductName")
	if err != nil {
		return ""
	}
	build, _, _ := k.GetStringValue("CurrentBuild")
	if n, err := strconv.Atoi(build); err == nil && n >= firstWindows11 {
		product = strings.Replace(product, "Windows 10", "Windows 11", 1)
	}
	return product
}
