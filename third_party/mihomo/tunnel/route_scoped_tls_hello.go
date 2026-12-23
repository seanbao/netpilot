package tunnel

import (
	"bytes"
	"crypto/tls"
	"encoding/binary"
	"errors"
	"io"
	"slices"
	"sync"
	"time"

	N "github.com/metacubex/mihomo/common/net"
	"golang.org/x/crypto/cryptobyte"
)

const (
	tlsHelloInspectionBudget = 250 * time.Millisecond
	maxClientHelloRecord     = 4096 // Total wire budget, including all record headers.
	maxClientHelloRecords    = 4
	maxServerHelloFlight     = 32 << 10
	maxServerHelloRecords    = 4
)

var errScopedTLSHello = errors.New("unsupported scoped TLS hello")
var errScopedTLSFatalAlert = errors.New("peer rejected scoped TLS hello")

// A string owns immutable wire bytes, independent of the inbound bufio.Reader.
// The sole constructor runs the complete conservative wire grammar below.
type sealedClientHello struct {
	wire  string
	offer tlsHelloOffer
}

type tlsHelloOffer struct {
	matchesObservedName               bool
	session                           string
	ciphers, versions, groups, shares map[uint16]bool
	extensions                        map[uint16]bool
	protocols                         map[string]bool
	settingsProtocols                 map[string]bool
	recordSizeLimit                   uint16
	fragmentLimit                     byte
	rejection                         tlsHelloRejection // Closed category only, no arbitrary wire identifiers.
	extendedSuites                    bool
	psks                              int
	pskModes                          []byte
}

func inspectScopedClientHello(c *N.BufferedConn, peek *sync.Mutex, deadline time.Time) (*sealedClientHello, string) {
	peek.Lock()
	defer peek.Unlock()
	if c.SetReadDeadline(deadline) != nil {
		reviews.tcpHelloIncomplete.Add(1)
		return nil, "incomplete"
	}
	defer c.SetReadDeadline(time.Time{})
	// An ordinary rule match can outlast the inspection window (for
	// example while resolving a domain). Only a socket read needs the
	// remaining budget. A complete, already buffered record costs no wait.
	peekBytes := func(n int) []byte {
		buffered := c.Buffered() >= n
		if !buffered && !time.Now().Before(deadline) {
			return nil
		}
		b, err := c.Peek(n)
		if err != nil || !buffered && !time.Now().Before(deadline) {
			return nil
		}
		return b
	}
	header := peekBytes(5)
	if header == nil {
		reviews.tcpHelloIncomplete.Add(1)
		return nil, "incomplete"
	}
	if header[0] != 22 || header[1] != 3 || header[2] < 1 || header[2] > 3 {
		// A TLS-looking record in an unsupported form must not be used as a
		// positive indication that another connection can skip the handshake.
		if header[0] >= 20 && header[0] <= 26 {
			if header[0] != 22 {
				reviews.declinedClientHello(rejectHelloRecord)
			} else {
				reviews.declinedClientHello(rejectHelloRecordVersion)
			}
			return nil, "unsupported_hello"
		}
		reviews.tcpHelloNonTLS.Add(1)
		return nil, "non_tls"
	}
	size := 5 + int(binary.BigEndian.Uint16(header[3:]))
	if size > maxClientHelloRecord || size >= c.Reader().Size() {
		reviews.declinedClientHello(rejectHelloOversize)
		return nil, "unsupported_hello" // A full reader cannot establish the absence of buffered trailing bytes.
	}
	record := peekBytes(size)
	if record == nil {
		reviews.tcpHelloIncomplete.Add(1)
		return nil, "incomplete"
	}
	message := record[5:]
	if c.Buffered() != size {
		// A continuation must already be in the same peek buffer. Never wait for
		// another record or consume a partial flight while deciding eligibility.
		record = peekBytes(c.Buffered())
		message = bufferedClientHelloMessage(record, size, c.Reader().Size())
		if message == nil {
			reviews.tcpHelloTrailing.Add(1)
			return nil, "trailing_data"
		}
	}
	offer, ok := parseScopedClientHello(message)
	if !ok {
		reviews.declinedClientHello(offer.rejection)
		return nil, "unsupported_hello"
	}
	reviews.acceptedClientHello(&offer, len(record) != size)
	return &sealedClientHello{wire: string(record), offer: offer}, ""
}

