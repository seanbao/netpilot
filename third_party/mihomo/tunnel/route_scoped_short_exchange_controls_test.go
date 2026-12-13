package tunnel

import (
	"io"
	"testing"
	"time"
)

func TestShortExchangeRejectsMultiplexingAndOverlappingOrIdleObservations(t *testing.T) {
	for _, offer := range []tlsHelloOffer{{protocols: map[string]bool{"h2": true}}, {protocols: map[string]bool{"http/1.1": true, "h2": true}}} {
		if singleStreamTLSOffer(offer) {
			t.Fatal("multiplexing offer admitted")
		}
	}
	origin := time.Now()
	first := &routeScopedResponseWaiting{finished: origin}
	for _, mode := range []string{"overlapping-reads", "overlapping-writes", "idle-before-upload", "idle-before-read", "read-error", "excess-duration"} {
		t.Run(mode, func(t *testing.T) {
			x := new(scopedShortExchange)
			record := append([]byte{23, 3, 3, 0, 40}, make([]byte, 40)...)
			write := origin.Add(time.Millisecond)
			read := write.Add(time.Millisecond)
			switch mode {
			case "overlapping-reads":
				x.begin(&x.reading)
				x.begin(&x.reading)
			case "overlapping-writes":
				x.begin(&x.writing)
				x.begin(&x.writing)
			case "idle-before-upload":
				x.finishWrite(origin, origin.Add(time.Second), record, nil, first)
			case "idle-before-read":
				x.finishWrite(write, write, record, nil, first)
				x.finishRead(read.Add(time.Second), read.Add(time.Second+time.Millisecond), 1, nil, first)
			case "read-error":
				x.finishRead(read, read, 0, io.ErrUnexpectedEOF, first)
			case "excess-duration":
				x.finishRead(read, read.Add(4*time.Second), 1, nil, first)
			}
			if !x.rejected.Load() {
				t.Fatal("ambiguous or idle observation retained")
			}
		})
	}
}

func TestShortExchangeRetriesNeedSameStreamHelloAndFreshServerReply(t *testing.T) {
	body := append([]byte{3, 3}, make([]byte, 32)...)
	body = append(body, 0, 0, 2, 0xc0, 0x2f, 1, 0)
	hello := scopedTestTLSRecord(scopedTestTLSMessage(1, body))
	ccsAndHello := append([]byte{20, 3, 3, 0, 1, 1}, hello...)
	origin := time.Now()
	first := &routeScopedResponseWaiting{finished: origin}
	for _, mode := range []string{"unsolicited_second_hello", "different_session", "late_client", "repeated_client_hello", "malformed_server_reply"} {
		t.Run(mode, func(t *testing.T) {
			offer := singleStreamClientHello(hello)
			if offer == nil {
				t.Fatal("invalid test hello")
			}
			s := &scopedShortExchange{expectRetry: mode != "unsolicited_second_hello", offer: offer}
			start := origin.Add(time.Millisecond)
			switch mode {
			case "different_session":
				s.offer.session = "different"
			case "late_client":
				start = start.Add(time.Second)
			}
			s.finishWrite(start, start, ccsAndHello, nil, first)
			switch mode {
			case "repeated_client_hello", "malformed_server_reply":
				if s.rejected.Load() || s.retrySent.IsZero() || s.replies != 0 || s.encryptedRecords != 0 {
					t.Fatal("the accepted retry was counted as application data")
				}
				if mode == "repeated_client_hello" {
					s.finishWrite(start, start, ccsAndHello, nil, first)
				} else {
					s.observeServerHello([]byte{22, 3, 3, 0, 99, 2}, start, start.Add(time.Millisecond))
				}
			}
			if !s.rejected.Load() {
				t.Fatal("invalid retry sequence admitted")
			}
		})
	}
}

func TestShortExchangeRequiresMatchedInitialServerHello(t *testing.T) {
	body := append([]byte{3, 3}, make([]byte, 32)...)
	body = append(body, 0, 0, 2, 0xc0, 0x2f, 1, 0)
	hello := scopedTestTLSRecord(scopedTestTLSMessage(1, body))
	offer := singleStreamClientHello(hello)
	if offer == nil {
		t.Fatal("invalid client fixture")
	}
	server := func(cipher byte) []byte {
		body := append([]byte{3, 3}, make([]byte, 32)...)
		body = append(body, 0, 0xc0, cipher, 0)
		return scopedTestTLSRecord(scopedTestTLSMessage(2, body))
	}
	for _, test := range []struct {
		name  string
		wire  []byte
		valid bool
	}{
		{"matched", server(0x2f), true},
		{"cipher-not-offered", server(0x30), false},
		{"invalid-header", []byte{22, 3, 3, 0, 2}, false},
		{"alert", []byte{21, 3, 3, 0, 2, 2, 40}, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			x := &scopedShortExchange{offer: offer}
			now := time.Now()
			x.observeServerHello(test.wire, now, now.Add(time.Millisecond))
			if x.rejected.Load() == test.valid || x.offer != nil {
				t.Fatal("invalid short-exchange negotiation verdict")
			}
		})
	}
	wire := server(0x2f)
	now := time.Now()
	for split := 1; split < len(wire); split++ {
		x := &scopedShortExchange{offer: offer}
		tmp := append([]byte(nil), wire[:split]...)
		x.observeServerHello(tmp, now, now)
		tmp[0] = 0
		x.observeServerHello(wire[split:], now, now)
		if x.rejected.Load() || x.offer != nil || x.helloPrefix != nil {
			t.Fatalf("legal split at %d rejected or retained", split)
		}
	}
	x := &scopedShortExchange{offer: offer}
	x.observeServerHello(wire[:8], now, now)
	x.finishWrite(now, now, []byte{23, 3, 3, 0, 1, 1}, nil, &routeScopedResponseWaiting{finished: now})
	if !x.rejected.Load() {
		t.Fatal("later ciphertext admitted before a complete ServerHello")
	}

}
