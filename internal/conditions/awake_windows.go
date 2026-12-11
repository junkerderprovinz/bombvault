package conditions

import (
	"runtime"
	"sync"

	"golang.org/x/sys/windows"
)

var setThreadExecutionState = windows.NewLazySystemDLL("kernel32.dll").NewProc("SetThreadExecutionState")

const (
	esContinuous     = 0x80000000
	esSystemRequired = 0x00000001
)

// KeepAwake keeps the computer from going to sleep until the returned
// function is called. Windows ties the request to a thread, so one thread
// holds it for the whole time.
func KeepAwake(string) func() {
	done, stopped := make(chan struct{}), make(chan struct{})
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		_, _, _ = setThreadExecutionState.Call(esContinuous | esSystemRequired)
		<-done
		_, _, _ = setThreadExecutionState.Call(esContinuous)
		close(stopped)
	}()
	return sync.OnceFunc(func() {
		close(done)
		<-stopped
	})
}
