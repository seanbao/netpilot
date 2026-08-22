package tunnel

import (
	"context"
	"encoding/json"
	"errors"
	"net/netip"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	C "github.com/metacubex/mihomo/constant"
	RC "github.com/metacubex/mihomo/rules/common"
)

type fixedTestAdmission struct {
	live       atomic.Bool
	panicOnUse bool
}

func (a *fixedTestAdmission) Allows(m *C.Metadata, candidate string) bool {
	if a.panicOnUse {
		panic("fixed admission test")
	}
	return a.live.Load() && candidate == "SECONDARY" && m.RouteFixedRecordID == "user-fixed-record" && !routeCatalogDialLocalDestination(m)
}

func fixedTestSelection(r RouteResolution, admission C.FixedRouteAdmission) RouteResolutionSelection {
	return RouteResolutionSelection{SelectionKind: "fixed_rule", FixedRecordID: "user-fixed-record", FixedAdmission: admission,
		FixedExecutionIdentitySHA256: "sha256:" + strings.Repeat("d", 64), FixedOperationIdentitySHA256: "sha256:" + strings.Repeat("a", 64),
		Adapter: "SECONDARY", Enforce: true, ValidUntilUnixMS: time.Now().Add(time.Minute).UnixMilli(), SnapshotGeneration: 9,
		PlanIdentitySHA256: "sha256:" + strings.Repeat("a", 64), CatalogIdentitySHA256: "sha256:" + strings.Repeat("b", 64),
		RuleSpace: r.RuleSpace, RuleIndex: r.RuleIndex, RuleIndexKnown: r.RuleIndexKnown,
		NativeEpoch: r.AuthoritySource.NativeEpoch, RuleRevision: r.AuthoritySource.RuleRevision, ProxyRevision: r.AuthoritySource.ProxyRevision,
		OwnerEpoch: "rm1:" + strings.Repeat("1", 32) + ":1"}
}

func fixedDialFixture(t *testing.T, network C.NetWork, dial func(context.Context, *C.Metadata) (C.Conn, error)) (catalogDialTestFixture, *fixedTestAdmission) {
	t.Helper()
	f := catalogDialFixture(t, time.Now().Add(time.Minute), true, successfulRouteDial("ORIGINAL", nil), dial, successfulRouteDial("FALLBACK", nil))
	gate := &fixedTestAdmission{}
	gate.live.Store(true)
	SetRouteResolutionSelector(func(r RouteResolution) RouteResolutionSelection {
		matched, candidate, valid := r.MatchNativeRule(RC.NewDomain("catalog-dial.example", "SECONDARY"))
		if !valid || !matched || candidate != "SECONDARY" {
			return RouteResolutionSelection{}
		}
		return fixedTestSelection(r, gate)
	})
	m := &C.Metadata{NetWork: network, Type: C.INNER, Host: "catalog-dial.example", DstPort: 443, DstIP: netip.MustParseAddr("8.8.8.8"), RouteTargetOriginalIP: "8.8.8.8"}
	selected, _, err := resolveMetadata(m)
	if err != nil || selected != f.secondary || m.RouteSelectionKind != "fixed_rule" || m.RouteFixedAdmission == nil || !m.RoutePlanApplied {
		t.Fatalf("actual fixed match failed: selected=%v err=%v metadata=%+v", selected, err, m)
	}
	f.primary, f.metadata = selected, m
	return f, gate
}

