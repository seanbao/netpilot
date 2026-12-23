//go:build (linux && !android) || windows

package desktophost

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"
	pb "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"golang.org/x/net/proxy"
	"google.golang.org/protobuf/proto"
)

// The Flutter launcher adopts policy authority and sends the selected policy's
// fingerprint on Start. A legacy Start without it exercises a different receipt.
func TestDesktopPolicyBoundMonitorAcknowledgesSuccessiveBatches(t *testing.T) {
	o := isolated(t)
	o.AdoptRoutingPolicy = true
	s := startTest(t, o)
	c := connect(t, s.Ready(), 'C')
	id := saveProfileContent(t, c, []byte("mode: rule\nrules:\n  - MATCH,DIRECT\n"), true)
	policy := result(t, c, request(t, 110, &pb.RuntimeConfigRequest{ProfileId: id})).GetGetRuntimeConfig().GetRoutingPolicy().GetPolicySha256()
	if policy == "" {
		t.Fatal("missing routing policy")
	}
	started := startProfileWithPolicy(t, c, id, policy)
	owner := &pb.RuntimeEvidenceOwner{ProfileId: id, TunnelSession: started.Lifecycle.Session.GetSession(), TunnelArtifact: started.Lifecycle.ArtifactApply.AppliedArtifact}
	if owner.TunnelArtifact.GetRoutingPolicySha256() != policy {
		t.Fatal("the desktop did not start with the selected policy")
	}
	proxyURL, err := url.Parse("http://" + nextEvent(t, connect(t, s.Ready(), 'E'), true).Mixed)
	if err != nil {
		t.Fatal(err)
	}
	tr := &http.Transport{Proxy: http.ProxyURL(proxyURL), DisableKeepAlives: true}
	defer tr.CloseIdleConnections()
	client := &http.Client{Transport: tr, Timeout: 5 * time.Second}
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "verified")
	}))
	defer origin.Close()
	for round := 1; round <= 2; round++ {
		res, err := client.Get(origin.URL)
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(res.Body)
		res.Body.Close()
		if err != nil || string(body) != "verified" {
			t.Fatalf("body=%q err=%v", body, err)
		}
		awaitDesktop(t, func() bool {
			monitor := result(t, c, request(t, 214, &pb.TunnelStatusRequest{})).GetGetTunnelStatus().Runtime.Monitor
			if monitor.ReportFailures != 0 {
				t.Fatalf("round %d: events=%d failures=%d pending=%d error=%s", round, monitor.EventCount, monitor.ReportFailures, monitor.PendingEventBatches, monitor.LastError)
			}
			q := &pb.ListRuntimeObservationsRequest{Page: &pb.ListRuntimeObservationsRequest_Start{Start: &pb.ListRuntimeObservationsStart{
				Owner: owner, PageSize: 32}}}
			rows := result(t, c, request(t, 127, q)).GetListRuntimeObservations().Observations
			closed := 0
			for _, row := range rows {
				if !proto.Equal(row.GetProvenance().GetTunnelArtifact(), owner.TunnelArtifact) {
					t.Fatal("runtime evidence lost the bound policy")
				}
				if row.State == "closed" && row.DownloadBytes > 0 {
					closed++
				}
			}
			return closed == round && monitor.ObservationReports >= uint64(round) && monitor.PendingEventBatches == 0
		})
	}
	// A stale or missing policy must not acquire the new session's rows.
	for _, other := range []string{"", digest([]byte("unrelated policy"))} {
		stale := proto.CloneOf(owner)
		stale.TunnelArtifact.RoutingPolicySha256 = other
		q := &pb.ListRuntimeObservationsRequest{Page: &pb.ListRuntimeObservationsRequest_Start{Start: &pb.ListRuntimeObservationsStart{
			Owner: stale, PageSize: 32}}}
		if rows := result(t, c, request(t, 127, q)).GetListRuntimeObservations().Observations; len(rows) != 0 {
			t.Fatal("read evidence from another routing policy")
		}
	}
	stopProfile(t, c, started)
}

