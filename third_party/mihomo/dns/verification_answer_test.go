package dns

import (
	D "github.com/miekg/dns"
	"net"
	"testing"
	"time"
)

func TestVerificationAnswerUsesActualCNAMEExpiryAndDoesNotConsumeCacheRecovery(t *testing.T) {
	q := new(D.Msg)
	q.SetQuestion("start.controlled.test.", D.TypeA)
	reply := new(D.Msg)
	reply.SetReply(q)
	reply.Answer = []D.RR{&D.CNAME{Hdr: D.RR_Header{Name: q.Question[0].Name, Rrtype: D.TypeCNAME, Class: D.ClassINET, Ttl: 3}, Target: "end.controlled.test."}, &D.A{Hdr: D.RR_Header{Name: "end.controlled.test.", Rrtype: D.TypeA, Class: D.ClassINET, Ttl: 60}, A: net.ParseIP("192.0.2.9")}}
	received := time.Now().Add(-time.Second)
	a := &BoundedDNSAnswer{query: q, message: reply, received: received}
	ips, until, err := a.VerificationAddresses()
	if err != nil || len(ips) != 1 || ips[0].String() != "192.0.2.9" || !until.Equal(received.Add(3*time.Second)) || a.used.Load() {
		t.Fatalf("bad diagnostic lease: %v %v %v", ips, until, err)
	}
	for _, mutate := range []func(){func() { reply.Answer[0].Header().Ttl = 0 }, func() { reply.Answer[0].Header().Ttl = 3; a.received = time.Now().Add(-4 * time.Second) }, func() { a.received = time.Now(); reply.Question[0].Qtype = D.TypeAAAA }} {
		mutate()
		if _, _, err := a.VerificationAddresses(); err == nil {
			t.Fatal("expired, zero-TTL or mismatched answer admitted")
		}
	}
}
