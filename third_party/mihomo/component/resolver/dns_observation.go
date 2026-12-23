package resolver

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
	"unicode"
)

const DNSObservationSchemaVersion uint32 = 1

// DNSObservationTarget is provenance, not a verified TLS identity. An original
// synthetic address can correlate mapping checks, never identify its missing owner.
type DNSObservationTarget struct {
	Host                string `json:"host,omitempty"`
	HostSource          string `json:"host_source,omitempty"`
	HostConfidence      string `json:"host_confidence,omitempty"`
	DNSValidUntilUnixMS int64  `json:"dns_valid_until_unix_ms,omitempty"`
	OriginalIP          string `json:"original_ip,omitempty"`
	DestinationIP       string `json:"destination_ip,omitempty"`
	DestinationIsFakeIP bool   `json:"destination_is_fake_ip,omitempty"`
	DestinationPort     uint16 `json:"destination_port,omitempty"`
	Transport           string `json:"transport,omitempty"`
}

// DNSObservation contains native resolver / preprocessing API facts. It has no
// adapter or bound-path fields and cannot be interpreted as a node failure.
type DNSObservation struct {
	DNSObservationTarget
	DNSObservationSource
	DNSRecoveryLineage
	SchemaVersion         uint32   `json:"schema_version"`
	OperationID           string   `json:"operation_id"`
	ParentOperationID     string   `json:"parent_operation_id,omitempty"`
	CorrelationKind       string   `json:"correlation_kind,omitempty"`
	CorrelationKey        string   `json:"correlation_key,omitempty"`
	Stage                 string   `json:"stage"`
	Phase                 string   `json:"phase"`
	QueryType             uint16   `json:"query_type,omitempty"`
	QueryClass            uint16   `json:"query_class,omitempty"`
	ResolverKind          string   `json:"resolver_kind,omitempty"`
	CacheState            string   `json:"cache_state,omitempty"`
	CacheValidUntilUnixMS int64    `json:"cache_valid_until_unix_ms,omitempty"`
	StartedUnixNS         int64    `json:"started_unix_ns"`
	ObservedUnixNS        int64    `json:"observed_unix_ns"`
	EndedUnixNS           int64    `json:"ended_unix_ns,omitempty"`
	ElapsedNS             int64    `json:"elapsed_ns,omitempty"`
	Outcome               string   `json:"outcome"`
	FailureKind           string   `json:"failure_kind,omitempty"`
	ContextState          string   `json:"context_state,omitempty"`
	ResponseCode          int      `json:"response_code"` // -1 means no DNS response.
	AnswerCount           int      `json:"answer_count"`
	Addresses             []string `json:"addresses,omitempty"`
	AddressesOmitted      bool     `json:"addresses_omitted,omitempty"`
	ResponseTTLKnown      bool     `json:"response_ttl_known"`
	ResponseMinTTLSeconds uint32   `json:"response_min_ttl_seconds"`
	IdentityOmitted       bool     `json:"identity_omitted,omitempty"`
}

// DNSObserver must return immediately. The mobile boundary supplies a bounded
// TryLock queue; hook installation does not enable queries, probes or retries.
type DNSObserver func(DNSObservation)
type dnsObserverHolder struct {
	observe   DNSObserver
	epoch     string
	next      atomic.Uint64
	exhausted atomic.Bool
}

var dnsObserver atomic.Pointer[dnsObserverHolder]

func SetDNSObserver(observer DNSObserver) error {
	if observer == nil {
		ClearDNSObserver()
		return nil
	}
	var entropy [16]byte
	if _, err := rand.Read(entropy[:]); err != nil {
		return errors.New("DNS observer identity unavailable")
	}
	dnsObserver.Store(&dnsObserverHolder{observe: observer, epoch: hex.EncodeToString(entropy[:])})
	return nil
}
func ClearDNSObserver() { dnsObserver.Store(nil) }

type dnsObservationParentKey struct{}
type DNSObservationRecorder struct {
	holder    *dnsObserverHolder
	initial   DNSObservation
	started   time.Time
	completed atomic.Bool
	localUDP  bool
}

// CarryDNSObservationParent copies only telemetry lineage and its capture fence when native code
// deliberately replaces a context (singleflight / background cache refresh).
// It never transfers a deadline or cancellation into those existing operations.
func CarryDNSObservationParent(dst, src context.Context) context.Context {
	if id, ok := src.Value(dnsObservationParentKey{}).(string); ok {
		dst = context.WithValue(dst, dnsObservationParentKey{}, id)
	}
	if source, ok := src.Value(dnsObservationSourceKey{}).(DNSObservationSource); ok {
		dst = context.WithValue(dst, dnsObservationSourceKey{}, source)
	}
	if lineage, ok := src.Value(dnsRecoveryLineageKey{}).(DNSRecoveryLineage); ok {
		dst = context.WithValue(dst, dnsRecoveryLineageKey{}, lineage)
	}
	return dst
}

