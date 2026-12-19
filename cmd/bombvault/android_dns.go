package main

import (
	"context"
	"errors"
	"net"
	"os"
	"strings"
	"sync/atomic"
	"time"

	// Android ships no zoneinfo Go can read, so TZ would fall back to UTC.
	_ "time/tzdata"
)

// Go on Android finds no /etc/resolv.conf and asks a resolver on localhost, so
// every lookup fails. The app writes the active network's nameservers to the
// file named in ANDROID_DNS_FILE and rewrites it when the network changes, so
// it is read on every dial.
func init() {
	file := os.Getenv("ANDROID_DNS_FILE")
	if file == "" {
		return
	}
	var next atomic.Uint32
	net.DefaultResolver = &net.Resolver{
		PreferGo: true,
		Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
			raw, err := os.ReadFile(file) //nolint:gosec // G304: the file the app names for its nameservers
			if err != nil {
				return nil, err
			}
			var servers []string
			for _, entry := range strings.Split(string(raw), ",") {
				entry = strings.TrimSpace(entry)
				if entry == "" {
					continue
				}
				if _, _, err := net.SplitHostPort(entry); err != nil {
					entry = net.JoinHostPort(entry, "53")
				}
				servers = append(servers, entry)
			}
			if len(servers) == 0 {
				return nil, errors.New("no nameservers known")
			}
			first := int(next.Add(1) - 1)
			var last error
			for i := range servers {
				dialer := net.Dialer{Timeout: 5 * time.Second}
				conn, err := dialer.DialContext(ctx, network, servers[(first+i)%len(servers)])
				if err == nil {
					return conn, nil
				}
				last = err
			}
			return nil, last
		},
	}
}
