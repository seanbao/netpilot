package session

import (
	"io"
	"net"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"github.com/metacubex/mihomo/transport/anytls/pipe"
)

// Stream implements net.Conn
type Stream struct {
	id uint32

	sess *Session

	pipeR         *pipe.PipeReader
	pipeW         *pipe.PipeWriter
	writeDeadline pipe.PipeDeadline

	dieHook func()
	closed  atomic.Pointer[streamClose]

	reportOnce sync.Once
}

// The first close owns cleanup and publishes one immutable reason to
// concurrent readers and writers, including a FIN from the receive loop.
type streamClose struct {
	err     error
	peerFIN bool
}

// PeerFIN is true only if the first close was the peer's empty FIN frame
// for this exact stream. A whole session shutdown uses the same read error.
func (s *Stream) PeerFIN() bool {
	ended := s.closed.Load()
	return ended != nil && ended.peerFIN
}

// newStream initiates a Stream struct
func newStream(id uint32, sess *Session) *Stream {
	s := new(Stream)
	s.id = id
	s.sess = sess
	s.pipeR, s.pipeW = pipe.Pipe()
	s.writeDeadline = pipe.MakePipeDeadline()
	return s
}

// Read implements net.Conn
func (s *Stream) Read(b []byte) (n int, err error) {
	n, err = s.pipeR.Read(b)
	if n == 0 {
		if closed := s.closed.Load(); closed != nil {
			err = closed.err
		}
	}
	return
}

// Write implements net.Conn
func (s *Stream) Write(b []byte) (n int, err error) {
	select {
	case <-s.writeDeadline.Wait():
		return 0, os.ErrDeadlineExceeded
	default:
	}
	if closed := s.closed.Load(); closed != nil {
		return 0, closed.err
	}
	n, err = s.sess.writeDataFrame(s.id, b)
	return
}

// Close implements net.Conn
func (s *Stream) Close() error {
	return s.closeWithError(io.ErrClosedPipe)
}

// closeLocally does not echo a FIN to the remote peer.
func (s *Stream) closeLocally() {
	_ = s.finish(net.ErrClosed, false, false)
}

func (s *Stream) closeWithError(err error) error {
	return s.finish(err, true, false)
}

func (s *Stream) finish(reason error, notify, peerFIN bool) error {
	if !s.closed.CompareAndSwap(nil, &streamClose{reason, peerFIN}) {
		return s.closed.Load().err
	}
	_ = s.pipeR.Close()
	var err error
	if notify {
		err = s.sess.streamClosed(s.id)
	}
	// Reuse is safe only after the outgoing FIN and stream removal.
	if s.dieHook != nil {
		s.dieHook()
		s.dieHook = nil
	}
	return err
}

func (s *Stream) SetReadDeadline(t time.Time) error {
	return s.pipeR.SetReadDeadline(t)
}

func (s *Stream) SetWriteDeadline(t time.Time) error {
	s.writeDeadline.Set(t)
	return nil
}

func (s *Stream) SetDeadline(t time.Time) error {
	s.SetWriteDeadline(t)
	return s.SetReadDeadline(t)
}

// LocalAddr satisfies net.Conn interface
func (s *Stream) LocalAddr() net.Addr {
	if ts, ok := s.sess.conn.(interface {
		LocalAddr() net.Addr
	}); ok {
		return ts.LocalAddr()
	}
	return nil
}

// RemoteAddr satisfies net.Conn interface
func (s *Stream) RemoteAddr() net.Addr {
	if ts, ok := s.sess.conn.(interface {
		RemoteAddr() net.Addr
	}); ok {
		return ts.RemoteAddr()
	}
	return nil
}

// HandshakeFailure should be called when Server fail to create outbound proxy
func (s *Stream) HandshakeFailure(err error) error {
	var once bool
	s.reportOnce.Do(func() {
		once = true
	})
	if once && err != nil && s.sess.peerVersion.Load() >= 2 {
		f := newFrame(cmdSYNACK, s.id)
		f.data = []byte(err.Error())
		if _, err := s.sess.writeControlFrame(f); err != nil {
			return err
		}
	}
	return nil
}

// HandshakeSuccess should be called when Server success to create outbound proxy
func (s *Stream) HandshakeSuccess() error {
	var once bool
	s.reportOnce.Do(func() {
		once = true
	})
	if once && s.sess.peerVersion.Load() >= 2 {
		if _, err := s.sess.writeControlFrame(newFrame(cmdSYNACK, s.id)); err != nil {
			return err
		}
	}
	return nil
}
