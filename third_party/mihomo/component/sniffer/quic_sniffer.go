package sniffer

import (
	"bytes"
	"crypto"
	"crypto/aes"
	"crypto/cipher"
	"encoding/binary"
	"errors"
	"io"
	"sync"
	"time"

	"github.com/metacubex/mihomo/common/buf"
	"github.com/metacubex/mihomo/common/utils"
	"github.com/metacubex/mihomo/constant"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/constant/sniffer"

	"github.com/metacubex/quic-go/quicvarint"
	"golang.org/x/crypto/hkdf"
)

// Modified from https://github.com/v2fly/v2ray-core/blob/master/common/protocol/quic/sniff.go

const (
	versionDraft29 uint32 = 0xff00001d
	version1       uint32 = 0x1
	version2       uint32 = 0x6b3343cf

	quicPacketTypeInitial = 0x00
	quicPacketType0RTT    = 0x01
	quicPacketTypeRetry   = 0x03

	maxQUICDatagramSize = 65535
	minQUICInitialSize  = 1200

	QUICInitialV1      = "quic_v1_initial"
	QUICInitialV2      = "quic_v2_initial"
	QUICInitialNonQUIC = "non_quic"

	// Timeout before quic sniffer all packets
	quicWaitConn = time.Second * 3

	// maxCryptoStreamOffset is the maximum offset allowed on any of the crypto streams.
	// This limits the size of the ClientHello and Certificates that can be received.
	maxCryptoStreamOffset = 16 * (1 << 10)
)

var (
	quicSaltOld       = []byte{0xaf, 0xbf, 0xec, 0x28, 0x99, 0x93, 0xd2, 0x4c, 0x9e, 0x97, 0x86, 0xf1, 0x9c, 0x61, 0x11, 0xe0, 0x43, 0x90, 0xa8, 0x99}
	quicSalt          = []byte{0x38, 0x76, 0x2c, 0xf7, 0xf5, 0x59, 0x34, 0xb3, 0x4d, 0x17, 0x9a, 0xe6, 0xa4, 0xc8, 0x0c, 0xad, 0xcc, 0xbb, 0x7f, 0x0a}
	quicSaltV2        = []byte{0x0d, 0xed, 0xe3, 0xde, 0xf7, 0x00, 0xa6, 0xdb, 0x81, 0x93, 0x81, 0xbe, 0x6e, 0x26, 0x9d, 0xcb, 0xf9, 0xbd, 0x2e, 0xd9}
	errNotQuic        = errors.New("not QUIC")
	errNotQuicInitial = errors.New("not QUIC initial packet")
)

var _ sniffer.Sniffer = (*QuicSniffer)(nil)
var _ sniffer.MultiPacketSniffer = (*QuicSniffer)(nil)

type QuicSniffer struct {
	*BaseSniffer
}

func NewQuicSniffer(snifferConfig SnifferConfig) (*QuicSniffer, error) {
	ports := snifferConfig.Ports
	if len(ports) == 0 {
		ports = utils.IntRanges[uint16]{utils.NewRange[uint16](443, 443)}
	}
	return &QuicSniffer{
		BaseSniffer: NewBaseSniffer(ports, C.UDP),
	}, nil
}

func (sniffer *QuicSniffer) Protocol() string {
	return "quic"
}

func (sniffer *QuicSniffer) SupportNetwork() C.NetWork {
	return C.UDP
}

func (sniffer *QuicSniffer) SniffData(b []byte) (string, error) {
	return "", ErrorUnsupportedSniffer
}

func (sniffer *QuicSniffer) WrapperSender(packetSender constant.PacketSender, replaceDomain sniffer.ReplaceDomain) constant.PacketSender {
	return &quicPacketSender{
		PacketSender:  packetSender,
		replaceDomain: replaceDomain,
		chClose:       make(chan struct{}),
	}
}

var _ constant.PacketSender = (*quicPacketSender)(nil)

type quicPacketSender struct {
	lock   sync.RWMutex
	stream quicCryptoStream
	result *string

	replaceDomain sniffer.ReplaceDomain

	constant.PacketSender

	chClose chan struct{}
	closed  bool
}

// Send will send PacketAdapter nonblocking
// the implement must call UDPPacket.Drop() inside Send
func (q *quicPacketSender) Send(current constant.PacketAdapter) {
	defer q.PacketSender.Send(current)

	q.lock.RLock()
	if q.closed {
		q.lock.RUnlock()
		return
	}
	q.lock.RUnlock()

	err := q.readQuicData(current.Data())
	if err != nil {
		q.close()
		return
	}
}

