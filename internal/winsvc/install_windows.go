package winsvc

import (
	"errors"
	"fmt"
	"path/filepath"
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

func config() mgr.Config {
	return mgr.Config{
		DisplayName:      Name,
		Description:      "Backs up the folders of this computer.",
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

// Install registers exe, with args, as the service Name running as
// LocalSystem. It needs an elevated process.
func Install(exe string, args ...string) error {
	if !filepath.IsAbs(exe) {
		return fmt.Errorf("winsvc: %q is not an absolute path", exe)
	}
	m, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer m.Disconnect() //nolint:errcheck // nothing left to do with the manager
	s, err := m.CreateService(Name, exe, config(), args...)
	if err != nil {
		return fmt.Errorf("winsvc: create %s: %w", Name, err)
	}
	defer s.Close() //nolint:errcheck // the handle only
	actions, reset := recovery()
	if err := s.SetRecoveryActions(actions, reset); err != nil {
		return removeAfter(s, err)
	}
	// Without this a run that ends with an error, rather than a crash, is
	// not restarted.
	if err := s.SetRecoveryActionsOnNonCrashFailures(true); err != nil {
		return removeAfter(s, err)
	}
	info := struct{ timeout uint32 }{uint32(preshutdownTimeout / time.Millisecond)}
	if err := windows.ChangeServiceConfig2(s.Handle, windows.SERVICE_CONFIG_PRESHUTDOWN_INFO, (*byte)(unsafe.Pointer(&info))); err != nil { //nolint:gosec // G103: SERVICE_PRESHUTDOWN_INFO as the API takes it
		return removeAfter(s, err)
	}
	return nil
}

// removeAfter deletes a service whose setup failed half way, so a second
// Install can start clean.
func removeAfter(s *mgr.Service, err error) error {
	return errors.Join(fmt.Errorf("winsvc: configure %s: %w", Name, err), s.Delete())
}

// Uninstall stops the service Name if it runs and removes it.
func Uninstall() error {
	m, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer m.Disconnect() //nolint:errcheck // nothing left to do with the manager
	s, err := m.OpenService(Name)
	if err != nil {
		return fmt.Errorf("winsvc: open %s: %w", Name, err)
	}
	defer s.Close() //nolint:errcheck // the handle only
	if err := stopService(s); err != nil {
		return err
	}
	return s.Delete()
}

func stopService(s *mgr.Service) error {
	st, err := s.Query()
	if err != nil {
		return err
	}
	if st.State == svc.Stopped {
		return nil
	}
	if st.State != svc.StopPending {
		if _, err := s.Control(svc.Stop); err != nil {
			return fmt.Errorf("winsvc: stop %s: %w", Name, err)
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
	return fmt.Errorf("winsvc: %s did not stop within %s", Name, removeWait)
}
