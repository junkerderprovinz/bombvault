package rescue

import (
	"encoding/binary"
	"errors"
	"io"
	"log"
	"net"
	"sync"
)

// The parts of the NBD protocol the stick speaks: the fixed newstyle
// handshake, NBD_OPT_GO and NBD_OPT_EXPORT_NAME, and reads. Everything else
// is refused, since an image never changes.
const (
	nbdMagic        = 0x4e42444d41474943
	nbdOptMagic     = 0x49484156454f5054
	nbdRepMagic     = 0x3e889045565a9
	nbdRequestMagic = 0x25609513
	nbdReplyMagic   = 0x67446698

	nbdFlagFixedNewstyle  = 1 << 0
	nbdFlagNoZeroes       = 1 << 1
	nbdFlagCFixedNewstyle = 1 << 0
	nbdFlagCNoZeroes      = 1 << 1

	nbdFlagHasFlags = 1 << 0
	nbdFlagReadOnly = 1 << 1

	nbdOptExportName = 1
	nbdOptAbort      = 2
	nbdOptInfo       = 6
	nbdOptGo         = 7

	nbdRepAck         = 1
	nbdRepInfo        = 3
	nbdRepErrUnsup    = 1<<31 + 1
	nbdRepErrUnknown  = 1<<31 + 6
	nbdInfoExport     = 0
	nbdCmdRead        = 0
	nbdCmdWrite       = 1
	nbdCmdDisc        = 2
	nbdErrPerm        = 1
	nbdErrInval       = 22
	nbdMaxRead        = 32 << 20
	nbdTransmitFlags  = nbdFlagHasFlags | nbdFlagReadOnly
	nbdHandshakeFlags = nbdFlagFixedNewstyle | nbdFlagNoZeroes
)

// nbdServer hands partitions of an image to the kernel's NBD client on the
// loopback, so the stick mounts them read only with the kernel's own file
// systems.
type nbdServer struct {
	ln      net.Listener
	exports map[string]*io.SectionReader
	wg      sync.WaitGroup
	mu      sync.Mutex
	conns   []net.Conn
}

// serveNBD starts a server for exports, by name, on a free port of the
// loopback.
func serveNBD(exports map[string]*io.SectionReader) (*nbdServer, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	s := &nbdServer{ln: ln, exports: exports}
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			s.mu.Lock()
			s.conns = append(s.conns, c)
			s.mu.Unlock()
			s.wg.Add(1)
			go func() {
				defer s.wg.Done()
				defer c.Close() //nolint:errcheck // the client went
				if err := s.serve(c); err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, net.ErrClosed) {
					log.Printf("rescue: nbd: %v", err)
				}
			}()
		}
	}()
	return s, nil
}

// Addr is where the server listens, host and port.
func (s *nbdServer) Addr() string { return s.ln.Addr().String() }

// Close stops the server and drops its clients.
func (s *nbdServer) Close() error {
	err := s.ln.Close()
	s.mu.Lock()
	for _, c := range s.conns {
		_ = c.Close()
	}
	s.mu.Unlock()
	s.wg.Wait()
	return err
}

func (s *nbdServer) serve(c net.Conn) error {
	hello := binary.BigEndian.AppendUint64(nil, nbdMagic)
	hello = binary.BigEndian.AppendUint64(hello, nbdOptMagic)
	hello = binary.BigEndian.AppendUint16(hello, nbdHandshakeFlags)
	if _, err := c.Write(hello); err != nil {
		return err
	}
	var clientFlags uint32
	if err := binary.Read(c, binary.BigEndian, &clientFlags); err != nil {
		return err
	}
	export, err := s.negotiate(c, clientFlags&nbdFlagCNoZeroes != 0)
	if err != nil || export == nil {
		return err
	}
	return s.transmit(c, export)
}

