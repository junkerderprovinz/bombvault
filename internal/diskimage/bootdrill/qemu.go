package bootdrill

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// QEMU starts machines as QEMU processes of its own and talks to each over
// QMP on a unix socket.
type QEMU struct {
	Bin      string
	Firmware Firmware
}

// Name says which kind of runner this is.
func (q *QEMU) Name() string { return "qemu" }

// qmpWait bounds how long QEMU may take to open its QMP socket.
const qmpWait = 15 * time.Second

// Start starts the machine of s.
func (q *QEMU) Start(ctx context.Context, s Spec) (_ Machine, err error) {
	vars := filepath.Join(s.Dir, "vars.fd")
	if err := copyFile(q.Firmware.Vars, vars); err != nil {
		return nil, fmt.Errorf("copy the firmware's variables: %w", err)
	}
	// A unix socket path is limited to about 100 bytes, which s.Dir may
	// pass, so the socket gets a short folder of its own.
	sockDir, err := os.MkdirTemp("", "bvqmp")
	if err != nil {
		return nil, err
	}
	m := &qemuMachine{sockDir: sockDir, vars: vars, exited: make(chan struct{}), answers: make(chan qmpMessage, 1)}
	defer func() {
		if err != nil {
			_ = m.Close(context.WithoutCancel(ctx))
		}
	}()
	sock := filepath.Join(sockDir, "qmp")
	m.cmd = exec.Command(q.Bin, q.args(s, vars, sock)...) //nolint:gosec // G204: the binary detection found, with arguments of our own
	m.cmd.Stderr = &m.stderr
	if err := m.cmd.Start(); err != nil {
		return nil, err
	}
	go func() {
		_ = m.cmd.Wait()
		close(m.exited)
	}()
	if err := m.connect(ctx, sock); err != nil {
		return nil, err
	}
	return m, nil
}

func (q *QEMU) args(s Spec, vars, sock string) []string {
	var disks []string
	for i, f := range append([]string{s.Disk}, s.Extra...) {
		dev := fmt.Sprintf("ide-hd,drive=disk%d,bus=ide.%d", i, i)
		if s.NVMe {
			dev = fmt.Sprintf("nvme,drive=disk%d,serial=bombvault", i)
			if i > 0 {
				dev += strconv.Itoa(i)
			}
		}
		disks = append(disks, "-drive", fmt.Sprintf("if=none,id=disk%d,format=raw,file=%s", i, f), "-device", dev)
	}
	args := []string{
		"-name", s.Name,
		"-nodefaults", "-no-user-config",
		"-machine", "q35,accel=kvm",
		"-cpu", "host",
		"-m", strconv.Itoa(s.MemoryMiB),
		"-smp", strconv.Itoa(max(s.CPUs, 1)),
		"-drive", "if=pflash,format=raw,unit=0,readonly=on,file=" + q.Firmware.Code,
		"-drive", "if=pflash,format=raw,unit=1,file=" + vars,
	}
	args = append(args, disks...)
	return append(args,
		"-vga", "std",
		"-display", "none",
		"-nic", "none",
		"-serial", "null",
		"-monitor", "none",
		"-qmp", "unix:"+sock+",server=on,wait=off",
	)
}

type qmpMessage struct {
	Event  string          `json:"event"`
	Return json.RawMessage `json:"return"`
	Error  *struct {
		Desc string `json:"desc"`
	} `json:"error"`
}

type qemuMachine struct {
	cmd     *exec.Cmd
	stderr  tailBuffer
	exited  chan struct{}
	sockDir string
	vars    string

	conn    net.Conn
	mu      sync.Mutex // one command at a time
	answers chan qmpMessage
	resets  atomic.Int64
	closed  sync.Once
}

