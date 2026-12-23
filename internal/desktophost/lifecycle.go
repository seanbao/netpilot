//go:build (linux && !android) || windows

package desktophost

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"slices"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"
	pb "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/controlv1"
	"google.golang.org/protobuf/proto"
)

var languageTag = regexp.MustCompile(`^[A-Za-z]{2,8}(-[A-Za-z0-9]{1,8}){0,7}$`)
var profileDigest = regexp.MustCompile(`^[0-9a-f]{64}$`)

// Only host command receipts, preferences and session state are persisted
// here. All profile, selection and routing data are read from Core SQLite.
type hostState struct {
	Lineage                       string
	Generation, SessionGeneration uint64
	Cursor                        *pb.TunnelSessionCursor
	SessionActive                 bool
	ElevationHandoff              *elevationSession `json:",omitempty"`
	Prefs                         *pb.UiPreferences
	Commands                      map[string]*pb.HostCommandReceipt
}

func (h *Coordinator) openState() error {
	data, err := readPrivateFile(h.statePath, 16<<20)
	switch {
	case errors.Is(err, os.ErrNotExist):
		h.state = hostState{Lineage: "h1:" + randomHex(16), Prefs: &pb.UiPreferences{SmartRouting: proto.Bool(true), LanguageTag: "system", Generation: 1, ExperienceMode: pb.ExperienceMode_EXPERIENCE_MODE_SIMPLE}, Commands: map[string]*pb.HostCommandReceipt{}}
	case err != nil:
		return err
	default:
		if err := json.Unmarshal(data, &h.state); err != nil {
			return err
		}
		if h.state.Commands == nil || h.state.Prefs == nil || h.state.Lineage == "" {
			return errors.New("invalid desktop host state")
		}
	}
	if !h.engine.options.ResumeSession {
		h.state.ElevationHandoff = nil
	}
	h.state.Generation++
	// Ingress belongs to one process. Close its exact durable session if the
	// previous process exited before recording a Stop.
	if h.state.SessionActive {
		h.advanceCursor()
		h.state.SessionActive = false
	}
	now := time.Now().UnixMilli()
	h.prune(now)
	for id, c := range h.state.Commands {
		if c.State == pb.MutationState_MUTATION_STATE_RUNNING ||
			c.State == pb.MutationState_MUTATION_STATE_UNKNOWN && (c.Phase != pb.HostCommandPhase_HOST_COMMAND_PHASE_DISPATCHED || c.TerminalUnixMs != 0 || c.TerminalError != nil || c.Replayed) {
			h.state.Commands[id] = h.unknownCommand(c, now)
		}
	}
	return h.save()
}

func (h *Coordinator) unknownCommand(c *pb.HostCommandReceipt, now int64) *pb.HostCommandReceipt {
	return &pb.HostCommandReceipt{
		Ref: c.Ref, TunnelSession: c.TunnelSession,
		State: pb.MutationState_MUTATION_STATE_UNKNOWN, Phase: pb.HostCommandPhase_HOST_COMMAND_PHASE_DISPATCHED,
		UpdatedUnixMs:    min(c.Ref.ExpiresUnixMs, max(now, c.Ref.CreatedUnixMs, c.UpdatedUnixMs, c.TunnelSession.GetUpdatedUnixMs())),
		HostStateVersion: h.version(),
	}
}
func (h *Coordinator) save() error {
	data, err := json.Marshal(h.state)
	if err != nil {
		return err
	}
	return atomicPrivateWrite(h.statePath, data)
}
func (h *Coordinator) prune(now int64) {
	for k, c := range h.state.Commands {
		if c.GetRef().GetExpiresUnixMs() <= now {
			delete(h.state.Commands, k)
		}
	}
}
func (h *Coordinator) version() *pb.HostStateVersion {
	return &pb.HostStateVersion{Lineage: h.state.Lineage, Generation: h.state.Generation}
}
func (h *Coordinator) unsettled(now int64) []*pb.HostCommandReceipt {
	var commands []*pb.HostCommandReceipt
	for _, command := range h.state.Commands {
		if command.Ref.ExpiresUnixMs <= now {
			continue
		}
		switch command.State {
		case pb.MutationState_MUTATION_STATE_RESERVED, pb.MutationState_MUTATION_STATE_RUNNING, pb.MutationState_MUTATION_STATE_UNKNOWN:
			item := proto.CloneOf(command)
			item.HostStateVersion = h.version()
			commands = append(commands, item)
		}
	}
	slices.SortFunc(commands, func(a, b *pb.HostCommandReceipt) int {
		return cmp.Or(cmp.Compare(b.Ref.CreatedUnixMs, a.Ref.CreatedUnixMs), cmp.Compare(a.Ref.LogicalId, b.Ref.LogicalId))
	})
	return commands
}
func (h *Coordinator) advanceCursor() {
	h.state.Cursor = h.nextCursor()
	h.state.SessionGeneration = h.state.Cursor.Ref.Generation
}