// DoSniff wait sniffer recv all fragments and update the domain
func (q *quicPacketSender) DoSniff(metadata *constant.Metadata) error {
	timer := time.NewTimer(quicWaitConn)
	defer timer.Stop()
	select {
	case <-q.chClose:
		q.lock.RLock()
		if q.result != nil {
			host := *q.result
			q.replaceDomain(metadata, host)
		}
		q.lock.RUnlock()
		break
	case <-timer.C:
		q.close()
	}

	return q.PacketSender.DoSniff(metadata)
}

// Close stop the Process loop
func (q *quicPacketSender) Close() {
	q.PacketSender.Close()
	q.close()
}

func (q *quicPacketSender) close() {
	q.lock.Lock()
	q.closeLocked()
	q.lock.Unlock()
}

func (q *quicPacketSender) closeLocked() {
	if !q.closed {
		close(q.chClose)
		q.closed = true
		q.stream = quicCryptoStream{}
	}
}

// QUICInitialInfo describes only the observed first datagram. The SNI, if
// present, is the name advertised by the client and carries no routing authority.
type QUICInitialInfo struct {
	State             string
	CoalescedZeroRTT  bool
	InitialOnly       bool // The entire datagram consists of valid client Initial packets.
	StartsClientHello bool // The first Initial includes the start of the TLS CRYPTO stream.
	SNI               string
}

// InspectQUICInitial inspects one UDP payload without modifying it or waiting
// for more packets. The boolean reports an authenticated v1/v2 client Initial.
// Empty, unsupported or malformed QUIC-like payloads have an empty state.
// Zero-RTT detection checks headers only, since its keys require a TLS session.
func InspectQUICInitial(data []byte) (QUICInitialInfo, bool) {
	var stream quicCryptoStream
	info, ok := inspectQUICInitial(data, stream.add)
	result := QUICInitialInfo{State: info.State, CoalescedZeroRTT: info.CoalescedZeroRTT,
		InitialOnly: info.InitialOnly, StartsClientHello: info.StartsClientHello}
	if sni, err := stream.serverName(); err == nil && sni != nil && info.validFrames {
		result.SNI = *sni
	}
	return result, ok
}

// QUICInitialConnectionID identifies a client Initial flight. The lengths are
// part of the identity since a connection ID can end with zero bytes.
type QUICInitialConnectionID struct {
	Version                uint32
	DCID, SCID             [20]byte
	DCIDLength, SCIDLength uint8
}

type QUICInitialFallbackInfo struct {
	Connection        QUICInitialConnectionID
	State             string
	CoalescedZeroRTT  bool
	InitialOnly       bool
	StartsClientHello bool
	validFrames       bool
}

// ClassifyQUICInitialForFallback checks Initial packets without allocating or
// reassembling a TLS CRYPTO stream. Its result retains no packet storage.
func ClassifyQUICInitialForFallback(data []byte) (QUICInitialFallbackInfo, bool) {
	return inspectQUICInitial(data, nil)
}

func inspectQUICInitial(data []byte, add func(uint64, []byte)) (QUICInitialFallbackInfo, bool) {
	if len(data) == 0 || len(data) > maxQUICDatagramSize {
		return QUICInitialFallbackInfo{}, false
	}
	if data[0]&0xc0 != 0xc0 {
		return QUICInitialFallbackInfo{State: QUICInitialNonQUIC}, false
	}

	first, err := parseQUICLongPacket(data)
	if err != nil || first.version == versionDraft29 {
		return QUICInitialFallbackInfo{}, false
	}
	var initial quicLongPacket
	var zeroRTT bool
	initialOnly := len(data) >= minQUICInitialSize && len(first.dcid) >= 8
	for packet, rest := first, data[len(first.data):]; ; {
		switch packet.kind {
		case quicPacketTypeInitial:
			if initial.data == nil {
				initial = packet
			} else if initialOnly {
				payload, err := packet.decryptInitial()
				initialOnly = err == nil && visitQUICCryptoFrames(payload, nil) == nil
			}
		case quicPacketType0RTT:
			zeroRTT = true
		}
		initialOnly = initialOnly && packet.kind == quicPacketTypeInitial && bytes.Equal(packet.scid, first.scid)
		if len(rest) == 0 {
			break
		}
		packet, err = parseQUICLongPacket(rest)
		if err != nil || packet.version != first.version || !bytes.Equal(packet.dcid, first.dcid) {
			initialOnly = false
			break
		}
		rest = rest[len(packet.data):]
	}
	if initial.data == nil {
		return QUICInitialFallbackInfo{}, false
	}
	payload, err := initial.decryptInitial()
	if err != nil {
		return QUICInitialFallbackInfo{}, false
	}
	info := QUICInitialFallbackInfo{State: QUICInitialV1, CoalescedZeroRTT: zeroRTT}
	info.Connection.Version = initial.version
	info.Connection.DCIDLength = uint8(copy(info.Connection.DCID[:], initial.dcid))
	info.Connection.SCIDLength = uint8(copy(info.Connection.SCID[:], initial.scid))
	if initial.version == version2 {
		info.State = QUICInitialV2
	}
	var startsClientHello bool
	if visitQUICCryptoFrames(payload, func(offset uint64, frame []byte) {
		if offset == 0 {
			startsClientHello = frame[0] == 1
		}
		if add != nil {
			add(offset, frame)
		}
	}) == nil {
		info.validFrames = true
		info.InitialOnly = initialOnly
		info.StartsClientHello = startsClientHello
	}
	return info, true
}