func (m *qemuMachine) connect(ctx context.Context, sock string) error {
	deadline := time.Now().Add(qmpWait)
	for {
		c, err := net.Dial("unix", sock)
		if err == nil {
			m.conn = c
			break
		}
		select {
		case <-m.exited:
			return fmt.Errorf("QEMU stopped at once: %s", m.stderr.String())
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
		if time.Now().After(deadline) {
			return errors.New("QEMU did not open its QMP socket")
		}
	}
	r := bufio.NewReader(m.conn)
	if _, err := r.ReadBytes('\n'); err != nil {
		return fmt.Errorf("read QEMU's greeting: %w", err)
	}
	go m.read(r)
	_, err := m.command(ctx, "qmp_capabilities", nil)
	return err
}

// read counts RESET events and hands answers to the command waiting for
// them.
func (m *qemuMachine) read(r *bufio.Reader) {
	defer close(m.answers)
	for {
		line, err := r.ReadBytes('\n')
		if err != nil {
			return
		}
		var msg qmpMessage
		if json.Unmarshal(line, &msg) != nil {
			continue
		}
		switch {
		case msg.Event == "RESET":
			m.resets.Add(1)
		case msg.Event != "":
		default:
			m.answers <- msg
		}
	}
}

func (m *qemuMachine) command(ctx context.Context, name string, args any) (json.RawMessage, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	cmd := map[string]any{"execute": name}
	if args != nil {
		cmd["arguments"] = args
	}
	b, err := json.Marshal(cmd)
	if err != nil {
		return nil, err
	}
	if _, err := m.conn.Write(append(b, '\n')); err != nil {
		return nil, err
	}
	select {
	case msg, ok := <-m.answers:
		switch {
		case !ok:
			return nil, errors.New("QEMU closed its QMP socket")
		case msg.Error != nil:
			return nil, fmt.Errorf("QEMU refused %s: %s", name, msg.Error.Desc)
		}
		return msg.Return, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (m *qemuMachine) Resets(context.Context) (int, error) { return int(m.resets.Load()), nil }

func (m *qemuMachine) Running(context.Context) (bool, error) {
	select {
	case <-m.exited:
		return false, nil
	default:
		return true, nil
	}
}

func (m *qemuMachine) Screenshot(ctx context.Context) ([]byte, error) {
	file := filepath.Join(m.sockDir, "screen.ppm")
	defer os.Remove(file) //nolint:errcheck // the folder goes on Close
	if _, err := m.command(ctx, "screendump", map[string]string{"filename": file}); err != nil {
		return nil, err
	}
	return os.ReadFile(file) //nolint:gosec // G304: a file in our own folder
}

// quitWait is how long QEMU gets to quit before it is killed.
const quitWait = 10 * time.Second

func (m *qemuMachine) Close(ctx context.Context) error {
	m.closed.Do(func() {
		if m.conn != nil && m.cmd.Process != nil {
			qctx, cancel := context.WithTimeout(ctx, quitWait)
			_, _ = m.command(qctx, "quit", nil)
			cancel()
		}
		if m.cmd != nil && m.cmd.Process != nil {
			select {
			case <-m.exited:
			case <-time.After(quitWait):
				_ = m.cmd.Process.Kill()
				<-m.exited
			}
		}
		if m.conn != nil {
			_ = m.conn.Close()
		}
		_ = os.RemoveAll(m.sockDir)
		_ = os.Remove(m.vars)
	})
	return nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src) //nolint:gosec // G304: a firmware file detection found
	if err != nil {
		return err
	}
	defer in.Close() //nolint:errcheck // read only

	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600) //nolint:gosec // G304: a file in the machine's own folder
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}

// tailBuffer keeps the end of what a process writes to stderr, for the
// error when it stops at once.
type tailBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (t *tailBuffer) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.buf.Write(p)
	if t.buf.Len() > 4096 {
		t.buf.Next(t.buf.Len() - 4096)
	}
	return len(p), nil
}

func (t *tailBuffer) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return strings.TrimSpace(t.buf.String())
}
