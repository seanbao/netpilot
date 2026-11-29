//go:build (linux && !android) || windows

package desktophost

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"
	pb "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/controlv1"
	core "github.com/seanbao/netpilot/mobile/netpilot"
	"google.golang.org/protobuf/proto"
)

const maxRequest = 64 << 10
const maxResponse = 2 << 20

var processOwner sync.Mutex
var requestID = regexp.MustCompile(`^[A-Za-z0-9._:-]{1,64}$`)
var traceParent = regexp.MustCompile(`^00-([0-9a-f]{32})-([0-9a-f]{16})-[0-9a-f]{2}$`)
var traceKey = regexp.MustCompile(`^(?:[a-z][a-z0-9_*/-]{0,255}|[a-z0-9][a-z0-9_*/-]{0,240}@[a-z][a-z0-9_*/-]{0,13})$`)

type wireFailure struct{ detail *pb.StructuredError }

func (w wireFailure) Error() string { return w.detail.Message }
func failure(c pb.ErrorCode, msg string) error {
	return wireFailure{&pb.StructuredError{Code: c, Origin: pb.ErrorOrigin_ERROR_ORIGIN_PLATFORM_HOST, Message: msg}}
}
func invalid(msg string) error     { return failure(pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, msg) }
func conflict(msg string) error    { return failure(pb.ErrorCode_ERROR_CODE_CONFLICT, msg) }
func unavailable(msg string) error { return failure(pb.ErrorCode_ERROR_CODE_UNAVAILABLE, msg) }
func unsupported() error {
	return failure(pb.ErrorCode_ERROR_CODE_UNSUPPORTED_OPERATION, "capability unavailable on this desktop")
}
func digest(b []byte) string { s := sha256.Sum256(b); return "sha256:" + hex.EncodeToString(s[:]) }
func platformID() pb.Platform {
	if runtime.GOOS == "windows" {
		return pb.Platform_PLATFORM_WINDOWS
	}
	return pb.Platform_PLATFORM_LINUX
}

// Packaged daemons expose the same version as the desktop application.
var releaseVersion string

func buildVersion() string {
	if releaseVersion != "" {
		return releaseVersion
	}
	if info, ok := debug.ReadBuildInfo(); ok {
		if info.Main.Version != "" && info.Main.Version != "(devel)" {
			return info.Main.Version
		}
		for _, setting := range info.Settings {
			if setting.Key == "vcs.revision" {
				return "dev+" + setting.Value
			}
		}
	}
	return "dev"
}

type Coordinator struct {
	mu          sync.Mutex
	transition  *desktopTransition
	stopPending chan struct{}
	// requestMu protects the exact request that can still be cancelled.
	cancelRequest string
	cancelLoad    context.CancelFunc
	// Proxy ownership must remain accessible even if a tracker blocks under mu.
	proxyMu            sync.Mutex
	proxyClosing       bool
	elevation          elevationPhase
	requestMu          sync.Mutex
	pending            map[string]bool
	completed          []string
	workers            sync.WaitGroup
	connectionReports  []connectionReport
	lastReportSequence uint64
	engine             engine
	state              hostState
	statePath          string
	locks              []*os.File
	proxyLock          *os.File
	canProxy           bool
	activity           map[string]*activityRecord
	pick               func(context.Context) (string, error)
	subscriptionClient func(bool) *http.Client
	quotas             subscriptionQuotas
	picker             bool
	changeMu           sync.Mutex // also permits TUN watchers to signal while Close holds mu
	changed            chan struct{}
	closed             bool
}

func (h *Coordinator) setTUNEnabled(ctx context.Context, enabled bool) (bool, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	e := &h.engine
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if h.closed || h.transition != nil || h.elevation != elevationIdle {
		return false, errors.New("unavailable")
	}
	var closeErr error
	if enabled {
		if readiness := e.tunAdapter.Readiness(); !readiness.TUNAvailable {
			return false, errors.New(readiness.TUNReason)
		}
		if err := ctx.Err(); err != nil {
			return false, err
		}
		if e.in != nil && e.tun == nil {
			if err := e.openTUN(ctx); err != nil {
				return false, err
			}
		}
	} else if e.tun != nil {
		// Close retires the listener before releasing OS resources. Even a
		// cleanup error must not publish a live listener or close it twice.
		closeErr = e.tun.Close()
		e.tun = nil
	}
	e.options.TUN = enabled
	h.signal()
	if closeErr != nil {
		return false, errors.New("close_failed")
	}
	return e.tun != nil, nil
}

