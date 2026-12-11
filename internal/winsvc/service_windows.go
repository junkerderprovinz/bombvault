package winsvc

import (
	"context"
	"errors"
	"log"
	"time"

	"golang.org/x/sys/windows/svc"
)

// Power event types of a SERVICE_CONTROL_POWEREVENT. Windows sends
// PBT_APMRESUMEAUTOMATIC on every wake and PBT_APMRESUMESUSPEND only once a
// person is back, so the first alone stands for Resume.
const (
	pbtAPMSuspend         = 0x4
	pbtAPMResumeAutomatic = 0x12
)

const accepts = svc.AcceptStop | svc.AcceptShutdown | svc.AcceptPreShutdown | svc.AcceptPowerEvent

// eventBuffer holds the events the program has not read yet. The handler
// never waits on the program, since the control manager waits on the handler.
const eventBuffer = 16

// stopCheckpoint is how often a stopping service tells the control manager it
// is still at it, so ending a backup is not taken for a hang.
const stopCheckpoint = 2 * time.Second

// Run runs the program as the service s until the control manager stops it,
// which cancels the context run gets. An error from run reports the service
// as failed, so its recovery actions restart it.
func (s Service) Run(run func(ctx context.Context, events <-chan Event) error) error {
	return svc.Run(s.Name, &handler{run: run})
}

type handler struct {
	run func(ctx context.Context, events <-chan Event) error
}

func (h *handler) Execute(_ []string, requests <-chan svc.ChangeRequest, status chan<- svc.Status) (bool, uint32) {
	status <- svc.Status{State: svc.StartPending}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	events := make(chan Event, eventBuffer)
	done := make(chan error, 1)
	go func() { done <- h.run(ctx, events) }()
	status <- svc.Status{State: svc.Running, Accepts: accepts}

	send := func(e Event) {
		select {
		case events <- e:
		default:
			log.Printf("winsvc: %s dropped, the program reads no events", e)
		}
	}
	stopping := svc.Status{State: svc.StopPending, WaitHint: uint32(3 * stopCheckpoint / time.Millisecond)}
	stop := func() {
		if ctx.Err() == nil {
			status <- stopping
			cancel()
		}
	}
	var tick <-chan time.Time
	for {
		select {
		case err := <-done:
			if err == nil || (errors.Is(err, context.Canceled) && ctx.Err() != nil) {
				return false, 0
			}
			log.Printf("winsvc: %v", err)
			return true, 1
		case <-tick:
			stopping.CheckPoint++
			status <- stopping
		case c := <-requests:
			switch c.Cmd {
			case svc.Interrogate:
				status <- c.CurrentStatus
			case svc.Stop, svc.Shutdown:
				stop()
			case svc.PreShutdown:
				send(PreShutdown)
				stop()
			case svc.PowerEvent:
				switch c.EventType {
				case pbtAPMSuspend:
					send(Suspend)
				case pbtAPMResumeAutomatic:
					send(Resume)
				}
			}
			if ctx.Err() != nil && tick == nil {
				t := time.NewTicker(stopCheckpoint)
				defer t.Stop()
				tick = t.C
			}
		}
	}
}
