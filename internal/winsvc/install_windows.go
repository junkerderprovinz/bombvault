package winsvc

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
)

// preshutdownTimeout is how long Windows waits for the service after
// PreShutdown, time to record an unfinished backup and end restic.
const preshutdownTimeout = 30 * time.Second

// removeWait bounds how long Uninstall waits for the service to stop.
const removeWait = 30 * time.Second

func (s Service) config() mgr.Config {
	return mgr.Config{
		DisplayName:      s.Name,
		Description:      s.Description,
		StartType:        mgr.StartAutomatic,
		DelayedAutoStart: true,
		ErrorControl:     mgr.ErrorNormal,
	}
}

// recovery restarts the service after each failure, sooner the first time.
// A day without failures starts the count over.
func recovery() ([]mgr.RecoveryAction, uint32) {
	return []mgr.RecoveryAction{
		{Type: mgr.ServiceRestart, Delay: 10 * time.Second},
		{Type: mgr.ServiceRestart, Delay: time.Minute},
		{Type: mgr.ServiceRestart, Delay: 5 * time.Minute},
	}, uint32((24 * time.Hour).Seconds())
}

// Install registers exe, with args, as the service s running as LocalSystem.
// It needs an elevated process.
func (sv Service) Install(exe string, args ...string) error {
	if !filepath.IsAbs(exe) {
		return fmt.Errorf("winsvc: %q is not an absolute path", exe)
	}
	m, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer m.Disconnect() //nolint:errcheck // nothing left to do with the manager
	s, err := m.CreateService(sv.Name, exe, sv.config(), args...)
	if err != nil {
		return fmt.Errorf("winsvc: create %s: %w", sv.Name, err)
	}
	defer s.Close() //nolint:errcheck // the handle only
	actions, reset := recovery()
	if err := s.SetRecoveryActions(actions, reset); err != nil {
		return removeAfter(sv.Name, s, err)
	}
	// Without this a run that ends with an error, rather than a crash, is
	// not restarted.
	if err := s.SetRecoveryActionsOnNonCrashFailures(true); err != nil {
		return removeAfter(sv.Name, s, err)
	}
	info := struct{ timeout uint32 }{uint32(preshutdownTimeout / time.Millisecond)}
	if err := windows.ChangeServiceConfig2(s.Handle, windows.SERVICE_CONFIG_PRESHUTDOWN_INFO, (*byte)(unsafe.Pointer(&info))); err != nil { //nolint:gosec // G103: SERVICE_PRESHUTDOWN_INFO as the API takes it
		return removeAfter(sv.Name, s, err)
	}
	return nil
}

// removeAfter deletes a service whose setup failed half way, so a second
// Install can start clean.
func removeAfter(name string, s *mgr.Service, err error) error {
	return errors.Join(fmt.Errorf("winsvc: configure %s: %w", name, err), s.Delete())
}

// Uninstall stops the service s if it runs and removes it.
func (sv Service) Uninstall() error {
	m, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer m.Disconnect() //nolint:errcheck // nothing left to do with the manager
	s, err := m.OpenService(sv.Name)
	if err != nil {
		return fmt.Errorf("winsvc: open %s: %w", sv.Name, err)
	}
	defer s.Close() //nolint:errcheck // the handle only
	if err := stopService(sv.Name, s); err != nil {
		return err
	}
	// Windows removes a deleted service once its last handle closes, so a
	// second uninstall can find it still listed and already on its way out.
	if err := s.Delete(); err != nil && !errors.Is(err, windows.ERROR_SERVICE_MARKED_FOR_DELETE) {
		return err
	}
	return nil
}

// Running reports whether s is installed and running. It asks only for the
// rights to read the service's status, which every account has.
func (sv Service) Running() (bool, error) {
	m, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if err != nil {
		return false, err
	}
	defer windows.CloseServiceHandle(m) //nolint:errcheck // the handle only
	name, err := windows.UTF16PtrFromString(sv.Name)
	if err != nil {
		return false, err
	}
	h, err := windows.OpenService(m, name, windows.SERVICE_QUERY_STATUS)
	if errors.Is(err, windows.ERROR_SERVICE_DOES_NOT_EXIST) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer windows.CloseServiceHandle(h) //nolint:errcheck // the handle only
	var st windows.SERVICE_STATUS
	if err := windows.QueryServiceStatus(h, &st); err != nil {
		return false, err
	}
	return st.CurrentState == windows.SERVICE_RUNNING, nil
}

