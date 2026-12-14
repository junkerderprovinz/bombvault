// Package winsvc runs BombVault as a Windows service: it answers the service
// control manager, passes power and shutdown notices on as events, and
// installs and removes the service. Outside Windows only the event names
// build, so code that logs them needs no build tags.
package winsvc

// Service is a service BombVault registers with Windows.
type Service struct {
	Name        string
	Description string
}

// Instance is the service that runs this computer's backups.
var Instance = Service{Name: "BombVault", Description: "Backs up the folders of this computer."}

// Imager reads disks through VSS for the desktop app, which runs as the
// person signed in and may not.
var Imager = Service{Name: "BombVault Imager", Description: "Reads whole disks for BombVault's disk images."}

// Vault keeps the protected folder of the desktop app: an append-only
// rest-server over a folder only this service may open.
var Vault = Service{Name: "BombVault Vault", Description: "Keeps the protected backup folder of BombVault, which only adds backups and never deletes them."}

// Event is a notice from Windows the running program may act on.
type Event int

const (
	// Suspend arrives just before the computer goes to sleep.
	Suspend Event = iota + 1
	// Resume arrives when the computer wakes up, with or without a person at
	// the keyboard.
	Resume
	// PreShutdown arrives before Windows shuts down, while the service still
	// has time to end its work in order. The run's context is cancelled right
	// after.
	PreShutdown
)

func (e Event) String() string {
	switch e {
	case Suspend:
		return "suspend"
	case Resume:
		return "resume"
	case PreShutdown:
		return "preshutdown"
	}
	return "unknown"
}