func BeginDNSObservation(ctx context.Context, observation DNSObservation) (*DNSObservationRecorder, context.Context) {
	holder := dnsObserver.Load()
	if holder == nil || holder.exhausted.Load() {
		return nil, ctx
	}
	seq := holder.next.Add(1)
	if seq == 0 {
		holder.exhausted.Store(true)
		return nil, ctx
	}
	observation.SchemaVersion = DNSObservationSchemaVersion
	observation.DNSObservationSource = captureDNSObservationSource(ctx)
	observation.DNSRecoveryLineage, _ = ctx.Value(dnsRecoveryLineageKey{}).(DNSRecoveryLineage)
	observation.OperationID = holder.epoch + ":" + strconv.FormatUint(seq, 10)
	observation.ParentOperationID, _ = ctx.Value(dnsObservationParentKey{}).(string)
	observation.Stage, observation.Outcome, observation.ResponseCode = "started", "pending", -1
	started := time.Now()
	observation.StartedUnixNS, observation.ObservedUnixNS = started.UnixNano(), started.UnixNano()
	sanitizeDNSObservation(&observation)
	if observation.OriginalIP != "" && strings.HasPrefix(observation.Phase, "pre_match_") {
		observation.CorrelationKind = "original_address"
		observation.CorrelationKey = dnsCorrelation("original_address", observation.OriginalIP)
	} else if observation.Host != "" {
		observation.CorrelationKind = "dns_question"
		observation.CorrelationKey = dnsCorrelation("dns_question", observation.Host+"\x00"+strconv.Itoa(int(observation.QueryType))+"\x00"+strconv.Itoa(int(observation.QueryClass)))
	}
	// A UDP metadata precheck is a synchronous, local lookup. For a bare
	// address it often proves nothing about DNS, even on each packet of
	// the same association. Hold just this pair until the lookup returns.
	// Network operations still publish their start immediately, including
	// those which never complete. Preserve the original capture and clock.
	local := observation.Phase == "pre_match_mapping" && observation.Transport == "udp" &&
		observation.Host == "" && !observation.IdentityOmitted && !observation.DestinationIsFakeIP &&
		observation.OriginalIP != "" && observation.OriginalIP == observation.DestinationIP
	r := &DNSObservationRecorder{holder: holder, initial: observation, started: started, localUDP: local}
	if !local {
		r.publish(observation)
	}
	ctx = context.WithValue(ctx, dnsObservationSourceKey{}, observation.DNSObservationSource)
	return r, context.WithValue(ctx, dnsObservationParentKey{}, observation.OperationID)
}

func dnsCorrelation(kind, key string) string {
	sum := sha256.Sum256([]byte(kind + "\x00" + key))
	return hex.EncodeToString(sum[:])
}

// DNSObservationResult supplies only what the native operation actually returned.
// Target refreshes mapping provenance after preprocessing without rewriting the
// original operation/correlation identity.
type DNSObservationResult struct {
	Err                              error
	Target                           *DNSObservationTarget
	Outcome, FailureKind, CacheState string
	CacheValidUntilUnixMS            int64
	ResponseCode                     int
	AnswerCount                      int
	Addresses                        []string
	AddressesOmitted                 bool
	ResponseTTLKnown                 bool
	ResponseMinTTLSeconds            uint32
}