func TestDesktopTrafficAccessAndProbes(t *testing.T) {
	s := startTest(t, isolated(t))
	c := connect(t, s.Ready(), 'C')
	id := saveProfile(t, c)
	started := startProfile(t, c, id)
	events := connect(t, s.Ready(), 'E')
	addr := nextEvent(t, events, true).Mixed
	hold := make(chan struct{})
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodHead {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		fmt.Fprint(w, "desktop traffic")
		w.(http.Flusher).Flush()
		select {
		case <-hold:
		case <-r.Context().Done():
		}
	}))
	defer origin.Close()
	proxy, _ := url.Parse("http://" + addr)
	tr := &http.Transport{Proxy: http.ProxyURL(proxy), DisableKeepAlives: true}
	defer tr.CloseIdleConnections()
	res, err := (&http.Client{Transport: tr, Timeout: 20 * time.Second}).Get(origin.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	buf := make([]byte, len("desktop traffic"))
	if _, err = io.ReadFull(res.Body, buf); err != nil {
		t.Fatal(err)
	}
	owner := &pb.RuntimeEvidenceOwner{ProfileId: id, TunnelSession: started.Lifecycle.Session.GetSession(), TunnelArtifact: started.Lifecycle.ArtifactApply.AppliedArtifact}
	rows := func() []*pb.RuntimeObservation {
		return result(t, c, request(t, 127, &pb.ListRuntimeObservationsRequest{Page: &pb.ListRuntimeObservationsRequest_Start{Start: &pb.ListRuntimeObservationsStart{
			Owner: owner, PageSize: 32}}})).GetListRuntimeObservations().Observations
	}
	awaitDesktop(t, func() bool {
		for _, r := range rows() {
			if r.Network == "tcp" && r.State != "closed" && r.DownloadBytes >= int64(len(buf)) && r.Provenance.GetProfileId() == id {
				return true
			}
		}
		return false
	})
	monitor := result(t, c, request(t, 214, &pb.TunnelStatusRequest{})).GetGetTunnelStatus().Runtime.Monitor
	if monitor.ObservationsReported == 0 || monitor.SessionNodeTraffic.GetNodes()["DIRECT"].GetDownloadBytes() == 0 {
		t.Fatal("missing native traffic counters", monitor)
	}
	close(hold)
	io.Copy(io.Discard, res.Body)
	awaitDesktop(t, func() bool {
		for _, r := range rows() {
			if r.State == "closed" && r.DownloadBytes > 0 && r.ClosedUnixSeconds != 0 {
				return true
			}
		}
		return false
	})
	if _, err := observeNetwork(); err != nil {
		// An isolated host can still display real live and closed traffic.
		if got := exchange(t, c, request(t, 202, &pb.ProbePathsRequest{MaxPaths: proto.Uint32(1)})); got.GetError().GetCode() != pb.ErrorCode_ERROR_CODE_UNAVAILABLE {
			t.Fatal(got)
		}
		return
	}
	readAccess := func(target *pb.RuntimeTargetIdentity) *pb.ReadRuntimeTargetEvidenceResponse {
		return result(t, c, request(t, 142, &pb.ReadRuntimeTargetEvidenceRequest{Selector: &pb.ReadRuntimeTargetEvidenceRequest_FirstPage{FirstPage: &pb.RuntimeTargetEvidenceFirstPage{ProfileId: id, Target: target, PageSize: 2}}})).GetReadRuntimeTargetEvidence()
	}
	awaitDesktop(t, func() bool { return len(readAccess(nil).Items) > 0 })
	detail := readAccess(readAccess(nil).Items[0].Target.Target)
	if len(detail.Items) == 0 || !detail.TargetFound {
		t.Fatal("missing retained detail", detail)
	}
	readPlan := func() *pb.RuntimeTargetVerificationContext {
		return result(t, c, request(t, 226, &pb.VerifyRuntimeTargetRequest{Action: &pb.VerifyRuntimeTargetRequest_Context{
			Context: &pb.RuntimeTargetVerificationContextRequest{ProfileId: id},
		}})).GetVerifyRuntimeTarget().GetContext()
	}
	for _, record := range []bool{false, true} {
		before := readPlan()
		p := result(t, c, request(t, 202, &pb.ProbePathsRequest{ProfileId: &id, Url: &origin.URL, TimeoutMs: proto.Uint32(1000), MaxPaths: proto.Uint32(16), Expected: proto.String("204"), RecordSamples: &record})).GetProbePaths()
		if len(p.Results) == 0 || !p.Results[0].GetOk() || p.Results[0].GetStatusCode() != 204 || p.Results[0].DelayMs == nil || p.GetSamplesRecorded() != record || !proto.Equal(p.Provenance.TunnelSession, owner.TunnelSession) {
			t.Fatal("unexpected typed probe result", p)
		}
		if record {
			after := readPlan()
			if before == nil || after == nil || after.RouteSnapshotGeneration <= before.RouteSnapshotGeneration ||
				!proto.Equal(after.Source, before.Source) || p.GetReloadRequested() {
				t.Fatal("recorded probe did not refresh the plan in the existing session", before, after, p)
			}
		}
	}
	mismatch := result(t, c, request(t, 202, &pb.ProbePathsRequest{Url: &origin.URL, Expected: proto.String("200"), MaxPaths: proto.Uint32(1), RecordSamples: proto.Bool(false)})).GetProbePaths()
	if mismatch.Results[0].GetOk() || mismatch.Results[0].GetError() != "unexpected_status" {
		t.Fatal("probe accepted an unexpected HTTP status", mismatch)
	}
	// An explicit opt-out blocks the automatic request at the host too, even
	// if a stale UI has already prepared it. Manual checks remain separate.
	setCheck := func(disabled bool) {
		t.Helper()
		snap := result(t, c, request(t, 219, &pb.HostSnapshotRequest{})).GetGetHostSnapshot().Durable
		reply := result(t, c, request(t, 204, &pb.UpdateUiPreferencesRequest{
			ExpectedGeneration: snap.Preferences.Generation, ExpectedHostStateVersion: snap.HostStateVersion,
			LanguageTag: proto.String(snap.Preferences.LanguageTag), StartupSelfTestDisabled: proto.Bool(disabled),
		})).GetUpdateUiPreferences()
		if reply.Preferences.StartupSelfTestDisabled == nil ||
			reply.Preferences.GetStartupSelfTestDisabled() != disabled ||
			reply.Preferences.GetSmartRouting() != snap.Preferences.GetSmartRouting() {
			t.Fatal("startup preference patch changed routing or was dropped")
		}
	}
	setCheck(true)
	check := &pb.ProbePathsRequest{ProfileId: &id, Url: &origin.URL, MaxPaths: proto.Uint32(1), RecordSamples: proto.Bool(false)}
	if reply := exchange(t, c, request(t, 202, check)); reply.GetError() == nil {
		t.Fatal("opted out startup check accepted")
	}
	check.RecordSamples = proto.Bool(true)
	if !result(t, c, request(t, 202, check)).GetProbePaths().GetSamplesRecorded() {
		t.Fatal("manual probe was suppressed by startup opt-out")
	}
	setCheck(false)
	check.RecordSamples = proto.Bool(false)
	if len(result(t, c, request(t, 202, check)).GetProbePaths().Results) != 1 {
		t.Fatal("startup check unavailable after re-enabling")
	}
	// Preference writes advance the host fence, but leave the tunnel alone.
	current := result(t, c, request(t, 214, &pb.TunnelStatusRequest{})).GetGetTunnelStatus()
	if !proto.Equal(started.Lifecycle.Session, current.Lifecycle.Session) {
		t.Fatal("updating the startup setting restarted the tunnel")
	}
	stopProfile(t, c, current)
	if reply := exchange(t, c, request(t, 202, &pb.ProbePathsRequest{MaxPaths: proto.Uint32(1)})); reply.GetError() == nil {
		t.Fatal("probe ran after Stop")
	}
}