func TestFixedSelectionRequiresRealNativePredicateAndOriginalBoundary(t *testing.T) {
	for _, scenario := range []string{"matched", "unmatched", "reject", "group_reject", "allow_before_deny", "no_predicate", "different_predicate_adapter", "direct_mode", "global_mode", "special_proxy", "local", "wrong_row"} {
		t.Run(scenario, func(t *testing.T) {
			preserveAuthorityConfig(t)
			original := &routeResolutionTestProxy{name: "DIRECT", adapterType: C.Direct}
			reject := &routeResolutionTestProxy{name: "REJECT", adapterType: C.Reject}
			candidate := &routeResolutionTestProxy{name: "SECONDARY", adapterType: C.Socks5}
			group := &catalogApplyGroup{routeResolutionTestProxy: routeResolutionTestProxy{name: "GROUP", adapterType: C.Selector}, selected: reject}
			UpdateProxies(map[string]C.Proxy{"DIRECT": original, "REJECT": reject, "SECONDARY": candidate, "GROUP": group, "GLOBAL": original}, nil)
			originalRules := []C.Rule{RC.NewMatch("DIRECT")}
			switch scenario {
			case "unmatched":
				originalRules = []C.Rule{RC.NewDomain("other.example", "DIRECT")}
			case "reject":
				originalRules = []C.Rule{RC.NewMatch("REJECT")}
			case "group_reject":
				originalRules = []C.Rule{RC.NewMatch("GROUP")}
			case "allow_before_deny":
				originalRules = []C.Rule{RC.NewDomain("fixed.example", "DIRECT"), RC.NewDomain("fixed.example", "REJECT"), RC.NewMatch("REJECT")}
			case "direct_mode":
				SetMode(Direct)
			case "global_mode":
				SetMode(Global)
			}
			UpdateRules(originalRules, nil, nil)
			gate := &fixedTestAdmission{}
			gate.live.Store(true)
			SetRouteResolutionSelector(func(r RouteResolution) RouteResolutionSelection {
				if scenario != "no_predicate" {
					adapter := "SECONDARY"
					if scenario == "different_predicate_adapter" {
						adapter = "DIRECT"
					}
					matched, _, valid := r.MatchNativeRule(RC.NewMatch(adapter))
					if !valid || !matched {
						return RouteResolutionSelection{}
					}
				}
				s := fixedTestSelection(r, gate)
				if scenario == "wrong_row" {
					s.RuleIndex++
				}
				return s
			})
			m := &C.Metadata{NetWork: C.TCP, Type: C.INNER, Host: "fixed.example", DstPort: 443}
			if scenario == "special_proxy" {
				m.SpecialProxy = "DIRECT"
			}
			if scenario == "local" {
				m.DstIP = netip.MustParseAddr("10.0.0.1")
			}
			selected, actualRule, err := resolveMetadata(m)
			want := original
			if scenario == "matched" || scenario == "unmatched" || scenario == "allow_before_deny" {
				want = candidate
			}
			if scenario == "reject" {
				want = reject
			}
			if scenario == "group_reject" {
				if selected != group {
					t.Fatalf("native rejecting group changed: %v", selected)
				}
			} else if err != nil || selected != want {
				t.Fatalf("selected=%v want=%v err=%v metadata=%+v", selected, want, err, m)
			}
			if scenario == "unmatched" && (actualRule != nil || m.RouteRuleIndexKnown || m.RouteRuleSpace != "" || m.RouteMatchedAdapterDisposition != "route") {
				t.Fatal("unmatched fixed forged an original catalog row or lost the native outlet")
			}
			if scenario == "allow_before_deny" && actualRule.RuleType() != C.Domain {
				t.Fatal("later deny was promoted over original first match")
			}
			if want != candidate && m.RouteFixedAdmission != nil {
				t.Fatal("declined fixed ticket survived")
			}
		})
	}
}