func (r *DNSObservationRecorder) Complete(ctx context.Context, result DNSObservationResult) {
	if r == nil || !r.completed.CompareAndSwap(false, true) {
		return
	}
	o := r.initial
	if result.Target != nil {
		o.DNSObservationTarget = *result.Target
	}
	if r.localUDP {
		if result.Target != nil && result.Err == nil && ctx.Err() == nil && result.FailureKind == "" &&
			(result.Outcome == "prepared" || result.Outcome == "identity_unverified") &&
			o.Host == "" && o.HostSource == "destination_ip" &&
			(o.HostConfidence == "missing" || o.HostConfidence == "observed") &&
			o.DNSValidUntilUnixMS == 0 && !o.DestinationIsFakeIP &&
			o.OriginalIP == r.initial.OriginalIP && o.DestinationIP == o.OriginalIP {
			return // Connection evidence already holds this exact endpoint.
		}
		r.publish(r.initial)
	}
	o.Stage = "completed"
	o.EndedUnixNS = time.Now().UnixNano()
	o.ObservedUnixNS = o.EndedUnixNS
	o.ElapsedNS = time.Since(r.started).Nanoseconds()
	o.Outcome, o.FailureKind = result.Outcome, result.FailureKind
	if result.Err != nil {
		o.FailureKind = DNSFailureKind(result.Err)
		if result.FailureKind != "" {
			o.FailureKind = result.FailureKind
		}
		o.Outcome = "failed"
		if o.FailureKind == "cancelled" {
			o.Outcome = "cancelled"
		}
		if o.FailureKind == "unknown" {
			o.Outcome = "unknown"
		}
	}
	if o.Outcome == "" || o.Outcome == "pending" {
		o.Outcome = "unknown"
	}
	if err := ctx.Err(); err != nil {
		o.ContextState = DNSFailureKind(err)
	}
	o.CacheState, o.CacheValidUntilUnixMS = result.CacheState, result.CacheValidUntilUnixMS
	o.ResponseCode, o.AnswerCount = result.ResponseCode, result.AnswerCount
	o.Addresses, o.AddressesOmitted = result.Addresses, result.AddressesOmitted
	o.ResponseTTLKnown, o.ResponseMinTTLSeconds = result.ResponseTTLKnown, result.ResponseMinTTLSeconds
	sanitizeDNSObservation(&o)
	r.publish(o)
}

func (r *DNSObservationRecorder) publish(o DNSObservation) {
	defer func() { _ = recover() }()
	r.holder.observe(o)
}

func sanitizeDNSObservation(o *DNSObservation) {
	clean := func(s string, max int, host bool) string {
		if len(s) > max || strings.Contains(s, "://") || strings.IndexFunc(s, unicode.IsControl) >= 0 || host && strings.ContainsAny(s, "/@?#\\ ") {
			o.IdentityOmitted = true
			return ""
		}
		return s
	}
	o.Host = strings.ToLower(strings.TrimSuffix(clean(o.Host, 253, true), "."))
	o.HostSource, o.HostConfidence = clean(o.HostSource, 64, false), clean(o.HostConfidence, 64, false)
	o.RecoveryID, o.RecoveryTriggerOperationID, o.RecoveryCandidateID = clean(o.RecoveryID, 64, true), clean(o.RecoveryTriggerOperationID, 64, true), clean(o.RecoveryCandidateID, 64, true)
	for _, target := range []*string{&o.OriginalIP, &o.DestinationIP} {
		if *target == "" {
			continue
		}
		ip, err := netip.ParseAddr(*target)
		if err != nil || ip.Zone() != "" {
			*target = ""
			o.IdentityOmitted = true
		} else {
			*target = ip.Unmap().String()
		}
	}
	capacity := len(o.Addresses)
	if capacity > 16 {
		capacity = 16
	}
	addresses := make([]string, 0, capacity)
	for i, raw := range o.Addresses {
		if i >= 16 {
			o.AddressesOmitted = true
			break
		}
		ip, err := netip.ParseAddr(raw)
		if err != nil || ip.Zone() != "" {
			o.AddressesOmitted = true
			continue
		}
		addresses = append(addresses, ip.Unmap().String())
	}
	o.Addresses = addresses
	for _, value := range []*string{&o.Phase, &o.Stage, &o.ResolverKind, &o.CacheState, &o.Outcome, &o.FailureKind, &o.ContextState, &o.Transport} {
		*value = clean(*value, 64, false)
	}
}

// Classification never retains raw error messages or upstream URLs/credentials.
func DNSFailureKind(err error) string {
	if err == nil {
		return ""
	}
	switch {
	case errors.Is(err, context.Canceled):
		return "cancelled"
	case errors.Is(err, context.DeadlineExceeded):
		return "deadline_exceeded"
	case errors.Is(err, ErrIPv6Disabled):
		return "ipv6_disabled"
	case errors.Is(err, ErrIPVersion):
		return "address_family_mismatch"
	case errors.Is(err, ErrIPNotFound):
		return "no_address"
	case errors.Is(err, syscall.ECONNREFUSED):
		return "connection_refused"
	case errors.Is(err, syscall.ECONNRESET):
		return "connection_reset"
	case errors.Is(err, syscall.ENETUNREACH), errors.Is(err, syscall.EHOSTUNREACH):
		return "network_unreachable"
	case errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF):
		return "unexpected_eof"
	}
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) {
		if dnsErr.IsNotFound {
			return "name_not_found"
		}
		if dnsErr.IsTimeout {
			return "timeout"
		}
		return "dns_error"
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return "timeout"
	}
	return "unknown"
}