func (h *Coordinator) nextCursor() *pb.TunnelSessionCursor {
	updated := max(time.Now().UnixMilli(), h.state.Cursor.GetUpdatedUnixMs()+1)
	return &pb.TunnelSessionCursor{Ref: &pb.TunnelSessionRef{OpaqueId: randomHex(32), Generation: h.state.SessionGeneration + 1}, Revision: 1, UpdatedUnixMs: updated}
}

func (h *Coordinator) expectation() *pb.TunnelSessionExpectation {
	if h.state.Cursor == nil {
		return &pb.TunnelSessionExpectation{Current: &pb.TunnelSessionExpectation_Absent{Absent: true}}
	}
	return &pb.TunnelSessionExpectation{Current: &pb.TunnelSessionExpectation_Session{Session: h.state.Cursor}}
}
func (h *Coordinator) status() *pb.TunnelStatusResponse {
	if t := h.transition; t != nil && t.snapshot != nil {
		return proto.CloneOf(t.snapshot)
	}
	now := time.Now()
	e := &h.engine
	running := e.in != nil
	l := &pb.TunnelLifecycleSnapshot{State: pb.TunnelLifecycleState_TUNNEL_LIFECYCLE_STATE_STOPPED, Session: h.expectation(), HostStateVersion: h.version(), ArtifactApply: &pb.TunnelArtifactApplySnapshot{State: pb.TunnelArtifactApplyState_TUNNEL_ARTIFACT_APPLY_STATE_NOT_REQUIRED, RecoveryRequired: proto.Bool(false)}}
	rt := &pb.TunnelRuntimeSnapshot{HostRuntimeActive: proto.Bool(running), IngressActive: proto.Bool(running), NativeOwnerConfirmed: proto.Bool(running), ControlEndpointActive: proto.Bool(false), ObservedUnixMs: proto.Int64(now.UnixMilli()), Transition: &pb.TunnelTransitionSnapshot{Phase: pb.TunnelTransitionPhase_TUNNEL_TRANSITION_PHASE_IDLE}}
	if running {
		l.State = pb.TunnelLifecycleState_TUNNEL_LIFECYCLE_STATE_RUNNING
		l.ProfileId = proto.String(e.profile)
		l.ArtifactApply = &pb.TunnelArtifactApplySnapshot{State: pb.TunnelArtifactApplyState_TUNNEL_ARTIFACT_APPLY_STATE_APPLIED, AppliedArtifact: e.applied, DesiredArtifact: e.applied, TargetCoreStateVersion: e.applied.SourceStateVersion, AppliedCoreStateVersion: e.applied.SourceStateVersion, RecoveryRequired: proto.Bool(false)}
		rt.ActiveSinceUnixMs = proto.Int64(e.started.UnixMilli())
		rt.ActiveElapsedMs = proto.Uint64(uint64(time.Since(e.started).Milliseconds()))
		rt.Monitor = h.monitorStatus()
	}
	return &pb.TunnelStatusResponse{Lifecycle: l, Runtime: rt}
}

type desktopTransition struct {
	snapshot *pb.TunnelStatusResponse
	cancel   context.CancelFunc
	done     chan struct{}
}

