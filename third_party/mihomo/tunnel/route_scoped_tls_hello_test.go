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
		hello, _ := inspectScopedClientHello(buf, &sync.Mutex{}, deadline)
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

// A proxy rule may spend the entire peek budget resolving its destination or
// validating the scoped candidates while the client hello is already buffered.
func TestScopedTLSHelloAfterRouteResolution(t *testing.T) {
	body := append([]byte{3, 3}, make([]byte, 32)...)
	body = append(body, 0, 0, 2, 0xc0, 0x2f, 1, 0)
	record := scopedTestTLSRecord(scopedTestTLSMessage(1, body))
	for _, tc := range []struct {
		name     string
		buffered []byte
		accept   bool
	}{
		{"complete", record, true},
		{"partial_header", record[:2], false},
		{"partial_body", record[:len(record)-1], false},
		{"trailing_data", append(bytes.Clone(record), 23), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client, peer := net.Pipe()
			defer client.Close()
			defer peer.Close()
			buf := N.NewBufferedConn(client)
			go func() { _, _ = peer.Write(tc.buffered) }()
			if _, err := buf.Peek(len(tc.buffered)); err != nil {
				t.Fatal(err)
			}
			hello, _ := inspectScopedClientHello(buf, &sync.Mutex{}, time.Now().Add(-time.Second))
			if (hello != nil) != tc.accept || hello != nil && hello.wire != string(record) {
				t.Fatalf("cached hello accepted = %t, want %t", hello != nil, tc.accept)
			}
			if buf.Buffered() != len(tc.buffered) {
				t.Fatal("inspection consumed inbound bytes")
			}
		})
	}
}

