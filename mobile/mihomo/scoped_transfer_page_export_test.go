package mihomo

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/metacubex/mihomo/common/ruleauthority"
	"github.com/metacubex/mihomo/component/resolver"
	nativeconfig "github.com/metacubex/mihomo/config"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/appservice"
	pb "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/controlv1"
	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/runtimecatalog"
	"google.golang.org/protobuf/proto"
)

// Actual Rule and Group grants independently retain the same target. The
// frozen slice is Core-owned, never synthesized by this exporter. Native
// sockets/actors are real; the retained TUN and closed origins are fixtures.
func TestScopedTransferPublicFrozenPageActualIndependentRuleGroupAndOrdinaryDial(t *testing.T) {
	directory := os.Getenv("NETPILOT_SCOPED_TRANSFER_PAGE_DIR")
	if directory != "" {
		entries, err := os.ReadDir(directory)
		if !filepath.IsAbs(directory) || filepath.Clean(directory) != directory || err != nil || len(entries) != 0 {
			t.Fatal("whole page capture requires a fresh existing absolute directory", err)
		}
	}
	l := newScopedTransferNativeLab(t)
	for i := 0; i < 3; i++ {
		l.download(t)
	}
	oldLease := installedScopedEnhancements.Load().sessions[0].lease
	oldTrial := l.health(t).Trial
	if oldLease.Binding().Scope.Kind != "rule" || oldTrial == nil {
		t.Fatal("actual Rule baseline did not independently issue a trial")
	}
	originalTrial := oldTrial.Metadata()
	if originalTrial.MaxNewConnections != 3 || originalTrial.MaxConcurrentConnections != 1 {
		t.Fatal("original actual trial lost finite3/1 quota", originalTrial)
	}
	scopedUDPActualRevoke(t, l.f, oldLease) // Same public Core revoke, no UDP claim.
	if oldLease.Current() || oldTrial.Current() {
		t.Fatal("retired Rule still authorizes allocation")
	}
	// New Group confirmation is independent of the now-revoked Rule record.
	config := enhancementGrantNativeConfig(t, l.f.service, l.f.profile.ID)
	allow, deny := true, false
	review, err := l.f.service.PreviewEnhancementGroupGrant(t.Context(), appservice.EnhancementGroupGrantReviewRequest{ProfileID: l.f.profile.ID,
		ExpectedStateVersion: config.StateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision, CatalogIdentitySHA256: l.f.catalog.Catalog.IdentitySHA256,
		GroupName: "Review", Permissions: appservice.EnhancementGrantPermissionIntent{WithinOriginalGroup: &allow, OtherGroupNames: []string{}, DirectToProxy: &deny, ProxyToDirect: &deny, ActiveProbe: &deny, Hedge: &deny}})
	if err != nil {
		t.Fatal("independent public Group review", err)
	}
	_ = scopedEnhancementIssue(t, l.f, review, 893601)
	l.collection, l.learner = scopedMigrationRefresh(t, l.f, l.planning, l.collection)
	newLease := installedScopedEnhancements.Load().sessions[0].lease
	if newLease.Binding().Scope.Kind != "group" || newLease.Binding().RecordID == oldLease.Binding().RecordID {
		t.Fatal("Group borrowed retired Rule identity")
	}
	l.download(t)
	if oldLease.Current() || oldTrial.Current() || !reflect.DeepEqual(originalTrial, oldTrial.Metadata()) {
		t.Fatal("new independent Group revived/refilled retired Rule")
	}
	e := controlv1.NewExecutor(l.f.service)
	files := []map[string]any{}
	call := func(label string, request *pb.ExecuteRequest, mutation *pb.MutationRef) *pb.ExecuteResponse {
		t.Helper()
		version, schema, id, deadline := pb.ProtocolVersion, pb.SchemaFingerprint, "actual-scope-page-"+label, time.Now().Add(time.Minute).UnixMilli()
		q := &pb.RequestEnvelope{ProtocolVersion: &version, SchemaFingerprint: &schema, RequestId: &id, DeadlineUnixMs: &deadline, MutationRef: mutation, Request: &pb.RequestEnvelope_Execute{Execute: request}}
		wire, err := proto.Marshal(q)
		if err != nil {
			t.Fatal(err)
		}
		output := e.Execute(t.Context(), wire)
		response := new(pb.ResponseEnvelope)
		if err := proto.Unmarshal(output, response); err != nil || response.GetError() != nil {
			t.Fatal("actual binary scope page", label, err, response.GetError())
		}
		if directory != "" {
			for side, raw := range map[string][]byte{"request": wire, "response": output} {
				name := label + "." + side + ".pb"
				if err := os.WriteFile(filepath.Join(directory, name), raw, 0600); err != nil {
					t.Fatal(err)
				}
				files = append(files, map[string]any{"name": name, "bytes": len(raw), "sha256": fmt.Sprintf("%x", sha256.Sum256(raw))})
			}
		}
		return response.GetExecute()
	}
	target := l.query.Target.Identity
	targetPB := &pb.RuntimeTargetIdentity{Kind: string(target.Kind), Value: target.Value, Port: uint32(target.Port), Protocol: string(target.Protocol), Family: string(target.Family)}
	firstRequest := &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_ReadRuntimeEnhancementTargetCache{ReadRuntimeEnhancementTargetCache: &pb.ReadRuntimeEnhancementTargetCacheRequest{
		Selector: &pb.ReadRuntimeEnhancementTargetCacheRequest_First{First: &pb.RuntimeEnhancementTargetCachePageFirst{ProfileId: l.f.profile.ID, Target: targetPB, PageSize: 1}}}}}
	first := func() *pb.ReadRuntimeEnhancementTargetCacheResponse {
		operations.Lock()
		defer operations.Unlock()
		return call("page-first", firstRequest, nil).GetReadRuntimeEnhancementTargetCache()
	}()
	if first.TotalEntries != 2 || len(first.Entries) != 1 || first.Offset != 0 || first.NextOffset != 1 || first.Complete || first.NextPageToken == "" || !proto.Equal(first.SelectedTarget, targetPB) {
		t.Fatal("same target did not retain two independently authorized scope rows", first)
	}
	nextRequest := &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_ReadRuntimeEnhancementTargetCache{ReadRuntimeEnhancementTargetCache: &pb.ReadRuntimeEnhancementTargetCacheRequest{
		Selector: &pb.ReadRuntimeEnhancementTargetCacheRequest_PageToken{PageToken: first.NextPageToken}}}}
	next := call("page-next", nextRequest, nil).GetReadRuntimeEnhancementTargetCache()
	if len(next.Entries) != 1 || next.Offset != 1 || next.NextOffset != 2 || !next.Complete || next.NextPageToken != "" {
		t.Fatal("scope-unit continuation boundaries were not real", next)
	}
	for _, page := range []*pb.ReadRuntimeEnhancementTargetCacheResponse{first, next} {
		if page.SnapshotId != first.SnapshotId || page.SnapshotUnixMs != first.SnapshotUnixMs || page.CacheRevision != first.CacheRevision || page.ReadRevision != first.ReadRevision || !proto.Equal(page.SourceStateVersion, first.SourceStateVersion) || !proto.Equal(page.SelectedTarget, targetPB) {
			t.Fatal("continuation changed original captured source/header", page)
		}
	}
	rows := append(append([]*pb.RuntimeEnhancementTargetCacheEntry{}, first.Entries...), next.Entries...)
	for _, row := range rows {
		if row.Transfer == nil || !proto.Equal(row.Target, targetPB) || row.Source == nil {
			t.Fatal("same-target scope row lost typed transfer provenance", row)
		}
		switch row.RecordId {
		case oldLease.Binding().RecordID:
			if row.Transfer.Trial == nil || row.Transfer.Trial.MaxNewConnections != 3 || row.Transfer.Trial.MaxConcurrentConnections != 1 || row.Transfer.Trial.ValidUntilUnixMs != originalTrial.ValidUntilUnixMS || row.Transfer.Current.Trial != nil {
				t.Fatal("retired original3/1 trial became credit or renewed", row)
			}
		case newLease.Binding().RecordID:
			if row.Transfer.Current.SourceCurrent != nil || row.Transfer.Current.Trial != nil {
				t.Fatal("captured Native lock-busy unknown became known source/zero trial", row)
			}
		default:
			t.Fatal("page borrowed a foreign scope record", row.RecordId)
		}
	}
	if rows[0].Id == rows[1].Id || rows[0].RecordId == rows[1].RecordId {
		t.Fatal("target dedup erased independent Rule/Group source identities")
	}
	clear := &pb.ClearRuntimeEnhancementTargetCacheRequest{ProfileId: l.f.profile.ID, ExpectedCacheRevision: first.CacheRevision, Scope: &pb.ClearRuntimeEnhancementTargetCacheRequest_All{All: &pb.ClearAllEnhancementTargetCache{}}}
	payload, err := controlv1.CanonicalMutationPayload(clear)
	if err != nil {
		t.Fatal(err)
	}
	created, expires := time.Now().Add(-time.Minute).UnixMilli(), time.Now().Add(time.Hour).UnixMilli()
	ref := &pb.MutationRef{Operation: pb.Operation_OPERATION_CLEAR_RUNTIME_ENHANCEMENT_TARGET_CACHE, LogicalId: fmt.Sprintf("m1:%d:%d:%032x", created, expires, 893602), CreatedUnixMs: created, ExpiresUnixMs: expires, PayloadFingerprint: fmt.Sprintf("sha256:%x", sha256.Sum256(payload))}
	cleared := call("clear", &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_ClearRuntimeEnhancementTargetCache{ClearRuntimeEnhancementTargetCache: clear}}, ref).GetClearRuntimeEnhancementTargetCache()
	if cleared.Mutation.State != pb.MutationState_MUTATION_STATE_COMMITTED || cleared.Result.AffectedTargets != 1 {
		t.Fatal("actual clear did not address the one target's two scopes", cleared)
	}
	repeated := call("page-next-after-clear", nextRequest, nil).GetReadRuntimeEnhancementTargetCache()
	if !proto.Equal(next, repeated) {
		t.Fatal("frozen captured Current/header/row were refreshed after clear", next, repeated)
	}
	fresh := call("empty-after-clear", firstRequest, nil).GetReadRuntimeEnhancementTargetCache()
	if len(fresh.Entries) != 0 || fresh.TotalEntries != 0 || !fresh.Complete || fresh.SnapshotId == first.SnapshotId || fresh.CacheRevision == first.CacheRevision || oldTrial.Current() || !reflect.DeepEqual(oldTrial.Metadata(), originalTrial) {
		t.Fatal("fresh read resurrected retired rows or original quota", fresh)
	}
	// A scoped fallback carries its own route-selection provenance and must
	// never be relabeled ordinary. This independent source has no grant at all.
	x := newScopedPageOrdinaryHostFixture(t)
	scopedMigrationIngress(t)
	tunnel.SetRouteObservedTargetMatchObserver(func(actual *tunnel.RouteObservedTargetMatch) {
		facts := actual.Facts()
		target, normalizeErr := routeResolutionTarget(facts.Resolution, facts.ObservedAtUnixMS)
		actualBinding, actualBindingOK := tunnel.LookupRouteAuthorityBinding(facts.Resolution)
		t.Logf("ordinary actual match: ref=%s native_current=%t host=%q host_source=%q confidence=%q destination=%q original_ip=%q fake=%t rule=%s/%d adapter=%q epoch=%d observed=%d until=%d normalized_kind=%s normalized_value=%q normalize_error=%v",
			facts.Reference, actual.NativeCurrent(), facts.Resolution.Host, facts.Resolution.HostSource, facts.Resolution.HostConfidence, facts.Resolution.DestinationIP, facts.Resolution.OriginalDestinationIP, facts.Resolution.DestinationIsFakeIP,
			facts.Resolution.RuleSpace, facts.Resolution.RuleIndex, facts.Resolution.OriginalAdapter, facts.Resolution.AuthoritySource.NativeEpoch, facts.ObservedAtUnixMS, facts.ValidUntilUnixMS,
			target.Identity.Kind, target.Identity.Value, normalizeErr)
		t.Logf("ordinary actual original binding: lookup=%t same=%t source_current=%t source=%+v original_rule=%p",
			actualBindingOK, actualBinding == facts.Binding, ruleauthority.IsCurrent(facts.Resolution.AuthoritySource), facts.Resolution.AuthoritySource, tunnel.Rules()[facts.Resolution.RuleIndex])
		recordNativeObservedTargetMatch(actual) // Original pointer; no DTO custody.
	})
	t.Cleanup(func() { tunnel.SetRouteObservedTargetMatchObserver(recordNativeObservedTargetMatch) })
	origin, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = origin.Close() })
	originDone := make(chan error, 1)
	originRelease := make(chan struct{})
	var originReleaseOnce sync.Once
	releaseOrigin := func() { originReleaseOnce.Do(func() { close(originRelease) }) }
	t.Cleanup(releaseOrigin)
	originalBody := "actual independent ordinary DIRECT dial body"
	go func() {
		connection, err := origin.Accept()
		if err != nil {
			originDone <- err
			return
		}
		defer connection.Close()
		_ = connection.SetDeadline(time.Now().Add(3 * time.Second))
		request := make([]byte, len(originalBody))
		_, err = io.ReadFull(connection, request)
		if err == nil && string(request) != originalBody {
			err = fmt.Errorf("actual ordinary peer received another payload %q", request)
		}
		if err == nil {
			_, err = connection.Write(request)
		}
		originDone <- err
		<-originRelease
	}()
	client, ingress := net.Pipe()
	// The actual imported hosts entry resolves this explicit original domain.
	// A caller SniffHost with no verified mapping cannot authenticate it.
	metadata := &C.Metadata{Type: C.INNER, NetWork: C.TCP, DNSMode: C.DNSNormal, Host: "ordinary.example", DstIP: netip.MustParseAddr("127.0.0.1"), DstPort: origin.Addr().(*net.TCPAddr).AddrPort().Port(), SrcIP: netip.MustParseAddr("127.0.0.1"), SrcPort: 32501}
	nativeDone := make(chan struct{})
	go func() { tunnel.Tunnel.HandleTCPConn(ingress, metadata); close(nativeDone) }()
	_ = client.SetDeadline(time.Now().Add(3 * time.Second))
	_, writeErr := fmt.Fprint(client, originalBody)
	ordinaryBody := make([]byte, len(originalBody))
	readBytes, readErr := io.ReadFull(client, ordinaryBody)
	releaseOrigin()
	_ = client.Close()
	select {
	case <-nativeDone:
	case <-time.After(3 * time.Second):
		t.Fatal("original ordinary TCP did not settle")
	}
	if writeErr != nil || readErr != nil || string(ordinaryBody) != originalBody || metadata.RouteScopedExecution != nil {
		t.Fatal("independent no-grant native body failed/borrowed scope", writeErr, readErr, "bytes", readBytes, "expected", len(originalBody), metadata)
	}
	if err := <-originDone; err != nil {
		t.Fatal("actual original origin", err)
	}
	ordinaryBatch := ordinaryBridgePending(t, x.buffer)
	t.Logf("ordinary binding: current=%t global_same=%t service_same=%t owner_same=%t created_ns=%d batch_authentic=%t batch_current=%t rule_host=%q host=%q sniff=%q dst=%s",
		x.binding.current(), currentOrdinaryCoreObservationBinding.Load() == x.binding, x.binding.service == x.f.service,
		currentRouteAuthorityOwner.Load() == x.binding.owner, x.binding.createdUnixNS, ordinaryBatch.Authentic(), ordinaryBatch.NativeCurrent(), metadata.RuleHost(), metadata.Host, metadata.SniffHost, metadata.DstIP)
	for index, row := range ordinaryBatch.Rows() {
		if row == nil {
			t.Logf("ordinary row%d: nil private witness", index)
			continue
		}
		original := row.SourceFacts()
		retained := ordinaryBatch.facts.Entries[index]
		source, sourceOK := ordinaryBatch.rowSourceFacts(index)
		operations.Lock()
		observed := nativeObservedTargetMatches[original.MatchReference]
		observedFound := observed != nil
		observedOwner, observedDNS, matchSame := false, false, false
		if observed != nil {
			observedOwner, observedDNS = observed.owner == x.binding.owner, observed.dns == x.binding.dns
			matchSame = row.MatchesObservedContext(observed.native)
		}
		bindingDNSCurrent := dnsCapture == x.binding.dns
		operations.Unlock()
		prepared, prepareErr := prepareOrdinaryCoreObservation(ordinaryBatch, index, x.binding)
		t.Logf("ordinary row%d: disposition=%s stage=%s selection=%q auth=%t native_current=%t batch_row_current=%t source_ok=%t retained_owner=%t retained_dns=%t retained_owner_same=%t retained_dns_same=%t binding_dns_current=%t observed_found=%t observed_owner_same=%t observed_dns_same=%t match_same=%t started_ns=%d created_ns=%d ref=%q rule=%s/%d adapter=%q native_epoch=%d observed_ms=%d until_ms=%d network=%d/%d/dns%d prepare_error=%v prepared=%t",
			index, row.Facts().Disposition, row.Facts().Stage, row.Facts().RouteSelectionKind, row.Authentic(), row.NativeCurrent(), ordinaryBatch.rowNativeCurrent(index), sourceOK,
			retained.owner != nil, retained.dns != nil, retained.owner == x.binding.owner, retained.dns == x.binding.dns, bindingDNSCurrent,
			observedFound, observedOwner, observedDNS, matchSame, row.Facts().StartedUnixNS, x.binding.createdUnixNS,
			original.MatchReference, original.RuleSpace, original.RuleIndex, original.OriginalAdapter, original.Authority.NativeEpoch,
			original.ObservedAtUnixMS, original.ValidUntilUnixMS, source.AndroidNetworkGeneration, source.NetworkGeneration, source.DNSEpoch, prepareErr, prepared != nil)
	}
	ordinaryReceipt := ordinaryBridgePersist(t, x, ordinaryBatch)
	accepted := 0
	for _, row := range ordinaryReceipt.Rows {
		if row.Disposition == "accepted" || row.Disposition == "duplicate" {
			accepted++
		}
	}
	if accepted == 0 {
		t.Fatal("independent real dial private source did not persist", ordinaryReceipt)
	}
	e = controlv1.NewExecutor(x.f.service)
	ordinary := call("ordinary-dial", &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_ReadRuntimeTargetEvidence{ReadRuntimeTargetEvidence: &pb.ReadRuntimeTargetEvidenceRequest{
		Selector: &pb.ReadRuntimeTargetEvidenceRequest_FirstPage{FirstPage: &pb.RuntimeTargetEvidenceFirstPage{ProfileId: x.f.profile.ID, PageSize: 2,
			Target: &pb.RuntimeTargetIdentity{Kind: "domain", Value: "ordinary.example", Port: uint32(metadata.DstPort), Protocol: "tcp", Family: "any"}}}}}}, nil).GetReadRuntimeTargetEvidence()
	dialFound := false
	for _, item := range ordinary.Items {
		if item.Transfer != nil || !item.ObservationOnly || item.Detail == nil || item.Detail.RawEvent == nil || item.Detail.RawEvent.OrdinaryObservation == nil {
			t.Fatal("ordinary receipt borrowed transfer/legacy learning authority", item)
		}
		if item.Detail.Level == "" && item.Detail.Observation == nil && item.Target.RecentResult == nil && item.Target.Epoch == 0 &&
			item.Detail.RawEvent.Stage == "completed" && item.Detail.RawEvent.DialOutcome == "returned_connection" && item.Detail.RawEvent.ActualAdapter == "DIRECT" {
			dialFound = true
		}
	}
	if !ordinary.ObservationOnly || !dialFound || ordinary.Scope != nil {
		t.Fatal("actual independent dial observation missing", ordinary)
	}
	if directory != "" {
		proof := map[string]any{"schema": pb.SchemaFingerprint, "pairs": len(files) / 2, "files": files, "original_trial": originalTrial, "retired_rule_record_id": oldLease.Binding().RecordID, "current_at_page_group_record_id": newLease.Binding().RecordID, "scope_profile_id": l.f.profile.ID, "ordinary_profile_id": x.f.profile.ID,
			"actual_slow_connections": l.slow.tcpConnects.Load(), "actual_fast_connections": l.fast.tcpConnects.Load(), "actual_slow_requests": l.slow.httpRequests.Load(), "actual_fast_requests": l.fast.httpRequests.Load(), "actual_body_sha256": fmt.Sprintf("%x", sha256.Sum256(l.slow.body)),
			"scope": "Actual public independent Rule/Group grants and original Native sockets/Core opaque trial, one ordinary private source batch, actual frozen scope-unit OP162 pages and clear. No synthetic Current/offset/legacy observation permissions. Host TUN/closed origin fixture; not two-direction stop/19 repeated bodies/JNI/Android/effect/whole Goal."}
		data, err := json.MarshalIndent(proof, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(directory, "provenance.json"), append(data, '\n'), 0600); err != nil {
			t.Fatal(err)
		}
	}
}

