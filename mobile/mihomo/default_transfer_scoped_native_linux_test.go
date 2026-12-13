//go:build linux && netpilot_transfer_lab

package mihomo

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/metacubex/mihomo/common/ruleauthority"
	C "github.com/metacubex/mihomo/constant"
	"github.com/seanbao/netpilot/internal/appservice"
	pb "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/routing"
)

// Exercise the production scoped grant and private native outcome path with the
// same DNS servers, TLS resources, pacing and original-rule controls in each arm.
func runScopedMeasuredTransferLab(t *testing.T, direction string) {
	lab, original, proxies := newMeasuredTransferLab(t, direction, true)
	cfg := enhancementGrantNativeConfig(t, lab.svc, lab.profile)
	admitted, err := lab.svc.AdmitRuntimeRouteCatalog(t.Context(), appservice.RuntimeCatalogAdmissionRequest{
		ProfileID: lab.profile, ExpectedStateVersion: cfg.StateVersion, ExpectedConfigurationRevision: cfg.ConfigurationRevision,
		ExpectedOwnerEpoch: lab.owner, ExpectedArtifactSHA256: "sha256:" + lab.artifact.ConfigHash, NowUnixMS: time.Now().UnixMilli(),
	}, scopedMigrationReader())
	if err != nil {
		t.Fatal("native catalog admission", err)
	}
	s := &scopedRepeatedResourceLab{
		f:        enhancementGrantNativeFixture{service: lab.svc, profile: cfg.Profile, catalog: admitted},
		original: original, fast: lab.fastPath, observedHost: "download.example", policy: cfg.RoutingPolicy,
		readings: make(map[string]*pb.RuntimeEnhancementTargetTransferEvidence), metadataByID: make(map[string]*C.Metadata),
	}
	if dir := os.Getenv("NETPILOT_TRANSFER_LAB_DIR"); dir != "" {
		s.dir = filepath.Join(dir, direction)
		if err := os.MkdirAll(s.dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	s.planning = scopedEnhancementDNSPlanning(t, s.f)
	s.planning.Network.Transport, s.planning.Network.Metered = routing.NetworkTransport(lab.network.Transport), lab.network.Metered
	scopedMigrationIngress(t)
	scopedTransferTraceOriginalSelection(t)
	s.source = ruleauthority.Read()
	initialGrants, err := lab.svc.ReadEnhancementGrants(t.Context(), lab.profile)
	if err != nil || len(initialGrants.Slots) != 0 {
		t.Fatal("import granted route changes", err)
	}
	finishHeld := lab.openHeld(t, original)
	if len(DrainScopedEnhancementTCPOutcomes(64)) != 0 {
		t.Fatal("pre-consent held stream entered learning")
	}
	grantDirection := "proxy_to_direct"
	if original == "DIRECT" {
		grantDirection = "direct_to_proxy"
	}
	s.authorizeWithBackup(t, grantDirection, "AUTO")
	lab.scoped = s

	resource := func(id, path, lane string) measuredTransferReceipt {
		t.Helper()
		start := len(s.traces)
		host := s.observedHost
		if lane == "ungranted" {
			host = "proxy-only.example"
		}
		r := lab.download(t, host, id, lane != "ungranted")
		if r.Path != path || r.Origin != "198.51.100.10:443" {
			t.Fatal("unexpected actual TLS route", id, r, path)
		}
		if lane == "ungranted" {
			if s.metadataByID[id].RouteScopedExecution != nil || len(s.traces) != start {
				t.Fatal("another rule borrowed the scoped grant", id)
			}
		} else {
			if s.metadataByID[id].RouteScopedExecution == nil {
				t.Fatal("missing scoped admission", id)
			}
			s.checkSettledResource(t, id, lane, start)
		}
		return r
	}
	var baseline, warm []measuredTransferReceipt
	for i := 0; i < 3; i++ {
		baseline = append(baseline, resource(fmt.Sprintf("baseline-%d", i), original, "ordinary"))
		if i < 2 && s.health(t).Trial != nil {
			t.Fatal("partial baseline issued a trial")
		}
	}
	s.trial = s.health(t).Trial
	if s.trial == nil {
		t.Fatal("three measured baselines did not issue a trial", s.export(t, "no-trial"))
	}
	s.originalTrial = s.trial.Metadata()
	if m := s.originalTrial; m.MaxNewConnections != 3 || m.MaxConcurrentConnections != 1 || m.DialTimeoutMS != 1000 {
		t.Fatal("unexpected finite trial limits", m)
	}
	if lab.progressBudget {
		resource("progress-budget", s.fast, "trial_candidate")
		v := s.export(t, "stopped")
		if !lab.progressStopPublished || time.Now().UnixMilli() >= s.originalTrial.ValidUntilUnixMS ||
			v.State != "trial_stopped" || v.GetWithdrawal().GetReasonCode() != "early_progress_budget" || v.GetTrial().GetIdentitySha256() != s.originalTrial.IdentitySHA256 {
			t.Fatal("real stalled trial did not stop before expiry", v)
		}
		resource("after-progress-stop-1", original, "ordinary")
		resource("after-progress-stop-2", original, "ordinary")
		resource("proxy-only-after-progress-stop", "AUTO", "ungranted")
		finishHeld()
		s.checkPermission(t)
		lab.verifyMeasuredResources(t, direction, baseline, nil, 8, nil, nil)
		return
	}
	for i := 0; i < 3; i++ {
		resource(fmt.Sprintf("trial-%d", i), s.fast, "trial_candidate")
		if i < 2 && s.health(t).TransferComparison != nil {
			t.Fatal("partial trial cohort promoted")
		}
	}
	s.initial = s.export(t, "comparison-ready")
	if s.initial.State != "comparison_ready" || s.initial.ComparisonIdentitySha256 == "" || len(s.initial.Paths) != 2 || s.health(t).TransferComparison == nil {
		t.Fatal("complete trial did not produce a live comparison", s.initial)
	}
	if lab.autoGroup {
		// An actual adopted selection retains the exact comparison guard used
		// to witness a subsequent automatic member change before the next dial.
		resource("adopted-before-group-change", s.fast, "ordinary")
		guard := s.health(t).ChainGuard
		proxyIndex := slices.IndexFunc(s.query.Candidates, func(c routing.ScopedNativeRankCandidate) bool { return c.Direction == "proxy" })
		if proxyIndex < 0 {
			t.Fatal("missing original proxy candidate")
		}
		oldProxy := s.query.Candidates[proxyIndex]
		chain := guard.NativeChain(oldProxy.Identity)
		if chain == nil || !chain.NativeCurrent() {
			t.Fatal("original automatic proxy lost its native chain before the change")
		}
		lab.probeAutomaticGroup(t, proxies, true)
		if ruleauthority.Read().Source() != s.source.Source() || chain.NativeCurrent() {
			t.Fatal("automatic change did not invalidate the original chain under the same structural source")
		}
		oldGroup := s.query.AutomaticGroupSHA256
		lab.groupTransition = true
		after := resource("after-automatic-group-change", original, "ordinary")
		lab.groupTransition = false
		if after.Path != original {
			t.Fatal("member change reused old route", after)
		}
		// A different immediate member has its own candidate identity. Its
		// current selection must be cold even while OP162 retains old history.
		if slices.ContainsFunc(s.query.Candidates, func(c routing.ScopedNativeRankCandidate) bool { return c.Identity == oldProxy.Identity }) {
			t.Fatal("next real socket kept the old URLTest member", s.query.Candidates)
		}
		h := s.health(t)
		if s.trial.Current() || oldGroup == "" || s.query.AutomaticGroupSHA256 == oldGroup || s.query.AutomaticGroupSHA256 == "" ||
			len(h.Health) == 0 || h.TransferComparison != nil || h.Trial != nil || h.TransferTrialPreference != nil {
			t.Fatal("first fresh member outcome failed to learn independent health", h)
		}
		resource("new-group-baseline-2", original, "ordinary")
		if h := s.health(t); h.Trial != nil || h.TransferComparison != nil {
			t.Fatal("new member inherited old sample credit", h)
		}
		resource("new-group-baseline-3", original, "ordinary")
		h = s.health(t)
		if h.Trial == nil || h.Trial.Metadata().IdentitySHA256 == s.originalTrial.IdentitySHA256 || h.TransferComparison != nil {
			t.Fatal("three fresh measured sockets did not form an independent finite trial", h)
		}
		page := s.transferPage(t, "after-group-change")
		if page == nil || len(page.Entries) != 2 {
			t.Fatal("missing original or new group history", page)
		}
		var originalRecord, newRecord bool
		for _, row := range page.Entries {
			v := row.GetTransfer()
			switch v.GetTrial().GetIdentitySha256() {
			case s.originalTrial.IdentitySHA256:
				originalRecord = v.GetWithdrawal() != nil && v.GetCreatedAtUnixMs() == s.initial.CreatedAtUnixMs && v.GetValidUntilUnixMs() == s.initial.ValidUntilUnixMs
			case h.Trial.Metadata().IdentitySHA256:
				newRecord = v.GetComparisonIdentitySha256() == "" && v.GetCreatedAtUnixMs() > s.initial.CreatedAtUnixMs
			}
		}
		if !originalRecord || !newRecord {
			t.Fatal("original history or new group samples mixed", page)
		}
		resource("other-after-group-change", "AUTO", "ungranted")
		finishHeld()
		s.checkPermission(t)
		lab.verifyMeasuredResources(t, direction, baseline, nil, 12, nil, nil)
		return
	}
	for i := 0; i < 20; i++ {
		warm = append(warm, resource(fmt.Sprintf("adopted-%d", i), s.fast, "ordinary"))
		resource(fmt.Sprintf("other-%d", i), "AUTO", "ungranted")
	}
	expected := 47
	var addressChange, rateChange map[string]any
	if strings.HasSuffix(direction, "_degraded") {
		lab.degradedPath.Store(true)
		var slow []measuredTransferReceipt
		for i := 0; i < 3; i++ {
			r := resource(fmt.Sprintf("same-path-slow-%d", i), s.fast, "ordinary")
			if r.ElapsedMS <= baseline[0].ElapsedMS {
				t.Fatal("controlled rate reversal missing", r)
			}
			slow = append(slow, r)
			v := s.export(t, fmt.Sprintf("rate-review-%d", i))
			s.checkOriginal(t, v, "rate review")
			if i < 2 && v.State != "comparison_ready" || i == 2 && (v.State != "preference_retired" || v.GetWithdrawal().GetReasonCode() != "rate_advantage_lost") {
				t.Fatal("wrong retirement boundary", i, v)
			}
		}
		after := resource("after-rate-review", original, "ordinary")
		if after.ElapsedMS >= slow[0].ElapsedMS {
			t.Fatal("fallback failed to improve completion time", after)
		}
		rateChange = map[string]any{"slow_downloads": slow, "after_review_download": after}
		expected += 4
	} else if s.fast == "DIRECT" {
		s.alternateAddress = "198.51.100.11"
		lab.changedDNS.Store(true)
		after := lab.downloadAt(t, s.observedHost, "new-address", true, s.alternateAddress)
		if after.Origin != s.alternateAddress+":443" {
			t.Fatal("new origin address missing", after)
		}
		v := s.export(t, "after-address-change")
		if v.GetWithdrawal().GetReasonCode() != "actual_path_changed" || s.health(t).TransferComparison != nil || s.health(t).Trial != nil {
			t.Fatal("old destination comparison survived", v)
		}
		resource("other-after-address-change", "AUTO", "ungranted")
		addressChange = map[string]any{"client_receipt": after, "comparison_retired": true, "after_reason": v.Withdrawal.ReasonCode}
		expected += 2
	}
	finishHeld()
	s.checkPermission(t)
	lab.verifyMeasuredResources(t, direction, baseline, warm, expected, addressChange, rateChange)
}

// Match the controller settlement order, then demand the same private native
// receipts as every other independent download.
func (lab *measuredTransferLab) pumpGroupTransition(t *testing.T) {
	t.Helper()
	s := lab.scoped
	if rows := DrainScopedEnhancementChainRetirements(64); len(rows) > 0 {
		result, err := s.learner.RetireTransferChains(t.Context(), rows)
		if err != nil || result.Accepted != len(rows) || len(result.Settled) != len(rows) {
			t.Fatal("native comparison retirement failed", result, err)
		}
		for _, settled := range result.Settled {
			if !settled {
				t.Fatal("unsettled native comparison retirement")
			}
		}
		AcknowledgeScopedEnhancementChainRetirements(rows, result)
	}
	s.pump(t, false)
}
