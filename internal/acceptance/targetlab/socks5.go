package targetlab

import (
	"encoding/binary"
	"errors"
	"io"
	"net"
	"strconv"
	"sync"
	"time"
)

func readSOCKSAddress(reader io.Reader, kind byte) (string, error) {
	var host string
	switch kind {
	case 1:
		var raw [4]byte
		if _, err := io.ReadFull(reader, raw[:]); err != nil {
			return "", err
		}
		host = net.IP(raw[:]).String()
	case 4:
		var raw [16]byte
		if _, err := io.ReadFull(reader, raw[:]); err != nil {
			return "", err
		}
		host = net.IP(raw[:]).String()
	case 3:
		var length [1]byte
		if _, err := io.ReadFull(reader, length[:]); err != nil {
			return "", err
		}
		if length[0] == 0 {
			return "", errors.New("empty SOCKS hostname")
		}
		raw := make([]byte, int(length[0]))
		if _, err := io.ReadFull(reader, raw); err != nil {
			return "", err
		}
		host = string(raw)
	default:
		return "", errors.New("unsupported SOCKS address")
	}
	var port [2]byte
	if _, err := io.ReadFull(reader, port[:]); err != nil {
		return "", err
	}
	return net.JoinHostPort(host, strconv.Itoa(int(binary.BigEndian.Uint16(port[:])))), nil
}
func encodeSOCKSAddress(authority string) ([]byte, error) {
	host, portText, err := net.SplitHostPort(authority)
	if err != nil {
		return nil, err
	}
	port, err := strconv.Atoi(portText)
	if err != nil || port < 0 || port > 65535 {
		return nil, errors.New("invalid SOCKS port")
	}
	var encoded []byte
	if ip := net.ParseIP(host); ip != nil {
		if v4 := ip.To4(); v4 != nil {
			encoded = append([]byte{1}, v4...)
		} else {
			encoded = append([]byte{4}, ip.To16()...)
		}
	} else {
		if len(host) == 0 || len(host) > 253 {
			return nil, errors.New("invalid SOCKS host")
		}
		encoded = append([]byte{3, byte(len(host))}, []byte(host)...)
	}
	return append(encoded, byte(port>>8), byte(port)), nil
}
func writeSOCKSReply(conn net.Conn, status byte, address string) error {
	_, err := writeSOCKSReplyCount(conn, status, address)
	return err
}
func writeSOCKSReplyCount(conn net.Conn, status byte, address string) (int, error) {
	encoded, err := encodeSOCKSAddress(address)
	if err != nil {
		return 0, err
	}
	return conn.Write(append([]byte{5, status, 0}, encoded...))
}
func (p *protocolLab) serveSOCKS(listener net.Listener, family string) {
	for {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		connection := p.setupAccepted(family)
		select {
		case p.slots <- struct{}{}:
		default:
			p.setupEvent(connection, family, "capacity", "rejected", 0)
			conn.Close()
			continue
		}
		if !p.addResource(conn) {
			p.setupEvent(connection, family, "control_resource", "fixture_closed", 0)
			<-p.slots
			return
		}
		if !p.run(func() { defer func() { p.releaseResource(conn); <-p.slots }(); p.handleSOCKS(conn, family, connection) }) {
			p.setupEvent(connection, family, "handler_start", "fixture_closed", 0)
			p.releaseResource(conn)
			<-p.slots
			return
		}
	}
}
func (p *protocolLab) handleSOCKS(conn net.Conn, family string, connection uint64) {
	defer p.setupEvent(connection, family, "handler_return", "returned", 0)
	conn.SetDeadline(time.Now().Add(3 * time.Second))
	var header [2]byte
	n, err := io.ReadFull(conn, header[:])
	outcome := setupIOOutcome(err)
	if err == nil && (header[0] != 5 || header[1] == 0 || header[1] > 16) {
		outcome = "invalid_message"
	}
	p.setupEvent(connection, family, "greeting_header", outcome, n)
	if err != nil || header[0] != 5 || header[1] == 0 || header[1] > 16 {
		return
	}
	methods := make([]byte, int(header[1]))
	n, err = io.ReadFull(conn, methods)
	p.setupEvent(connection, family, "greeting_methods", setupIOOutcome(err), n)
	if err != nil {
		return
	}
	noAuth := false
	for _, method := range methods {
		noAuth = noAuth || method == 0
	}
	if !noAuth {
		n, err = conn.Write([]byte{5, 255})
		outcome = setupIOOutcome(err)
		if err == nil {
			outcome = "no_supported_method"
		}
		p.setupEvent(connection, family, "method_reply", outcome, n)
		return
	}
	n, err = conn.Write([]byte{5, 0})
	p.setupEvent(connection, family, "method_reply", setupIOOutcome(err), n)
	if err != nil {
		return
	}
	var command [4]byte
	n, err = io.ReadFull(conn, command[:])
	outcome = setupIOOutcome(err)
	if err == nil && (command[0] != 5 || command[2] != 0) {
		outcome = "invalid_message"
	}
	p.setupEvent(connection, family, "request_header", outcome, n)
	if err != nil || command[0] != 5 || command[2] != 0 {
		return
	}
	addressReader := &setupReadCounter{Reader: conn}
	authority, err := readSOCKSAddress(addressReader, command[3])
	p.setupEvent(connection, family, "request_address", setupIOOutcome(err), addressReader.bytes)
	if err != nil {
		return
	}
	switch command[1] {
	case 1:
		p.socksConnect(conn, authority, family)
	case 3:
		p.setupEvent(connection, family, "udp_associate_request", "ok", 4+addressReader.bytes)
		p.socksAssociate(conn, family, connection)
	default:
		writeSOCKSReply(conn, 7, "0.0.0.0:0")
	}
}
func (p *protocolLab) socksConnect(client net.Conn, authority, family string) {
	d := p.destinations[authority]
	legacy, legacyOK := p.parent.targets[authority]
	if d == nil && !legacyOK {
		writeSOCKSReply(client, 2, "0.0.0.0:0")
		return
	}
	protocol, scope, backend, condition, canonical, targetFamily := "https_tcp", "", "", "", "", family
	if d != nil {
		protocol, scope, backend, condition, canonical, targetFamily = d.target.Protocol, d.target.Scope, d.backend, d.target.Condition, d.authority, d.target.AddressFamily
	} else {
		scope, backend, condition, canonical = legacy.target.Scope, legacy.backend, legacy.target.Condition, authority
		targetFamily = "ipv4" // legacy health origin is IPv4 even over an IPv6 SOCKS control connection.
	}
	receipt := ProtocolFlowReceipt{FlowID: randomIdentity(), Authority: canonical, Scope: scope, Protocol: protocol, AddressFamily: targetFamily, ObservedClient: client.RemoteAddr().String(), Outcome: "denied_before_connect"}
	if condition == "direct_only" || protocol != "https_tcp" {
		p.flow(receipt)
		writeSOCKSReply(client, 2, "0.0.0.0:0")
		return
	}
	network := "tcp4"
	if targetFamily == "ipv6" {
		network = "tcp6"
	}
	outbound, err := net.DialTimeout(network, backend, 2*time.Second)
	if err != nil {
		receipt.Outcome = "backend_connect_failed"
		p.flow(receipt)
		writeSOCKSReply(client, 5, "0.0.0.0:0")
		return
	}
	if !p.addResource(outbound) {
		writeSOCKSReply(client, 1, "0.0.0.0:0")
		return
	}
	defer p.releaseResource(outbound)
	receipt.Outcome, receipt.OutboundLocal, receipt.OutboundRemote = "connected", outbound.LocalAddr().String(), outbound.RemoteAddr().String()
	p.flow(receipt)
	key := socketKey(protocol, receipt.OutboundLocal, receipt.OutboundRemote)
	if d != nil {
		p.mu.Lock()
		p.owners[key] = protocolOwner{flow: receipt.FlowID, authority: canonical}
		p.mu.Unlock()
		defer func() { p.mu.Lock(); delete(p.owners, key); p.mu.Unlock() }()
	} else {
		p.parent.mu.Lock()
		p.parent.proxyOwners[receipt.OutboundLocal] = proxyOwner{receipt.FlowID, canonical}
		p.parent.mu.Unlock()
		defer func() { p.parent.mu.Lock(); delete(p.parent.proxyOwners, receipt.OutboundLocal); p.parent.mu.Unlock() }()
		p.parent.recordProxy(ProxyReceipt{ConnectionID: receipt.FlowID, Authority: canonical, Scope: scope, Outcome: "connected", ObservedClient: client.RemoteAddr().String(), OutboundLocal: receipt.OutboundLocal, OutboundRemote: receipt.OutboundRemote})
	}
	if writeSOCKSReply(client, 0, outbound.LocalAddr().String()) != nil {
		return
	}
	client.SetDeadline(time.Now().Add(30 * time.Second))
	outbound.SetDeadline(time.Now().Add(30 * time.Second))
	done := make(chan struct{})
	go func() { io.Copy(outbound, client); outbound.Close(); close(done) }()
	io.Copy(client, outbound)
	client.Close()
	outbound.Close()
	<-done
}