// The original record boundaries stay intact in the sealed wire. Only a
// separate scratch copy of one fragmented handshake is used for parsing.
// A complete first handshake followed by any extra record is never eligible.
func bufferedClientHelloMessage(wire []byte, first, capacity int) []byte {
	if first < 6 || len(wire)-first < 6 || len(wire) > maxClientHelloRecord || len(wire) >= capacity || wire[5] != 1 {
		return nil
	}
	// Reject trailing data on the ordinary single-record path before allocating.
	if first >= 9 && clientHelloLength(wire[5:]) <= first-5 {
		return nil
	}
	msg := make([]byte, 0, len(wire)-10)
	msg = append(msg, wire[5:first]...)
	tail := wire[first:]
	for n := 1; len(tail) != 0; n++ {
		if n >= maxClientHelloRecords || len(tail) < 6 || !bytes.Equal(tail[:3], wire[:3]) {
			return nil
		}
		size := int(binary.BigEndian.Uint16(tail[3:5]))
		if size == 0 || size > len(tail)-5 {
			return nil
		}
		msg = append(msg, tail[5:5+size]...)
		tail = tail[5+size:]
	}
	if len(msg) < 4 || clientHelloLength(msg) != len(msg) {
		return nil
	}
	return msg
}

func clientHelloLength(msg []byte) int {
	return 4 + (int(msg[1])<<16 | int(msg[2])<<8 | int(msg[3]))
}

type tlsBytes = cryptobyte.String

func tlsZeroByte(b *tlsBytes) bool {
	var v uint8
	return b.ReadUint8(&v) && v == 0
}

func tlsWordSet(b tlsBytes) (map[uint16]bool, bool) {
	if len(b) == 0 || len(b)%2 != 0 {
		return nil, false
	}
	values := make(map[uint16]bool)
	for !b.Empty() {
		var v uint16
		b.ReadUint16(&v)
		if values[v] {
			return nil, false
		}
		values[v] = true
	}
	return values, true
}

// Every admitted extension has a complete known grammar. Unknown forms take
// the ordinary serial path. GREASE extension bodies are opaque by definition.
func tlsGrease(v uint16) bool { return byte(v) == byte(v>>8) && v&0xf == 0xa }

func parseScopedClientHello(msg tlsBytes) (o tlsHelloOffer, ok bool) {
	return parseScopedClientHelloForName(msg, "")
}

func parseScopedClientHelloForName(msg tlsBytes, observedName string) (o tlsHelloOffer, ok bool) {
	var body, id, ciphers, compression, exts tlsBytes
	if len(msg) == 0 {
		return o, false
	}
	if msg[0] != 1 {
		o.rejection = rejectHelloRecord
		return o, false
	}
	msg = msg[1:]
	var length uint32
	if !msg.ReadUint24(&length) {
		return o, false
	}
	if int(length) > len(msg) {
		o.rejection = rejectHelloFragment
		return o, false
	}
	if int(length) != len(msg) {
		return o, false
	}
	body = msg
	var version uint16
	if !body.ReadUint16(&version) {
		return o, false
	}
	if version != tls.VersionTLS12 {
		o.rejection = rejectHelloLegacyVersion
		return o, false
	}
	if !body.Skip(32) ||
		!body.ReadUint8LengthPrefixed(&id) || len(id) > 32 || !body.ReadUint16LengthPrefixed(&ciphers) ||
		!body.ReadUint8LengthPrefixed(&compression) || !bytes.Equal(compression, []byte{0}) {
		return o, false
	}
	o.session = string(id)
	o.ciphers, ok = tlsWordSet(ciphers)
	if !ok {
		return o, false
	}
	o.versions = map[uint16]bool{tls.VersionTLS12: true}
	o.extensions = make(map[uint16]bool)
	if !body.Empty() && (!body.ReadUint16LengthPrefixed(&exts) || !body.Empty()) {
		return o, false
	}
	// Extension order varies. After a rejection, read only the remaining
	// bounded headers so that diagnostics still see privacy and early-data
	// exclusions. Never resume negotiation or search extension payloads.
	rejected := false
	for !exts.Empty() {
		var typ uint16
		var data tlsBytes
		if !exts.ReadUint16(&typ) || !exts.ReadUint16LengthPrefixed(&data) {
			return o, false
		}
		switch typ {
		case 0x002a:
			o.rejection = rejectHelloEarlyData // Count early data first when both are present.
			return o, false
		case 0xfe0d, 0xfd00:
			o.rejection = rejectHelloPrivate
			rejected = true
		}
		if rejected {
			continue
		}
		if o.extensions[typ] || typ == 41 && !exts.Empty() {
			o.rejection = rejectHelloConflict
			rejected = true
			continue
		}
		if !o.clientExtension(typ, data) {
			if o.rejection == 0 {
				o.rejection = rejectHelloExtensionFormat
			}
			rejected = true
			continue
		}
		o.extensions[typ] = true
		// The known SNI grammar above has consumed exactly one name.
		// Retain only equality, never the name or bytes of the offer.
		if typ == 0 && observedName != "" && len(data) > 5 {
			o.matchesObservedName = sameRouteTargetHost(string(data[5:]), observedName)
		}
	}
	if rejected {
		return o, false
	}
	for group := range o.shares {
		if !o.groups[group] {
			o.rejection = rejectHelloKeyShare
			return o, false
		}
	}
	for protocol := range o.settingsProtocols {
		if !o.protocols[protocol] || !o.versions[tls.VersionTLS13] {
			o.rejection = rejectHelloConflict
			return o, false
		}
	}
	if !o.versions[tls.VersionTLS13] && (o.recordSizeLimit > 16384 || o.extensions[34]) {
		o.rejection = rejectHelloConflict
		return o, false
	}
	if o.psks > 0 && (!o.versions[tls.VersionTLS13] || len(o.pskModes) == 0) {
		o.rejection = rejectHelloConflict
		return o, false
	}
	// An unrecognized negotiated suite must still work through ordinary relay.
	// Admit the offer only when every selectable suite can be validated here.
	for cipher := range o.ciphers {
		if extendedTLS12Suite(cipher) {
			o.extendedSuites = true
			continue
		}
		if !scopedTLS12Ciphers[cipher] && !(cipher >= 0x1301 && cipher <= 0x1305) &&
			cipher != 0x00ff && cipher != 0x5600 && !tlsGrease(cipher) {
			o.rejection = rejectHelloSuite
			return o, false
		}
	}
	if !o.versions[tls.VersionTLS12] && !o.versions[tls.VersionTLS13] {
		o.rejection = rejectHelloOfferedVersion
		return o, false
	}
	return o, true
}