type quicLongPacket struct {
	version uint32
	kind    byte
	dcid    []byte
	scid    []byte
	data    []byte
	pnStart int
}

func parseQUICLongPacket(data []byte) (quicLongPacket, error) {
	if len(data) < 6 || len(data) > maxQUICDatagramSize || data[0]&0xc0 != 0xc0 {
		return quicLongPacket{}, errNotQuic
	}
	version := binary.BigEndian.Uint32(data[1:5])
	kind := (data[0] >> 4) & 0x3
	switch version {
	case versionDraft29, version1:
	case version2:
		// RFC 9369 rotates Retry, Initial, 0-RTT and Handshake.
		kind = (kind - 1) & 0x3
	default:
		return quicLongPacket{}, errNotQuic
	}

	dcidLen := int(data[5])
	if dcidLen > 20 || 7+dcidLen > len(data) {
		return quicLongPacket{}, errNotQuic
	}
	dcid := data[6 : 6+dcidLen]
	scidLen := int(data[6+dcidLen])
	headerLen := 7 + dcidLen + scidLen
	if scidLen > 20 || headerLen > len(data) {
		return quicLongPacket{}, errNotQuic
	}
	packet := quicLongPacket{version: version, kind: kind, dcid: dcid, scid: data[7+dcidLen : headerLen], data: data}
	if kind == quicPacketTypeRetry {
		// Retry has no Length field and consumes the datagram.
		return packet, nil
	}
	if kind == quicPacketTypeInitial {
		tokenLen, width, err := quicvarint.Parse(data[headerLen:])
		headerLen += width
		if len(dcid) == 0 || err != nil || tokenLen > uint64(len(data)-headerLen) {
			return quicLongPacket{}, errNotQuic
		}
		headerLen += int(tokenLen)
	}
	packetLen, width, err := quicvarint.Parse(data[headerLen:])
	headerLen += width
	if err != nil || packetLen < 4+aes.BlockSize || packetLen > uint64(len(data)-headerLen) {
		return quicLongPacket{}, errNotQuic
	}
	packet.pnStart = headerLen
	packet.data = data[:packet.pnStart+int(packetLen)]
	return packet, nil
}

func (p quicLongPacket) decryptInitial() ([]byte, error) {
	salt, labelPrefix := quicSalt, "quic "
	switch p.version {
	case versionDraft29:
		salt = quicSaltOld
	case version2:
		salt, labelPrefix = quicSaltV2, "quicv2 "
	}
	secret := hkdf.Extract(crypto.SHA256.New, p.dcid, salt)
	client := hkdfExpandLabel(crypto.SHA256, secret, nil, "client in", crypto.SHA256.Size())
	hp := hkdfExpandLabel(crypto.SHA256, client, nil, labelPrefix+"hp", 16)
	block, err := aes.NewCipher(hp)
	if err != nil {
		return nil, err
	}

	var mask [aes.BlockSize]byte
	block.Encrypt(mask[:], p.data[p.pnStart+4:p.pnStart+4+aes.BlockSize])
	first := p.data[0] ^ (mask[0] & 0x0f)
	if first&0x0c != 0 { // Reserved bits are zero after removing header protection.
		return nil, errNotQuicInitial
	}
	pnLen := int(first&0x3) + 1
	headerLen := p.pnStart + pnLen
	scratch := make([]byte, len(p.data))
	header := scratch[:headerLen]
	copy(header, p.data)
	header[0] = first

	key := hkdfExpandLabel(crypto.SHA256, client, nil, labelPrefix+"key", 16)
	iv := hkdfExpandLabel(crypto.SHA256, client, nil, labelPrefix+"iv", 12)
	for i := 0; i < pnLen; i++ {
		header[p.pnStart+i] ^= mask[i+1]
		iv[len(iv)-pnLen+i] ^= header[p.pnStart+i]
	}
	block, err = aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return aead.Open(scratch[headerLen:headerLen], iv, p.data[headerLen:], header)
}