// Caller holds mu from command reservation through admitting the private load.
func (h *Coordinator) beginLoad(ctx context.Context, id, profile string, cursor *pb.TunnelSessionCursor) (context.Context, func()) {
	ctx, cancel := context.WithCancel(ctx)
	snapshot := proto.CloneOf(h.status())
	if h.engine.in == nil {
		snapshot.Lifecycle.State = pb.TunnelLifecycleState_TUNNEL_LIFECYCLE_STATE_STARTING
		snapshot.Lifecycle.ProfileId = proto.String(profile)
	}
	snapshot.Lifecycle.Session = &pb.TunnelSessionExpectation{Current: &pb.TunnelSessionExpectation_Session{Session: cursor}}
	snapshot.Lifecycle.ArtifactApply.State = pb.TunnelArtifactApplyState_TUNNEL_ARTIFACT_APPLY_STATE_PENDING
	snapshot.Runtime.Transition = &pb.TunnelTransitionSnapshot{Phase: pb.TunnelTransitionPhase_TUNNEL_TRANSITION_PHASE_STARTING_RUNTIME, StartedUnixMs: proto.Int64(time.Now().UnixMilli())}
	t := &desktopTransition{snapshot: snapshot, cancel: cancel, done: make(chan struct{})}
	h.transition = t
	h.requestMu.Lock()
	h.cancelRequest, h.cancelLoad = id, cancel
	h.requestMu.Unlock()
	h.workers.Add(1)
	h.signal()
	return ctx, func() {
		h.endLoadCancellation()
		cancel()
		h.transition = nil
		close(t.done)
		h.workers.Done()
	}
}

func (h *Coordinator) endLoadCancellation() {
	h.requestMu.Lock()
	h.cancelRequest, h.cancelLoad = "", nil
	h.requestMu.Unlock()
}