func (o *tlsHelloOffer) clientExtension(typ uint16, b tlsBytes) bool {
	var list, value tlsBytes
	switch typ {
	case 0: // The only supported SNI name type is host_name, at most once.
		return b.ReadUint16LengthPrefixed(&list) && b.Empty() && tlsZeroByte(&list) &&
			list.ReadUint16LengthPrefixed(&value) && list.Empty() && tlsServerName(value)
	case 1: // RFC 6066 §4. TLS 1.2 must echo exactly the offered value.
		return b.ReadUint8(&o.fragmentLimit) && b.Empty() && o.fragmentLimit >= 1 && o.fragmentLimit <= 4
	case 17: // RFC 6961 §2.2. Only empty OCSP and OCSP-multi requests.
		if !b.ReadUint16LengthPrefixed(&list) || !b.Empty() || list.Empty() {
			return false
		}
		var seen [3]bool
		for !list.Empty() {
			var kind byte
			if !list.ReadUint8(&kind) || kind < 1 || kind > 2 || seen[kind] ||
				!list.ReadUint16LengthPrefixed(&value) || !bytes.Equal(value, []byte{0, 0, 0, 0}) {
				return false
			}
			seen[kind] = true
		}
		return true
	case 5: // OCSP with empty responder and request-extension lists.
		return bytes.Equal(b, []byte{1, 0, 0, 0, 0})
	case 10, 13, 34, 50: // delegated_credential also carries a SignatureSchemeList (RFC 9345)
		if !b.ReadUint16LengthPrefixed(&list) || !b.Empty() {
			return false
		}
		words, ok := tlsWordSet(list)
		if typ == 10 {
			o.groups = words
		}
		return ok
	case 11:
		return b.ReadUint8LengthPrefixed(&list) && b.Empty() && bytes.Contains(list, []byte{0})
	case 16, 17513, 17613: // ALPN and the two deployed ALPS code points
		if !b.ReadUint16LengthPrefixed(&list) || !b.Empty() || list.Empty() {
			return false
		}
		protocols := make(map[string]bool)
		for !list.Empty() {
			if !list.ReadUint8LengthPrefixed(&value) || value.Empty() || protocols[string(value)] {
				return false
			}
			protocols[string(value)] = true
		}
		if typ == 16 {
			o.protocols = protocols
		} else if o.settingsProtocols == nil {
			o.settingsProtocols = protocols
		} else {
			return false
		}
		return true
	case 18, 22, 23, 49: // SCT, encrypt_then_mac, extended_master_secret, post_handshake_auth
		return b.Empty()
	case 21:
		return len(bytes.Trim(b, "\x00")) == 0
	case 27: // compress_certificate
		if !b.ReadUint8LengthPrefixed(&list) || !b.Empty() {
			return false
		}
		_, ok := tlsWordSet(list)
		return ok
	case 28: // RFC 8449, includes the inner content type for TLS 1.3
		return b.ReadUint16(&o.recordSizeLimit) && b.Empty() && o.recordSizeLimit >= 64 && o.recordSizeLimit <= 16385
	case 35: // TLS 1.2 session ticket, opaque.
		return true
	case 41:
		var binders tlsBytes
		if !b.ReadUint16LengthPrefixed(&list) || list.Empty() || !b.ReadUint16LengthPrefixed(&binders) || !b.Empty() {
			return false
		}
		for !list.Empty() {
			if !list.ReadUint16LengthPrefixed(&value) || value.Empty() || !list.Skip(4) ||
				!binders.ReadUint8LengthPrefixed(&value) || len(value) < 32 {
				return false
			}
			o.psks++
		}
		return binders.Empty()
	case 43:
		if !b.ReadUint8LengthPrefixed(&list) || !b.Empty() {
			return false
		}
		var ok bool
		o.versions, ok = tlsWordSet(list)
		return ok
	case 45:
		if !b.ReadUint8LengthPrefixed(&list) || !b.Empty() || list.Empty() {
			return false
		}
		o.pskModes = slices.Clone(list)
		return true
	case 51:
		if !b.ReadUint16LengthPrefixed(&list) || !b.Empty() {
			return false
		}
		o.shares = make(map[uint16]bool)
		for !list.Empty() {
			var g uint16
			if !list.ReadUint16(&g) || o.shares[g] || !list.ReadUint16LengthPrefixed(&value) || !tlsKeyShare(g, value, false) {
				o.rejection = rejectHelloKeyShare
				return false
			}
			o.shares[g] = true
		}
		return true
	case 0xff01: // Empty renegotiated_connection on an initial hello.
		return bytes.Equal(b, []byte{0})
	default:
		if tlsGrease(typ) {
			return true
		}
		o.rejection = rejectHelloExtensionHigh
		if typ < 256 {
			o.rejection = rejectHelloExtensionLow
		}
		return false
	}
}

