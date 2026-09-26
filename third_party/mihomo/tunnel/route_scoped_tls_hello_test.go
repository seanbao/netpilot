package tunnel

import (
	"bytes"
	"crypto/tls"
	"encoding/binary"
	"io"
	"net"
	"sync"
	"testing"
	"time"

	N "github.com/metacubex/mihomo/common/net"
)

func scopedTestTLSRecord(payload []byte) []byte {
	return append([]byte{22, 3, 3, byte(len(payload) >> 8), byte(len(payload))}, payload...)
}

func scopedTestTLSMessage(typ byte, body []byte) []byte {
	return append([]byte{typ, byte(len(body) >> 16), byte(len(body) >> 8), byte(len(body))}, body...)
}

type scopedHelloDeadlineLog struct {
	net.Conn
	set []time.Time
}

func (c *scopedHelloDeadlineLog) SetReadDeadline(t time.Time) error {
	c.set = append(c.set, t)
	return c.Conn.SetReadDeadline(t)
}

func TestScopedTLSHelloInspectionSharedDeadlineAndImmutableCopy(t *testing.T) {
	body := append([]byte{3, 3}, make([]byte, 32)...)
	body = append(body, 0, 0, 2, 0xc0, 0x2f, 1, 0)
	record := scopedTestTLSRecord(scopedTestTLSMessage(1, body))
	for _, partial := range []bool{false, true} {
		client, peer := net.Pipe()
		log := &scopedHelloDeadlineLog{Conn: client}
		buf := N.NewBufferedConn(log)
		prefix := record
		if partial {
			prefix = record[:8]
		}
		go func() { _, _ = peer.Write(prefix) }()
		if _, err := buf.Peek(1); err != nil {
			t.Fatal(err)
		}
		// Simulate an opportunistic peek which already spent 225 ms.
		deadline := time.Now().Add(tlsHelloInspectionBudget - 225*time.Millisecond)
		hello := inspectScopedClientHello(buf, &sync.Mutex{}, deadline)
		if len(log.set) != 2 || log.set[0] != deadline || !log.set[1].IsZero() || (hello == nil) != partial {
			t.Fatal("inspection added a deadline or failed to restore it", partial, log.set)
		}
		if partial {
			go func() { _, _ = peer.Write(record[len(prefix):]) }()
		}
		got := make([]byte, len(record))
		if _, err := io.ReadFull(buf, got); err != nil || !bytes.Equal(got, record) {
			t.Fatal("inspection consumed or poisoned the serial stream", err)
		}
		if hello != nil {
			go func() { _, _ = peer.Write(bytes.Repeat([]byte{0xa5}, len(record))) }()
			if _, err := buf.Peek(len(record)); err != nil || hello.wire != string(record) {
				t.Fatal("sealed bytes depended on the reusable inbound buffer", err)
			}
		}
		peer.Close()
		client.Close()
	}
}