type socksUDPFlow struct {
	conn        *net.UDPConn
	destination *protocolDestination
	owner       protocolOwner
	key         string
}
type socksUDPAssociation struct {
	parent   *protocolLab
	id       string
	relay    *net.UDPConn
	clientIP net.IP
	peer     *net.UDPAddr
	mu       sync.Mutex
	closed   bool
	flows    map[string]*socksUDPFlow
}

func (p *protocolLab) socksAssociate(control net.Conn, family string, connection uint64) {
	network := "udp4"
	if family == "ipv6" {
		network = "udp6"
	}
	relay, err := net.ListenUDP(network, &net.UDPAddr{IP: control.LocalAddr().(*net.TCPAddr).IP})
	p.setupEvent(connection, family, "relay_allocate", setupIOOutcome(err), 0)
	if err != nil {
		n, replyErr := writeSOCKSReplyCount(control, 1, "0.0.0.0:0")
		p.setupEvent(connection, family, "udp_associate_reply", setupIOOutcome(replyErr), n)
		return
	}
	if !p.addResource(relay) {
		p.setupEvent(connection, family, "relay_resource", "fixture_closed", 0)
		return
	}
	association := &socksUDPAssociation{parent: p, id: randomIdentity(), relay: relay, clientIP: control.RemoteAddr().(*net.TCPAddr).IP, flows: map[string]*socksUDPFlow{}}
	defer association.close()
	receipt := AssociationReceipt{AssociationID: association.id, AddressFamily: family, ObservedClient: control.RemoteAddr().String(), ObservedLocal: control.LocalAddr().String(), RelayAddress: relay.LocalAddr().String(), Outcome: "opened"}
	p.mu.Lock()
	if len(p.evidence.Associations) < maxReceipts {
		p.evidence.Associations = append(p.evidence.Associations, receipt)
	} else {
		p.evidence.Dropped++
	}
	p.mu.Unlock()
	n, replyErr := writeSOCKSReplyCount(control, 0, relay.LocalAddr().String())
	p.setupEvent(connection, family, "udp_associate_reply", setupIOOutcome(replyErr), n)
	if replyErr != nil {
		return
	}
	control.SetDeadline(time.Now().Add(2 * time.Minute))
	if !p.run(association.serve) {
		return
	}
	var byteAfterAssociation [1]byte
	control.Read(byteAfterAssociation[:])
	p.mu.Lock()
	receipt.Outcome = "closed"
	if len(p.evidence.Associations) < maxReceipts {
		p.evidence.Associations = append(p.evidence.Associations, receipt)
	} else {
		p.evidence.Dropped++
	}
	p.mu.Unlock()
}
func (a *socksUDPAssociation) close() {
	a.mu.Lock()
	a.closed = true
	flows := make([]*socksUDPFlow, 0, len(a.flows))
	for _, flow := range a.flows {
		flows = append(flows, flow)
	}
	a.mu.Unlock()
	a.parent.releaseResource(a.relay)
	for _, flow := range flows {
		if flow.conn != nil {
			a.parent.releaseResource(flow.conn)
			a.parent.mu.Lock()
			delete(a.parent.owners, flow.key)
			a.parent.mu.Unlock()
		}
	}
}
func (a *socksUDPAssociation) serve() {
	buffer := make([]byte, 65535)
	for {
		n, peer, err := a.relay.ReadFromUDP(buffer)
		if err != nil {
			return
		}
		if n < 4 || buffer[0] != 0 || buffer[1] != 0 {
			continue
		}
		if buffer[2] != 0 {
			a.parent.mu.Lock()
			a.parent.evidence.RejectedFragments++
			a.parent.mu.Unlock()
			continue
		}
		if !peer.IP.Equal(a.clientIP) {
			a.parent.mu.Lock()
			a.parent.evidence.RejectedPeers++
			a.parent.mu.Unlock()
			continue
		}
		a.mu.Lock()
		if a.closed {
			a.mu.Unlock()
			return
		}
		if a.peer == nil {
			a.peer = peer
		}
		samePeer := a.peer.String() == peer.String()
		a.mu.Unlock()
		if !samePeer {
			a.parent.mu.Lock()
			a.parent.evidence.RejectedPeers++
			a.parent.mu.Unlock()
			continue
		}
		reader := &sliceReader{data: buffer[4:n]}
		authority, err := readSOCKSAddress(reader, buffer[3])
		if err != nil {
			continue
		}
		payload := reader.data
		d := a.parent.destinations[authority]
		if d == nil || d.target.Protocol == "https_tcp" {
			a.parent.mu.Lock()
			a.parent.evidence.RejectedAuthorities++
			a.parent.mu.Unlock()
			continue
		}
		a.mu.Lock()
		if a.closed {
			a.mu.Unlock()
			return
		}
		flow := a.flows[d.authority]
		if flow == nil && len(a.flows) < 32 {
			flow = a.makeFlow(d, peer)
			if flow != nil {
				a.flows[d.authority] = flow
			}
		}
		a.mu.Unlock()
		if flow == nil {
			continue
		}
		if flow.conn == nil {
			a.parent.datagram("proxy_denied_before_forward", d, peer.String(), a.relay.LocalAddr().String(), payload, flow.owner)
			continue
		}
		if _, err = flow.conn.Write(payload); err == nil {
			a.parent.datagram("proxy_forwarded", d, peer.String(), a.relay.LocalAddr().String(), payload, flow.owner)
		}
	}
}