func (h *Coordinator) command(ctx context.Context, r *pb.RequestEnvelope, op pb.Operation, payload proto.Message) (*pb.ExecuteResponse, error) {
	ref := r.MutationRef
	start, end, err := appservice.MutationWindow(ref.GetLogicalId())
	now := time.Now().UnixMilli()
	b, encodeErr := controlv1.CanonicalMutationPayload(payload)
	if err != nil || encodeErr != nil || ref.GetOperation() != op || ref.CreatedUnixMs != start || ref.ExpiresUnixMs != end || start > now+120000 || end <= now || ref.PayloadFingerprint != digest(b) {
		return nil, invalid("invalid desktop command reference or fingerprint")
	}
	h.prune(now)
	if prior := h.state.Commands[ref.LogicalId]; prior != nil {
		if !proto.Equal(prior.Ref, ref) {
			return nil, conflict("command identity was already used")
		}
		if prior.TerminalError != nil {
			return nil, wireFailure{prior.TerminalError}
		}
		if prior.State != pb.MutationState_MUTATION_STATE_COMMITTED {
			return nil, unavailable("command outcome uncertain")
		}
		c := proto.CloneOf(prior)
		c.Replayed = true
		return h.commandResponse(op, c), nil
	}
	e := r.GetExecute()
	var version *pb.HostStateVersion
	switch op {
	case 212:
		q := e.GetStartTunnel()
		version = q.ExpectedHostStateVersion
		if h.engine.in != nil || !proto.Equal(q.ExpectedTunnel, h.expectation()) {
			return nil, conflict("start tunnel expectation changed")
		}
		if q.ProfileId == "" {
			return nil, invalid("start requires a profile")
		}
	case 213:
		q := e.GetStopTunnel()
		version = q.ExpectedHostStateVersion
		if q.Reason < pb.TunnelStopReason_TUNNEL_STOP_REASON_USER || q.Reason > pb.TunnelStopReason_TUNNEL_STOP_REASON_RECOVERY {
			return nil, invalid("invalid stop reason")
		}
		expected := h.state.Cursor
		if t := h.transition; t != nil {
			expected = t.snapshot.Lifecycle.Session.GetSession()
		}
		if expected == nil || !proto.Equal(q.ExpectedTunnel, expected) {
			return nil, conflict("stop tunnel expectation changed")
		}
	case 204:
		q := e.GetUpdateUiPreferences()
		version = q.ExpectedHostStateVersion
		if q.ExpectedGeneration != h.state.Prefs.Generation {
			return nil, conflict("UI preferences changed")
		}
		if q.ExperienceMode != pb.ExperienceMode_EXPERIENCE_MODE_UNSPECIFIED || q.QuickSettingsHintAcknowledged != nil ||
			q.LanguageTag == nil || len(q.GetLanguageTag()) > 63 || !languageTag.MatchString(q.GetLanguageTag()) ||
			(q.GetProfileIntroductionSha256() != "" && !profileDigest.MatchString(q.GetProfileIntroductionSha256())) {
			return nil, invalid("invalid desktop UI preferences")
		}
	case 205:
		q := e.GetApplyTunnelPreferences()
		version = q.ExpectedHostStateVersion
		if q.SmartRouting == nil {
			return nil, invalid("missing smart routing preference")
		}
		if q.ExpectedPreferencesGeneration != h.state.Prefs.Generation || !proto.Equal(q.ExpectedTunnel, h.expectation()) {
			return nil, conflict("preferences or tunnel changed")
		}
	}
	if !proto.Equal(version, h.version()) {
		return nil, conflict("host state version changed")
	}
	if len(h.state.Commands) >= 1024 {
		return nil, unavailable("desktop command journal is full")
	}
	c := &pb.HostCommandReceipt{Ref: ref, State: pb.MutationState_MUTATION_STATE_RUNNING, Phase: pb.HostCommandPhase_HOST_COMMAND_PHASE_PREPARING, UpdatedUnixMs: now, HostStateVersion: h.version()}
	if op != pb.Operation_OPERATION_UPDATE_UI_PREFERENCES {
		c.TunnelSession = h.state.Cursor
	}
	switch op {
	case pb.Operation_OPERATION_START_TUNNEL:
		c.TunnelSession = h.nextCursor()
	case pb.Operation_OPERATION_APPLY_TUNNEL_PREFERENCES:
		if h.engine.in != nil {
			// A Stop targeting the old running revision cannot cancel a reload
			// that its caller has never observed. Commit this cursor on success.
			c.TunnelSession = proto.CloneOf(h.state.Cursor)
			c.TunnelSession.Revision++
			c.TunnelSession.UpdatedUnixMs = max(now, c.TunnelSession.UpdatedUnixMs+1)
		}
	case pb.Operation_OPERATION_STOP_TUNNEL:
		c.TunnelSession = e.GetStopTunnel().ExpectedTunnel
	}
	h.state.Commands[ref.LogicalId] = c
	if err = h.save(); err != nil {
		delete(h.state.Commands, ref.LogicalId)
		return nil, failure(pb.ErrorCode_ERROR_CODE_PERSISTENCE_FAILED, "could not reserve desktop command")
	}
	switch op {
	case 212:
		q := e.GetStartTunnel()
		gen := c.TunnelSession.Ref.Generation
		ctx, finish := h.beginLoad(ctx, r.GetRequestId(), q.ProfileId, c.TunnelSession)
		defer finish()
		smart := q.SmartRouting
		if smart == nil {
			smart = h.state.Prefs.SmartRouting
		}
		err = h.load(ctx, q.ProfileId, smart, q.ExpectedRoutingPolicySha256, fmt.Sprintf("rm1:%s:%d", randomHex(16), gen))
		h.transition.snapshot = nil
		if err == nil {
			h.state.Cursor, h.state.SessionGeneration = c.TunnelSession, gen
		}
	case 213:
		if t := h.transition; t != nil {
			// This Stop already reserved the observed cursor and host version.
			// Settle its predecessor first, even if the request loses its client.
			t.cancel()
			h.stopPending = make(chan struct{})
			h.workers.Add(1)
			defer func() { close(h.stopPending); h.stopPending = nil; h.workers.Done() }()
			h.mu.Unlock()
			<-t.done
			h.mu.Lock()
		}
		err = h.stop(ctx)
	case 204:
		q := e.GetUpdateUiPreferences()
		h.state.Prefs.LanguageTag = q.GetLanguageTag()
		if q.StartupSelfTestDisabled != nil {
			h.state.Prefs.StartupSelfTestDisabled = proto.Bool(q.GetStartupSelfTestDisabled())
			if q.GetStartupSelfTestDisabled() && h.engine.probeStartup && h.engine.probeCancel != nil {
				h.engine.probeCancel()
			}
		}
		if q.ProfileIntroductionSha256 != nil {
			h.state.Prefs.ProfileIntroductionSha256 = q.ProfileIntroductionSha256
		}
		h.state.Prefs.Generation++
	case 205:
		q := e.GetApplyTunnelPreferences()
		if h.engine.in != nil {
			ctx, finish := h.beginLoad(ctx, r.GetRequestId(), h.engine.profile, c.TunnelSession)
			defer finish()
			err = h.load(ctx, h.engine.profile, q.SmartRouting, "", fmt.Sprintf("rm1:%s:%d", randomHex(16), h.state.Cursor.Ref.Generation))
			h.transition.snapshot = nil
			if err == nil {
				h.state.Cursor = c.TunnelSession
			}
		}
		if err == nil {
			h.state.Prefs.SmartRouting = proto.Bool(q.GetSmartRouting())
			h.state.Prefs.Generation++
		}
	}
	if h.engine.in == nil && h.state.SessionActive {
		h.advanceCursor()
	}
	h.state.SessionActive = h.engine.in != nil
	h.state.Generation++
	c.HostStateVersion = h.version()
	c.Phase = pb.HostCommandPhase_HOST_COMMAND_PHASE_SETTLED
	c.UpdatedUnixMs = time.Now().UnixMilli()
	c.TerminalUnixMs = c.UpdatedUnixMs
	c.State = pb.MutationState_MUTATION_STATE_COMMITTED
	if err != nil {
		c.State = pb.MutationState_MUTATION_STATE_REJECTED_TERMINAL
		c.TerminalError = &pb.StructuredError{Code: pb.ErrorCode_ERROR_CODE_FAILED_PRECONDITION, Origin: pb.ErrorOrigin_ERROR_ORIGIN_PLATFORM_HOST, Message: "desktop tunnel command failed"}
		if errors.Is(err, context.Canceled) {
			c.TerminalError.Code = pb.ErrorCode_ERROR_CODE_CANCELLED
			c.TerminalError.Message = "desktop tunnel command cancelled"
		}
		var w wireFailure
		if errors.As(err, &w) {
			c.TerminalError = w.detail
		}
	}
	h.signal()
	if err := h.saveSettlement(c); err != nil {
		return nil, err
	}
	if c.TerminalError != nil {
		return nil, wireFailure{c.TerminalError}
	}
	return h.commandResponse(op, c), nil
}