// Start starts the installed service s, which an automatic start would
// otherwise only do at the next boot.
func (sv Service) Start() error {
	m, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer m.Disconnect() //nolint:errcheck // nothing left to do with the manager
	s, err := m.OpenService(sv.Name)
	if err != nil {
		return fmt.Errorf("winsvc: open %s: %w", sv.Name, err)
	}
	defer s.Close() //nolint:errcheck // the handle only
	if err := s.Start(); err != nil {
		return fmt.Errorf("winsvc: start %s: %w", sv.Name, err)
	}
	return nil
}

// Hold stops the service if it runs, so its program file can be replaced or
// removed, and returns a function that starts it again. When the program is
// gone by then, as after an uninstall, that function removes the service,
// stopped or not, so nothing is left that points at a missing file.
func (sv Service) Hold() (func() error, error) {
	nothing := func() error { return nil }
	m, err := mgr.Connect()
	if err != nil {
		return nil, err
	}
	defer m.Disconnect() //nolint:errcheck // nothing left to do with the manager
	s, err := m.OpenService(sv.Name)
	if errors.Is(err, windows.ERROR_SERVICE_DOES_NOT_EXIST) {
		return nothing, nil
	}
	if err != nil {
		return nil, fmt.Errorf("winsvc: open %s: %w", sv.Name, err)
	}
	defer s.Close() //nolint:errcheck // the handle only
	cfg, err := s.Config()
	if err != nil {
		return nil, err
	}
	exe := program(cfg.BinaryPathName)
	st, err := s.Query()
	if err != nil {
		return nil, err
	}
	running := st.State != svc.Stopped
	if running {
		if err := stopService(sv.Name, s); err != nil {
			return nil, err
		}
	}
	return func() error {
		if _, err := os.Stat(exe); errors.Is(err, fs.ErrNotExist) {
			return sv.Uninstall()
		}
		if !running {
			return nil
		}
		return sv.Start()
	}, nil
}

// program is the file a service's command line starts, which CreateService
// quotes when its path holds a space.
func program(cmdline string) string {
	if rest, ok := strings.CutPrefix(cmdline, `"`); ok {
		exe, _, _ := strings.Cut(rest, `"`)
		return exe
	}
	exe, _, _ := strings.Cut(cmdline, " ")
	return exe
}

func stopService(name string, s *mgr.Service) error {
	st, err := s.Query()
	if err != nil {
		return err
	}
	if st.State == svc.Stopped {
		return nil
	}
	if st.State != svc.StopPending {
		if _, err := s.Control(svc.Stop); err != nil {
			return fmt.Errorf("winsvc: stop %s: %w", name, err)
		}
	}
	deadline := time.Now().Add(removeWait)
	for time.Now().Before(deadline) {
		time.Sleep(300 * time.Millisecond)
		if st, err = s.Query(); err != nil {
			return err
		}
		if st.State == svc.Stopped {
			return nil
		}
	}
	return fmt.Errorf("winsvc: %s did not stop within %s", name, removeWait)
}

// Pid is the process id of the running service s. It asks only for the
// rights to read the service's status, which every account has.
func (sv Service) Pid() (uint32, error) {
	m, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if err != nil {
		return 0, err
	}
	defer windows.CloseServiceHandle(m) //nolint:errcheck // the handle only
	name, err := windows.UTF16PtrFromString(sv.Name)
	if err != nil {
		return 0, err
	}
	h, err := windows.OpenService(m, name, windows.SERVICE_QUERY_STATUS)
	if err != nil {
		return 0, err
	}
	defer windows.CloseServiceHandle(h) //nolint:errcheck // the handle only
	var st windows.SERVICE_STATUS_PROCESS
	var needed uint32
	if err := windows.QueryServiceStatusEx(h, windows.SC_STATUS_PROCESS_INFO, (*byte)(unsafe.Pointer(&st)), uint32(unsafe.Sizeof(st)), &needed); err != nil { //nolint:gosec // G103: the struct the call fills in
		return 0, err
	}
	if st.CurrentState != windows.SERVICE_RUNNING {
		return 0, fmt.Errorf("winsvc: %s is not running", sv.Name)
	}
	return st.ProcessId, nil
}