// negotiate answers options until the client picks an export, which it
// returns, or leaves.
func (s *nbdServer) negotiate(c net.Conn, noZeroes bool) (*io.SectionReader, error) {
	for {
		var opt struct {
			Magic  uint64
			Option uint32
			Length uint32
		}
		if err := binary.Read(c, binary.BigEndian, &opt); err != nil {
			return nil, err
		}
		if opt.Magic != nbdOptMagic || opt.Length > 4096 {
			return nil, errors.New("the client spoke something other than NBD")
		}
		data := make([]byte, opt.Length)
		if _, err := io.ReadFull(c, data); err != nil {
			return nil, err
		}
		switch opt.Option {
		case nbdOptExportName:
			export, ok := s.exports[string(data)]
			if !ok {
				return nil, errors.New("the client asked for an export that is not there")
			}
			reply := binary.BigEndian.AppendUint64(nil, uint64(export.Size())) //nolint:gosec // G115: a partition's size
			reply = binary.BigEndian.AppendUint16(reply, nbdTransmitFlags)
			if !noZeroes {
				reply = append(reply, make([]byte, 124)...)
			}
			_, err := c.Write(reply)
			return export, err
		case nbdOptInfo, nbdOptGo:
			export := s.exportOf(data)
			if export == nil {
				if err := nbdReply(c, opt.Option, nbdRepErrUnknown, nil); err != nil {
					return nil, err
				}
				continue
			}
			info := binary.BigEndian.AppendUint16(nil, nbdInfoExport)
			info = binary.BigEndian.AppendUint64(info, uint64(export.Size())) //nolint:gosec // G115: a partition's size
			info = binary.BigEndian.AppendUint16(info, nbdTransmitFlags)
			if err := nbdReply(c, opt.Option, nbdRepInfo, info); err != nil {
				return nil, err
			}
			if err := nbdReply(c, opt.Option, nbdRepAck, nil); err != nil {
				return nil, err
			}
			if opt.Option == nbdOptGo {
				return export, nil
			}
		case nbdOptAbort:
			return nil, nbdReply(c, opt.Option, nbdRepAck, nil)
		default:
			if err := nbdReply(c, opt.Option, nbdRepErrUnsup, nil); err != nil {
				return nil, err
			}
		}
	}
}

// exportOf reads the export name out of the data of NBD_OPT_GO or
// NBD_OPT_INFO.
func (s *nbdServer) exportOf(data []byte) *io.SectionReader {
	if len(data) < 4 {
		return nil
	}
	n := int(binary.BigEndian.Uint32(data))
	if n > len(data)-4 {
		return nil
	}
	return s.exports[string(data[4:4+n])]
}

func nbdReply(c net.Conn, option, typ uint32, data []byte) error {
	b := binary.BigEndian.AppendUint64(nil, nbdRepMagic)
	b = binary.BigEndian.AppendUint32(b, option)
	b = binary.BigEndian.AppendUint32(b, typ)
	b = binary.BigEndian.AppendUint32(b, uint32(len(data))) //nolint:gosec // G115: a reply of a few bytes
	_, err := c.Write(append(b, data...))
	return err
}

// transmit answers reads of export until the client disconnects.
func (s *nbdServer) transmit(c net.Conn, export *io.SectionReader) error {
	buf := make([]byte, 0, 1<<20)
	for {
		var req struct {
			Magic  uint32
			Flags  uint16
			Type   uint16
			Handle uint64
			Offset uint64
			Length uint32
		}
		if err := binary.Read(c, binary.BigEndian, &req); err != nil {
			return err
		}
		if req.Magic != nbdRequestMagic {
			return errors.New("the client sent a request without its magic")
		}
		switch req.Type {
		case nbdCmdDisc:
			return nil
		case nbdCmdRead:
			end := req.Offset + uint64(req.Length)
			if req.Length > nbdMaxRead || end < req.Offset || end > uint64(export.Size()) { //nolint:gosec // G115: a partition's size
				if err := nbdAnswer(c, req.Handle, nbdErrInval, nil); err != nil {
					return err
				}
				continue
			}
			if cap(buf) < int(req.Length) {
				buf = make([]byte, req.Length)
			}
			buf = buf[:req.Length]
			if _, err := export.ReadAt(buf, int64(req.Offset)); err != nil && !errors.Is(err, io.EOF) { //nolint:gosec // G115: checked against the size above
				log.Printf("rescue: nbd: reading the image: %v", err)
				if err := nbdAnswer(c, req.Handle, nbdErrInval, nil); err != nil {
					return err
				}
				continue
			}
			if err := nbdAnswer(c, req.Handle, 0, buf); err != nil {
				return err
			}
		case nbdCmdWrite:
			if _, err := io.CopyN(io.Discard, c, int64(req.Length)); err != nil {
				return err
			}
			if err := nbdAnswer(c, req.Handle, nbdErrPerm, nil); err != nil {
				return err
			}
		default:
			if err := nbdAnswer(c, req.Handle, nbdErrInval, nil); err != nil {
				return err
			}
		}
	}
}

func nbdAnswer(c net.Conn, handle uint64, code uint32, data []byte) error {
	b := binary.BigEndian.AppendUint32(make([]byte, 0, 16+len(data)), nbdReplyMagic)
	b = binary.BigEndian.AppendUint32(b, code)
	b = binary.BigEndian.AppendUint64(b, handle)
	_, err := c.Write(append(b, data...))
	return err
}
