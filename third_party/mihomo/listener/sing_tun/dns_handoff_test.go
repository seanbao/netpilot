package sing_tun

import (
	"context"
	"errors"
	"github.com/metacubex/mihomo/component/resolver"
	"github.com/metacubex/sing/common/buf"
	M "github.com/metacubex/sing/common/metadata"
	N "github.com/metacubex/sing/common/network"
	D "github.com/miekg/dns"
	"testing"
	"time"
)

type handoffReply struct {
	target M.Socksaddr
	data   []byte
	calls  int
	err    error
}

func (w *handoffReply) WritePacket(p *buf.Buffer, dest M.Socksaddr) error {
	w.calls++
	w.target = dest
	w.data = append([]byte(nil), p.Bytes()...)
	if w.err == nil {
		p.Release()
	}
	return w.err
}

func TestDNSUnderlayFailureCompletesOnlyLiveQueries(t *testing.T) {
	for _, mode := range []string{"declined", "capacity", "cancelled", "shutdown", "malformed", "writerGone", "writeError"} {
		t.Run(mode, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			gate := NewStartupDispatchGate()
			gate.Release()
			l := &Listener{startupGate: gate}
			h := &ListenerHandler{startupGate: gate}
			pending := l.PauseForUnderlay()
			defer pending.Finish(false)
			q := new(D.Msg).SetQuestion("relay.test.", D.TypeAAAA)
			q.SetEdns0(1232, true)
			raw, err := q.Pack()
			if err != nil {
				t.Fatal(err)
			}
			if mode == "malformed" {
				raw = raw[:3]
			}
			n := len(raw)
			if mode == "declined" || mode == "writeError" {
				n = resolver.SafeDnsPacketSize
			}
			packet := buf.NewSize(n)
			packet.Write(raw)
			endpoint := M.ParseSocksaddr("172.19.0.2:53")
			reply := new(handoffReply)
			var w N.PacketWriter = reply
			if mode == "writerGone" {
				w = nil
			}
			if mode == "writeError" {
				reply.err = errors.New("closed")
			}
			if mode == "capacity" {
				gate.waiters.Store(handoffLimit)
			}
			done := make(chan struct{})
			go func() {
				defer close(done)
				h.relayDnsPacket(ctx, packet, N.ReadWaitOptions{MTU: resolver.SafeDnsPacketSize}, endpoint, nil, &w, gate.captureDNS(), time.Now())
			}()
			if mode != "capacity" {
				awaitUnderlayWaiters(t, gate, 1)
				switch mode {
				case "shutdown":
					gate.Abort()
				case "cancelled":
					cancel()
				default:
					pending.Finish(false)
				}
			}
			select {
			case <-done:
			case <-time.After(2 * time.Second):
				t.Fatal("relay did not finish")
			}
			if packet.Cap() != 0 {
				t.Fatal("input not released")
			}
			switch mode {
			case "shutdown", "cancelled", "malformed", "writerGone":
				if reply.calls != 0 {
					t.Fatal("unexpected reply after retirement or malformed input")
				}
			default:
				var answer D.Msg
				if reply.calls != 1 || reply.target != endpoint || answer.Unpack(reply.data) != nil || !answer.Response ||
					!answer.RecursionAvailable || answer.Id != q.Id || answer.Rcode != D.RcodeServerFailure ||
					len(answer.Question) != 1 || answer.Question[0] != q.Question[0] || len(answer.Answer)+len(answer.Ns)+len(answer.Extra) != 0 {
					t.Fatalf("expected one temporary failure for original question: calls=%d response=%v", reply.calls, answer.String())
				}
			}
		})
	}
}

func TestDNSHandoffFailureHasNoAnswerForNonQueries(t *testing.T) {
	for _, mode := range []string{"empty", "response", "multi", "class", "truncated", "notify", "answer"} {
		q := new(D.Msg).SetQuestion("relay.test.", D.TypeA)
		switch mode {
		case "empty":
			q.Question = nil
		case "response":
			q.Response = true
		case "multi":
			q.Question = append(q.Question, q.Question[0])
		case "class":
			q.Question[0].Qclass = D.ClassCHAOS
		case "truncated":
			q.Truncated = true
		case "notify":
			q.Opcode = D.OpcodeNotify
		case "answer":
			q.Answer = []D.RR{&D.A{Hdr: D.RR_Header{Name: "relay.test.", Rrtype: D.TypeA, Class: D.ClassINET}}}
		}
		wire, err := q.Pack()
		if err != nil {
			t.Fatal(mode, err)
		}
		if _, err = handoffDNSFailure(wire, nil); err == nil {
			t.Fatalf("accepted %s", mode)
		}
	}
}