type sliceReader struct{ data []byte }

func (r *sliceReader) Read(buffer []byte) (int, error) {
	if len(r.data) == 0 {
		return 0, io.EOF
	}
	n := copy(buffer, r.data)
	r.data = r.data[n:]
	return n, nil
}
func (a *socksUDPAssociation) makeFlow(d *protocolDestination, peer *net.UDPAddr) *socksUDPFlow {
	owner := protocolOwner{association: a.id, flow: randomIdentity(), authority: d.authority}
	flow := &socksUDPFlow{destination: d, owner: owner}
	receipt := ProtocolFlowReceipt{FlowID: owner.flow, AssociationID: a.id, Authority: d.authority, Scope: d.target.Scope, Protocol: d.target.Protocol, AddressFamily: d.target.AddressFamily, ObservedClient: peer.String(), Outcome: "denied_before_forward"}
	if d.target.Condition == "direct_only" {
		a.parent.flow(receipt)
		return flow
	}
	network := "udp4"
	if d.target.AddressFamily == "ipv6" {
		network = "udp6"
	}
	remote, err := net.ResolveUDPAddr(network, d.backend)
	if err != nil {
		return nil
	}
	conn, err := net.DialUDP(network, nil, remote)
	if err != nil {
		return nil
	}
	if !a.parent.addResource(conn) {
		return nil
	}
	flow.conn = conn
	flow.key = socketKey(d.target.Protocol, conn.LocalAddr().String(), conn.RemoteAddr().String())
	a.parent.mu.Lock()
	if len(a.parent.owners) >= maxProtocolFlows {
		a.parent.mu.Unlock()
		a.parent.releaseResource(conn)
		return nil
	}
	a.parent.owners[flow.key] = owner
	a.parent.mu.Unlock()
	receipt.Outcome, receipt.OutboundLocal, receipt.OutboundRemote = "associated", conn.LocalAddr().String(), conn.RemoteAddr().String()
	a.parent.flow(receipt)
	a.parent.run(func() {
		buffer := make([]byte, 65535)
		// Match the declared numeric endpoint that the proxy client sent. A
		// domain-form response is legal SOCKS, but Mihomo's UDP adapter requires
		// an IP peer and cannot attribute a domain-form reply to an actual peer.
		_, port, _ := net.SplitHostPort(d.authority)
		address, _ := encodeSOCKSAddress(net.JoinHostPort(d.target.AdvertiseIP, port))
		header := append([]byte{0, 0, 0}, address...)
		for {
			n, err := conn.Read(buffer)
			if err != nil {
				return
			}
			packet := append(append([]byte(nil), header...), buffer[:n]...)
			if _, err = a.relay.WriteToUDP(packet, peer); err != nil {
				return
			}
		}
	})
	return flow
}
