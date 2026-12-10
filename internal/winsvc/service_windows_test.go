package winsvc

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
)

// session drives a handler the way the control manager does.
type session struct {
	t        *testing.T
	requests chan svc.ChangeRequest
	status   chan svc.Status
	events   chan (<-chan Event)
	ctx      chan context.Context
	exit     chan [2]any
}

func start(t *testing.T, run func(ctx context.Context, events <-chan Event) error) *session {
	t.Helper()
	s := &session{
		t:        t,
		requests: make(chan svc.ChangeRequest),
		status:   make(chan svc.Status, 64),
		events:   make(chan (<-chan Event), 1),
		ctx:      make(chan context.Context, 1),
		exit:     make(chan [2]any, 1),
	}
	h := &handler{run: func(ctx context.Context, events <-chan Event) error {
		s.ctx <- ctx
		s.events <- events
		return run(ctx, events)
	}}
	go func() {
		specific, code := h.Execute(nil, s.requests, s.status)
		s.exit <- [2]any{specific, code}
	}()
	s.waitFor(svc.Running)
	return s
}

func (s *session) waitFor(state svc.State) svc.Status {
	s.t.Helper()
	timeout := time.After(5 * time.Second)
	for {
		select {
		case st := <-s.status:
			if st.State == state {
				return st
			}
		case <-timeout:
			s.t.Fatalf("the service never reported state %d", state)
		}
	}
}

func (s *session) send(c svc.ChangeRequest) {
	s.t.Helper()
	select {
	case s.requests <- c:
	case <-time.After(5 * time.Second):
		s.t.Fatalf("the handler took no request %v", c.Cmd)
	}
}

func (s *session) exitCode() (bool, uint32) {
	s.t.Helper()
	select {
	case e := <-s.exit:
		return e[0].(bool), e[1].(uint32)
	case <-time.After(5 * time.Second):
		s.t.Fatal("the handler did not return")
	}
	return false, 0
}

func untilCancelled(ctx context.Context, _ <-chan Event) error {
	<-ctx.Done()
	return ctx.Err()
}

func TestTheServiceRunsWithItsControls(t *testing.T) {
	s := start(t, untilCancelled)
	s.send(svc.ChangeRequest{Cmd: svc.Interrogate, CurrentStatus: svc.Status{State: svc.Running, Accepts: accepts}})
	st := s.waitFor(svc.Running)
	for _, a := range []svc.Accepted{svc.AcceptStop, svc.AcceptShutdown, svc.AcceptPreShutdown, svc.AcceptPowerEvent} {
		if st.Accepts&a == 0 {
			t.Errorf("accepts %b lacks %b", st.Accepts, a)
		}
	}
	s.send(svc.ChangeRequest{Cmd: svc.Stop})
	s.waitFor(svc.StopPending)
	if specific, code := s.exitCode(); specific || code != 0 {
		t.Errorf("exit = %v %d, want a clean stop", specific, code)
	}
}

func TestPowerEventsReachTheProgram(t *testing.T) {
	s := start(t, untilCancelled)
	events := <-s.events
	for _, typ := range []uint32{pbtAPMSuspend, 0x7, pbtAPMResumeAutomatic, 0xA} {
		s.send(svc.ChangeRequest{Cmd: svc.PowerEvent, EventType: typ})
	}
	s.send(svc.ChangeRequest{Cmd: svc.Stop})
	s.exitCode()

	var got []Event
	for len(events) > 0 {
		got = append(got, <-events)
	}
	if len(got) != 2 || got[0] != Suspend || got[1] != Resume {
		t.Fatalf("events = %v, want suspend then one resume", got)
	}
}

func TestPreShutdownIsPassedOnBeforeTheStop(t *testing.T) {
	seen := make(chan Event, 1)
	s := start(t, func(ctx context.Context, events <-chan Event) error {
		<-ctx.Done()
		select {
		case e := <-events:
			seen <- e
		default:
			close(seen)
		}
		return nil
	})
	s.send(svc.ChangeRequest{Cmd: svc.PreShutdown})
	s.waitFor(svc.StopPending)
	s.exitCode()
	if e := <-seen; e != PreShutdown {
		t.Fatalf("event = %v, want preshutdown", e)
	}
}

func TestAStopThatTakesLongerKeepsReportingProgress(t *testing.T) {
	s := start(t, func(ctx context.Context, _ <-chan Event) error {
		<-ctx.Done()
		time.Sleep(stopCheckpoint + time.Second)
		return nil
	})
	s.send(svc.ChangeRequest{Cmd: svc.Stop})
	first := s.waitFor(svc.StopPending)
	next := s.waitFor(svc.StopPending)
	if next.CheckPoint <= first.CheckPoint || next.WaitHint == 0 {
		t.Errorf("checkpoints %d then %d, wait hint %d", first.CheckPoint, next.CheckPoint, next.WaitHint)
	}
	s.exitCode()
}

func TestARunThatFailsReportsAFailure(t *testing.T) {
	s := start(t, func(context.Context, <-chan Event) error { return errors.New("store damaged") })
	if specific, code := s.exitCode(); !specific || code == 0 {
		t.Fatalf("exit = %v %d, want a service specific failure", specific, code)
	}
}

func TestEventsTheProgramDoesNotReadDoNotBlockTheHandler(t *testing.T) {
	s := start(t, untilCancelled)
	for range eventBuffer + 4 {
		s.send(svc.ChangeRequest{Cmd: svc.PowerEvent, EventType: pbtAPMSuspend})
	}
	s.send(svc.ChangeRequest{Cmd: svc.Stop})
	s.exitCode()
}

func TestTheServiceStartsDelayedAndRestartsOnFailure(t *testing.T) {
	c := Instance.config()
	if c.StartType != mgr.StartAutomatic || !c.DelayedAutoStart {
		t.Errorf("start type %d, delayed %v, want delayed automatic", c.StartType, c.DelayedAutoStart)
	}
	if c.ServiceStartName != "" {
		t.Errorf("runs as %q, want LocalSystem", c.ServiceStartName)
	}
	actions, reset := recovery()
	if len(actions) == 0 || reset == 0 {
		t.Fatalf("recovery %v reset %d", actions, reset)
	}
	for _, a := range actions {
		if a.Type != mgr.ServiceRestart {
			t.Errorf("recovery action %d, want a restart", a.Type)
		}
	}
}

func TestInstallWantsAnAbsolutePath(t *testing.T) {
	if err := Instance.Install(filepath.Join("bin", "bombvault-desktop.exe")); err == nil {
		t.Fatal("Install took a relative path")
	}
}
