// Package ipc is the local channel between the service and the tray: a named
// pipe on Windows, a Unix socket elsewhere. Listen returns a net.Listener, so
// the HTTP API is served over it as it is over TCP, and Dial is the tray's
// side, to be set as the DialContext of its http.Transport.
package ipc

type options struct {
	address string
	owner   string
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

func collect(opts []Option) options {
	var o options
	for _, opt := range opts {
		opt(&o)
	}
	return o
}
