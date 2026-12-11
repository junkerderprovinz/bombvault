package virshcli

import (
	"bufio"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
)

// DomainCapabilities returns libvirt's XML of what KVM guests on x86_64 q35
// machines can have on the host. It fails where the host has no KVM.
func (c *Client) DomainCapabilities(ctx context.Context) (string, error) {
	return c.run(ctx, "domcapabilities", "--virttype", "kvm", "--arch", "x86_64", "--machine", "q35")
}

// Screenshot returns the screen of a running domain the way libvirt hands it
// over, PPM or PNG. virsh writes the file on this side of the connection.
func (c *Client) Screenshot(ctx context.Context, name string) ([]byte, error) {
	dir, err := os.MkdirTemp("", "bombvault-screen")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir) //nolint:errcheck // a temporary folder
	file := filepath.Join(dir, "screen")
	if _, err := c.run(ctx, "screenshot", "--file", file, "--", name); err != nil {
		return nil, err
	}
	return os.ReadFile(file) //nolint:gosec // G304: our own temporary file
}

// WatchReboots counts the reboots libvirt reports for a defined domain
// until stop is called or ctx ends. A guest that resets itself counts too.
func (c *Client) WatchReboots(ctx context.Context, name string) (count func() int, stop func(), err error) {
	ctx, cancel := context.WithCancel(ctx)
	cmd := exec.CommandContext(ctx, c.bin, c.baseArgs("event", "--domain", name, "--event", "reboot", "--loop")...) //nolint:gosec // G204: separate args, a domain name of our own
	out, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		return nil, nil, err
	}
	if err := cmd.Start(); err != nil {
		cancel()
		return nil, nil, err
	}
	var n atomic.Int64
	done := make(chan struct{})
	go func() {
		defer close(done)
		s := bufio.NewScanner(out)
		for s.Scan() {
			if strings.Contains(s.Text(), "'reboot'") {
				n.Add(1)
			}
		}
		_ = cmd.Wait()
	}()
	var once sync.Once
	return func() int { return int(n.Load()) }, func() {
		once.Do(func() {
			cancel()
			<-done
		})
	}, nil
}
