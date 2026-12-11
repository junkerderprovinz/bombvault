// Package ipc is the local channel between the service and the tray: a named
// pipe on Windows, a Unix socket elsewhere. Listen returns a net.Listener, so
// the HTTP API is served over it as it is over TCP, and Dial is the tray's
// side, to be set as the DialContext of its http.Transport.
package ipc

type options struct {
	address string
	owner   string
	admins  bool
}

// Option changes where Listen and Dial meet, or who may connect.
type Option func(*options)

// At replaces the default address: a pipe path such as \\.\pipe\name on
// Windows, a socket path elsewhere.
func At(address string) Option { return func(o *options) { o.address = address } }

// Owner lets the user with the string SID sid connect besides SYSTEM and the
// Administrators. Without it that is the user Listen runs as, so a service
// running as SYSTEM passes the SID of the person who installed it. Outside
// Windows the socket lies in the runtime folder of the user Listen runs as,
// which no one else can enter, and Owner changes nothing.
func Owner(sid string) Option { return func(o *options) { o.owner = sid } }

// Admins lets every signed-in user open the pipe and leaves the decision to
// ClientIsAdmin: an administrator who has not elevated holds the
// Administrators group only for deny entries, so the pipe's own rules would
// refuse him. It replaces Owner, and outside Windows it changes nothing.
func Admins() Option { return func(o *options) { o.admins = true } }

func collect(opts []Option) options {
	var o options
	for _, opt := range opts {
		opt(&o)
	}
	return o
}