func openCoordinator(o Options, backend proxyBackend, canProxy bool) (ready *Coordinator, openErr error) {
	if !processOwner.TryLock() {
		return nil, errors.New("Mihomo already belongs to a desktop coordinator")
	}
	h := &Coordinator{changed: make(chan struct{}), activity: make(map[string]*activityRecord), pending: make(map[string]bool),
		canProxy: canProxy, picker: pickerAvailable(), pick: pickFile, subscriptionClient: fetchClient, statePath: filepath.Join(o.DataDir, "desktop-host.json")}
	h.engine = engine{options: o, tunAdapter: nativeTun{signal: h.signal}, proxy: systemProxy{backend: backend}, lanInterfaces: detectDesktopLanInterfaces}
	h.quotas = make(subscriptionQuotas)
	defer func() {
		if ready == nil {
			// Taking the account lock transfers recovery responsibility even
			// if initialization fails before Start can call Close.
			if o.ResumeSession && h.proxyLock != nil {
				openErr = errors.Join(openErr, h.restoreSystemProxy(true))
			}
			h.releaseLocks()
		}
	}()
	for _, dir := range slices.Compact([]string{o.DataDir, o.RuntimeDir}) {
		f, err := lockDirectory(dir)
		if err != nil {
			return nil, err
		}
		h.locks = append(h.locks, f)
	}
	var err error
	if o.ResumeSession {
		if err := h.openState(); err != nil {
			return nil, err
		}
		session := h.state.ElevationHandoff
		if session == nil || session.Profile == "" || session.Port < 1 || session.Port > 65535 {
			return nil, errors.New("no committed desktop session to resume")
		}
		h.engine.options.MixedPort = session.Port
		h.engine.options.SystemProxy = session.SystemProxy
	}
	// Recover even a journal left by an older outgoing daemon. The
	// successor applies a fresh journal only after binding the mixed port.
	h.proxyLock, err = h.engine.proxy.recoverOrClaim(h.engine.options.SystemProxy)
	if err != nil {
		return nil, err
	}
	if h.engine.options.SystemProxy && !h.canProxy {
		return nil, errors.New("system proxy unavailable in this desktop session")
	}
	if err := configureEngine(o.DataDir); err != nil {
		return nil, err
	}
	if !o.ResumeSession {
		if err := h.openState(); err != nil {
			return nil, err
		}
	}
	if err := h.loadConnectionReports(); err != nil {
		return nil, err
	}
	if err := appservice.ReplaceDefaultStore(o.DataDir); err != nil {
		return nil, err
	}
	if o.AdoptRoutingPolicy {
		if err := h.adoptRoutingPolicy(); err != nil {
			return nil, errors.Join(err, appservice.DefaultService().Close())
		}
	}
	return h, nil
}

func (h *Coordinator) releaseLocks() {
	h.proxyMu.Lock()
	h.releaseProxyLock()
	h.proxyMu.Unlock()
	for _, f := range h.locks {
		f.Close()
	}
	processOwner.Unlock()
}
func (h *Coordinator) Close() error {
	proxyErr := h.restoreSystemProxy(true)
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return proxyErr
	}
	h.changeMu.Lock()
	h.closed = true
	close(h.changed)
	h.changeMu.Unlock()
	if h.transition != nil {
		h.transition.cancel()
	}
	clear(h.quotas)
	for _, a := range h.activity {
		if a.cancel != nil {
			a.cancel()
		}
	}
	h.mu.Unlock()
	h.workers.Wait()
	defer h.releaseLocks()
	h.mu.Lock()
	defer h.mu.Unlock()
	return errors.Join(h.stop(context.Background()), appservice.DefaultService().Close())
}
func (h *Coordinator) signal() {
	h.changeMu.Lock()
	defer h.changeMu.Unlock()
	if !h.closed {
		close(h.changed)
		h.changed = make(chan struct{})
	}
}