func (h *Coordinator) saveSettlement(c *pb.HostCommandReceipt) error {
	if err := h.save(); err != nil {
		_ = h.stop(context.Background())
		if h.state.SessionActive {
			h.advanceCursor()
			h.state.SessionActive = false
		}
		h.state.Commands[c.Ref.LogicalId] = h.unknownCommand(c, time.Now().UnixMilli())
		return failure(pb.ErrorCode_ERROR_CODE_PERSISTENCE_FAILED, "desktop command settlement failed; query the original command")
	}
	return nil
}
func (h *Coordinator) commandResponse(op pb.Operation, c *pb.HostCommandReceipt) *pb.ExecuteResponse {
	out := new(pb.ExecuteResponse)
	switch op {
	case 212:
		out.Result = &pb.ExecuteResponse_StartTunnel{StartTunnel: &pb.StartTunnelResponse{Command: c, Tunnel: h.status()}}
	case 213:
		out.Result = &pb.ExecuteResponse_StopTunnel{StopTunnel: &pb.StopTunnelResponse{Command: c, Tunnel: h.status()}}
	case 204:
		out.Result = &pb.ExecuteResponse_UpdateUiPreferences{UpdateUiPreferences: &pb.UpdateUiPreferencesResponse{Preferences: h.state.Prefs, Command: c}}
	case 205:
		out.Result = &pb.ExecuteResponse_ApplyTunnelPreferences{ApplyTunnelPreferences: &pb.ApplyTunnelPreferencesResponse{Command: c, Tunnel: h.status(), Preferences: h.state.Prefs}}
	}
	return out
}