func awaitDesktop(t *testing.T, ready func() bool) {
	t.Helper()
	for until := time.Now().Add(7 * time.Second); time.Now().Before(until); {
		if ready() {
			return
		}
		time.Sleep(60 * time.Millisecond)
	}
	t.Fatal("desktop runtime did not publish expected evidence")
}

func TestDesktopQuickAuthorization(t *testing.T) {
	o := isolated(t)
	o.AdoptRoutingPolicy = true
	s := startTest(t, o)
	c := connect(t, s.Ready(), 'C')
	// Two native HTTP adapters target a local CONNECT server. The server
	// answers inside the tunnel, so no public destination or DNS is needed.
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodConnect || r.Host != "stage6c.example:18080" {
			http.Error(w, "unexpected destination", http.StatusBadRequest)
			return
		}
		conn, buf, err := w.(http.Hijacker).Hijack()
		if err != nil {
			return
		}
		defer conn.Close()
		conn.SetDeadline(time.Now().Add(4 * time.Second))
		fmt.Fprint(conn, "HTTP/1.1 200 Connection established\r\n\r\n")
		if _, err := http.ReadRequest(buf.Reader); err == nil {
			fmt.Fprint(conn, "HTTP/1.1 200 OK\r\nContent-Length: 5\r\nConnection: close\r\n\r\ngrant")
		}
	}))
	defer upstream.Close()
	port := upstream.Listener.Addr().(*net.TCPAddr).Port
	id := saveProfileContent(t, c, []byte(fmt.Sprintf(`mode: rule
proxies:
  - {name: Alpha, type: http, server: 127.0.0.1, port: %d}
  - {name: Beta, type: http, server: 127.0.0.1, port: %d}
proxy-groups:
  - {name: Choice, type: select, proxies: [Alpha, Beta]}
rules:
  - DOMAIN,stage6c.example,Choice
  - MATCH,DIRECT
`, port, port)), true)
	started := startProfile(t, c, id)
	src := started.Runtime.Monitor.RouteAuthoritySource
	cfg := result(t, c, request(t, 110, &pb.RuntimeConfigRequest{ProfileId: id})).GetGetRuntimeConfig()
	query := &pb.ReadEnhancementGrantChoicesRequest{ProfileId: id, ExpectedStateVersion: cfg.StateVersion, ExpectedConfigurationRevision: cfg.ConfigurationRevision,
		ExpectedOwnerEpoch: src.OwnerEpoch, ExpectedArtifactSha256: src.ArtifactSha256, Kind: pb.EnhancementGrantChoiceKind_ENHANCEMENT_GRANT_CHOICE_KIND_GROUP, Limit: 32}
	choices := result(t, c, request(t, 157, query)).GetReadEnhancementGrantChoices()
	if !slices.ContainsFunc(choices.Groups, func(g *pb.EnhancementGrantGroupChoice) bool { return g.Name == "Choice" && g.EffectiveMemberCount == 2 }) {
		t.Fatal("missing applied native group", choices)
	}
	preview := result(t, c, request(t, 158, &pb.PreviewEnhancementGrantRequest{ProfileId: id, ExpectedStateVersion: choices.SourceStateVersion,
		ExpectedConfigurationRevision: choices.ConfigurationRevision, CatalogIdentitySha256: choices.CatalogIdentitySha256,
		Scope: &pb.PreviewEnhancementGrantRequest_Group{Group: &pb.EnhancementGrantGroupReference{GroupName: "Choice"}},
		Permissions: &pb.EnhancementGrantPermissionIntent{WithinOriginalGroup: proto.Bool(true), DirectToProxy: proto.Bool(false), ProxyToDirect: proto.Bool(false),
			ActiveProbe: proto.Bool(false), Hedge: proto.Bool(false)}})).GetPreviewEnhancementGrant().Review
	confirm := request(t, 159, &pb.ConfirmEnhancementGrantRequest{ProfileId: id, ReviewId: preview.ReviewId, ReviewSha256: preview.ReviewSha256,
		ExpectedSlotRevision: preview.SlotRevision, ExpectedCollectionRevision: preview.CollectionRevision})
	readPending := request(t, 227, &pb.TargetOperationIntentRequest{Action: &pb.TargetOperationIntentRequest_Read{Read: true}})
	readIntent := func() *pb.TargetOperationIntentSnapshot {
		return result(t, c, readPending).GetTargetOperationIntent().Snapshot
	}
	intent := &pb.TargetOperationIntent{IntentId: "toi1_" + randomHex(16), ProfileDisplayName: "local.yaml", CreatedUnixMs: confirm.MutationRef.CreatedUnixMs,
		Command: &pb.TargetOperationIntent_EnhancementGrantConfirm{EnhancementGrantConfirm: &pb.PendingEnhancementGrantConfirmIntent{
			Command: confirm.GetExecute().GetConfirmEnhancementGrant(), MutationRef: confirm.MutationRef, Reviewed: preview}}}
	create := request(t, 227, &pb.TargetOperationIntentRequest{Action: &pb.TargetOperationIntentRequest_Create{Create: &pb.CreateTargetOperationIntent{
		ExpectedRevision: readIntent().Revision, Intent: intent}}})
	pending := result(t, c, create).GetTargetOperationIntent().Snapshot
	if !proto.Equal(pending.Intent, intent) || !proto.Equal(result(t, c, create).GetTargetOperationIntent().Snapshot, pending) {
		t.Fatal("lost pending grant or create replay")
	}
	record := result(t, c, confirm).GetConfirmEnhancementGrant().Result
	list := func() *pb.ReadEnhancementGrantsResponse {
		return result(t, c, request(t, 161, &pb.ReadEnhancementGrantsRequest{ProfileId: id})).GetReadEnhancementGrants()
	}
	grants := list()
	if len(grants.Slots) != 1 || grants.Slots[0].Record.RecordId != record.RecordId {
		t.Fatal("missing committed grant", grants)
	}
	status := func() *pb.ScopedEnhancementExecutionStatus {
		return result(t, c, request(t, 214, &pb.TunnelStatusRequest{})).GetGetTunnelStatus().Runtime.Monitor.ScopedEnhancement
	}
	if _, err := observeNetwork(); err == nil {
		awaitDesktop(t, func() bool {
			s := status()
			return s.GetCurrent() && s.GetScopeCount() > 0 && s.GetOwnerEpoch() == src.OwnerEpoch
		})
	}
	address := nextEvent(t, connect(t, s.Ready(), 'E'), true).Mixed
	if body, err := httpThrough(address, "http://stage6c.example:18080/"); err != nil || body != "grant" {
		t.Fatalf("traffic through authorized group: %q %v", body, err)
	}
	if _, err := observeNetwork(); err == nil {
		cache := request(t, 162, &pb.ReadRuntimeEnhancementTargetCacheRequest{Selector: &pb.ReadRuntimeEnhancementTargetCacheRequest_First{
			First: &pb.RuntimeEnhancementTargetCachePageFirst{ProfileId: id, PageSize: 2},
		}})
		awaitDesktop(t, func() bool {
			reply := exchange(t, c, cache)
			if err := reply.GetError(); err != nil {
				// A receipt can advance the cache after Core timestamps this read.
				// Poll the new snapshot on this specific retryable conflict.
				fields := err.GetFieldViolations()
				if err.GetCode() == pb.ErrorCode_ERROR_CODE_CONFLICT && err.GetRetryable() &&
					len(fields) == 1 && fields[0].GetField() == "read_runtime_enhancement_target_cache.context" {
					return false
				}
				t.Fatalf("read learned target after authorized traffic: %v", err)
			}
			cachePage := reply.GetExecute().GetReadRuntimeEnhancementTargetCache()
			if cachePage == nil {
				t.Fatal("missing learned target cache response")
			}
			entries := cachePage.Entries
			return slices.ContainsFunc(entries, func(entry *pb.RuntimeEnhancementTargetCacheEntry) bool {
				return entry.RecordId == record.RecordId && entry.Target.GetPort() == 18080 && len(entry.Paths) != 0
			})
		})
	}
	slot := grants.Slots[0]
	result(t, c, request(t, 160, &pb.RevokeEnhancementGrantRequest{ProfileId: id, RecordId: record.RecordId, ExpectedRecordSha256: record.RecordSha256, ExpectedRecordRevision: record.Revision, ExpectedCollectionRevision: grants.CollectionRevision, ExpectedSlotRevision: slot.SlotRevision}))
	if status().GetCurrent() || list().Slots[0].DesiredState == slot.DesiredState {
		t.Fatal("revoked grant still active")
	}
	stopProfile(t, c, started)
	if reply := exchange(t, c, request(t, 157, query)); reply.GetError() == nil {
		t.Fatal("stopped owner supplied a live catalog")
	}
	// Losing the GUI after Confirm leaves the original reviewed intent. The
	// restarted host recovers exactly that intent; it never reissues a grant.
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s = startTest(t, o)
	c = connect(t, s.Ready(), 'C')
	if !proto.Equal(readIntent(), pending) {
		t.Fatal("intent changed after restart")
	}
	b, err := (proto.MarshalOptions{Deterministic: true}).Marshal(intent)
	if err != nil {
		t.Fatal(err)
	}
	del := &pb.DeleteTargetOperationIntent{ExpectedRevision: pending.Revision, ExpectedIntentId: intent.IntentId, ExpectedIntentSha256: digest(nil)}
	remove := func() *pb.ResponseEnvelope {
		return exchange(t, c, request(t, 227, &pb.TargetOperationIntentRequest{Action: &pb.TargetOperationIntentRequest_Delete{Delete: del}}))
	}
	if remove().GetError().GetCode() != pb.ErrorCode_ERROR_CODE_CONFLICT {
		t.Fatal("incorrect intent digest accepted")
	}
	del.ExpectedIntentSha256 = digest(b)
	cleared := remove().GetExecute().GetTargetOperationIntent().GetSnapshot()
	if cleared == nil || cleared.Intent != nil || !proto.Equal(remove().GetExecute().GetTargetOperationIntent().GetSnapshot(), cleared) {
		t.Fatal("intent deletion or idempotent replay failed")
	}
	if err := os.WriteFile(filepath.Join(o.DataDir, "target-operation.pb"), []byte("damaged"), 0600); err != nil {
		t.Fatal(err)
	}
	if r := exchange(t, c, readPending); r.GetError().GetCode() != pb.ErrorCode_ERROR_CODE_PERSISTENCE_FAILED {
		t.Fatal("unreadable pending intent was hidden")
	}
}