func (q *quicPacketSender) readQuicData(data []byte) error {
	packet, err := parseQUICLongPacket(data)
	if err != nil || packet.kind != quicPacketTypeInitial {
		return err
	}
	payload, err := packet.decryptInitial()
	if err != nil {
		return err
	}

	q.lock.Lock()
	defer q.lock.Unlock()
	if q.closed {
		return nil
	}
	if err := visitQUICCryptoFrames(payload, q.stream.add); err != nil {
		return err
	}
	domain, err := q.stream.serverName()
	if domain != nil && err == nil {
		q.result = domain
		q.closeLocked()
	}
	return err
}

func visitQUICCryptoFrames(payload []byte, add func(uint64, []byte)) error {
	buffer := buf.As(payload)
	for !buffer.IsEmpty() {
		frameType, _ := buffer.ReadByte()
		switch frameType {
		case 0x00, 0x01: // PADDING and PING
		case 0x02, 0x03: // ACK, ACK_ECN
			if err := skipQUICACK(buffer, frameType == 0x03); err != nil {
				return err
			}
		case 0x06: // CRYPTO
			offset, err := quicvarint.Read(buffer)
			if err != nil {
				return io.ErrUnexpectedEOF
			}
			length, err := quicvarint.Read(buffer)
			if err != nil || length > uint64(buffer.Len()) {
				return io.ErrUnexpectedEOF
			}
			if offset+length > maxCryptoStreamOffset {
				return io.ErrShortBuffer
			}
			frame, _ := buffer.ReadBytes(int(length))
			if len(frame) > 0 && add != nil {
				add(offset, frame)
			}
		case 0x1c: // CONNECTION_CLOSE
			if err := skipQUICVarints(buffer, 2); err != nil { // Error code and frame type.
				return err
			}
			length, err := quicvarint.Read(buffer)
			if err != nil || length > uint64(buffer.Len()) {
				return io.ErrUnexpectedEOF
			}
			_, _ = buffer.ReadBytes(int(length))
		default:
			return errNotQuicInitial
		}
	}
	return nil
}

func skipQUICACK(buffer *buf.Buffer, ecn bool) error {
	if err := skipQUICVarints(buffer, 2); err != nil { // Largest acknowledged and ACK delay.
		return err
	}
	count, err := quicvarint.Read(buffer)
	if err != nil || count > uint64(buffer.Len()/2) {
		return io.ErrUnexpectedEOF
	}
	fields := 1 + 2*int(count) // First ACK range, then gap and length for each range.
	if ecn {
		fields += 3
	}
	return skipQUICVarints(buffer, fields)
}

func skipQUICVarints(buffer *buf.Buffer, count int) error {
	for i := 0; i < count; i++ {
		if _, err := quicvarint.Read(buffer); err != nil {
			return io.ErrUnexpectedEOF
		}
	}
	return nil
}

type quicCryptoStream struct {
	buffer []byte
	// One bit per CRYPTO byte keeps allocation and reassembly work bounded even
	// when a ClientHello is spread across many overlapping fragments.
	present    [maxCryptoStreamOffset / 64]uint64
	contiguous int
}

func (s *quicCryptoStream) add(offset uint64, data []byte) {
	if s.buffer == nil {
		s.buffer = make([]byte, maxCryptoStreamOffset)
	}
	start := int(offset)
	copy(s.buffer[start:], data)
	for i := start; i < start+len(data); i++ {
		s.present[i/64] |= uint64(1) << (i % 64)
	}
	for s.contiguous < len(s.buffer) && s.present[s.contiguous/64]&(uint64(1)<<(s.contiguous%64)) != 0 {
		s.contiguous++
	}
}

func (s *quicCryptoStream) serverName() (*string, error) {
	if s.contiguous < 4 {
		return nil, nil
	}
	length := 4 + (int(s.buffer[1]) << 16) + (int(s.buffer[2]) << 8) + int(s.buffer[3])
	if length > s.contiguous {
		return nil, nil
	}
	if s.buffer[0] != 1 { // TLS ClientHello
		return nil, errNotClientHello
	}
	return ReadClientHello(s.buffer[:length])
}

func hkdfExpandLabel(hash crypto.Hash, secret, context []byte, label string, length int) []byte {
	b := make([]byte, 3, 3+6+len(label)+1+len(context))
	binary.BigEndian.PutUint16(b, uint16(length))
	b[2] = uint8(6 + len(label))
	b = append(b, []byte("tls13 ")...)
	b = append(b, []byte(label)...)
	b = b[:3+6+len(label)+1]
	b[3+6+len(label)] = uint8(len(context))
	b = append(b, context...)

	out := make([]byte, length)
	n, err := hkdf.Expand(hash.New, secret, b).Read(out)
	if err != nil || n != length {
		panic("quic: HKDF-Expand-Label invocation failed unexpectedly")
	}
	return out
}
