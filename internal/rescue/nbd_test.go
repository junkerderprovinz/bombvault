package rescue

import (
	"bytes"
	"encoding/binary"
	"io"
	"net"
	"testing"
)

// nbdClient opens export name on the server at addr the way nbd-client does,
// with NBD_OPT_GO, and returns the connection, the export's size and its flags.
func nbdClient(t *testing.T, addr, name string) (net.Conn, uint64, uint16) {
	t.Helper()
	c, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	var hello struct {
		Magic, Opt uint64
		Flags      uint16
	}
	if err := binary.Read(c, binary.BigEndian, &hello); err != nil {
		t.Fatal(err)
	}
	if hello.Magic != nbdMagic || hello.Opt != nbdOptMagic || hello.Flags&nbdFlagFixedNewstyle == 0 {
		t.Fatalf("hello %+v", hello)
	}
	data := binary.BigEndian.AppendUint32(nil, uint32(len(name))) //nolint:gosec // G115: a short export name
	data = append(data, name...)
	data = binary.BigEndian.AppendUint16(data, 0)
	msg := binary.BigEndian.AppendUint32(nil, nbdFlagCNoZeroes|nbdFlagCFixedNewstyle)
	msg = binary.BigEndian.AppendUint64(msg, nbdOptMagic)
	msg = binary.BigEndian.AppendUint32(msg, nbdOptGo)
	msg = binary.BigEndian.AppendUint32(msg, uint32(len(data))) //nolint:gosec // G115: a few bytes of option
	msg = append(msg, data...)
	if _, err := c.Write(msg); err != nil {
		t.Fatal(err)
	}
	var size uint64
	var flags uint16
	for {
		var rep struct {
			Magic     uint64
			Opt, Type uint32
			Length    uint32
		}
		if err := binary.Read(c, binary.BigEndian, &rep); err != nil {
			t.Fatal(err)
		}
		body := make([]byte, rep.Length)
		if _, err := io.ReadFull(c, body); err != nil {
			t.Fatal(err)
		}
		switch rep.Type {
		case nbdRepInfo:
			size, flags = binary.BigEndian.Uint64(body[2:]), binary.BigEndian.Uint16(body[10:])
		case nbdRepAck:
			return c, size, flags
		default:
			return nil, 0, 0
		}
	}
}

func nbdRead(t *testing.T, c net.Conn, typ uint16, off uint64, n uint32) (uint32, []byte) {
	t.Helper()
	req := binary.BigEndian.AppendUint32(nil, nbdRequestMagic)
	req = binary.BigEndian.AppendUint16(req, 0)
	req = binary.BigEndian.AppendUint16(req, typ)
	req = binary.BigEndian.AppendUint64(req, 42)
	req = binary.BigEndian.AppendUint64(req, off)
	req = binary.BigEndian.AppendUint32(req, n)
	if typ == nbdCmdWrite {
		req = append(req, make([]byte, n)...)
	}
	if _, err := c.Write(req); err != nil {
		t.Fatal(err)
	}
	var rep struct {
		Magic, Error uint32
		Handle       uint64
	}
	if err := binary.Read(c, binary.BigEndian, &rep); err != nil {
		t.Fatal(err)
	}
	if rep.Magic != nbdReplyMagic || rep.Handle != 42 {
		t.Fatalf("reply %+v", rep)
	}
	if rep.Error != 0 || typ != nbdCmdRead {
		return rep.Error, nil
	}
	b := make([]byte, n)
	if _, err := io.ReadFull(c, b); err != nil {
		t.Fatal(err)
	}
	return 0, b
}

func TestTheNBDServerHandsEachPartitionOutReadOnly(t *testing.T) {
	disk := make([]byte, 1<<20)
	for i := range disk {
		disk[i] = byte(i / 4096)
	}
	srv, err := serveNBD(map[string]*io.SectionReader{
		"p1": io.NewSectionReader(bytes.NewReader(disk), 64<<10, 128<<10),
	})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close() //nolint:errcheck // test server

	c, size, flags := nbdClient(t, srv.Addr(), "p1")
	if c == nil || size != 128<<10 || flags&nbdFlagReadOnly == 0 {
		t.Fatalf("export of %d bytes, flags %x", size, flags)
	}
	if code, b := nbdRead(t, c, nbdCmdRead, 4096, 8192); code != 0 || !bytes.Equal(b, disk[64<<10+4096:64<<10+4096+8192]) {
		t.Errorf("read gave %d and the wrong bytes", code)
	}
	if code, _ := nbdRead(t, c, nbdCmdWrite, 0, 512); code == 0 {
		t.Error("a write was taken")
	}
	if code, _ := nbdRead(t, c, nbdCmdRead, 128<<10-512, 4096); code == 0 {
		t.Error("a read past the end was answered")
	}

	if c, _, _ := nbdClient(t, srv.Addr(), "p9"); c != nil {
		t.Error("an export that is not there was opened")
	}
}

func TestAFileSystemIsKnownByItsSignature(t *testing.T) {
	for want, sig := range map[string]struct {
		at  int
		sig string
	}{
		"ntfs":  {3, "NTFS    "},
		"exfat": {3, "EXFAT   "},
		"vfat":  {54, "FAT16   "},
		"xfs":   {0, "XFSB"},
		"btrfs": {0x10040, "_BHRfS_M"},
		"ext4":  {1024 + 56, "\x53\xef"},
		"":      {0, "LUKS\xba\xbe"},
	} {
		b := make([]byte, 1<<17)
		copy(b[sig.at:], sig.sig)
		if got := fileSystemOf(bytes.NewReader(b)); got != want {
			t.Errorf("%q at %d is %q, want %q", sig.sig, sig.at, got, want)
		}
	}
}
