package mihomo

import (
	"bufio"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"testing"
	"time"

	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/appservice"
	contractv1 "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/controlv1"
	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
	"github.com/seanbao/netpilot/internal/runtimecatalog"
	"google.golang.org/protobuf/proto"
)

// One actual imported Core/native source owns the comparison, original dial,
// journal mutations, installed record, successful new HTTP connection and
// revocation. The test proxy maps the public literal to local TLS. The ingress
// is a pipe into the real native TCP handler, not an Android TUN or public CDN.
func TestPersistentRepairBinaryCoreNativeHTTPAndRevocation(t *testing.T) {
	currentPersistentRepairBinaryPipeline(t, false)
}

func TestPersistentRepairToggleBinaryCoreNativeHTTPAndRevocation(t *testing.T) {
	currentPersistentRepairBinaryPipeline(t, true)
}

// The exact older PathRef pipeline is archived in ignored evidence. Its helper
// below remains historical source; the retained named gates now exercise actual
// current scoped consent, opaque installation and future business sockets.

func testPersistentRepairControlPipeline(t *testing.T, svc *appservice.Service, snapshot routing.RoutePlanSnapshot, request targetVerificationBegin, comparison routing.FixedAddressComparison, roots *x509.CertPool, assertRequest func(string), toggle ...bool) {
	t.Helper()
	ctx := context.Background()
	reader := runtimecatalog.NewTemporaryTargetReader(runtimecatalog.TemporaryTargetNativePort{
		Read: RuntimeTemporaryTargetRouteAuthorityJSON, Validate: ValidateRuntimeTemporaryTargetRouteAuthorityJSON,
		ReadComparison: ReadRuntimeTargetComparisonJSON, ReadPersistentRepairSource: ReadRuntimePersistentRepairSourceJSON,
		ReadPersistentExecution: RuntimePersistentRepairExecutionJSON, ValidatePersistentExecution: ValidateRuntimePersistentRepairExecutionJSON,
	})
	executor := controlv1.NewExecutor(svc)
	executor.TemporaryTargetReader = reader
	toggleRun := len(toggle) == 1 && toggle[0]
	fixtureDirectory := os.Getenv("NETPILOT_PERSISTENT_REPAIR_FIXTURE_DIR")
	if toggleRun {
		fixtureDirectory = os.Getenv("NETPILOT_PERSISTENT_REPAIR_TOGGLE_FIXTURE_DIR")
	}
	index := 0
	call := func(operation *contractv1.ExecuteRequest, ref *contractv1.MutationRef) *contractv1.ExecuteResponse {
		t.Helper()
		index++
		version, fingerprint, id, deadline := contractv1.ProtocolVersion, contractv1.SchemaFingerprint, fmt.Sprintf("persistent-pipeline-%02d", index), time.Now().Add(time.Minute).UnixMilli()
		envelope := &contractv1.RequestEnvelope{ProtocolVersion: &version, SchemaFingerprint: &fingerprint, RequestId: &id, DeadlineUnixMs: &deadline, MutationRef: ref,
			Request: &contractv1.RequestEnvelope_Execute{Execute: operation}}
		wire, err := proto.Marshal(envelope)
		if err != nil {
			t.Fatal(err)
		}
		responseWire := executor.Execute(ctx, wire)
		var response contractv1.ResponseEnvelope
		if err := proto.Unmarshal(responseWire, &response); err != nil {
			t.Fatal(err)
		}
		if response.GetError() != nil {
			t.Fatalf("binary operation %d: %v", index, response.GetError())
		}
		if directory := fixtureDirectory; directory != "" {
			if err := os.MkdirAll(directory, 0o755); err != nil {
				t.Fatal(err)
			}
			for suffix, data := range map[string][]byte{"request": wire, "response": responseWire} {
				if err := os.WriteFile(filepath.Join(directory, fmt.Sprintf("%02d.%s.pb", index, suffix)), data, 0o644); err != nil {
					t.Fatal(err)
				}
			}
		}
		return response.GetExecute()
	}
	mutation := func(operation contractv1.Operation, command proto.Message, nonce int) *contractv1.MutationRef {
		t.Helper()
		payload, err := controlv1.CanonicalMutationPayload(command)
		if err != nil {
			t.Fatal(err)
		}
		created, expires := time.Now().Add(-time.Minute).UnixMilli(), time.Now().Add(24*time.Hour).UnixMilli()
		return &contractv1.MutationRef{LogicalId: fmt.Sprintf("m1:%d:%d:%032x", created, expires, nonce), Operation: operation, PayloadFingerprint: fmt.Sprintf("sha256:%x", sha256.Sum256(payload)), CreatedUnixMs: created, ExpiresUnixMs: expires}
	}
	read := func() *contractv1.ReadRuntimePersistentRepairsResponse {
		return call(&contractv1.ExecuteRequest{Operation: &contractv1.ExecuteRequest_ReadRuntimePersistentRepairs{ReadRuntimePersistentRepairs: &contractv1.ReadRuntimePersistentRepairsRequest{ProfileId: request.ProfileID}}}, nil).GetReadRuntimePersistentRepairs()
	}
	empty := read()
	if !empty.Complete || len(empty.Records) != 0 || empty.CollectionRevision == "" {
		t.Fatal("invalid empty collection", empty)
	}

	// A real original adapter returns CONNECT but fails TLS. No dial fallback
	// or HTTP replay is permitted after application handshake bytes were sent.
	dial := persistentPipelineDialer(t, roots, request)
	original := dial(false)
	assertRequest("AUTO")
	if original.RouteSelectionKind != "" || original.OriginalAdapter != "AUTO" || original.CandidateAdapter != "AUTO" || original.DialOutcome != "returned_connection" {
		t.Fatalf("original connection did not retain dial-only truth: %+v", original)
	}
	network := &model.RuntimeNetworkContextObservation{AndroidNetworkGeneration: snapshot.AndroidNetworkGeneration, Revision: snapshot.NetworkGeneration, Transport: "wifi", IPv4Available: true, DNSEpoch: snapshot.DNSEpoch, RouteEpoch: 2}
	report := func(event appservice.RuntimeTargetEvent) appservice.RuntimeTargetReportResult {
		t.Helper()
		result, err := svc.ReportRuntimeTargetEvidence(ctx, appservice.RuntimeTargetReportRequest{ExpectedOwnerEpoch: request.Ticket.Source.OwnerEpoch, ProfileID: request.ProfileID, ArtifactSHA256: request.Ticket.Source.ArtifactSHA256, NetworkContext: network, NowUnixMS: time.Now().UnixMilli(), Events: []appservice.RuntimeTargetEvent{event}})
		if err != nil || result.AcceptedCount != 1 {
			t.Fatalf("actual native event rejected: %+v %v event=%+v", result, err, event)
		}
		return result
	}
	reported := report(original)
	accepted := reported.Receipts[0]
	if accepted.Target == nil {
		t.Fatal("original observation omitted actual target")
	}
	target := accepted.Target
	contextRequest := appservice.RuntimeTemporaryTargetRouteContextRequest{ProfileID: request.ProfileID, ExpectedConfigurationRevision: empty.ConfigurationRevision, Observation: appservice.RuntimeTemporaryTargetRouteObservationRef{ScopeIdentitySHA256: reported.ScopeIdentitySHA256, ScopeEpoch: reported.ScopeEpoch, Target: *target, TargetEpoch: accepted.AcceptedTargetEpoch, AttemptID: original.AttemptID, Stage: original.Stage}}
	if _, err := svc.ResolveRuntimeTemporaryTargetRouteContext(ctx, contextRequest, reader); err != nil {
		t.Fatalf("actual original observation/context join: %v report=%+v event=%+v", err, reported, original)
	}
	if _, err := svc.PreviewRuntimePersistentRepair(ctx, appservice.RuntimePersistentRepairPreviewRequest{Context: contextRequest, ExpectedCollectionRevision: empty.CollectionRevision, ComparisonIdentitySHA256: comparison.IdentitySHA256, SelectedPath: model.PathRef{Type: "proxy_group", Name: "ALT"}}, reader); !errors.Is(err, appservice.ErrRuntimeTemporaryTargetRouteObservation) {
		t.Fatalf("comparison older than the observed connection must not authorize repair: %v", err)
	}
	// The UI diagnoses an already observed connection. The earlier comparison
	// in the shared source fixture predates this business request and correctly
	// cannot authorize its repair. Run a new job after the admitted observation.
	request.Ticket.VerificationID = "verify:persistent-after-observation"
	request.DeadlineUnixMS = time.Now().Add(3 * time.Second).UnixMilli()
	if begun := beginManualVerification(t, request); begun.Disposition != "running" {
		t.Fatal("fresh comparison not admitted", begun)
	}
	completed := awaitManualVerification(t, request.Ticket, func(r targetVerificationReceipt) bool { return r.Disposition != "running" })
	if completed.Disposition != "completed" || completed.ComparisonIdentitySHA256 == comparison.IdentitySHA256 {
		t.Fatal("new observed request reused old comparison", completed)
	}
	assertRequest("AUTO")
	assertRequest("ALT")
	authority, err := reader.ReadRuntimeTemporaryTargetRouteAuthority(ctx)
	if err != nil {
		t.Fatal(err)
	}
	comparison, err = reader.(appservice.RuntimeTargetComparisonReader).ReadRuntimeTargetComparison(ctx, authority, completed.ComparisonIdentitySHA256)
	if err != nil {
		t.Fatal(err)
	}
	preview := call(&contractv1.ExecuteRequest{Operation: &contractv1.ExecuteRequest_PreviewRuntimePersistentRepair{PreviewRuntimePersistentRepair: &contractv1.PreviewRuntimePersistentRepairRequest{
		ProfileId: request.ProfileID, ExpectedConfigurationRevision: empty.ConfigurationRevision, ExpectedCollectionRevision: empty.CollectionRevision,
		ComparisonIdentitySha256: comparison.IdentitySHA256, SelectedPath: &contractv1.PathRef{Type: contractv1.PathType_PATH_TYPE_PROXY_GROUP, Name: "ALT"},
		Observation: &contractv1.RuntimeTemporaryTargetObservationRef{ScopeIdentitySha256: reported.ScopeIdentitySHA256, ScopeEpoch: reported.ScopeEpoch,
			Target: &contractv1.RuntimeTargetIdentity{Kind: string(target.Kind), Value: target.Value, Port: uint32(target.Port), Protocol: string(target.Protocol), Family: string(target.Family)}, TargetEpoch: accepted.AcceptedTargetEpoch, AttemptId: original.AttemptID, Stage: original.Stage},
	}}}, nil).GetPreviewRuntimePersistentRepair()
	if preview.PreviewId == "" || preview.Reviewed.ComparisonIdentity != comparison.IdentitySHA256 || preview.Reviewed.VerifiedLayer != "http" || preview.Reviewed.BusinessCompletion != "unconfirmed" {
		t.Fatal("preview lost native comparison or invented business completion", preview)
	}
	command := &contractv1.ApplyRuntimePersistentRepairRequest{ProfileId: request.ProfileID, PreviewId: preview.PreviewId, PreviewSha256: preview.PreviewSha256, ExpectedCollectionRevision: preview.CollectionRevision, AcknowledgeExpandedScope: proto.Bool(false), AcknowledgePriority: proto.Bool(false)}
	ref := mutation(contractv1.Operation_OPERATION_APPLY_RUNTIME_PERSISTENT_REPAIR, command, 20501)
	op := &contractv1.ExecuteRequest{Operation: &contractv1.ExecuteRequest_ApplyRuntimePersistentRepair{ApplyRuntimePersistentRepair: command}}
	applied := call(op, ref).GetApplyRuntimePersistentRepair()
	if applied.GetMutation().GetState() != contractv1.MutationState_MUTATION_STATE_COMMITTED || applied.Result == nil {
		t.Fatal(applied)
	}
	if replay := call(op, ref).GetApplyRuntimePersistentRepair(); !proto.Equal(applied, replay) {
		t.Fatal("duplicate apply changed journal result")
	}
	query := call(&contractv1.ExecuteRequest{Operation: &contractv1.ExecuteRequest_QueryMutation{QueryMutation: &contractv1.QueryMutationRequest{Ref: ref}}}, nil).GetQueryMutation()
	if query.GetCommittedProfileId() != request.ProfileID || !proto.Equal(query.PersistentRepair, applied.Result) {
		t.Fatal("query lost exact persistent result", query)
	}
	if pending := read(); len(pending.Records) != 1 || pending.Records[0].ExecutionStatus.State == "confirmed_active" {
		t.Fatal("save falsely claimed installation", pending)
	}
	build := func() routing.RoutePlanSnapshot {
		t.Helper()
		config, err := svc.RuntimeConfig(ctx, model.ListRuntimeConfigRequest{ProfileID: request.ProfileID})
		if err != nil {
			t.Fatal(err)
		}
		executor.RuntimeCatalogReader = runtimecatalog.NewReader(runtimecatalog.NativePort{Owner: RouteAuthorityOwnerJSON, Begin: BeginRouteAuthorityCatalogReadJSON, Page: ReadRouteAuthorityCatalogPageJSON, Validate: ValidateRouteAuthorityCatalogReadJSON, PersistentRepairBinding: ReadRuntimePersistentRepairBinding, PersistentRepairInspection: ReadRuntimePersistentRepairInspectionJSON})
		built := call(&contractv1.ExecuteRequest{Operation: &contractv1.ExecuteRequest_BuildRoutePlanSnapshot{BuildRoutePlanSnapshot: &contractv1.BuildRoutePlanSnapshotRequest{ArtifactSha256: request.Ticket.Source.ArtifactSHA256, Context: &contractv1.RuntimePathPlanningContext{ProfileId: request.ProfileID, ExpectedStateVersion: &contractv1.StateVersion{Lineage: config.StateVersion.Lineage, Generation: config.StateVersion.Generation}, NetworkContext: &contractv1.RuntimeNetworkContextSnapshot{AndroidNetworkGeneration: network.AndroidNetworkGeneration, Revision: network.Revision, Transport: contractv1.RuntimeNetworkTransport_RUNTIME_NETWORK_TRANSPORT_WIFI, Ipv4Available: true, DnsEpoch: network.DNSEpoch, RouteEpoch: network.RouteEpoch}}}}}, nil).GetBuildRoutePlanSnapshot()
		value, err := routing.ParseCanonicalRoutePlanSnapshot(built.CanonicalSnapshotJson)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := InstallRoutePlanSnapshotForOwnerJSON(string(built.CanonicalSnapshotJson), request.Ticket.Source.OwnerEpoch); err != nil {
			t.Fatal(err)
		}
		return value
	}
	installed := build()
	active := read()
	if len(active.Records) != 1 || active.Records[0].ExecutionStatus.State != "confirmed_active" || active.Records[0].ExecutionStatus.SnapshotSha256 != installed.ContentSHA256 {
		t.Fatal("exact native installation missing", active)
	}
	used := dial(true)
	assertRequest("ALT")
	if used.RouteSelectionKind != "persistent" || used.PersistentRecordID != applied.Result.RecordId || used.PersistentRecordRevision != applied.Result.RecordRevision || used.PersistentExecutionIdentitySHA256 != active.Records[0].ExecutionStatus.ExecutionSha256 || used.PersistentRoutesEpoch != active.Records[0].ExecutionStatus.CollectionEpoch {
		t.Fatalf("actual successful HTTP used a different repair: %+v", used)
	}
	report(used)
	withUse := read()
	if len(withUse.Records[0].RecentUses) != 1 || withUse.Records[0].RecentUses[0].AttemptId != used.AttemptID {
		t.Fatal("real connection use not attributed", withUse)
	}
	if toggleRun {
		for i, enabled := range []bool{false, true} {
			current := withUse.Records[0]
			c := &contractv1.SetRuntimePersistentRepairEnabledRequest{ProfileId: request.ProfileID, RecordId: current.RecordId,
				ExpectedRecordRevision: current.RecordRevision, ExpectedRecordSha256: current.RecordSha256,
				ExpectedCollectionRevision: withUse.CollectionRevision, ExpectedConfigurationRevision: withUse.ConfigurationRevision, Enabled: proto.Bool(enabled)}
			ref := mutation(contractv1.Operation_OPERATION_SET_RUNTIME_PERSISTENT_REPAIR_ENABLED, c, 20510+i)
			op := &contractv1.ExecuteRequest{Operation: &contractv1.ExecuteRequest_SetRuntimePersistentRepairEnabled{SetRuntimePersistentRepairEnabled: c}}
			result := call(op, ref).GetSetRuntimePersistentRepairEnabled()
			state := contractv1.RuntimePersistentRepairState_RUNTIME_PERSISTENT_REPAIR_STATE_DISABLED
			if enabled {
				state = contractv1.RuntimePersistentRepairState_RUNTIME_PERSISTENT_REPAIR_STATE_ENABLED
			}
			if result.GetResult().GetState() != state || result.Result.RecordRevision <= current.RecordRevision || result.Result.RecordSha256 != applied.Result.RecordSha256 {
				t.Fatal("toggle changed immutable record", result)
			}
			if replay := call(op, ref).GetSetRuntimePersistentRepairEnabled(); !proto.Equal(result, replay) {
				t.Fatal("toggle replay changed receipt")
			}
			if query := call(&contractv1.ExecuteRequest{Operation: &contractv1.ExecuteRequest_QueryMutation{QueryMutation: &contractv1.QueryMutationRequest{Ref: ref}}}, nil).GetQueryMutation(); !proto.Equal(query.PersistentRepair, result.Result) {
				t.Fatal("toggle query lost result")
			}
			if pending := read(); pending.Records[0].ExecutionStatus.State != "pending_install" {
				t.Fatal("toggle claimed installation before publication", pending)
			}
			build()
			withUse = read()
			expected := "confirmed_inactive"
			if enabled {
				expected = "confirmed_active"
			}
			if withUse.Records[0].ExecutionStatus.State != expected || !proto.Equal(withUse.Records[0].Reviewed, active.Records[0].Reviewed) || withUse.Records[0].SavedRecordRevision != applied.Result.RecordRevision {
				t.Fatal("toggle lost original review or priority", withUse)
			}
			event := dial(enabled)
			if enabled {
				assertRequest("ALT")
				if event.PersistentRecordID != applied.Result.RecordId || event.PersistentRecordRevision != applied.Result.RecordRevision || event.PersistentRoutesEpoch != withUse.CollectionEpoch {
					t.Fatal("resumed HTTP did not use same persistent record", event)
				}
			} else {
				assertRequest("AUTO")
				if event.PersistentRecordID != "" || event.RouteSelectionKind == "persistent" {
					t.Fatal("disabled repair still carried new traffic", event)
				}
			}
		}
	}
	revoke := &contractv1.RevokeRuntimePersistentRepairRequest{ProfileId: request.ProfileID, RecordId: applied.Result.RecordId, ExpectedRecordRevision: withUse.Records[0].RecordRevision, ExpectedRecordSha256: applied.Result.RecordSha256, ExpectedCollectionRevision: withUse.CollectionRevision}
	revokeRef := mutation(contractv1.Operation_OPERATION_REVOKE_RUNTIME_PERSISTENT_REPAIR, revoke, 20502)
	revokeOp := &contractv1.ExecuteRequest{Operation: &contractv1.ExecuteRequest_RevokeRuntimePersistentRepair{RevokeRuntimePersistentRepair: revoke}}
	revoked := call(revokeOp, revokeRef).GetRevokeRuntimePersistentRepair()
	if revoked.Result.GetState() != contractv1.RuntimePersistentRepairState_RUNTIME_PERSISTENT_REPAIR_STATE_REVOKED || revoked.Result.RecordRevision <= applied.Result.RecordRevision {
		t.Fatal(revoked)
	}
	if replay := call(revokeOp, revokeRef).GetRevokeRuntimePersistentRepair(); !proto.Equal(revoked, replay) {
		t.Fatal("duplicate revoke changed result")
	}
	if query := call(&contractv1.ExecuteRequest{Operation: &contractv1.ExecuteRequest_QueryMutation{QueryMutation: &contractv1.QueryMutationRequest{Ref: revokeRef}}}, nil).GetQueryMutation(); !proto.Equal(query.PersistentRepair, revoked.Result) {
		t.Fatal("revoke recovery changed result", query)
	}
	if pending := read(); pending.Records[0].ExecutionStatus.State != "pending_install" {
		t.Fatal("revoke falsely claimed removal before installation", pending)
	}
	build()
	if inactive := read(); inactive.Records[0].ExecutionStatus.State != "confirmed_inactive" || len(inactive.Records[0].RecentUses) != 1 || inactive.ConfigurationRevision != empty.ConfigurationRevision {
		t.Fatal("revocation lost history or changed imported rules", inactive)
	}
	after := dial(false)
	assertRequest("AUTO")
	if after.PersistentRecordID != "" || after.RouteSelectionKind == "persistent" || after.CandidateAdapter != "AUTO" {
		t.Fatalf("revoked repair remained on actual connection: %+v", after)
	}
}

