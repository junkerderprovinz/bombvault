package winsvc

import (
	"errors"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc/eventlog"
)

// RegisterEvents makes the service a source of the Application event log, the
// only place a service can say why it stopped.
func (s Service) RegisterEvents() error {
	err := eventlog.InstallAsEventCreate(s.Name, eventlog.Error)
	if err == nil {
		return nil
	}
	if l, openErr := eventlog.Open(s.Name); openErr == nil {
		_ = l.Close()
		return nil
	}
	return err
}

// RemoveEvents takes the source away again. A source that is not there is fine.
func (s Service) RemoveEvents() error {
	err := eventlog.Remove(s.Name)
	if errors.Is(err, windows.ERROR_FILE_NOT_FOUND) {
		return nil
	}
	return err
}

// ReportError writes err to the event log as the service. It does nothing when
// the source is not registered, since there is nowhere else to tell.
func (s Service) ReportError(err error) {
	l, openErr := eventlog.Open(s.Name)
	if openErr != nil {
		return
	}
	defer func() { _ = l.Close() }()
	_ = l.Error(1, err.Error())
}