func TestFixedAdmissionIsFlowBoundNonSerializedAndRechecked(t *testing.T) {
	for _, mutation := range []string{"current", "pure", "host", "port", "record", "source", "owner", "operation", "kind", "borrowed_labels", "serialized", "expired", "revoked", "panic", "udp_current", "udp_revoked"} {
		t.Run(mutation, func(t *testing.T) {
			network := C.TCP
			if strings.HasPrefix(mutation, "udp_") {
				network = C.UDP
			}
			f, gate := fixedDialFixture(t, network, successfulRouteDial("SECONDARY", nil))
			m := f.metadata.Clone()
			switch mutation {
			case "pure":
				m = m.Pure()
			case "host":
				m.Host = "other.example"
			case "port":
				m.DstPort++
			case "record":
				m.RouteFixedRecordID = "other-record"
			case "source":
				UpdateRules([]C.Rule{RC.NewMatch("REJECT")}, nil, nil)
			case "owner":
				m.RouteOwnerEpoch = "another-owner"
			case "operation":
				m.RouteFixedOperationIdentitySHA256 = "sha256:" + strings.Repeat("f", 64)
			case "kind":
				m.RouteSelectionKind = "temporary"
			case "borrowed_labels":
				m.RouteFixedAdmission = gate
			case "serialized":
				encoded, err := json.Marshal(m)
				if err != nil {
					t.Fatal(err)
				}
				// Metadata's public NetWork is marshal-only; inspect the wire
				// object and reconstruct labels without claiming a full roundtrip.
				var wire map[string]any
				if err := json.Unmarshal(encoded, &wire); err != nil {
					t.Fatal(err)
				}
				if wire["routeFixedRecordId"] != m.RouteFixedRecordID || wire["RouteFixedAdmission"] != nil || wire["routeFixedAdmission"] != nil {
					t.Fatal("fixed capability leaked to JSON")
				}
				m.RouteFixedAdmission = nil
			case "expired":
				m.RoutePlanValidUntilUnixMS = time.Now().Add(-time.Second).UnixMilli()
			case "revoked", "udp_revoked":
				gate.live.Store(false)
			case "panic":
				gate.panicOnUse = true
			}
			err := admitRouteCatalogDial(context.Background(), m, f.primary)
			allowed := mutation == "current" || mutation == "pure" || mutation == "udp_current"
			if allowed && err != nil || !allowed && !errors.Is(err, errRouteCatalogDialRevoked) {
				t.Fatalf("admission=%v allowed=%t", err, allowed)
			}
			if err := admitRouteCatalogDial(context.Background(), m, f.original); !errors.Is(err, errRouteCatalogDialRevoked) {
				t.Fatal("fixed borrowed by original/different candidate")
			}
		})
	}
}

func TestFixedRetryRevocationDoesNotCreateUnattemptedObservations(t *testing.T) {
	var calls, observations atomic.Int32
	var gate *fixedTestAdmission
	f, g := fixedDialFixture(t, C.TCP, func(context.Context, *C.Metadata) (C.Conn, error) {
		calls.Add(1)
		gate.live.Store(false)
		return nil, syscall.ECONNREFUSED
	})
	gate = g
	if err := SetRouteAttemptObserver(func(RouteAttemptObservation) { observations.Add(1) }); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(ClearRouteAttemptObserver)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	conn, _, _, err := dialTCPRoutePlan(ctx, f.primary, f.metadata, func(C.Proxy, error) {})
	if conn != nil || !errors.Is(err, errRouteCatalogDialRevoked) || calls.Load() != 1 || observations.Load() != 3 || len(f.metadata.RoutePlanFailedAdapters) != 0 {
		t.Fatalf("retry crossed revoked fixed operation: err=%v calls=%d observations=%d", err, calls.Load(), observations.Load())
	}
}

