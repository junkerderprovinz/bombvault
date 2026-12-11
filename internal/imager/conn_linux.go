package imager

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"syscall"
)

// maxMessage caps one message; the largest is a stack record.
const maxMessage = 64 << 20

// maxFDs caps the descriptors one message carries.
const maxFDs = 200

// conn frames JSON messages on a unix socket with a length in front, and
// passes descriptors with the first bytes of a message.
type conn struct {
	c *net.UnixConn
}

func (c conn) send(v any, fds []int) error {
	body, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if len(fds) > maxFDs {
		return fmt.Errorf("%d descriptors in one message", len(fds))
	}
	msg := make([]byte, 4+len(body))
	binary.BigEndian.PutUint32(msg, uint32(len(body))) //nolint:gosec // G115: capped by maxMessage on the reading side
	copy(msg[4:], body)
	var oob []byte
	if len(fds) > 0 {
		oob = syscall.UnixRights(fds...)
	}
	n, _, err := c.c.WriteMsgUnix(msg, oob, nil)
	if err != nil {
		return err
	}
	if n < len(msg) {
		_, err = c.c.Write(msg[n:])
	}
	return err
}

// recv reads one message into v and returns the descriptors that came
// with it, which the caller has to close.
func (c conn) recv(v any) ([]int, error) {
	hdr := make([]byte, 4)
	oob := make([]byte, syscall.CmsgSpace(maxFDs*4))
	n, oobn, _, _, err := c.c.ReadMsgUnix(hdr, oob)
	if err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, io.EOF
	}
	fds, err := parseRights(oob[:oobn])
	if err != nil {
		return nil, err
	}
	if n < 4 {
		if _, err := io.ReadFull(c.c, hdr[n:]); err != nil {
			closeAll(fds)
			return nil, err
		}
	}
	size := binary.BigEndian.Uint32(hdr)
	if size > maxMessage {
		closeAll(fds)
		return nil, fmt.Errorf("message of %d bytes", size)
	}
	body := make([]byte, size)
	if _, err := io.ReadFull(c.c, body); err != nil {
		closeAll(fds)
		return nil, err
	}
	if err := json.Unmarshal(body, v); err != nil {
		closeAll(fds)
		return nil, err
	}
	return fds, nil
}

func parseRights(oob []byte) ([]int, error) {
	if len(oob) == 0 {
		return nil, nil
	}
	msgs, err := syscall.ParseSocketControlMessage(oob)
	if err != nil {
		return nil, err
	}
	var fds []int
	for _, m := range msgs {
		got, err := syscall.ParseUnixRights(&m)
		if err != nil {
			closeAll(fds)
			return nil, err
		}
		fds = append(fds, got...)
	}
	return fds, nil
}

func closeAll(fds []int) {
	for _, fd := range fds {
		_ = syscall.Close(fd)
	}
}

// errClosed reports a peer that went away.
func errClosed(err error) bool {
	return errors.Is(err, io.EOF) || errors.Is(err, net.ErrClosed) || errors.Is(err, syscall.EPIPE) || errors.Is(err, syscall.ECONNRESET)
}
