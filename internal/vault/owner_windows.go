package vault

import (
	"fmt"
	"unsafe"

	"github.com/junkerderprovinz/bombvault/internal/winsvc"
	"golang.org/x/sys/windows"
)

var getExtendedTCPTable = windows.NewLazySystemDLL("iphlpapi.dll").NewProc("GetExtendedTcpTable")

const (
	afINET                   = 2
	tcpTableOwnerPIDListener = 3
)

// tcpRow is MIB_TCPROW_OWNER_PID.
type tcpRow struct {
	state, localAddr, localPort, remoteAddr, remotePort, pid uint32
}

// listenerPID is the process listening on the loopback port.
func listenerPID(port int) (uint32, error) {
	var size uint32
	buf := []byte{0}
	for range 4 {
		r, _, _ := getExtendedTCPTable.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)), 0, afINET, tcpTableOwnerPIDListener, 0) //nolint:gosec // G103: the table the call fills in
		switch windows.Errno(r) {
		case windows.ERROR_INSUFFICIENT_BUFFER:
			buf = make([]byte, size)
			continue
		case 0:
		default:
			return 0, fmt.Errorf("read the open ports: %w", windows.Errno(r))
		}
		n := *(*uint32)(unsafe.Pointer(&buf[0]))                    //nolint:gosec // G103: the table starts with its row count
		rows := unsafe.Slice((*tcpRow)(unsafe.Pointer(&buf[4])), n) //nolint:gosec // G103: the rows follow the count
		for _, row := range rows {
			// The port sits in network order in the low 16 bits.
			p := int(row.localPort&0xff)<<8 | int(row.localPort>>8&0xff)
			if p == port && row.localAddr == 0x0100007F {
				return row.pid, nil
			}
		}
		return 0, ErrNotListening
	}
	return 0, fmt.Errorf("read the open ports: the table kept changing")
}

// checkOwner accepts the listener that is the process of the vault service.
func checkOwner(port int) error {
	pid, err := listenerPID(port)
	if err != nil {
		return err
	}
	svcPID, err := winsvc.Vault.Pid()
	if err != nil {
		return notService(err.Error())
	}
	if pid != svcPID {
		return notService(fmt.Sprintf("process %d", pid))
	}
	return nil
}
