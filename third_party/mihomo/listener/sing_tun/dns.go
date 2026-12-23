package sing_tun

import (
	"context"
	"net"
	"net/netip"
	"sync"
	"sync/atomic"
	"time"

	"github.com/metacubex/mihomo/component/resolver"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/listener/sing"

	"github.com/metacubex/sing/common/buf"
	"github.com/metacubex/sing/common/bufio"
	M "github.com/metacubex/sing/common/metadata"
	"github.com/metacubex/sing/common/network"
	D "github.com/miekg/dns"
)

func (h *ListenerHandler) ShouldHijackDns(targetAddr netip.AddrPort) bool {
	for _, addrPort := range h.DnsAddrPorts {
		if addrPort == targetAddr || (addrPort.Addr().IsUnspecified() && targetAddr.Port() == 53) {
			return true
		}
	}
	return false
}

func (h *ListenerHandler) NewConnection(ctx context.Context, conn net.Conn, metadata M.Metadata) error {
	if err := h.startupGate.Wait(ctx); err != nil {
		return err
	}
	if h.ShouldHijackDns(metadata.Destination.AddrPort()) {
		admission := h.startupGate.captureDNS()
		if err := admission.wait(ctx); err != nil {
			return err
		}
		if generation := admission.generation; generation != nil {
			scoped, cancel := context.WithCancel(ctx)
			defer cancel()
			// A persistent TCP DNS stream may contain further queries after
			// the switch. Retire just this one stream, including a blocked read.
			stop := context.AfterFunc(generation.ctx, cancel)
			defer stop()
			closeStream := context.AfterFunc(scoped, func() { _ = conn.Close() })
			defer closeStream()
			if !admission.current() {
				return errUnderlayChanged
			}
			ctx = scoped
		}
		return resolver.RelayDnsConn(ctx, conn, resolver.DefaultDnsReadTimeout)
	}
	if err := h.startupGate.waitForUnderlay(ctx); err != nil {
		return err
	}
	return h.ListenerHandler.NewConnection(ctx, conn, metadata)
}

func (h *ListenerHandler) NewPacket(ctx context.Context, key netip.AddrPort, buffer *buf.Buffer, metadata M.Metadata, init func(natConn network.PacketConn) network.PacketWriter) {
	dns := h.ShouldHijackDns(metadata.Destination.AddrPort())
	if err := h.waitForPacketStart(ctx, dns); err != nil {
		buffer.Release()
		return
	}
	if dns {
		writer := init(nil)
		rwOptions := network.ReadWaitOptions{
			FrontHeadroom: network.CalculateFrontHeadroom(writer),
			RearHeadroom:  network.CalculateRearHeadroom(writer),
			MTU:           resolver.SafeDnsPacketSize,
		}
		go h.relayDnsPacket(ctx, buffer, rwOptions, metadata.Destination, nil, &writer, h.startupGate.captureDNS(), time.Now())
		return
	}
	h.ListenerHandler.NewPacket(ctx, key, buffer, metadata, init)
}

func (h *ListenerHandler) NewPacketConnection(ctx context.Context, conn network.PacketConn, metadata M.Metadata) error {
	dns := h.ShouldHijackDns(metadata.Destination.AddrPort())
	if err := h.waitForPacketStart(ctx, dns); err != nil {
		return err
	}
	if dns {
		defer func() { _ = conn.Close() }()
		mutex := sync.Mutex{}
		var writer network.PacketWriter = conn // a new interface to set nil in defer
		defer func() {
			mutex.Lock() // this goroutine must exit after all conn.WritePacket() is not running
			defer mutex.Unlock()
			writer = nil
		}()
		rwOptions := network.ReadWaitOptions{
			FrontHeadroom: network.CalculateFrontHeadroom(conn),
			RearHeadroom:  network.CalculateRearHeadroom(conn),
			MTU:           resolver.SafeDnsPacketSize,
		}
		readWaiter, isReadWaiter := bufio.CreatePacketReadWaiter(conn)
		if isReadWaiter {
			readWaiter.InitializeReadWaiter(rwOptions)
		}
		for {
			var (
				readBuff *buf.Buffer
				dest     M.Socksaddr
				err      error
			)
			_ = conn.SetReadDeadline(time.Now().Add(resolver.DefaultDnsReadTimeout))
			readBuff = nil // clear last loop status, avoid repeat release
			if isReadWaiter {
				readBuff, dest, err = readWaiter.WaitReadPacket()
			} else {
				readBuff = rwOptions.NewPacketBuffer()
				dest, err = conn.ReadPacket(readBuff)
				if readBuff != nil {
					rwOptions.PostReturn(readBuff)
				}
			}
			if err != nil {
				if readBuff != nil {
					readBuff.Release()
				}
				if sing.ShouldIgnorePacketError(err) {
					break
				}
				return err
			}
			go h.relayDnsPacket(ctx, readBuff, rwOptions, dest, &mutex, &writer, h.startupGate.captureDNS(), time.Now())
		}
		return nil
	}
	return h.ListenerHandler.NewPacketConnection(ctx, conn, metadata)
}