func newScopedPageOrdinaryHostFixture(t *testing.T) ordinaryBridgeTestFixture {
	t.Helper()
	prior := currentOrdinaryCoreObservationBinding.Load()
	t.Cleanup(func() { currentOrdinaryCoreObservationBinding.Store(prior) })
	content := "hosts:\n  ordinary.example: 127.0.0.1\n" + strings.Replace(enhancementGrantNativeYAML, "direct.example", "ordinary.example", 1)
	f := newEnhancementGrantNativeFixtureWithYAML(t, content)
	planning := scopedEnhancementDNSPlanning(t, f)
	config := enhancementGrantNativeConfig(t, f.service, f.profile.ID)
	truth := true
	artifact, err := f.service.PrepareTunnelArtifact(t.Context(), model.PrepareTunnelArtifactRequest{ProfileID: f.profile.ID, MinimumStateVersion: config.StateVersion,
		Target: model.TunnelArtifactTargetMihomo, SmartRouting: &truth, HostExecutionCapability: &model.TunnelArtifactHostExecutionCapability{
			CapabilityID: "netpilot.android.mihomo", Revision: 1, Platform: model.HostPlatformAndroid, IngressMode: model.TunnelArtifactIngressModeTun,
			Tun:                      &model.TunnelArtifactTunExecutionCapability{Addresses: []string{"172.19.0.1/30"}, MTU: 9000, DNSCaptureMode: model.TunnelArtifactDNSCaptureModeHijack, DNSAddresses: []string{"172.19.0.2"}, AutoRoute: &truth, StrictRoute: &truth, Stack: "system"},
			RouteAutoDetectInterface: &truth, RuleSetPolicy: model.TunnelArtifactRuleSetPolicyEngineManagedRemote, OwnerRuleResolution: model.TunnelArtifactOwnerRuleResolutionUnavailable}})
	if err != nil || "sha256:"+artifact.ConfigHash != f.catalog.Catalog.Source.ArtifactSHA256 {
		t.Fatal("public compiled original hosts artifact changed source", err)
	}
	priorCatalog, err := tunnel.CurrentRouteAuthorityCatalog()
	if err != nil {
		t.Fatal("original native catalog before hosts application", err)
	}
	priorToken, priorMode := ruleauthority.Read(), tunnel.Mode()
	originalRule := tunnel.Rules()[0]
	t.Logf("ordinary hosts before Parse: catalog_current=%t token_current=%t source=%+v mode=%s original_rule=%p adapter=%s",
		priorCatalog.Current(), ruleauthority.Current(priorToken), priorToken.Source(), priorMode, originalRule, originalRule.Adapter())
	parsed, err := nativeconfig.Parse([]byte(artifact.ConfigYAML))
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("ordinary hosts after Parse: old_catalog_current=%t old_token_current=%t old_source=%+v current_source=%+v mode=%s original_rule_same=%t original_rule=%p",
		priorCatalog.Current(), ruleauthority.Current(priorToken), priorToken.Source(), ruleauthority.Read().Source(), tunnel.Mode(), tunnel.Rules()[0] == originalRule, tunnel.Rules()[0])
	if tunnel.Mode() != priorMode || tunnel.Rules()[0] != originalRule || !priorCatalog.Current() || !ruleauthority.Current(priorToken) {
		t.Fatal("actual hosts validation changed original rule objects or retired the installed source")
	}
	oldHosts := resolver.DefaultHosts
	resolver.DefaultHosts = resolver.NewHosts(parsed.Hosts)
	t.Cleanup(func() {
		resolver.DefaultHosts = oldHosts
		for _, proxy := range parsed.Proxies {
			_ = proxy.Close()
		}
		for _, provider := range parsed.Providers {
			if closer, ok := provider.(interface{ Close() error }); ok {
				_ = closer.Close()
			}
		}
	})
	if _, found := resolver.DefaultHosts.Search("ordinary.example", false); !found {
		t.Fatal("actual original compiled hosts mapping was not loaded")
	}
	// Validation leaves the original mode/catalog source intact. Complete this
	// fixture's original compiled hosts application before the final real
	// capture/admission and any ordinary binding or traffic.
	// The original rules/proxies stay installed; no grant or observation exists.
	reader := runtimecatalog.NewReader(runtimecatalog.NativePort{NewEnhancementReviewPort: nativeEnhancementReviewPortForTest, Owner: RouteAuthorityOwnerJSON, Begin: BeginRouteAuthorityCatalogReadJSON,
		ExecutionSourceValidate: ValidateRuntimeEnhancementExecutionSource, ObservationSourceValidate: ValidateRuntimeEnhancementObservationSource,
		TransferCurrentRead: ReadRuntimeEnhancementTargetTransferCurrent,
		TargetCaptureRead:   ReadRuntimeEnhancementTargetCapture, TargetCaptureValidate: ValidateRuntimeEnhancementTargetCapture, TargetChoicesRead: ReadRuntimeEnhancementTargetChoices,
		Page: ReadRouteAuthorityCatalogPageJSON, Validate: ValidateRouteAuthorityCatalogReadJSON,
		InspectionBegin: BeginRouteNativeInspectionReadJSON, InspectionPage: ReadRouteNativeInspectionPageJSON, InspectionValidate: ValidateRouteNativeInspectionReadJSON})
	f.catalog, err = f.service.AdmitRuntimeRouteCatalog(t.Context(), appservice.RuntimeCatalogAdmissionRequest{ProfileID: f.profile.ID,
		ExpectedStateVersion: config.StateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision,
		ExpectedOwnerEpoch: f.catalog.Catalog.Source.OwnerEpoch, ExpectedArtifactSHA256: "sha256:" + artifact.ConfigHash, NowUnixMS: time.Now().UnixMilli()}, reader)
	if err != nil {
		t.Fatal("final original hosts configuration catalog admission", err)
	}
	finalCatalog, err := tunnel.CurrentRouteAuthorityCatalog()
	if err != nil || !finalCatalog.Current() || finalCatalog.Source() != ruleauthority.Read().Source() || tunnel.Rules()[0] != originalRule {
		t.Fatal("final catalog did not retain the actual original rule publication", err)
	}
	t.Logf("ordinary hosts final admission: current=%t source=%+v mode=%s original_rule_same=%t original_rule=%p core_native_epoch=%d",
		finalCatalog.Current(), finalCatalog.Source(), tunnel.Mode(), tunnel.Rules()[0] == originalRule, tunnel.Rules()[0], f.catalog.Catalog.Source.NativeEpoch)
	n := planning.Network
	input := ordinaryObservationInstall{Profile: planning.Profile, ConfigurationRevision: config.ConfigurationRevision,
		ArtifactSHA256: f.catalog.Catalog.Source.ArtifactSHA256, OwnerEpoch: f.catalog.Catalog.Source.OwnerEpoch, MinimumStateVersion: config.StateVersion,
		Network: model.RuntimeNetworkContextObservation{AndroidNetworkGeneration: n.AndroidNetworkGeneration, Revision: n.Generation, Transport: string(n.Transport), Metered: n.Metered,
			IPv4Available: n.IPv4Available, IPv6Available: n.IPv6Available, DNSEpoch: n.DNSEpoch, RouteEpoch: n.RouteEpoch}}
	bridge := &ordinaryObservationBridge{}
	if _, err := bridge.bind(f.service, ordinaryBridgeJSON(t, input)); err != nil {
		t.Fatal("public imported hosts/compiled Core/original Native binding", err)
	}
	binding := currentOrdinaryCoreObservationBinding.Load()
	if binding == nil || binding.service != f.service || !binding.current() {
		t.Fatal("actual original imported-source binding missing")
	}
	buffer := testRouteAttemptBuffer(t, routeAttemptBufferCapacity)
	if err := tunnel.SetRouteAttemptWitnessObserver(buffer.offerWitness); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tunnel.SetRouteAttemptWitnessObserver(routeAttemptObservations.offerWitness) })
	return ordinaryBridgeTestFixture{f: f, bridge: bridge, buffer: buffer, install: input, binding: binding}
}