// A cancel read must be able to observe a request while the lifecycle lock is held.
func (h *Coordinator) cancelDisposition(id string) pb.CancelDisposition {
	h.requestMu.Lock()
	defer h.requestMu.Unlock()
	switch {
	case h.cancelLoad != nil && h.cancelRequest == id:
		h.cancelLoad()
		return pb.CancelDisposition_CANCEL_DISPOSITION_ACCEPTED
	case h.pending[id]:
		return pb.CancelDisposition_CANCEL_DISPOSITION_NOT_CANCELLABLE
	case slices.Contains(h.completed, id):
		return pb.CancelDisposition_CANCEL_DISPOSITION_ALREADY_COMPLETED
	default:
		return pb.CancelDisposition_CANCEL_DISPOSITION_NOT_FOUND
	}
}

func (h *Coordinator) register(id string) bool {
	h.requestMu.Lock()
	defer h.requestMu.Unlock()
	if h.pending[id] {
		return false
	}
	h.pending[id] = true
	return true
}

func (h *Coordinator) finish(id string) {
	h.requestMu.Lock()
	defer h.requestMu.Unlock()
	delete(h.pending, id)
	h.completed = append(h.completed, id)
	if len(h.completed) > 256 {
		h.completed = h.completed[1:]
	}
}

func callCore(ctx context.Context, op *pb.ExecuteRequest) *pb.ResponseEnvelope {
	return callCoreWithRef(ctx, op, nil)
}

func (h *Coordinator) adoptRoutingPolicy() error {
	version, adopted := appservice.DefaultService().DesktopPolicyAuthority()
	if adopted {
		return nil
	}
	payload := &pb.AdoptLegacyRoutingPolicyAuthorityRequest{
		ExpectedCatalogStateVersion: &pb.StateVersion{Lineage: version.Lineage, Generation: version.Generation},
		LegacySmartRouting:          h.state.Prefs.SmartRouting, LegacyPreferencesGeneration: h.state.Prefs.Generation,
		LegacyHostStateVersion: h.version(),
	}
	b, err := controlv1.CanonicalMutationPayload(payload)
	if err != nil {
		return err
	}
	start := time.Now().UnixMilli()
	end := start + (30 * 24 * time.Hour).Milliseconds()
	ref := &pb.MutationRef{LogicalId: fmt.Sprintf("m1:%d:%d:%s", start, end, randomHex(16)),
		Operation:          pb.Operation_OPERATION_ADOPT_LEGACY_ROUTING_POLICY_AUTHORITY,
		PayloadFingerprint: digest(b), CreatedUnixMs: start, ExpiresUnixMs: end}
	reply := callCoreWithRef(context.Background(), &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_AdoptLegacyRoutingPolicyAuthority{AdoptLegacyRoutingPolicyAuthority: payload}}, ref)
	if reply.GetError() != nil {
		return wireFailure{reply.GetError()}
	}
	if reply.GetExecute().GetAdoptLegacyRoutingPolicyAuthority().GetMutation().GetStateVersion() == nil {
		return errors.New("Core did not confirm desktop routing policy adoption")
	}
	return nil
}

func callCoreWithRef(ctx context.Context, op *pb.ExecuteRequest, ref *pb.MutationRef) *pb.ResponseEnvelope {
	r := &pb.RequestEnvelope{MutationRef: ref, ProtocolVersion: proto.Uint32(pb.ProtocolVersion), SchemaFingerprint: proto.String(pb.SchemaFingerprint), RequestId: proto.String("desktop-internal"), DeadlineUnixMs: proto.Int64(time.Now().Add(time.Minute).UnixMilli()), Request: &pb.RequestEnvelope_Execute{Execute: op}}
	b, _ := proto.Marshal(r)
	out := new(pb.ResponseEnvelope)
	_ = proto.Unmarshal(core.DesktopExecutor().Execute(ctx, b), out)
	return out
}