// Count packet or association entry separately from received DNS messages.
// The latter may be read many times from one association.
func (h *ListenerHandler) waitForPacketStart(ctx context.Context, dns bool) error {
	if !dns {
		return h.startupGate.Wait(ctx)
	}
	dnsUDP.entries.Add(1)
	start := time.Now()
	err := h.startupGate.Wait(ctx)
	dnsUDP.startupMicros.Add(time.Since(start).Microseconds())
	if err != nil {
		dnsUDP.startupRejected.Add(1)
	}
	return err
}

// No names, packet identifiers, record contents or destinations.
var dnsUDP struct {
	entries, startupRejected, startupMicros, queuedMicros                atomic.Int64
	handoffMicros, answerMicros, writeMicros, stale, physical, deadlines atomic.Int64
	received, written, writeError, cancelled, invalid                    atomic.Int64
	handoffFailed, serverFailure, slowHandoff, slowAnswer, slowWrite     atomic.Int64
}

func AppendDNSRelayCounts(stats map[string]int64) {
	stats["dnsUdpEntries"] = dnsUDP.entries.Load()
	stats["dnsUdpStartupRejected"] = dnsUDP.startupRejected.Load()
	stats["dnsUdpStartupMicros"] = dnsUDP.startupMicros.Load()
	stats["dnsUdpQueuedMicros"] = dnsUDP.queuedMicros.Load()
	stats["dnsUdpHandoffMicros"] = dnsUDP.handoffMicros.Load()
	stats["dnsUdpAnswerMicros"] = dnsUDP.answerMicros.Load()
	stats["dnsUdpWriteMicros"] = dnsUDP.writeMicros.Load()
	stats["dnsUdpStale"] = dnsUDP.stale.Load()
	stats["dnsUdpPhysicalReady"] = dnsUDP.physical.Load()
	stats["dnsUdpDeadlines"] = dnsUDP.deadlines.Load()
	stats["dnsUdpReceived"] = dnsUDP.received.Load()
	stats["dnsUdpWritten"] = dnsUDP.written.Load()
	stats["dnsUdpWriteError"] = dnsUDP.writeError.Load()
	stats["dnsUdpCancelled"] = dnsUDP.cancelled.Load()
	stats["dnsUdpInvalid"] = dnsUDP.invalid.Load()
	stats["dnsUdpHandoffFailed"] = dnsUDP.handoffFailed.Load()
	stats["dnsUdpServerFailure"] = dnsUDP.serverFailure.Load()
	stats["dnsUdpSlowHandoff"] = dnsUDP.slowHandoff.Load()
	stats["dnsUdpSlowAnswer"] = dnsUDP.slowAnswer.Load()
	stats["dnsUdpSlowWrite"] = dnsUDP.slowWrite.Load()
}

// A temporary failure carries the question and transaction ID only. No
// upstream, cache, Fake-IP mapping or routing evidence is touched. Never
// convert a response or a multi-question packet into a new answer.
func handoffDNSFailure(payload, dst []byte) ([]byte, error) {
	var request D.Msg
	if err := request.Unpack(payload); err != nil {
		return nil, err
	}
	if request.Response || request.Opcode != D.OpcodeQuery || request.Truncated || len(request.Question) != 1 ||
		request.Question[0].Qclass != D.ClassINET || len(request.Answer) != 0 || len(request.Ns) != 0 {
		return nil, D.ErrRcode
	}
	reply := new(D.Msg).SetRcode(&request, D.RcodeServerFailure)
	reply.RecursionAvailable = true
	return reply.PackBuffer(dst)
}

// All timing below is observational only. A slow stage never changes route selection.
const dnsRelaySlowStage = 250 * time.Millisecond

