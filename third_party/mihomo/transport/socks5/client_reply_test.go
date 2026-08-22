package socks5

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"strconv"
	"testing"
)

type clientReplyFixture struct {
	*bytes.Reader
	requests bytes.Buffer
}

func (f *clientReplyFixture) Write(p []byte) (int, error) { return f.requests.Write(p) }

func TestClientHandshakeRejectsNonzeroReplyWithoutReadingBoundAddress(t *testing.T) {
	for _, command := range []Command{CmdConnect, CmdBind, CmdUDPAssociate} {
		for _, code := range []byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 255} {
			t.Run(fmt.Sprintf("command%d-reply%d", command, code), func(t *testing.T) {
				// Error status is decisive even if the peer sends no address.
				f := &clientReplyFixture{Reader: bytes.NewReader([]byte{Version, 0, Version, code, 0})}
				address, err := ClientHandshake(f, Addr{AtypIPv4, 192, 0, 2, 1, 1, 187}, command, nil)
				var status Error
				if address != nil || !errors.As(err, &status) || status != Error(code) {
					t.Fatalf("rejected SOCKS reply became success or unrelated EOF: address=%v error=%v", address, err)
				}
			})
		}
	}
}

func TestClientHandshakeSuccessPreservesAddressAndApplicationBytes(t *testing.T) {
	for _, command := range []Command{CmdConnect, CmdBind, CmdUDPAssociate} {
		for _, address := range []Addr{
			{AtypIPv4, 192, 0, 2, 4, 1, 187},
			{AtypDomainName, 4, 't', 'e', 's', 't', 0, 80},
			{AtypIPv6, 0x20, 1, 0x0d, 0xb8, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1, 1, 187},
		} {
			t.Run(fmt.Sprintf("command%d-type%d", command, address[0]), func(t *testing.T) {
				wire := append([]byte{Version, 0, Version, 0, 0}, address...)
				wire = append(wire, []byte("untouched-application-data")...)
				f := &clientReplyFixture{Reader: bytes.NewReader(wire)}
				got, err := ClientHandshake(f, Addr{AtypIPv4, 192, 0, 2, 1, 1, 187}, command, nil)
				if err != nil || !bytes.Equal(got, address) {
					t.Fatal("valid successful reply changed", got, err)
				}
				remaining, err := io.ReadAll(f)
				if err != nil || string(remaining) != "untouched-application-data" {
					t.Fatal("handshake consumed business bytes", remaining, err)
				}
			})
		}
	}
}

func TestClientHandshakeRejectsMalformedReplyHeader(t *testing.T) {
	for _, header := range [][]byte{{4, 0, 0}, {Version, 0, 1}, {4, 5, 0}} {
		t.Run(fmt.Sprintf("%x", header), func(t *testing.T) {
			wire := append([]byte{Version, 0}, header...)
			wire = append(wire, []byte{AtypIPv4, 192, 0, 2, 4, 0, 80}...)
			f := &clientReplyFixture{Reader: bytes.NewReader(wire)}
			address, err := ClientHandshake(f, Addr{AtypIPv4, 192, 0, 2, 1, 0, 80}, CmdConnect, nil)
			if address != nil || err == nil {
				t.Fatal("malformed reply accepted", address, err)
			}
		})
	}
}

func TestClientHandshakeTruncatedReplyCannotSucceed(t *testing.T) {
	for _, partial := range [][]byte{{}, {Version}, {Version, 0}, {Version, 0, 0, AtypIPv4, 127}} {
		t.Run(fmt.Sprintf("%x", partial), func(t *testing.T) {
			f := &clientReplyFixture{Reader: bytes.NewReader(append([]byte{Version, 0}, partial...))}
			_, err := ClientHandshake(f, Addr{AtypIPv4, 192, 0, 2, 1, 0, 80}, CmdConnect, nil)
			if !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
				t.Fatal("truncated reply returned success or invented a target refusal", err)
			}
		})
	}
}

func TestClientHandshakeFullRejectedReplyDoesNotYieldAddressOrConsumePayload(t *testing.T) {
	for _, code := range []byte{1, 2, 3, 4, 5, 6, 7, 8} {
		t.Run(strconv.Itoa(int(code)), func(t *testing.T) {
			trailing := []byte{AtypIPv4, 192, 0, 2, 9, 0, 80, 'n', 'o', 't', '-', 'b', 'u', 's', 'i', 'n', 'e', 's', 's'}
			f := &clientReplyFixture{Reader: bytes.NewReader(append([]byte{Version, 0, Version, code, 0}, trailing...))}
			address, err := ClientHandshake(f, Addr{AtypIPv4, 192, 0, 2, 1, 0, 80}, CmdConnect, nil)
			var status Error
			if address != nil || !errors.As(err, &status) || status != Error(code) {
				t.Fatal("complete rejection fabricated a usable connection", err)
			}
			left, err := io.ReadAll(f)
			if err != nil || !bytes.Equal(left, trailing) {
				t.Fatal("rejected reply consumed address/application payload", err)
			}
		})
	}
}