// Validate the wire encoding of the reviewed named groups. Peer key
// authentication and cryptographic negotiation still belong to the endpoints.
func tlsKeyShare(group uint16, key []byte, server bool) bool {
	switch group {
	case 23:
		return len(key) == 65 && key[0] == 4
	case 24:
		return len(key) == 97 && key[0] == 4
	case 25:
		return len(key) == 133 && key[0] == 4
	case 29:
		return len(key) == 32
	case 30:
		return len(key) == 56
	case 4588: // X25519MLKEM768, encapsulation key vs ciphertext.
		if server {
			return len(key) == 1120
		}
		return len(key) == 1216
	default:
		return tlsGrease(group) && !server && len(key) > 0
	}
}

func tlsServerName(name []byte) bool {
	if len(name) == 0 || len(name) > 253 {
		return false
	}
	for _, label := range bytes.Split(name, []byte(".")) {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, ch := range label {
			if !(ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z' || ch >= '0' && ch <= '9' || ch == '-') {
				return false
			}
		}
	}
	return true
}

var helloRetryRandom = [...]byte{0xcf, 0x21, 0xad, 0x74, 0xe5, 0x9a, 0x61, 0x11, 0xbe, 0x1d, 0x8c, 0x02, 0x1e, 0x65, 0xb8, 0x91,
	0xc2, 0xa2, 0x11, 0x16, 0x7a, 0xbb, 0x8c, 0x5e, 0x07, 0x9e, 0x09, 0xe2, 0xc8, 0xa8, 0x33, 0x9c}

type scopedServerHello struct {
	wire     []byte
	complete time.Time
	retry    bool
}

// A single clear fatal alert has a five-byte record header and two alert
// bytes. Keep only a prefix length across reads, never the alert description
// or the caller's buffer. A mismatch ends the check on this stream.
const scopedFatalAlertSize = 7