func TestDesktopSystemProxyToggle(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", privateTestDir(t))
	t.Setenv("LOCALAPPDATA", privateTestDir(t))
	s := startTest(t, isolated(t))
	c := connect(t, s.Ready(), 'C')
	id := saveProfile(t, c)
	fake := memoryProxy{map[string]proxyValue{"server": {Key: "server", Value: "original", Present: true}}}
	s.host.mu.Lock()
	s.host.engine.proxy.backend = fake
	s.host.canProxy = true
	s.host.mu.Unlock()
	startProfile(t, c, id)
	ev := nextEvent(t, connect(t, s.Ready(), 'E'), true)
	toggle := func(owner string, enable bool) bool {
		conn := connect(t, s.Ready(), 'P')
		b, _ := json.Marshal(map[string]any{"owner_epoch": owner, "enabled": enable})
		if err := writeFrame(conn, b); err != nil {
			t.Fatal(err)
		}
		resp, err := readFrame(conn, 32)
		if err != nil {
			t.Fatal(err)
		}
		return string(resp) == "true"
	}
	if toggle("stale", true) || !toggle(ev.Owner, true) || !nextEvent(t, connect(t, s.Ready(), 'E'), true).SystemProxy {
		t.Fatal("could not enable the displayed session")
	}
	if !toggle(ev.Owner, false) || nextEvent(t, connect(t, s.Ready(), 'E'), true).SystemProxy {
		t.Fatal("could not disable the displayed session")
	}
	s.host.mu.Lock()
	defer s.host.mu.Unlock()
	if fake.values["server"].Value != "original" {
		t.Fatal("lost original system proxy")
	}
}