func validTrace(t *pb.TraceContext) bool {
	if t == nil {
		return true
	}
	m := traceParent.FindStringSubmatch(t.GetTraceparent())
	if m == nil || m[1] == strings.Repeat("0", 32) || m[2] == strings.Repeat("0", 16) {
		return false
	}
	if t.Tracestate == nil {
		return true
	}
	s := t.GetTracestate()
	parts := strings.Split(s, ",")
	if len(s) > 512 || len(parts) > 32 {
		return false
	}
	seen := map[string]bool{}
	for _, p := range parts {
		k, v, ok := strings.Cut(strings.Trim(p, " \t"), "=")
		if !ok || !traceKey.MatchString(k) || seen[k] || v == "" || len(v) > 256 || v[0] == ' ' {
			return false
		}
		for _, ch := range v {
			if ch < 32 || ch > 126 || ch == '=' {
				return false
			}
		}
		seen[k] = true
	}
	return true
}
func response(r *pb.RequestEnvelope) *pb.ResponseEnvelope {
	id := r.GetRequestId()
	if !requestID.MatchString(id) {
		id = "invalid-request"
	}
	out := &pb.ResponseEnvelope{ProtocolVersion: proto.Uint32(pb.ProtocolVersion), SchemaFingerprint: proto.String(pb.SchemaFingerprint), RequestId: &id, CompletedUnixMs: proto.Int64(time.Now().UnixMilli())}
	if validTrace(r.GetTraceContext()) {
		out.TraceContext = r.GetTraceContext()
	}
	return out
}
func errorBytes(r *pb.RequestEnvelope, err error) []byte {
	out := response(r)
	var w wireFailure
	if !errors.As(err, &w) {
		w = wireFailure{&pb.StructuredError{Code: pb.ErrorCode_ERROR_CODE_FAILED_PRECONDITION, Origin: pb.ErrorOrigin_ERROR_ORIGIN_PLATFORM_HOST, Message: "desktop operation could not be completed"}}
	}
	out.Response = &pb.ResponseEnvelope_Error{Error: w.detail}
	return controlv1.EncodeDesktopResponse(out)
}
func isCore(op pb.Operation) bool { return op >= 100 && op <= 166 }

// These Core ports accept telemetry, planning inputs or a migration witness
// issued by the host itself. A Flutter client cannot attest to those facts.
func hostInternal(op pb.Operation) bool {
	switch op {
	case 117, 118, 122, 123, 132, 133, 141, 144:
		return true
	}
	return false
}
func requiresRef(op pb.Operation) bool {
	switch op {
	case 104, 106, 107, 108, 111, 112, 113, 114, 115, 116, 132, 137, 138, 140, 143, 148, 149, 152, 153, 154, 156, 159, 160, 163, 164, 165, 166, 204, 205, 212, 213:
		return true
	}
	return false
}
func operation(exec *pb.ExecuteRequest) (pb.Operation, proto.Message) {
	if exec == nil {
		return 0, nil
	}
	m := exec.ProtoReflect()
	f := m.WhichOneof(m.Descriptor().Oneofs().ByName("operation"))
	if f == nil {
		return 0, nil
	}
	return pb.Operation(f.Number()), m.Get(f).Message().Interface()
}
func (h *Coordinator) enabled(op pb.Operation) bool {
	if isCore(op) {
		return !hostInternal(op)
	}
	switch op {
	case 167, 202, 203, 204, 205, 206, 207, 212, 213, 214, 216, 218, 219, 224, 226, 227:
		return true
	case 211:
		return h.picker
	}
	return false
}
func (h *Coordinator) negotiate(q *pb.NegotiateRequest) (*pb.NegotiateResponse, error) {
	if !slices.Contains(q.SupportedProtocolVersions, pb.ProtocolVersion) || q.GetSchemaFingerprint() != pb.SchemaFingerprint || q.Platform != platformID() {
		return nil, failure(pb.ErrorCode_ERROR_CODE_PROTOCOL_MISMATCH, "incompatible desktop negotiation")
	}
	if strings.TrimSpace(q.ClientName) == "" || len(q.ClientName) > 128 || strings.TrimSpace(q.ClientVersion) == "" || len(q.ClientVersion) > 128 {
		return nil, invalid("missing or invalid desktop client identity")
	}
	ops := q.RequestedOperations
	if len(ops) == 0 {
		for n := range pb.Operation_name {
			if n != 0 {
				ops = append(ops, pb.Operation(n))
			}
		}
		slices.Sort(ops)
	}
	features := []string{"binary_exchange", "structured_errors", "typed_platform_reads", "reserved_host_control_v1", "desktop.mixed", "desktop.events", "desktop.traffic"}
	features = append(features, platformFeatures()...)
	if h.engine.tunAdapter.Readiness().TUNAvailable {
		features = append(features, "desktop.tun.available")
	}
	if h.canProxy {
		features = append(features, "desktop.system_proxy.available")
	}
	n := &pb.NegotiateResponse{
		SelectedProtocolVersion: proto.Uint32(pb.ProtocolVersion), SchemaFingerprint: proto.String(pb.SchemaFingerprint),
		Platform: platformID(), PlatformVersion: platformVersion(), CoreVersion: buildVersion(), DiagnosticSchemaVersion: 1,
		Features: features, Limits: &pb.TransportLimits{MaxRequestBytes: maxRequest, MaxResponseBytes: maxResponse, MaxInFlightRequests: 1, DefaultDeadlineMs: 5000},
	}
	seen := map[pb.Operation]bool{}
	for _, op := range ops {
		if seen[op] {
			return nil, invalid("duplicate requested operation")
		}
		seen[op] = true
		if _, ok := pb.Operation_name[int32(op)]; !ok || op == 0 {
			return nil, invalid("unknown requested operation")
		}
		c := &pb.OperationCapability{Operation: op, Enabled: h.enabled(op), Owner: pb.OperationOwner_OPERATION_OWNER_PLATFORM_HOST, MutationRefRequired: requiresRef(op)}
		if hostInternal(op) {
			c.Owner = pb.OperationOwner_OPERATION_OWNER_HOST_INTERNAL
		} else if isCore(op) {
			c.Owner = pb.OperationOwner_OPERATION_OWNER_CORE
		}
		if c.Enabled {
			c.MaxRequestBytes = maxRequest
			c.MaxResponseBytes = maxResponse
		}
		if op == 109 || op == 126 {
			c.TunnelArtifactHostExecutionCapability = buildCapability()
		}
		n.Operations = append(n.Operations, c)
	}
	return n, nil
}

