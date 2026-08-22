package controlv1

import (
	"strings"
	"testing"

	"github.com/seanbao/netpilot/internal/appservice"
	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
	"google.golang.org/protobuf/proto"
)

func TestMaximumTargetTransferPageFitsNegotiatedResponseBound(t *testing.T) {
	path := routing.BoundPathRef{Type: routing.PathTypeProxyGroup, Name: strings.Repeat("p", routing.MaxPathNameBytes), GraphGeneration: 1}
	v := &appservice.RuntimeTargetTransferEvidence{RuleFingerprint: "sha256:" + strings.Repeat("a", 64), RuleSpace: strings.Repeat("s", 512), OriginalPath: path,
		State: "collecting", CreatedAtUnixMS: 1700000000000, ValidUntilUnixMS: 1700000300000,
		Trial: &appservice.RuntimeTargetTransferTrialSummary{Baseline: path, Candidate: path, IdentitySHA256: "sha256:" + strings.Repeat("b", 64), MaxNewConnections: 8}}
	for i := 0; i < routing.MaxRoutePlanCandidates; i++ {
		p := appservice.RuntimeTargetTransferPathSummary{Path: path, SampleCount: 3, TrialSampleCount: 3, LowerBytesPerSecond: routing.MaxHealthThroughputBPS, UpperBytesPerSecond: routing.MaxHealthThroughputBPS,
			FirstObservedUnixMS: 1700000000000, LastObservedUnixMS: 1700000000000, MinSampleDurationMS: 3000, MaxSampleDurationMS: 3000, ConsistentIdentity: true, RequestedAddress: strings.Repeat("a", 64)}
		for n := 0; n < 8; n++ {
			p.AdapterChain = append(p.AdapterChain, strings.Repeat("n", 256))
		}
		v.Paths = append(v.Paths, p)
		if i < 2 {
			v.ReviewPaths = append(v.ReviewPaths, p)
		}
	}
	page := &appservice.RuntimeTargetEvidencePage{SourceStateVersion: model.StateVersion{Lineage: "s1:" + strings.Repeat("1", 32), Generation: 1}, Items: []appservice.RuntimeTargetPageItem{{Transfer: v}, {Transfer: v}}}
	encoded, err := runtimeTargetPageMessage(page)
	if err != nil || proto.Size(encoded) > 60*1024 {
		t.Fatal("bounded transfer rows exceed target evidence transport", err)
	}
	t.Logf("two maximum transfer rows: %d bytes", proto.Size(encoded))
	v.ReviewContinuation = &appservice.RuntimeTargetTransferContinuationSummary{Generation: 2, Phase: "comparison_ready",
		CurrentComparisonIdentitySHA256: "sha256:" + strings.Repeat("c", 64),
		LastWithdrawalIdentitySHA256:    "sha256:" + strings.Repeat("d", 64)}
	for i := 0; i < 2; i++ {
		v.ReviewContinuation.Latest = append(v.ReviewContinuation.Latest, appservice.RuntimeTargetTransferContinuationCohort{Source: "ordinary_review", SealedGeneration: 2, Path: v.Paths[i]})
		v.ReviewContinuation.Pending = append(v.ReviewContinuation.Pending, v.Paths[i])
	}
	// Core freezes detail pages containing continued review at one row. The
	// single maximum row must remain renderable under the same wire limit.
	page.Items = page.Items[:1]
	encoded, err = runtimeTargetPageMessage(page)
	if err != nil || proto.Size(encoded) > 60*1024 {
		t.Fatal("continued transfer row exceeds transport", err)
	}
	t.Logf("one maximum continued transfer row: %d bytes", proto.Size(encoded))
}
