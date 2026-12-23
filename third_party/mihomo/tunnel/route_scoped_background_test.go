package tunnel

import (
	"encoding/binary"
	"io"
	"net"
	"testing"
)

func TestBackgroundHandshakeNeedsExactPlaintextSNI(t *testing.T) {
	name := []byte("login.example.org")
	ext := func(id uint16, data []byte) []byte {
		b := binary.BigEndian.AppendUint16(nil, id)
		b = binary.BigEndian.AppendUint16(b, uint16(len(data)))
		return append(b, data...)
	}
	sni := ext(0, append([]byte{0, byte(3 + len(name)), 0, 0, byte(len(name))}, name...))
	for _, tc := range []struct {
		name, host string
		fields     []byte
		want       bool
	}{
		{"valid", "Login.Example.org.", sni, true},
		{"missing", "login.example.org", nil, false},
		{"wrong", "cdn.example.org", sni, false},
		{"hidden", "login.example.org", append(ext(0xfe0d, nil), sni...), false},
		{"early", "login.example.org", append(ext(42, nil), sni...), false},
		{"conflicting", "login.example.org", append(append([]byte{}, sni...), sni...), false},
		{"unsupported", "login.example.org", append(ext(0xffff, nil), sni...), false},
		{"not-enabled", "", sni, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := append([]byte{3, 3}, make([]byte, 32)...)
			body = append(body, 0, 0, 2, 0xc0, 0x2f, 1, 0, 0, byte(len(tc.fields)))
			payload := scopedTestTLSRecord(scopedTestTLSMessage(1, append(body, tc.fields...)))
			offer := singleRecordClientHelloForName(payload, tc.host)
			if got := offer != nil && offer.matchesObservedName; got != tc.want {
				t.Fatal(got)
			}
			if (offer != nil) != (singleRecordClientHello(payload) != nil) {
				t.Fatal("background comparison changed race eligibility")
			}
			for _, bad := range [][]byte{payload[:len(payload)-1], append(payload, 0), []byte("GET / HTTP/1.1")} {
				if singleRecordClientHelloForName(bad, tc.host) != nil {
					t.Fatal("incomplete hello or trailing data")
				}
			}
		})
	}
}

type testBackgroundStream struct{ net.Conn }

func (testBackgroundStream) Read(p []byte) (int, error)  { return len(p), nil }
func (testBackgroundStream) Write(p []byte) (int, error) { return len(p), nil }

func TestBackgroundTLSStreamBound(t *testing.T) {
	c := &backgroundTLSConn{Conn: testBackgroundStream{}}
	block := make([]byte, 40<<10)
	if n, err := c.Read(block); n != 32<<10 || err != nil {
		t.Fatal(n, err)
	}
	if n, err := c.Read(block); n != 0 || err != io.ErrUnexpectedEOF {
		t.Fatal(n, err)
	}
	if n, err := c.Write(block[:8<<10]); n != 8<<10 || err != nil {
		t.Fatal(n, err)
	}
	if n, err := c.Write(block[:1]); n != 0 || err != io.ErrShortWrite {
		t.Fatal(n, err)
	}
	if c.download+c.upload != 40<<10 {
		t.Fatal("extra TLS bytes")
	}
}