// Execute serializes Core commits and their native consequences. Frames contain
// unmodified generated protobuf envelopes on both sides of this boundary.
func (h *Coordinator) Execute(ctx context.Context, input []byte) []byte {
	r, err := controlv1.DecodeDesktopRequest(input)
	if err != nil {
		return errorBytes(nil, invalid("invalid Control-V1 request"))
	}
	if r.GetProtocolVersion() != pb.ProtocolVersion || r.GetSchemaFingerprint() != pb.SchemaFingerprint {
		return errorBytes(r, failure(pb.ErrorCode_ERROR_CODE_PROTOCOL_MISMATCH, "control schema or version mismatch"))
	}
	if !requestID.MatchString(r.GetRequestId()) || !validTrace(r.TraceContext) {
		return errorBytes(r, invalid("invalid request correlation"))
	}
	deadline := time.UnixMilli(r.GetDeadlineUnixMs())
	if (r.GetNegotiate() != nil || r.GetCancel() != nil) && r.DeadlineUnixMs == nil {
		deadline = time.Now().Add(5 * time.Second)
	}
	if deadline.After(time.Now().Add(2 * time.Minute)) {
		return errorBytes(r, failure(pb.ErrorCode_ERROR_CODE_DEADLINE_EXCEEDED, "invalid deadline"))
	}
	ctx, cancel := context.WithDeadline(ctx, deadline)
	defer cancel()
	if q := r.GetCancel(); q != nil {
		if ctx.Err() != nil {
			return errorBytes(r, failure(pb.ErrorCode_ERROR_CODE_DEADLINE_EXCEEDED, "request deadline elapsed"))
		}
		if !requestID.MatchString(q.TargetRequestId) || q.TargetRequestId == r.GetRequestId() || r.MutationRef != nil || r.ProfileContentLease != nil {
			return errorBytes(r, invalid("invalid cancel request"))
		}
		out := response(r)
		out.Response = &pb.ResponseEnvelope_Cancel{Cancel: &pb.CancelResponse{TargetRequestId: q.TargetRequestId, Disposition: h.cancelDisposition(q.TargetRequestId)}}
		return controlv1.EncodeDesktopResponse(out)
	}
	if !h.register(r.GetRequestId()) {
		return errorBytes(r, conflict("request ID is already in flight"))
	}
	defer h.finish(r.GetRequestId())
	h.mu.Lock()
	defer h.mu.Unlock()
	op, payload := operation(r.GetExecute())
	// Keep the original execution order for competing writes and Core calls.
	// The transition snapshot, command receipts and the fenced Stop stay available.
	for h.transition != nil || h.stopPending != nil {
		if op == 214 || op == 216 || op == 219 || op == 213 && h.stopPending == nil {
			break
		}
		done := h.stopPending
		if done == nil {
			done = h.transition.done
		}
		h.mu.Unlock()
		select {
		case <-done:
		case <-ctx.Done():
		}
		h.mu.Lock()
		if ctx.Err() != nil {
			break
		}
	}
	if ctx.Err() != nil {
		return errorBytes(r, failure(pb.ErrorCode_ERROR_CODE_DEADLINE_EXCEEDED, "request deadline elapsed"))
	}
	if h.closed || h.elevation != elevationIdle {
		return errorBytes(r, unavailable("desktop host is closing"))
	}
	if !isCore(op) && (r.ProfileContentLease != nil || requiresRef(op) != (r.MutationRef != nil)) {
		return errorBytes(r, invalid("invalid control attachments"))
	}
	out := response(r)
	switch {
	case r.GetNegotiate() != nil:
		n, err := h.negotiate(r.GetNegotiate())
		if err != nil {
			return errorBytes(r, err)
		}
		out.Response = &pb.ResponseEnvelope_Negotiate{Negotiate: n}
	case payload == nil:
		return errorBytes(r, invalid("missing operation"))
	case !h.enabled(op):
		return errorBytes(r, unsupported())
	case isCore(op):
		e := r.GetExecute()
		if q := e.GetInitializeCore(); q != nil && (q.DataDir != h.engine.options.DataDir || h.engine.in != nil) {
			return errorBytes(r, invalid("Core is bound to the daemon data directory and must be stopped for initialization"))
		}
		if op == 102 && h.engine.in != nil {
			return errorBytes(r, conflict("stop the desktop tunnel before closing Core"))
		}
		if (op == 109 && !proto.Equal(e.GetPrepareTunnelArtifact().HostExecutionCapability, buildCapability())) || (op == 126 && !proto.Equal(e.GetPreviewProfileArtifact().HostExecutionCapability, buildCapability())) {
			return errorBytes(r, invalid("unexpected desktop artifact capability"))
		}
		bytes := core.DesktopExecutor().Execute(ctx, input)
		if len(h.quotas) != 0 {
			switch op {
			case pb.Operation_OPERATION_DELETE_PROFILE, pb.Operation_OPERATION_PUT_PROFILE_CONTENT,
				pb.Operation_OPERATION_GET_PROFILE_LIFECYCLE, pb.Operation_OPERATION_PREVIEW_PROFILE_UPDATE,
				pb.Operation_OPERATION_APPLY_PROFILE_UPDATE, pb.Operation_OPERATION_UPDATE_PROFILE_SUBSCRIPTION:
				var reply pb.ResponseEnvelope
				if proto.Unmarshal(bytes, &reply) == nil && reply.GetExecute() != nil {
					h.quotas.observe(r, reply.GetExecute())
				}
			}
		}
		if (op == pb.Operation_OPERATION_CONFIRM_ENHANCEMENT_GRANT || op == pb.Operation_OPERATION_REVOKE_ENHANCEMENT_GRANT) && h.engine.in != nil {
			var reply pb.ResponseEnvelope
			if proto.Unmarshal(bytes, &reply) == nil && reply.GetExecute() != nil {
				h.engine.network.verification = nil
				h.engine.network.nextAttempt = time.Time{}
				h.engine.refreshPlan(ctx)
				h.signal()
			}
		}
		if op == 166 {
			var reply pb.ResponseEnvelope
			if proto.Unmarshal(bytes, &reply) == nil {
				if committed := reply.GetExecute().GetSetSelectorGroupSelection(); committed != nil {
					if err := h.engine.selectGroup(e.GetSetSelectorGroupSelection(), committed); err != nil {
						return errorBytes(r, unavailable("Core committed the selection but native application failed; query the mutation and retry"))
					}
					h.signal()
				}
			}
		}
		return bytes
	default:
		result, err := h.executeHost(ctx, r, op, payload)
		if err != nil {
			return errorBytes(r, err)
		}
		out.Response = &pb.ResponseEnvelope_Execute{Execute: result}
	}
	out.CompletedUnixMs = proto.Int64(time.Now().UnixMilli())
	return controlv1.EncodeDesktopResponse(out)
}
func (h *Coordinator) executeHost(ctx context.Context, r *pb.RequestEnvelope, op pb.Operation, payload proto.Message) (*pb.ExecuteResponse, error) {
	e := r.GetExecute()
	out := new(pb.ExecuteResponse)
	switch op {
	case 167:
		g, err := h.engine.readSelectors(e.GetReadLiveSelectorGroups())
		if err != nil {
			return nil, err
		}
		out.Result = &pb.ExecuteResponse_ReadLiveSelectorGroups{ReadLiveSelectorGroups: g}
	case 202:
		p, err := h.probe(ctx, e.GetProbePaths())
		if err != nil {
			return nil, err
		}
		out.Result = &pb.ExecuteResponse_ProbePaths{ProbePaths: p}
	case 203:
		out.Result = &pb.ExecuteResponse_LoadUiPreferences{LoadUiPreferences: &pb.LoadUiPreferencesResponse{Preferences: h.state.Prefs}}
	case 204, 205, 212, 213:
		return h.command(ctx, r, op, payload)
	case 206:
		out.Result = &pb.ExecuteResponse_GetNotificationPermissionStatus{GetNotificationPermissionStatus: permission()}
	case 207, 211:
		return h.activityRequest(ctx, e, op)
	case 214:
		out.Result = &pb.ExecuteResponse_GetTunnelStatus{GetTunnelStatus: h.status()}
	case 216:
		ref := e.GetQueryHostCommand().Ref
		if ref == nil {
			return nil, invalid("missing command reference")
		}
		c := h.state.Commands[ref.LogicalId]
		if c == nil {
			return nil, failure(pb.ErrorCode_ERROR_CODE_NOT_FOUND, "unknown desktop command")
		}
		if !proto.Equal(c.Ref, ref) {
			return nil, conflict("command reference mismatch")
		}
		out.Result = &pb.ExecuteResponse_QueryHostCommand{QueryHostCommand: &pb.QueryHostCommandResponse{Command: c}}
	case 218:
		out.Result = &pb.ExecuteResponse_GetHostDiagnostics{GetHostDiagnostics: &pb.HostDiagnosticsResponse{Diagnostics: &pb.HostDiagnosticsSnapshot{
			App:            &pb.HostApplicationDiagnostics{ApplicationId: proto.String("netpilot-desktopd"), VersionName: proto.String(buildVersion())},
			ObservedUnixMs: proto.Int64(time.Now().UnixMilli()),
		}}}
	case 219:
		s := h.status()
		now := time.Now().UnixMilli()
		out.Result = &pb.ExecuteResponse_GetHostSnapshot{GetHostSnapshot: &pb.HostSnapshotResponse{
			Durable: &pb.HostDurableSnapshot{
				HostStateVersion: h.version(), Preferences: h.state.Prefs, TunnelLifecycle: s.Lifecycle,
				NonterminalPublicCommands: h.unsettled(now), DedupeFloorUnixMs: now - (30 * 24 * time.Hour).Milliseconds(), CapturedUnixMs: now,
			},
			Runtime: s.Runtime,
		}}
	case 224:
		q := e.GetFetchProfileSubscription()
		sub, err := h.fetchSubscription(ctx, q)
		if err != nil {
			return nil, err
		}
		out.Result = &pb.ExecuteResponse_FetchProfileSubscription{FetchProfileSubscription: sub}
	case 227:
		intent, err := h.targetIntent(e.GetTargetOperationIntent())
		if err != nil {
			return nil, err
		}
		out.Result = &pb.ExecuteResponse_TargetOperationIntent{TargetOperationIntent: intent}
	case 226:
		v, err := h.engine.verify(ctx, e.GetVerifyRuntimeTarget())
		if err != nil {
			return nil, err
		}
		out.Result = &pb.ExecuteResponse_VerifyRuntimeTarget{VerifyRuntimeTarget: v}
	default:
		return nil, unsupported()
	}
	return out, nil
}