func TestFixedLateLocalRestoresOriginalWithoutDroppingSourceDeadline(t *testing.T) {
	for _, change := range []string{"current", "revoked_fixed", "source_changed", "expired", "original_reject"} {
		t.Run(change, func(t *testing.T) {
			f, gate := fixedDialFixture(t, C.TCP, successfulRouteDial("SECONDARY", nil))
			m := f.metadata.Pure()
			identity, source, deadline := m.RouteTargetIdentity(), m.RouteAuthorityEpoch, m.RoutePlanValidUntilUnixMS
			m.DstIP = netip.MustParseAddr("192.168.1.7")
			if change == "revoked_fixed" {
				gate.live.Store(false)
			}
			if change == "source_changed" {
				UpdateRules([]C.Rule{RC.NewMatch("REJECT")}, nil, nil)
			}
			if change == "expired" {
				m.RoutePlanValidUntilUnixMS = time.Now().Add(-time.Second).UnixMilli()
			}
			if change == "original_reject" {
				f.original.set(f.reject)
			}
			if err := admitRouteCatalogDial(context.Background(), m, f.primary); !errors.Is(err, errRouteCatalogDialRevoked) {
				t.Fatal("fixed candidate started with late local address")
			}
			selected, err := retainRouteCatalogLocalOriginal(context.Background(), m, f.primary)
			if change == "current" || change == "revoked_fixed" {
				if err != nil || selected != f.original || m.RouteSelectionKind != "" || m.RouteFixedAdmission != nil || m.RouteFixedRecordID != "" ||
					m.RouteFixedExecutionIdentitySHA256 != "" || m.RouteFixedOperationIdentitySHA256 != "" || m.RouteCatalogIdentitySHA256 != "" || m.RoutePlanIdentity != "" || m.RoutePlanGeneration != 0 ||
					!m.RoutePlanEnforced || !m.RoutePlanSourceBound || m.RoutePlanValidUntilUnixMS != deadline || m.RouteAuthorityEpoch != source || m.RouteTargetIdentity() != identity {
					t.Fatalf("local original lost authentic publication: selected=%v err=%v metadata=%+v", selected, err, m)
				}
				if err := admitRouteCatalogDial(context.Background(), m, selected); err != nil {
					t.Fatalf("current original blocked: %v", err)
				}
				UpdateRules([]C.Rule{RC.NewMatch("REJECT")}, nil, nil)
				if err := admitRouteCatalogDial(context.Background(), m, selected); !errors.Is(err, errRouteCatalogDialRevoked) {
					t.Fatal("restored original escaped publication fence")
				}
			} else if !errors.Is(err, errRouteCatalogDialRevoked) {
				t.Fatalf("unsafe original restoration: %v", err)
			}
		})
	}
}

func TestFixedShapeDoesNotBorrowAutomaticOrTargetPermissions(t *testing.T) {
	base := fixedTestSelection(RouteResolution{}, &fixedTestAdmission{})
	base.NativeEpoch = 1 // This test exercises shape only, not source admission.
	if !validRouteOperationSelection(base) {
		t.Fatal("valid fixed shape declined")
	}
	boundary := base
	boundary.FixedRecordID = strings.Repeat("r", 256)
	if !validRouteOperationSelection(boundary) {
		t.Fatal("existing portable-backup 256-byte record ID was rejected")
	}
	for _, mutation := range []string{"observe", "empty_record", "record_space", "record_long", "record_control", "operation", "template", "scope", "temporary", "persistent", "secondary", "fallback", "hedge", "grantless_kind"} {
		t.Run(mutation, func(t *testing.T) {
			s := base
			switch mutation {
			case "observe":
				s.Enforce = false
			case "empty_record":
				s.FixedRecordID = ""
			case "record_space":
				s.FixedRecordID = " record"
			case "record_long":
				s.FixedRecordID = strings.Repeat("r", 257)
			case "record_control":
				s.FixedRecordID = "record\n"
			case "operation":
				s.FixedOperationIdentitySHA256 = s.CatalogIdentitySHA256
			case "template":
				s.TemplateIdentitySHA256 = s.PlanIdentitySHA256
			case "scope":
				s.TargetEpoch = 1
			case "temporary":
				s.TemporaryRecordID = "ttr1:" + strings.Repeat("c", 32)
			case "persistent":
				s.PersistentRecordRevision = 1
			case "secondary":
				s.SecondaryAdapter = "OTHER"
			case "fallback":
				s.FallbackAdapters = []string{"OTHER"}
			case "hedge":
				s.HedgeDelayMS = 10
			case "grantless_kind":
				s.SelectionKind = ""
			}
			if validRouteOperationSelection(s) {
				t.Fatal("mixed permission accepted")
			}
		})
	}
}