func TestScopedTLSHelloServerCompatibilityAndBounds(t *testing.T) {
	offer := tlsHelloOffer{session: "x", ciphers: map[uint16]bool{0xc02f: true, 0x1301: true},
		versions: map[uint16]bool{tls.VersionTLS12: true, tls.VersionTLS13: true},
		groups:   map[uint16]bool{23: true, 29: true}, shares: map[uint16]bool{29: true},
		extensions: map[uint16]bool{18: true, 43: true, 51: true}}
	version := []byte{0, 43, 0, 2, 3, 4}
	share := append([]byte{0, 51, 0, 36, 0, 29, 0, 32}, make([]byte, 32)...)
	build := func(random []byte, session string, cipher uint16, extensions ...[]byte) []byte {
		body := append([]byte{3, 3}, random...)
		body = append(body, byte(len(session)))
		body = append(body, session...)
		body = append(body, byte(cipher>>8), byte(cipher), 0)
		if len(extensions) > 0 {
			ext := bytes.Join(extensions, nil)
			body = append(body, byte(len(ext)>>8), byte(len(ext)))
			body = append(body, ext...)
		}
		return scopedTestTLSMessage(2, body)
	}
	random := make([]byte, 32)
	sctExtension := func(data ...byte) []byte {
		return append([]byte{0, 18, 0, byte(len(data))}, data...)
	}
	scts := sctExtension(0, 7, 0, 1, 0x11, 0, 2, 0x22, 0x33)
	ok13 := build(random, "x", 0x1301, version, share)
	split := func(msg []byte, count int) []byte {
		var wire []byte
		for i := 0; i < count-1; i++ {
			wire = append(wire, scopedTestTLSRecord(msg[:1])...)
			msg = msg[1:]
		}
		return append(wire, scopedTestTLSRecord(msg)...)
	}
	shortShare := append([]byte{0, 51, 0, 5, 0, 29, 0, 1}, 1)
	retryNewGroup := []byte{0, 51, 0, 2, 0, 23}
	truncatedLength := bytes.Clone(ok13)
	truncatedLength[2]++
	largeFragment := make([]byte, 16384)
	largeFragment[0] = 2
	binary.BigEndian.PutUint16(largeFragment[2:], maxServerHelloFlight-4)
	overBudget := append(scopedTestTLSRecord(largeFragment), scopedTestTLSRecord(make([]byte, 16384))...)
	for _, tc := range []struct {
		name         string
		wire         []byte
		valid, retry bool
	}{
		{"TLS12_fresh_session", scopedTestTLSRecord(build(random, "new", 0xc02f)), true, false},
		{"TLS12_multiple_SCTs", scopedTestTLSRecord(build(random, "", 0xc02f, scts)), true, false},
		{"TLS12_empty_SCT_list", scopedTestTLSRecord(build(random, "", 0xc02f, sctExtension(0, 0))), false, false},
		{"TLS12_empty_SCT", scopedTestTLSRecord(build(random, "", 0xc02f, sctExtension(0, 2, 0, 0))), false, false},
		{"TLS12_truncated_SCT", scopedTestTLSRecord(build(random, "", 0xc02f, sctExtension(0, 3, 0, 2, 1))), false, false},
		{"TLS12_trailing_list_byte", scopedTestTLSRecord(build(random, "", 0xc02f, sctExtension(0, 4, 0, 1, 1, 0))), false, false},
		{"TLS12_trailing_extension_byte", scopedTestTLSRecord(build(random, "", 0xc02f, sctExtension(0, 3, 0, 1, 1, 0))), false, false},
		{"TLS13_SCT_in_ServerHello", scopedTestTLSRecord(build(random, "x", 0x1301, version, share, scts)), false, false},
		{"TLS13_four_records", split(ok13, 4), true, false},
		{"HRR", scopedTestTLSRecord(build(helloRetryRandom[:], "x", 0x1301, version, retryNewGroup)), true, true},
		{"HRR_cookie", scopedTestTLSRecord(build(helloRetryRandom[:], "x", 0x1301, version, []byte{0, 44, 0, 3, 0, 1, 1})), true, true},
		{"five_records", split(ok13, 5), false, false},
		{"32KiB_wire_budget", overBudget, false, false},
		{"truncated_handshake", scopedTestTLSRecord(truncatedLength), false, false},
		{"wrong_cipher", scopedTestTLSRecord(build(random, "x", 0x1302, version, share)), false, false},
		{"version_cipher_mismatch", scopedTestTLSRecord(build(random, "x", 0xc02f, version, share)), false, false},
		{"unsupported_version", scopedTestTLSRecord(build(random, "x", 0x1301, []byte{0, 43, 0, 2, 3, 5}, share)), false, false},
		{"session_echo", scopedTestTLSRecord(build(random, "y", 0x1301, version, share)), false, false},
		{"duplicate_extension", scopedTestTLSRecord(build(random, "x", 0x1301, version, version, share)), false, false},
		{"malformed_share", scopedTestTLSRecord(build(random, "x", 0x1301, version, shortShare)), false, false},
		{"missing_share", scopedTestTLSRecord(build(random, "x", 0x1301, version)), false, false},
		{"HRR_repeats_share", scopedTestTLSRecord(build(helloRetryRandom[:], "x", 0x1301, version, []byte{0, 51, 0, 2, 0, 29})), false, false},
		{"HRR_empty_change", scopedTestTLSRecord(build(helloRetryRandom[:], "x", 0x1301, version)), false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := readScopedServerHello(bytes.NewReader(tc.wire), &offer)
			if tc.valid != (err == nil) || tc.retry != got.retry || tc.valid && (!bytes.Equal(got.wire, tc.wire) || got.complete.IsZero()) {
				t.Fatal("ServerHello validation or retained wire", err, got.retry)
			}
		})
	}
}