func TestScopedTLSHelloServerCompatibilityAndBounds(t *testing.T) {
	offer := tlsHelloOffer{session: "x", ciphers: map[uint16]bool{0xc02f: true, 0x009e: true, 0x009f: true, 0x1301: true},
		versions: map[uint16]bool{tls.VersionTLS12: true, tls.VersionTLS13: true},
		groups:   map[uint16]bool{23: true, 29: true}, shares: map[uint16]bool{29: true},
		extensions: map[uint16]bool{18: true, 28: true, 34: true, 43: true, 51: true, 17513: true, 17613: true}}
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
		{"TLS12_DHE_RSA_AES128_GCM", scopedTestTLSRecord(build(random, "", 0x009e)), true, false},
		{"TLS12_DHE_RSA_AES256_GCM", scopedTestTLSRecord(build(random, "", 0x009f)), true, false},
		{"TLS12_fresh_session", scopedTestTLSRecord(build(random, "new", 0xc02f)), true, false},
		{"TLS12_multiple_SCTs", scopedTestTLSRecord(build(random, "", 0xc02f, scts)), true, false},
		{"TLS12_empty_SCT_list", scopedTestTLSRecord(build(random, "", 0xc02f, sctExtension(0, 0))), false, false},
		{"TLS12_empty_SCT", scopedTestTLSRecord(build(random, "", 0xc02f, sctExtension(0, 2, 0, 0))), false, false},
		{"TLS12_truncated_SCT", scopedTestTLSRecord(build(random, "", 0xc02f, sctExtension(0, 3, 0, 2, 1))), false, false},
		{"TLS12_trailing_list_byte", scopedTestTLSRecord(build(random, "", 0xc02f, sctExtension(0, 4, 0, 1, 1, 0))), false, false},
		{"TLS12_trailing_extension_byte", scopedTestTLSRecord(build(random, "", 0xc02f, sctExtension(0, 3, 0, 1, 1, 0))), false, false},
		{"TLS13_SCT_in_ServerHello", scopedTestTLSRecord(build(random, "x", 0x1301, version, share, scts)), false, false},
		{"TLS13_four_records", split(ok13, 4), true, false},
		{"TLS12_record_size_limit", scopedTestTLSRecord(build(random, "", 0xc02f, []byte{0, 28, 0, 2, 64, 0})), true, false},
		{"TLS12_oversized_record_limit", scopedTestTLSRecord(build(random, "", 0xc02f, []byte{0, 28, 0, 2, 64, 1})), false, false},
		{"TLS12_short_record_limit", scopedTestTLSRecord(build(random, "", 0xc02f, []byte{0, 28, 0, 1, 64})), false, false},
		{"TLS13_record_limit_in_ServerHello", scopedTestTLSRecord(build(random, "x", 0x1301, version, share, []byte{0, 28, 0, 2, 0, 64})), false, false},
		{"TLS13_ALPS_in_ServerHello", scopedTestTLSRecord(build(random, "x", 0x1301, version, share, []byte{0x44, 0xcd, 0, 0})), false, false},
		{"TLS13_credentials_in_ServerHello", scopedTestTLSRecord(build(random, "x", 0x1301, version, share, []byte{0, 34, 0, 0})), false, false},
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

func TestScopedTLSHelloOfferedCipherCompatibility(t *testing.T) {
	for _, tc := range []struct {
		suite uint16
		race  bool
	}{
		{0x009e, true}, {0x009f, true}, {0x00ff, true}, {0x5600, true},
		{0x2a2a, true}, {0xffab, false}, // GREASE vs selectable private-use suite.
	} {
		body := append([]byte{3, 3}, make([]byte, 32)...)
		body = append(body, 0, 0, 4, 0xc0, 0x2f, byte(tc.suite>>8), byte(tc.suite), 1, 0)
		if _, ok := parseScopedClientHello(scopedTestTLSMessage(1, body)); ok != tc.race {
			t.Errorf("offer containing suite %#04x: race=%v", tc.suite, ok)
		}
	}
}

func TestScopedTLSHelloModernClientExtensions(t *testing.T) {
	ext := func(typ uint16, data ...byte) []byte {
		return append([]byte{byte(typ >> 8), byte(typ), 0, byte(len(data))}, data...)
	}
	h2 := []byte{0, 3, 2, 'h', '2'}
	alpn, versions := ext(16, h2...), ext(43, 4, 3, 4, 3, 3)
	for _, tc := range []struct {
		name       string
		extensions [][]byte
		valid      bool
	}{
		{"modern", [][]byte{ext(17613, h2...), versions, ext(34, 0, 4, 8, 4, 4, 3), ext(28, 64, 1), alpn}, true},
		{"legacy_ALPS_codepoint", [][]byte{alpn, ext(17513, h2...), versions}, true},
		{"TLS12_record_limit", [][]byte{ext(28, 0, 64)}, true},
		{"both_ALPS_versions", [][]byte{alpn, versions, ext(17513, h2...), ext(17613, h2...)}, false},
		{"ALPS_without_ALPN", [][]byte{versions, ext(17613, h2...)}, false},
		{"ALPS_unoffered_protocol", [][]byte{versions, alpn, ext(17613, 0, 2, 1, 'x')}, false},
		{"ALPS_empty_protocol", [][]byte{versions, alpn, ext(17613, 0, 1, 0)}, false},
		{"ALPS_duplicate_protocol", [][]byte{versions, alpn, ext(17613, 0, 6, 2, 'h', '2', 2, 'h', '2')}, false},
		{"ALPS_truncated", [][]byte{versions, alpn, ext(17613, 0, 2, 2, 'h')}, false},
		{"ALPS_trailing", [][]byte{versions, alpn, ext(17613, 0, 3, 2, 'h', '2', 0)}, false},
		{"TLS12_ALPS", [][]byte{alpn, ext(17613, h2...)}, false},
		{"TLS12_credentials", [][]byte{ext(34, 0, 2, 8, 4)}, false},
		{"odd_signature_list", [][]byte{versions, ext(34, 0, 1, 8)}, false},
		{"empty_signature_list", [][]byte{versions, ext(34, 0, 0)}, false},
		{"duplicate_signature", [][]byte{versions, ext(34, 0, 4, 8, 4, 8, 4)}, false},
		{"record_limit_small", [][]byte{versions, ext(28, 0, 63)}, false},
		{"record_limit_large", [][]byte{versions, ext(28, 64, 2)}, false},
		{"record_limit_trailing", [][]byte{versions, ext(28, 0, 64, 1)}, false},
		{"TLS12_record_limit_large", [][]byte{ext(28, 64, 1)}, false},
		{"ECH_outer", [][]byte{versions, ext(0xfe0d, 0)}, false},
		{"early_data", [][]byte{versions, ext(42)}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := append([]byte{3, 3}, make([]byte, 32)...)
			body = append(body, 0, 0, 4, 0xc0, 0x2f, 0x13, 1, 1, 0)
			wire := bytes.Join(tc.extensions, nil)
			body = binary.BigEndian.AppendUint16(body, uint16(len(wire)))
			body = append(body, wire...)
			if _, ok := parseScopedClientHello(scopedTestTLSMessage(1, body)); ok != tc.valid {
				t.Fatal("admission", ok)
			}
		})
	}
}