func persistentPipelineDialer(t *testing.T, roots *x509.CertPool, request targetVerificationBegin) func(bool) appservice.RuntimeTargetEvent {
	t.Helper()
	oldStatus := tunnel.Status()
	tunnel.OnInnerLoading()
	tunnel.SetRouteResolutionSelector(selectInstalledRoutePlan)
	t.Cleanup(tunnel.ClearRouteResolutionSelector)
	t.Cleanup(func() {
		switch oldStatus {
		case tunnel.Running:
			tunnel.OnRunning()
		case tunnel.Inner:
			tunnel.OnInnerLoading()
		default:
			tunnel.OnSuspend()
		}
	})
	observations := make(chan tunnel.RouteAttemptObservation, 32)
	if err := tunnel.SetRouteAttemptObserver(func(e tunnel.RouteAttemptObservation) {
		select {
		case observations <- e:
		default:
			t.Error("test observation buffer exceeded")
		}
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tunnel.SetRouteAttemptObserver(routeAttemptObservations.offer) })
	return func(success bool) appservice.RuntimeTargetEvent {
		t.Helper()
		client, ingress := net.Pipe()
		done := make(chan struct{})
		go func() {
			tunnel.Tunnel.HandleTCPConn(ingress, &C.Metadata{Type: C.INNER, NetWork: C.TCP, DNSMode: C.DNSMapping, Host: request.Target.Value, DstIP: netip.MustParseAddr(request.FixedDestinationIP), DstPort: request.Target.Port, SrcIP: netip.MustParseAddr("127.0.0.1"), SrcPort: 33001})
			close(done)
		}()
		_ = client.SetDeadline(time.Now().Add(5 * time.Second))
		conn := tls.Client(client, &tls.Config{RootCAs: roots, ServerName: request.Target.Value, MinVersion: tls.VersionTLS12})
		err := conn.Handshake()
		if success && err == nil {
			_, err = fmt.Fprintf(conn, "GET / HTTP/1.1\r\nHost: %s:443\r\nConnection: close\r\n\r\n", request.Target.Value)
			if err == nil {
				response, readErr := http.ReadResponse(bufio.NewReader(conn), nil)
				err = readErr
				if err == nil {
					body, bodyErr := io.ReadAll(io.LimitReader(response.Body, 1025))
					_ = response.Body.Close()
					if bodyErr != nil || response.StatusCode != 200 || fmt.Sprintf("%x", sha256.Sum256(body)) != request.HTTP.BodySHA256 {
						t.Errorf("full HTTP response contract failed: %d %v", response.StatusCode, bodyErr)
					}
				}
			}
		}
		_ = client.Close()
		select {
		case <-done:
		case <-time.After(6 * time.Second):
			t.Fatal("native ingress did not settle")
		}
		if success && err != nil || !success && err == nil {
			t.Fatalf("actual TLS/HTTP success=%v: %v", success, err)
		}
		var settled *tunnel.RouteAttemptObservation
		for len(observations) > 0 {
			e := <-observations
			if e.Stage == "settled" && e.Disposition == "winner" {
				if settled != nil {
					t.Fatal("more than one winning business connection")
				}
				settled = &e
			}
		}
		if settled == nil {
			t.Fatal("actual TCP handler emitted no winning dial observation")
		}
		wire, err := json.Marshal(settled)
		if err != nil {
			t.Fatal(err)
		}
		var event appservice.RuntimeTargetEvent
		if err := json.Unmarshal(wire, &event); err != nil {
			t.Fatal(err)
		}
		return event
	}
}
