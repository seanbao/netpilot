package socks5

import (
	"bytes"
	"io"
	"testing"
	"time"
)

type commandShortWriter struct {
	*clientReplyFixture
	writes int
}

func (f *commandShortWriter) Write(p []byte) (int, error) {
	f.writes++
	n, err := f.clientReplyFixture.Write(p)
	if f.writes == 2 && n > 0 {
		n--
	}
	return n, err
}

func TestClientHandshakeConnectObserverOnlyCompleteCommandAndReply(t *testing.T) {
	for _, tc := range []struct {
		name      string
		command   Command
		response  []byte
		short     bool
		want      int
		wantError bool
	}{
		{"connect", CmdConnect, []byte{5, 0, 0, AtypIPv4, 127, 0, 0, 1, 0, 80}, false, 1, false},
		{"bind", CmdBind, []byte{5, 0, 0, AtypIPv4, 127, 0, 0, 1, 0, 80}, false, 0, false},
		{"udp", CmdUDPAssociate, []byte{5, 0, 0, AtypIPv4, 127, 0, 0, 1, 0, 80}, false, 0, false},
		{"short-command", CmdConnect, []byte{5, 0, 0, AtypIPv4, 127, 0, 0, 1, 0, 80}, true, 0, false},
		{"rejected", CmdConnect, []byte{5, 5, 0}, false, 0, true},
		{"bad-version", CmdConnect, []byte{4, 0, 0}, false, 0, true},
		{"truncated-bound", CmdConnect, []byte{5, 0, 0, AtypIPv4, 127}, false, 0, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			wire := append([]byte{5, 0}, tc.response...)
			if !tc.wantError {
				wire = append(wire, []byte("untouched-application")...)
			}
			fixture := &clientReplyFixture{Reader: bytes.NewReader(wire)}
			var rw io.ReadWriter = fixture
			if tc.short {
				rw = &commandShortWriter{clientReplyFixture: fixture}
			}
			observed := 0
			_, err := ClientHandshakeWithConnectObserver(rw, Addr{AtypDomainName, 1, 't', 1, 187}, tc.command, nil, func(started, finished time.Time) {
				if started.IsZero() || finished.Before(started) {
					t.Error("actual monotonic interval missing")
				}
				observed++
			})
			if (err != nil) != tc.wantError || observed != tc.want {
				t.Fatal("unexpected observer/legacy result", observed, err)
			}
			if !tc.wantError {
				rest, err := io.ReadAll(fixture)
				if err != nil || string(rest) != "untouched-application" {
					t.Fatal("observer consumed application bytes", string(rest), err)
				}
			}
		})
	}
}

func TestClientHandshakeConnectObserverPanicCannotChangeBusiness(t *testing.T) {
	fixture := &clientReplyFixture{Reader: bytes.NewReader([]byte{5, 0, 5, 0, 0, AtypIPv4, 127, 0, 0, 1, 0, 80})}
	if _, err := ClientHandshakeWithConnectObserver(fixture, Addr{AtypIPv4, 127, 0, 0, 1, 1, 187}, CmdConnect, nil, func(time.Time, time.Time) { panic("observation unavailable") }); err != nil {
		t.Fatal(err)
	}
}