func TestScopedHelloCountsSeparateInspectionFromRacing(t *testing.T) {
	body := append([]byte{3, 3}, make([]byte, 32)...)
	body = append(body, 0, 0, 2, 0xc0, 0x2f, 1, 0)
	record := scopedTestTLSRecord(scopedTestTLSMessage(1, body))
	for _, tc := range []struct {
		want string
		wire []byte
	}{
		{"tcpHelloNonTLS", []byte("HEAD / HTTP/1.1\r\n\r\n")},
		{"tcpHelloIncomplete", record[:6]},
		{"tcpHelloUnsupported", []byte{22, 3, 4, 0, 2}},
		{"tcpHelloUnsupported", []byte{23, 3, 3, 0, 1, 0}},
		{"tcpHelloTrailing", append(append([]byte(nil), record...), 0)},
		{"tcpHelloUnsupported", scopedTestTLSRecord([]byte{1, 0, 0, 0})},
		{"tcpHelloReady", record},
	} {
		lhs, rhs := net.Pipe()
		defer lhs.Close()
		defer rhs.Close()
		in := N.NewBufferedConn(lhs)
		// net.Pipe rejects SetReadDeadline as soon as either end is
		// closed. Keep the peer live while classifying buffered bytes.
		go func() { _, _ = rhs.Write(tc.wire) }()
		if _, err := in.Peek(len(tc.wire)); err != nil {
			t.Fatal(err)
		}
		before, after := map[string]int64{}, map[string]int64{}
		AppendSelectionReviewCounts(before)
		deadline := time.Now().Add(time.Second)
		if tc.want == "tcpHelloIncomplete" {
			// Exhaust the inspection budget without waiting for an EOF.
			deadline = time.Now()
		}
		hello, why := inspectScopedClientHello(in, &sync.Mutex{}, deadline)
		want := map[string]string{
			"tcpHelloIncomplete": "incomplete", "tcpHelloNonTLS": "non_tls",
			"tcpHelloTrailing": "trailing_data", "tcpHelloUnsupported": "unsupported_hello",
		}[tc.want]
		if why != want {
			t.Fatalf("%s skip=%q want=%q", tc.want, why, want)
		}
		AppendSelectionReviewCounts(after)
		if (hello != nil) != (tc.want == "tcpHelloReady") || in.Buffered() != len(tc.wire) {
			t.Fatal("inspection changed stream", tc.want)
		}
		if after[tc.want] != before[tc.want]+1 {
			t.Fatal(tc.want, after)
		}
		for key, n := range after {
			if key != tc.want && before[key] != n {
				t.Fatalf("inspection also counted %s", key)
			}
		}
	}
}

func TestTLSHelloDeclineCountsOnlyRecognizedExclusions(t *testing.T) {
	var totals selectionReviewTotals
	for i, typ := range []uint16{42, 0xfe0d, 0xfd00, 0xffff, 0} {
		body := append([]byte{3, 3}, make([]byte, 32)...)
		body = append(body, 0, 0, 2, 0xc0, 0x2f, 1, 0, 0, 5, byte(typ>>8), byte(typ), 0, 1, 0)
		offer, ok := parseScopedClientHello(scopedTestTLSMessage(1, body))
		if ok {
			t.Fatalf("unsupported client record %d was accepted", i)
		}
		totals.declinedClientHello(offer.excludedExtension)
	}
	if totals.tcpHelloUnsupported.Load() != 5 || totals.tcpHelloPrivate.Load() != 2 || totals.tcpHelloEarlyData.Load() != 1 || totals.tcpHelloReady.Load() != 0 {
		t.Fatalf("unexpected unsupported=%d private=%d early=%d ready=%d", totals.tcpHelloUnsupported.Load(), totals.tcpHelloPrivate.Load(), totals.tcpHelloEarlyData.Load(), totals.tcpHelloReady.Load())
	}
}

func TestRejectedHelloClassificationIsIndependentOfExtensionOrder(t *testing.T) {
	// The first unsupported extension need not be the sensitive one.
	// Never inspect opaque bodies or scan past a broken length.
	ext := func(typ uint16, data ...byte) []byte {
		return append([]byte{byte(typ >> 8), byte(typ), 0, byte(len(data))}, data...)
	}
	unknown, private, early := ext(0xffff), ext(0xfe0d, 1), ext(0x002a)
	for _, tc := range []struct {
		name   string
		want   uint16
		fields [][]byte
	}{
		{"unknown first", 0xfe0d, [][]byte{unknown, private}},
		{"private first", 0xfe0d, [][]byte{private, unknown}},
		{"private legacy", 0xfd00, [][]byte{unknown, ext(0xfd00)}},
		{"early last", 42, [][]byte{unknown, private, early}},
		{"early first", 42, [][]byte{early, private, unknown}},
		{"private then early", 42, [][]byte{private, early}},
		{"opaque", 0, [][]byte{ext(0xffff, private...)}},
		{"bad length", 0, [][]byte{unknown, {0, 51, 0, 18}, private}},
		{"duplicate", 0, [][]byte{ext(18), ext(18)}},
		{"only unknown", 0, [][]byte{unknown}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fields := bytes.Join(tc.fields, nil)
			body := append([]byte{3, 3}, make([]byte, 32)...)
			body = append(body, 0, 0, 2, 0xc0, 0x2f, 1, 0, 0, byte(len(fields)))
			offer, ok := parseScopedClientHello(scopedTestTLSMessage(1, append(body, fields...)))
			if ok || offer.excludedExtension != tc.want {
				t.Fatalf("accepted=%v class=0x%x want rejection/0x%x", ok, offer.excludedExtension, tc.want)
			}
		})
	}
}