func scopedFatalAlertPrefix(seen uint32, data []byte) uint32 {
	// Content type, record version (minor checked separately), length and level.
	expected := [...]byte{21, 3, 0, 0, 2, 2}
	for _, b := range data {
		switch {
		case seen >= uint32(len(expected)):
			return scopedFatalAlertSize // Any description completes the record.
		case seen == 2:
			if b < 1 || b > 3 {
				return 0
			}
		case b != expected[seen]:
			return 0
		}
		seen++
	}
	return seen
}

// Read only as far as the complete ServerHello requires. Any suffix returned
// by that Read belongs to the retained prefix, even partway into a certificate.
// The unread suffix stays on this socket for the ordinary relay.
func readScopedServerHello(r io.Reader, offer *tlsHelloOffer) (scopedServerHello, error) {
	var wire, msg []byte
	var header [5]byte
	var scratch [4096]byte
	for record := 0; record < maxServerHelloRecords; record++ {
		if _, err := io.ReadFull(r, header[:]); err != nil {
			return scopedServerHello{}, err
		}
		length := int(binary.BigEndian.Uint16(header[3:]))
		if record == 0 && scopedFatalAlertPrefix(0, header[:]) == 5 {
			var alert [2]byte
			if _, err := io.ReadFull(r, alert[:]); err != nil {
				return scopedServerHello{}, err
			}
			if scopedFatalAlertPrefix(5, alert[:]) == scopedFatalAlertSize {
				return scopedServerHello{}, errScopedTLSFatalAlert
			}
		}
		if header[0] != 22 || header[1] != 3 || header[2] != 3 || length == 0 || length > 16384 || len(wire)+5+length > maxServerHelloFlight {
			return scopedServerHello{}, errScopedTLSHello
		}
		wire = append(wire, header[:]...)
		for length > 0 {
			chunk := scratch[:]
			if length < len(chunk) {
				chunk = chunk[:length]
			}
			n, err := r.Read(chunk)
			wire, msg = append(wire, scratch[:n]...), append(msg, scratch[:n]...)
			length -= n
			if len(msg) > 0 && msg[0] != 2 {
				return scopedServerHello{}, errScopedTLSHello
			}
			if len(msg) >= 4 {
				end := 4 + (int(msg[1])<<16 | int(msg[2])<<8 | int(msg[3]))
				if end > maxServerHelloFlight {
					return scopedServerHello{}, errScopedTLSHello
				}
				if len(msg) >= end {
					received := time.Now()
					retry, ok := offer.serverHello(msg[4:end])
					if !ok {
						return scopedServerHello{}, errScopedTLSHello
					}
					return scopedServerHello{wire: wire, complete: received, retry: retry}, nil
				}
			}
			if err != nil {
				return scopedServerHello{}, err
			}
			if n == 0 {
				return scopedServerHello{}, io.ErrNoProgress
			}
		}
	}
	return scopedServerHello{}, errScopedTLSHello
}