func (h *ListenerHandler) dnsRelayActive(ctx context.Context) bool {
	return ctx.Err() == nil && (h.startupGate == nil || h.startupGate.state.Load() == dispatchReleased)
}

func (h *ListenerHandler) relayDnsPacket(session context.Context, readBuff *buf.Buffer, rwOptions network.ReadWaitOptions, dest M.Socksaddr, mutex *sync.Mutex, writer *network.PacketWriter, admission dnsAdmission, queued time.Time) {
	start := time.Now()
	dnsUDP.queuedMicros.Add(start.Sub(queued).Microseconds())
	ctx, cancel := context.WithDeadline(session, queued.Add(resolver.DefaultDnsRelayTimeout))
	defer cancel()
	dnsUDP.received.Add(1)
	// An underlay that cannot be committed is different from a retired
	// listener. On the still-live interface complete the pending DNS
	// transaction with SERVFAIL rather than losing it to a resolver timeout.
	handoffErr := admission.wait(ctx)
	dnsUDP.handoffMicros.Add(time.Since(start).Microseconds())
	resolving := time.Now()
	if resolving.Sub(start) >= dnsRelaySlowStage {
		dnsUDP.slowHandoff.Add(1)
	}
	if !h.dnsRelayActive(session) || handoffErr != nil && handoffErr != errUnderlayChanged && handoffErr != context.DeadlineExceeded {
		dnsUDP.cancelled.Add(1)
		readBuff.Release()
		return
	}
	inData := readBuff.Bytes()
	// Keep the original request intact while resolving and waiting for the
	// writer. A late answer may need to become a temporary failure.
	defer readBuff.Release()
	writeBuff := rwOptions.NewPacketBuffer()
	var msg []byte
	var err error
	if handoffErr != nil {
		dnsUDP.handoffFailed.Add(1)
	} else {
		if epoch := admission.generation; epoch != nil {
			if pending := admission.pending; pending != nil && pending.refreshing.Load() && admission.gate.handoff.Load() == pending {
				dnsUDP.physical.Add(1)
			}
			stop := context.AfterFunc(epoch.ctx, cancel)
			defer stop()
		}
		msg, err = resolver.RelayDnsPacket(ctx, inData, writeBuff.FreeBytes())
	}
	writing := time.Now()
	dnsUDP.answerMicros.Add(writing.Sub(resolving).Microseconds())
	if writing.Sub(resolving) >= dnsRelaySlowStage {
		dnsUDP.slowAnswer.Add(1)
	}
	if mutex != nil {
		mutex.Lock()
		defer mutex.Unlock()
	}
	conn := *writer
	if conn == nil || !h.dnsRelayActive(session) {
		dnsUDP.cancelled.Add(1)
		writeBuff.Release()
		return
	}
	stale := !admission.current()
	expired := ctx.Err() == context.DeadlineExceeded
	if stale {
		dnsUDP.stale.Add(1)
	}
	if expired {
		dnsUDP.deadlines.Add(1)
	}
	if stale || expired || handoffErr != nil {
		msg, err = handoffDNSFailure(inData, writeBuff.FreeBytes())
	}
	if err != nil || len(msg) < 12 || len(msg) > len(writeBuff.FreeBytes()) {
		dnsUDP.invalid.Add(1)
		writeBuff.Release()
		return
	}
	// PackBuffer is allowed to allocate a separate result.
	if &msg[0] != &writeBuff.FreeBytes()[0] {
		copy(writeBuff.FreeBytes(), msg)
	}
	serverFailure := msg[3]&0x0f == D.RcodeServerFailure
	writeBuff.Truncate(len(msg))
	err = conn.WritePacket(writeBuff, dest) // WritePacket will release writeBuff
	elapsed := time.Since(writing)
	dnsUDP.writeMicros.Add(elapsed.Microseconds())
	if elapsed >= dnsRelaySlowStage {
		dnsUDP.slowWrite.Add(1)
	}
	if err != nil {
		dnsUDP.writeError.Add(1)
		writeBuff.Release()
		return
	}
	dnsUDP.written.Add(1)
	if serverFailure {
		dnsUDP.serverFailure.Add(1)
	}
}

func (h *ListenerHandler) TypeMutation(typ C.Type) *ListenerHandler {
	handle := *h
	handle.ListenerHandler = h.ListenerHandler.TypeMutation(typ)
	return &handle
}