func TestStopDrainsLiveConnectionIntoRetiringCoreHistory(t *testing.T) {
	for _, tc := range []struct{ restart, policy bool }{{}, {true, false}, {true, true}} {
		t.Run(fmt.Sprintf("restart=%t/policy=%t", tc.restart, tc.policy), func(t *testing.T) {
			restart := tc.restart
			opts := isolated(t)
			opts.AdoptRoutingPolicy = tc.policy
			s := startTest(t, opts)
			c := connect(t, s.Ready(), 'C')
			var id, hash string
			if tc.policy {
				id = saveProfileContent(t, c, []byte("mode: rule\nrules:\n  - MATCH,DIRECT\n"), true)
				hash = result(t, c, request(t, 110, &pb.RuntimeConfigRequest{ProfileId: id})).GetGetRuntimeConfig().GetRoutingPolicy().GetPolicySha256()
				if hash == "" {
					t.Fatal("missing policy")
				}
			} else {
				id = saveProfile(t, c)
			}
			session := startProfileWithPolicy(t, c, id, hash)
			addr := nextEvent(t, connect(t, s.Ready(), 'E'), true).Mixed
			origin, err := net.Listen("tcp4", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer origin.Close()
			go func() {
				if conn, err := origin.Accept(); err == nil {
					defer conn.Close()
					io.Copy(conn, conn)
				}
			}()
			dialer, err := proxy.SOCKS5("tcp", addr, nil, proxy.Direct)
			if err != nil {
				t.Fatal(err)
			}
			stream, err := dialer.Dial("tcp", origin.Addr().String())
			if err != nil {
				t.Fatal(err)
			}
			defer stream.Close()
			stream.SetDeadline(time.Now().Add(5 * time.Second))
			msg := []byte("keep this connection open until Stop")
			if _, err := stream.Write(msg); err != nil {
				t.Fatal(err)
			}
			b := make([]byte, len(msg))
			if _, err := io.ReadFull(stream, b); err != nil || !bytes.Equal(b, msg) {
				t.Fatal("echo", err)
			}

			owner := &pb.RuntimeEvidenceOwner{ProfileId: id, TunnelSession: session.Lifecycle.Session.GetSession(),
				TunnelArtifact: session.Lifecycle.ArtifactApply.AppliedArtifact}
			var live connectionSample
			awaitDesktop(t, func() bool {
				event, _ := s.host.event()
				for _, row := range event.Connections {
					if row.Upload >= int64(len(msg)) && row.Download >= int64(len(msg)) {
						live = row
						return true
					}
				}
				return false
			})
			var first *pb.ReportRuntimeObservationsRequest
			if restart {
				// Lose Core before either the active sample or the close can be acknowledged.
				h := s.host
				h.mu.Lock()
				err := appservice.DefaultService().Close()
				if err == nil {
					h.engine.monitor.cursor = ""
					h.reportConnections(t.Context())
					if len(h.connectionReports) != 0 {
						first = proto.CloneOf(h.connectionReports[0].request)
					}
				}
				h.mu.Unlock()
				if err != nil || first == nil {
					t.Fatal("missing unacknowledged active batch", err)
				}
			}
			stopProfile(t, c, session)
			if restart {
				h := s.host
				h.mu.Lock()
				retained := len(h.connectionReports) >= 2 && h.connectionReports[0].stored &&
					proto.Equal(h.connectionReports[0].request, first) &&
					h.connectionReports[len(h.connectionReports)-1].stored
				h.mu.Unlock()
				if !retained {
					t.Fatal("retirement changed an uncertain batch or discarded the terminal delta")
				}
				if err := s.Close(); err != nil {
					t.Fatal(err)
				}
				s = startTest(t, opts)
				c = connect(t, s.Ready(), 'C')
			}
			awaitDesktop(t, func() bool {
				q := request(t, 127, &pb.ListRuntimeObservationsRequest{Page: &pb.ListRuntimeObservationsRequest_Start{
					Start: &pb.ListRuntimeObservationsStart{Owner: owner, PageSize: 32}}})
				for _, row := range result(t, c, q).GetListRuntimeObservations().Observations {
					if row.Id == live.ID && row.State == "closed" && row.ClosedUnixSeconds >= row.CreatedUnixSeconds &&
						row.ClosedUnixSeconds != 0 && row.UploadBytes == live.Upload && row.DownloadBytes == live.Download &&
						proto.Equal(row.Provenance.TunnelSession, owner.TunnelSession) &&
						proto.Equal(row.Provenance.TunnelArtifact, owner.TunnelArtifact) {
						return true
					}
				}
				return false
			})
			if restart {
				awaitDesktop(t, func() bool {
					s.host.mu.Lock()
					defer s.host.mu.Unlock()
					files, err := os.ReadDir(s.host.reportDir())
					return err == nil && len(files) == 0 && len(s.host.connectionReports) == 0
				})
			}
		})
	}
}