func (o *tlsHelloOffer) serverHello(b tlsBytes) (retry, ok bool) {
	var legacy, cipher uint16
	var random []byte
	var id, extensions tlsBytes
	if !b.ReadUint16(&legacy) || legacy != tls.VersionTLS12 || !b.ReadBytes(&random, 32) ||
		!b.ReadUint8LengthPrefixed(&id) || len(id) > 32 || !b.ReadUint16(&cipher) || !o.ciphers[cipher] ||
		!tlsZeroByte(&b) || !b.Empty() && (!b.ReadUint16LengthPrefixed(&extensions) || !b.Empty()) {
		return false, false
	}
	retry = bytes.Equal(random, helloRetryRandom[:])
	exts := make(map[uint16]tlsBytes)
	for !extensions.Empty() {
		var typ uint16
		var data tlsBytes
		if !extensions.ReadUint16(&typ) || !extensions.ReadUint16LengthPrefixed(&data) {
			return false, false
		}
		if _, dup := exts[typ]; dup || !o.extensions[typ] && !(retry && typ == 44 || typ == 0xff01 && o.ciphers[0x00ff]) {
			return false, false
		}
		exts[typ] = data
	}
	version, tls13 := exts[43]
	if tls13 {
		if !bytes.Equal(version, []byte{3, 4}) || !o.versions[tls.VersionTLS13] || string(id) != o.session ||
			cipher < 0x1301 || cipher > 0x1305 {
			return false, false
		}
		return retry, o.server13Extensions(exts, retry)
	}
	if retry || !o.versions[tls.VersionTLS12] || (!scopedTLS12Ciphers[cipher] && !extendedTLS12Suite(cipher)) ||
		o.versions[tls.VersionTLS13] && (bytes.Equal(random[24:], []byte("DOWNGRD\x01")) || bytes.Equal(random[24:], []byte("DOWNGRD\x00"))) {
		return false, false
	}
	// TLS 1.2 permits a fresh server session ID of any length up to 32.
	for typ, data := range exts {
		var list, value tlsBytes
		switch typ {
		case 1:
			// RFC 8449 §5 disallows selecting both record limits.
			if _, both := exts[28]; both || len(data) != 1 || data[0] != o.fragmentLimit {
				return false, false
			}
		case 17:
			if _, both := exts[5]; both || !data.Empty() {
				return false, false
			}
		case 0, 5, 22, 23, 35:
			if !data.Empty() {
				return false, false
			}
		case 11:
			if !data.ReadUint8LengthPrefixed(&list) || !data.Empty() || !bytes.Contains(list, []byte{0}) {
				return false, false
			}
		case 16:
			if !data.ReadUint16LengthPrefixed(&list) || !data.Empty() || !list.ReadUint8LengthPrefixed(&value) || !list.Empty() || !o.protocols[string(value)] {
				return false, false
			}
		case 28: // The TLS 1.3 response belongs in EncryptedExtensions.
			var limit uint16
			if !data.ReadUint16(&limit) || !data.Empty() || limit < 64 || limit > 16384 {
				return false, false
			}
		case 18: // RFC 6962 §3.3.1: a nonempty vector of nonempty opaque SerializedSCTs.
			if !data.ReadUint16LengthPrefixed(&list) || !data.Empty() || list.Empty() {
				return false, false
			}
			for !list.Empty() {
				if !list.ReadUint16LengthPrefixed(&value) || value.Empty() {
					return false, false
				}
			}
		case 0xff01:
			if !bytes.Equal(data, []byte{0}) {
				return false, false
			}
		default:
			return false, false
		}
	}
	return false, true
}

// Independent of Go's local TLS endpoint support. These additional standard
// TLS 1.2 suites in OpenSSL's default offer use the same ServerHello fields.
// NetPilot never negotiates a suite. The server must still select a suite
// from this client's offer, and only the endpoints perform authentication.
func extendedTLS12Suite(id uint16) bool {
	switch id {
	case 0x0033, 0x0039, 0x0067, 0x006b, 0xccaa: // DHE_RSA AES-CBC or ChaCha20-Poly1305
		return true
	case 0xc024, 0xc028, 0x003d: // ECDHE_ECDSA, ECDHE_RSA or RSA AES-256-CBC
		return true
	}
	return false
}

// The Go TLS endpoint does not implement finite-field DHE. Its two
// DHE_RSA AES-GCM suites use the same TLS 1.2 ServerHello grammar.
var scopedTLS12Ciphers = func() map[uint16]bool {
	known := map[uint16]bool{0x009e: true, 0x009f: true}
	for _, suites := range [][]*tls.CipherSuite{tls.CipherSuites(), tls.InsecureCipherSuites()} {
		for _, suite := range suites {
			if slices.Contains(suite.SupportedVersions, uint16(tls.VersionTLS12)) {
				known[suite.ID] = true
			}
		}
	}
	return known
}()

func (o *tlsHelloOffer) server13Extensions(exts map[uint16]tlsBytes, retry bool) bool {
	_, hasShare := exts[51]
	_, hasPSK := exts[41]
	_, hasCookie := exts[44]
	for typ, data := range exts {
		var v uint16
		var field tlsBytes
		switch typ {
		case 43:
		case 44:
			if !retry || !data.ReadUint16LengthPrefixed(&field) || field.Empty() || !data.Empty() {
				return false
			}
		case 51:
			if !data.ReadUint16(&v) || !o.groups[v] || tlsGrease(v) {
				return false
			}
			if retry {
				if o.shares[v] || !data.Empty() {
					return false
				}
			} else if !o.shares[v] || !data.ReadUint16LengthPrefixed(&field) || !tlsKeyShare(v, field, true) || !data.Empty() {
				return false
			}
		case 41:
			if retry || !data.ReadUint16(&v) || !data.Empty() || int(v) >= o.psks {
				return false
			}
		default:
			return false
		}
	}
	if retry {
		return hasShare || hasCookie
	}
	if hasPSK {
		mode := byte(0)
		if hasShare {
			mode = 1
		}
		return slices.Contains(o.pskModes, mode)
	}
	return hasShare
}
