package runtimecatalog

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/seanbao/netpilot/internal/appservice"
)

// Private port fixtures exercise transport/typed validation, not native group
// provenance, user confirmation, installed execution or successful granted I/O.
type enhancementReaderFixture struct {
	r             *nativeRuntimeCatalogReader
	parent        appservice.RuntimeCatalogCapture
	header        enhancementHeaderWire
	rows          []appservice.RuntimeEnhancementObject
	raw           string
	pages         map[int32]string
	begins        int
	expired       bool
	owner         *string
	catalogHeader *string
}

func enhancementFixtureLeaf(i int, name, kind, direction string) appservice.RuntimeEnhancementObject {
	return appservice.RuntimeEnhancementObject{ObjectID: fmt.Sprintf("n%d", i), Name: name, Kind: kind,
		RuntimeIdentity: fmt.Sprintf("rn1:%032x", i+1), Complete: true, ConfigurationSHA256: "sha256:" + strings.Repeat("a", 64),
		Direction: direction, TCP: true, UDP: true, AddressFamily: "any", EffectiveMembers: []string{}, Providers: []appservice.RuntimeEnhancementProvider{}}
}

func enhancementFixtureGroup(i int, name, kind, mode, selected string, members []string, fallback string) appservice.RuntimeEnhancementObject {
	return appservice.RuntimeEnhancementObject{ObjectID: fmt.Sprintf("n%d", i), Name: name, Kind: kind,
		RuntimeIdentity: fmt.Sprintf("rn1:%032x", i+1), Complete: true, Direction: "unknown", AddressFamily: "unknown", IsGroup: true,
		Strategy: "native-policy-fixture", SelectionMode: mode, RawSelected: selected, SettingsSHA256: "sha256:" + strings.Repeat("b", 64),
		EffectiveMembers: members, Providers: []appservice.RuntimeEnhancementProvider{{Name: "inline", Type: "Proxy", Vehicle: "Inline", Version: 1, AuthorityTracked: true}}, EmptyFallbackID: fallback}
}

func refreezeEnhancementFixture(rows []appservice.RuntimeEnhancementObject, roots []appservice.RuntimeEnhancementRoot) string {
	indexes := map[string]int{}
	for i := range rows {
		indexes[rows[i].ObjectID] = i
	}
	seen := map[int]bool{}
	var freeze func(int)
	freeze = func(i int) {
		if seen[i] {
			return
		}
		seen[i] = true
		r := &rows[i]
		members, dependencies := []string{}, []string{}
		for _, id := range r.EffectiveMembers {
			j := indexes[id]
			freeze(j)
			members = append(members, rows[j].SemanticSHA256)
		}
		for _, id := range []string{r.EmptyFallbackID, r.DialerObjectID} {
			if id != "" {
				j := indexes[id]
				freeze(j)
				dependencies = append(dependencies, rows[j].SemanticSHA256)
			}
		}
		if r.IsGroup {
			r.MemberSetSHA256 = enhancementDigest(struct {
				Domain  string
				Ordered []string
			}{"mihomo-route-ordered-members-v1", members})
		}
		r.SemanticSHA256 = enhancementDigest(struct {
			Domain, Name, Kind, Config, Settings, Members string
			Complete                                      bool
			Dependencies                                  []string
		}{
			"mihomo-route-object-v1", r.Name, r.Kind, r.ConfigurationSHA256, r.SettingsSHA256, r.MemberSetSHA256, r.Complete, dependencies})
	}
	values := []struct{ Name, Semantic string }{}
	for _, root := range roots {
		i := indexes[root.ObjectID]
		freeze(i)
		values = append(values, struct{ Name, Semantic string }{root.Name, rows[i].SemanticSHA256})
	}
	return enhancementDigest(struct {
		Domain string
		Roots  any
	}{"mihomo-route-native-graph-v1", values})
}

func newEnhancementReaderFixture(t *testing.T) *enhancementReaderFixture {
	t.Helper()
	r, owner, catalogHeader, _, _ := readerFixture(t)
	parent, err := r.ReadRuntimeRouteCatalog(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	f := &enhancementReaderFixture{r: r, parent: parent, owner: owner, catalogHeader: catalogHeader}
	f.rows = []appservice.RuntimeEnhancementObject{
		enhancementFixtureGroup(0, "AUTO", "URLTest", "native_auto", "", []string{"n1", "n2"}, "n3"),
		enhancementFixtureLeaf(1, "node-a", "Vless", "proxy"),
		enhancementFixtureGroup(2, "NESTED", "Selector", "selector", "DIRECT", []string{"n3"}, "n3"),
		enhancementFixtureLeaf(3, "DIRECT", "Direct", "direct"),
	}
	f.header = enhancementHeaderWire{SchemaVersion: 1, CaptureID: strings.Repeat("1", 32), CatalogCaptureID: parent.CaptureID,
		Source:         enhancementSourceWire{parent.Publication.NativeEpoch, parent.Publication.RuleRevision, parent.Publication.ProxyRevision},
		ArtifactSHA256: parent.Publication.ArtifactSHA256, RuntimeToken: strings.Repeat("c", 32), OwnerEpoch: parent.Publication.OwnerEpoch,
		Mode: "rule", IssuedAtUnixMS: 1_800_000_000_000, ValidUntilUnixMS: 1_800_000_030_000,
		ObjectCount: uint32(len(f.rows)), Complete: true, Roots: []appservice.RuntimeEnhancementRoot{{Name: "AUTO", ObjectID: "n0"}}}
	f.header.SemanticSHA256 = refreezeEnhancementFixture(f.rows, f.header.Roots)
	f.encode()
	r.port.InspectionBegin = func(id string) (string, error) {
		f.begins++
		if id != f.parent.CaptureID {
			return "", appservice.ErrRuntimeCatalogSource
		}
		return f.raw, nil
	}
	r.port.InspectionPage = func(id string, offset int32) (string, error) {
		if id != f.header.CaptureID || f.expired {
			return "", appservice.ErrRuntimeCatalogSource
		}
		raw, ok := f.pages[offset]
		if !ok {
			return "", appservice.ErrRuntimeCatalogSource
		}
		return raw, nil
	}
	r.port.InspectionValidate = func(id, parentID string) (string, error) {
		if id != f.header.CaptureID || parentID != f.parent.CaptureID || f.expired {
			return "", appservice.ErrRuntimeCatalogSource
		}
		return f.raw, nil
	}
	return f
}

func (f *enhancementReaderFixture) encode() {
	f.pages = map[int32]string{}
	f.header.Pages = []enhancementPageDescriptor{}
	f.header.TotalPageBytes = 0
	for offset := 0; offset < len(f.rows); offset += 2 {
		page := enhancementPageWire{SchemaVersion: 1, CaptureID: f.header.CaptureID, Offset: uint32(offset), Rows: f.rows[offset:min(offset+2, len(f.rows))]}
		b, _ := json.Marshal(page)
		f.pages[int32(offset)] = string(b)
		f.header.Pages = append(f.header.Pages, enhancementPageDescriptor{Offset: uint32(offset), Count: uint32(len(page.Rows)), SizeBytes: uint32(len(b)), SHA256: enhancementDigestBytes(b)})
		f.header.TotalPageBytes += uint32(len(b))
	}
	f.headerOnly()
}

func (f *enhancementReaderFixture) headerOnly() { b, _ := json.Marshal(f.header); f.raw = string(b) }

func (f *enhancementReaderFixture) read() (appservice.RuntimeEnhancementCapture, error) {
	return f.r.ReadRuntimeEnhancementCapture(context.Background(), f.parent.CaptureID, f.parent.Publication)
}

func TestTrustedEnhancementReaderPreservesOrderedNestedFactsAndDeepCopies(t *testing.T) {
	f := newEnhancementReaderFixture(t)
	got, err := f.read()
	if err != nil {
		t.Fatal(err)
	}
	if got.CatalogCaptureID != f.parent.CaptureID || got.CaptureID != f.header.CaptureID || got.Publication != f.parent.Publication ||
		got.IssuedAtUnixMS != f.header.IssuedAtUnixMS || got.ValidUntilUnixMS != f.header.ValidUntilUnixMS ||
		!reflect.DeepEqual(got.Objects, f.rows) || !reflect.DeepEqual(got.Roots, f.header.Roots) {
		t.Fatal("typed source, ordered members or nested manual lock was lost")
	}
	if got.Objects[0].Direction != "unknown" || got.Objects[0].TCP || got.Objects[0].UDP || got.Objects[2].RawSelected != "DIRECT" {
		t.Fatal("group was selected or leaf capabilities fabricated")
	}
	got.Objects[0].EffectiveMembers[0] = "caller-edit"
	got.Objects[0].Providers[0].Version = 900
	got.Roots[0].Name = "caller-edit"
	got.IssuedAtUnixMS = 1
	got.ValidUntilUnixMS = 2
	again, err := f.read()
	if err != nil || again.IssuedAtUnixMS != f.header.IssuedAtUnixMS || again.ValidUntilUnixMS != f.header.ValidUntilUnixMS ||
		!reflect.DeepEqual(again.Objects, f.rows) || !reflect.DeepEqual(again.Roots, f.header.Roots) || f.begins != 1 {
		t.Fatal("aliased or implicitly recaptured observation", err)
	}
	if err := f.r.ValidateRuntimeEnhancementCapture(context.Background(), again.CaptureID, again.CatalogCaptureID, again.Publication); err != nil {
		t.Fatal(err)
	}
}

func TestTrustedEnhancementReaderRejectsMalformedCurrentGraphAndManifest(t *testing.T) {
	cases := map[string]func(*enhancementReaderFixture){
		"missing_issued_time": func(f *enhancementReaderFixture) {
			f.raw = strings.Replace(f.raw, `"issued_at_unix_ms":1800000000000,`, "", 1)
		},
		"missing_deadline": func(f *enhancementReaderFixture) {
			f.raw = strings.Replace(f.raw, `"valid_until_unix_ms":1800000030000,`, "", 1)
		},
		"old_shape_missing_times": func(f *enhancementReaderFixture) {
			f.raw = strings.Replace(f.raw, `"issued_at_unix_ms":1800000000000,`, "", 1)
			f.raw = strings.Replace(f.raw, `"valid_until_unix_ms":1800000030000,`, "", 1)
		},
		"zero_issued_time":     func(f *enhancementReaderFixture) { f.header.IssuedAtUnixMS = 0; f.headerOnly() },
		"negative_issued_time": func(f *enhancementReaderFixture) { f.header.IssuedAtUnixMS = -1; f.headerOnly() },
		"zero_deadline":        func(f *enhancementReaderFixture) { f.header.ValidUntilUnixMS = 0; f.headerOnly() },
		"negative_deadline":    func(f *enhancementReaderFixture) { f.header.ValidUntilUnixMS = -1; f.headerOnly() },
		"empty_duration":       func(f *enhancementReaderFixture) { f.header.ValidUntilUnixMS = f.header.IssuedAtUnixMS; f.headerOnly() },
		"reversed_duration": func(f *enhancementReaderFixture) {
			f.header.ValidUntilUnixMS = f.header.IssuedAtUnixMS - 1
			f.headerOnly()
		},
		"overlong_duration":         func(f *enhancementReaderFixture) { f.header.ValidUntilUnixMS++; f.headerOnly() },
		"maximum_deadline_overflow": func(f *enhancementReaderFixture) { f.header.ValidUntilUnixMS = 1<<63 - 1; f.headerOnly() },
		"malformed_time_type": func(f *enhancementReaderFixture) {
			f.raw = strings.Replace(f.raw, `"issued_at_unix_ms":1800000000000`, `"issued_at_unix_ms":"1800000000000"`, 1)
		},
		"duplicate_object_id":    func(f *enhancementReaderFixture) { f.rows[1].ObjectID = "n0"; f.encode() },
		"duplicate_runtime_uuid": func(f *enhancementReaderFixture) { f.rows[1].RuntimeIdentity = f.rows[3].RuntimeIdentity; f.encode() },
		"invalid_runtime_uuid":   func(f *enhancementReaderFixture) { f.rows[1].RuntimeIdentity = "node-a"; f.encode() },
		"missing_member":         func(f *enhancementReaderFixture) { f.rows[0].EffectiveMembers[0] = "n99"; f.encode() },
		"nested_cycle":           func(f *enhancementReaderFixture) { f.rows[2].EffectiveMembers = []string{"n0"}; f.encode() },
		"ordered_members_tamper": func(f *enhancementReaderFixture) { f.rows[0].EffectiveMembers = []string{"n2", "n1"}; f.encode() },
		"ordered_rows_tamper":    func(f *enhancementReaderFixture) { f.rows[1], f.rows[2] = f.rows[2], f.rows[1]; f.encode() },
		"root_order": func(f *enhancementReaderFixture) {
			f.header.Roots = []appservice.RuntimeEnhancementRoot{{Name: "Z", ObjectID: "n3"}, {Name: "AUTO", ObjectID: "n0"}}
			f.headerOnly()
		},
		"duplicate_root": func(f *enhancementReaderFixture) {
			f.header.Roots = append(f.header.Roots, f.header.Roots[0])
			f.headerOnly()
		},
		"missing_root_ref": func(f *enhancementReaderFixture) { f.header.Roots[0].ObjectID = "n99"; f.headerOnly() },
		"unreachable_objects": func(f *enhancementReaderFixture) {
			f.header.Roots = []appservice.RuntimeEnhancementRoot{}
			f.headerOnly()
		},
		"false_complete_header":   func(f *enhancementReaderFixture) { f.header.Complete = false; f.headerOnly() },
		"incomplete_object_count": func(f *enhancementReaderFixture) { f.header.IncompleteObjectCount = 1; f.headerOnly() },
		"false_complete_row":      func(f *enhancementReaderFixture) { f.rows[1].Complete = false; f.encode() },
		"unknown_complete_kind": func(f *enhancementReaderFixture) {
			f.rows[1].Kind = "Unrecognized"
			f.header.SemanticSHA256 = refreezeEnhancementFixture(f.rows, f.header.Roots)
			f.encode()
		},
		"fully_rehashed_wrong_direction": func(f *enhancementReaderFixture) {
			f.rows[1].Direction = "direct"
			f.header.SemanticSHA256 = refreezeEnhancementFixture(f.rows, f.header.Roots)
			f.encode()
		},
		"invalid_config_hash": func(f *enhancementReaderFixture) { f.rows[1].ConfigurationSHA256 = "name-is-not-identity"; f.encode() },
		"invalid_member_hash": func(f *enhancementReaderFixture) { f.rows[0].MemberSetSHA256 = "name-is-not-identity"; f.encode() },
		"changed_semantic_hash": func(f *enhancementReaderFixture) {
			f.header.SemanticSHA256 = "sha256:" + strings.Repeat("0", 64)
			f.headerOnly()
		},
		"invalid_provider":                func(f *enhancementReaderFixture) { f.rows[0].Providers[0].AuthorityTracked = false; f.encode() },
		"null_members":                    func(f *enhancementReaderFixture) { f.rows[0].EffectiveMembers = nil; f.encode() },
		"group_selected_capability_claim": func(f *enhancementReaderFixture) { f.rows[0].Direction = "proxy"; f.encode() },
		"unknown_family":                  func(f *enhancementReaderFixture) { f.rows[1].AddressFamily = "best-effort"; f.encode() },
		"missing_dialer": func(f *enhancementReaderFixture) {
			f.rows[1].DialerProxy = "not-a-root"
			f.rows[1].DialerObjectID = "n3"
			f.encode()
		},
		"header_schema": func(f *enhancementReaderFixture) { f.header.SchemaVersion = 2; f.headerOnly() },
		"catalog_id":    func(f *enhancementReaderFixture) { f.header.CatalogCaptureID = strings.Repeat("9", 32); f.headerOnly() },
		"owner_epoch": func(f *enhancementReaderFixture) {
			f.header.OwnerEpoch = "rm1:" + strings.Repeat("9", 32) + ":1"
			f.headerOnly()
		},
		"artifact": func(f *enhancementReaderFixture) {
			f.header.ArtifactSHA256 = "sha256:" + strings.Repeat("9", 64)
			f.headerOnly()
		},
		"runtime_token": func(f *enhancementReaderFixture) { f.header.RuntimeToken = strings.Repeat("9", 32); f.headerOnly() },
		"native_epoch":  func(f *enhancementReaderFixture) { f.header.Source.NativeEpoch++; f.headerOnly() },
		"rule_revision": func(f *enhancementReaderFixture) {
			f.header.Source.RuleRevision = "sha256:" + strings.Repeat("9", 64)
			f.headerOnly()
		},
		"proxy_revision": func(f *enhancementReaderFixture) {
			f.header.Source.ProxyRevision = "sha256:" + strings.Repeat("9", 64)
			f.headerOnly()
		},
		"page_offset": func(f *enhancementReaderFixture) { f.header.Pages[1].Offset = 1; f.headerOnly() },
		"page_count":  func(f *enhancementReaderFixture) { f.header.Pages[0].Count++; f.headerOnly() },
		"page_digest": func(f *enhancementReaderFixture) {
			f.header.Pages[0].SHA256 = "sha256:" + strings.Repeat("0", 64)
			f.headerOnly()
		},
		"object_count": func(f *enhancementReaderFixture) { f.header.ObjectCount++; f.headerOnly() },
		"unknown_header_field": func(f *enhancementReaderFixture) {
			f.raw = strings.TrimSuffix(f.raw, "}") + `,"caller_attestation":true}`
		},
		"duplicate_header_field": func(f *enhancementReaderFixture) {
			f.raw = strings.Replace(f.raw, `"complete":true`, `"complete":false,"complete":true`, 1)
		},
		"missing_scalar_field": func(f *enhancementReaderFixture) {
			f.raw = strings.Replace(f.raw, `"incomplete_object_count":0,`, "", 1)
		},
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			f := newEnhancementReaderFixture(t)
			change(f)
			if _, err := f.read(); err == nil || f.r.enhancementCapture != nil {
				t.Fatal("invalid inspection became trusted")
			}
		})
	}
}

func TestTrustedEnhancementReaderKeepsNativeTimeAndNeverRenewsCachedDeadline(t *testing.T) {
	for _, lifetime := range []int64{1, 29_999, 30_000} {
		t.Run(fmt.Sprint(lifetime), func(t *testing.T) {
			f := newEnhancementReaderFixture(t)
			f.header.ValidUntilUnixMS = f.header.IssuedAtUnixMS + lifetime
			f.headerOnly()
			capture, err := f.read()
			if err != nil || capture.IssuedAtUnixMS != f.header.IssuedAtUnixMS || capture.ValidUntilUnixMS != f.header.ValidUntilUnixMS {
				t.Fatal("native issuance was redated or deadline extended", err)
			}
			// Same capture labels with later timestamps cannot update the reader's
			// already frozen bytes, even if the replacement interval is valid.
			f.header.IssuedAtUnixMS++
			f.header.ValidUntilUnixMS++
			f.headerOnly()
			if err := f.r.ValidateRuntimeEnhancementCapture(context.Background(), capture.CaptureID, capture.CatalogCaptureID, capture.Publication); err == nil {
				t.Fatal("timestamp substitution renewed retained capture")
			}
			if _, err := f.read(); err == nil || f.begins != 1 {
				t.Fatal("stale capture was implicitly reacquired")
			}
		})
	}
}

func TestTrustedEnhancementReaderOwnerSourceRacesExpiryAndForeignLabels(t *testing.T) {
	for _, subject := range []string{"before_begin", "during_page", "during_validate", "expired", "foreign_labels", "missing_ports", "cancelled"} {
		t.Run(subject, func(t *testing.T) {
			f := newEnhancementReaderFixture(t)
			switch subject {
			case "before_begin":
				*f.owner = strings.Replace(*f.owner, strings.Repeat("a", 32), strings.Repeat("9", 32), 1)
			case "during_page":
				old := f.r.port.InspectionPage
				f.r.port.InspectionPage = func(id string, offset int32) (string, error) {
					raw, err := old(id, offset)
					*f.catalogHeader = strings.Replace(*f.catalogHeader, `"native_epoch":2`, `"native_epoch":3`, 1)
					return raw, err
				}
			case "during_validate":
				old := f.r.port.InspectionValidate
				f.r.port.InspectionValidate = func(id, parent string) (string, error) {
					raw, err := old(id, parent)
					*f.owner = strings.Replace(*f.owner, strings.Repeat("a", 32), strings.Repeat("9", 32), 1)
					return raw, err
				}
			case "expired":
				if _, err := f.read(); err != nil {
					t.Fatal(err)
				}
				f.expired = true
			case "foreign_labels":
				foreign := f.parent.Publication
				foreign.OwnerEpoch = "caller-owned"
				if _, err := f.r.ReadRuntimeEnhancementCapture(context.Background(), f.parent.CaptureID, foreign); err == nil || f.begins != 0 {
					t.Fatal("foreign expected label acquired native facts")
				}
				return
			case "missing_ports":
				f.r.port.InspectionValidate = nil
			case "cancelled":
				ctx, cancel := context.WithCancel(context.Background())
				cancel()
				if _, err := f.r.ReadRuntimeEnhancementCapture(ctx, f.parent.CaptureID, f.parent.Publication); !errors.Is(err, context.Canceled) || f.begins != 0 {
					t.Fatal("cancelled read began capture", err)
				}
				return
			}
			if _, err := f.read(); err == nil {
				t.Fatal("changed/expired/unavailable source accepted")
			}
			if subject == "expired" {
				if _, err := f.read(); err == nil || f.begins != 1 {
					t.Fatal("expired cached read auto-acquired a new slot")
				}
			}
		})
	}
	f := newEnhancementReaderFixture(t)
	got, err := f.read()
	if err != nil {
		t.Fatal(err)
	}
	if err := f.r.ValidateRuntimeEnhancementCapture(context.Background(), strings.Repeat("9", 32), got.CatalogCaptureID, got.Publication); err == nil {
		t.Fatal("foreign inspection ID verified")
	}
	if err := f.r.ValidateRuntimeEnhancementCapture(context.Background(), got.CaptureID, strings.Repeat("9", 32), got.Publication); err == nil {
		t.Fatal("foreign catalog ID verified")
	}
	if err := f.r.ValidateRuntimeEnhancementCapture(context.Background(), got.CaptureID, got.CatalogCaptureID, appservice.RuntimeCatalogPublication{}); err == nil {
		t.Fatal("foreign publication verified")
	}
	// No parent has been frozen by this reader; expected public labels alone
	// cannot initiate the optional native inspection read.
	f = newEnhancementReaderFixture(t)
	f.r.capture = nil
	if _, err := f.read(); err == nil || f.begins != 0 {
		t.Fatal("caller labels substituted for owned parent capture")
	}
	for _, value := range []string{"", "caller-owned", "rm1:" + strings.Repeat("0", 32) + ":1", "rm1:" + strings.Repeat("a", 32) + ":01", "rm1:" + strings.Repeat("a", 32) + ":9223372036854775808"} {
		if enhancementOwnerEpoch(value) {
			t.Fatal("invalid current native owner epoch accepted", value)
		}
	}
}

func TestTrustedEnhancementReaderLeafDirectionCategoriesRemainExact(t *testing.T) {
	for _, item := range []struct{ kind, direction string }{
		{"Direct", "direct"}, {"Compatible", "direct"}, {"Reject", "reject"}, {"RejectDrop", "reject"},
		{"Pass", "control"}, {"PassRule", "control"}, {"Rematch", "control"}, {"Dns", "control"}, {"Socks5", "proxy"},
	} {
		t.Run(item.kind, func(t *testing.T) {
			f := newEnhancementReaderFixture(t)
			f.rows = []appservice.RuntimeEnhancementObject{enhancementFixtureLeaf(0, "typed-leaf", item.kind, item.direction)}
			f.header.Roots = []appservice.RuntimeEnhancementRoot{{Name: "map-alias", ObjectID: "n0"}}
			f.header.ObjectCount = 1
			f.header.SemanticSHA256 = refreezeEnhancementFixture(f.rows, f.header.Roots)
			f.encode()
			if got, err := f.read(); err != nil || got.Objects[0].Direction != item.direction {
				t.Fatal("valid current leaf category lost", err)
			}
			f = newEnhancementReaderFixture(t)
			wrong := "direct"
			if item.direction == wrong {
				wrong = "proxy"
			}
			f.rows = []appservice.RuntimeEnhancementObject{enhancementFixtureLeaf(0, "typed-leaf", item.kind, wrong)}
			f.header.Roots = []appservice.RuntimeEnhancementRoot{{Name: "map-alias", ObjectID: "n0"}}
			f.header.ObjectCount = 1
			f.header.SemanticSHA256 = refreezeEnhancementFixture(f.rows, f.header.Roots)
			f.encode()
			if _, err := f.read(); err == nil {
				t.Fatal("rehashed kind/direction mismatch accepted")
			}
		})
	}
}

func TestTrustedEnhancementReaderDialerRootAliasesAndLongestDepth(t *testing.T) {
	f := newEnhancementReaderFixture(t)
	f.rows[1].DialerProxy, f.rows[1].DialerObjectID = "ALIAS", "n3"
	// Preserve native preorder when the proxy first visits its dialer leaf.
	f.rows[2], f.rows[3] = f.rows[3], f.rows[2]
	f.rows[2].ObjectID, f.rows[3].ObjectID = "n2", "n3"
	f.rows[0].EffectiveMembers = []string{"n1", "n3"}
	f.rows[0].EmptyFallbackID = "n2"
	f.rows[1].DialerObjectID = "n2"
	f.rows[3].EffectiveMembers = []string{"n2"}
	f.rows[3].EmptyFallbackID = "n2"
	f.header.Roots = []appservice.RuntimeEnhancementRoot{{Name: "ALIAS", ObjectID: "n2"}, {Name: "AUTO", ObjectID: "n0"}}
	// ALIAS sorts first, so a real native traversal assigns its leaf n0.
	order := []appservice.RuntimeEnhancementObject{f.rows[2], f.rows[0], f.rows[1], f.rows[3]}
	for i := range order {
		order[i].ObjectID = fmt.Sprintf("n%d", i)
	}
	order[1].EffectiveMembers = []string{"n2", "n3"}
	order[1].EmptyFallbackID = "n0"
	order[2].DialerObjectID = "n0"
	order[3].EffectiveMembers = []string{"n0"}
	order[3].EmptyFallbackID = "n0"
	f.rows = order
	f.header.Roots = []appservice.RuntimeEnhancementRoot{{Name: "ALIAS", ObjectID: "n0"}, {Name: "AUTO", ObjectID: "n1"}}
	f.header.SemanticSHA256 = refreezeEnhancementFixture(f.rows, f.header.Roots)
	f.encode()
	if got, err := f.read(); err != nil || got.Objects[2].DialerProxy != "ALIAS" || got.Objects[0].Name != "DIRECT" {
		t.Fatal("actual root-map alias was rejected", err)
	}
	for _, edges := range []int{64, 65} {
		rows := []appservice.RuntimeEnhancementObject{}
		roots := []appservice.RuntimeEnhancementRoot{}
		for i := 0; i <= edges; i++ {
			row := enhancementFixtureLeaf(i, fmt.Sprintf("object-%03d", i), "Vless", "proxy")
			if i < edges {
				row.DialerProxy = fmt.Sprintf("root-%03d", i+1)
				row.DialerObjectID = fmt.Sprintf("n%d", i+1)
			}
			rows = append(rows, row)
			roots = append(roots, appservice.RuntimeEnhancementRoot{Name: fmt.Sprintf("root-%03d", i), ObjectID: row.ObjectID})
		}
		semantic := refreezeEnhancementFixture(rows, roots)
		capture := appservice.RuntimeEnhancementCapture{Objects: rows, Roots: roots, SemanticSHA256: semantic}
		err := validateEnhancementGraph(capture)
		if edges == 64 && err != nil || edges == 65 && !errors.Is(err, appservice.ErrRuntimeCatalogCapacity) {
			t.Fatal("longest shared/root path bound was not enforced", edges, err)
		}
	}
	// A shorter root visits and memoizes an entire depth64 chain first. A later
	// root adds one edge into that shared graph; "already visited" cannot waive
	// the longest depth65 path under the second root.
	rows := []appservice.RuntimeEnhancementObject{}
	roots := []appservice.RuntimeEnhancementRoot{{Name: "AA", ObjectID: "n0"}, {Name: "ZZ", ObjectID: "n65"}}
	for i := 0; i <= 65; i++ {
		row := enhancementFixtureLeaf(i, fmt.Sprintf("node-%03d", i), "Vless", "proxy")
		if i < 64 {
			row.DialerProxy, row.DialerObjectID = fmt.Sprintf("node-%03d", i+1), fmt.Sprintf("n%d", i+1)
		} else if i == 65 {
			row.DialerProxy, row.DialerObjectID = "AA", "n0"
		}
		rows = append(rows, row)
	}
	for i := 1; i <= 64; i++ {
		roots = append(roots, appservice.RuntimeEnhancementRoot{Name: fmt.Sprintf("node-%03d", i), ObjectID: fmt.Sprintf("n%d", i)})
	}
	semantic := refreezeEnhancementFixture(rows, roots)
	if err := validateEnhancementGraph(appservice.RuntimeEnhancementCapture{Objects: rows, Roots: roots, SemanticSHA256: semantic}); !errors.Is(err, appservice.ErrRuntimeCatalogCapacity) {
		t.Fatal("shared memoized suffix bypassed depth64 capacity", err)
	}
}

func TestTrustedEnhancementReaderCapacityFailsWithoutRepairOrPublication(t *testing.T) {
	for _, subject := range []string{"objects", "bytes", "page_bytes", "pages", "members", "providers", "edges"} {
		t.Run(subject, func(t *testing.T) {
			f := newEnhancementReaderFixture(t)
			switch subject {
			case "objects":
				f.header.ObjectCount = enhancementMaxObjects + 1
				f.headerOnly()
			case "bytes":
				f.header.TotalPageBytes = ^uint32(0)
				f.headerOnly()
			case "page_bytes":
				f.r.port.InspectionPage = func(string, int32) (string, error) { return strings.Repeat(" ", readMaxPageBytes+1), nil }
			case "pages":
				f.header.Pages = make([]enhancementPageDescriptor, readMaxPages+1)
				f.headerOnly()
			case "members":
				f.rows[0].EffectiveMembers = make([]string, enhancementMaxMembers+1)
				for i := range f.rows[0].EffectiveMembers {
					f.rows[0].EffectiveMembers[i] = "n1"
				}
				f.encode()
			case "providers":
				f.rows[0].Providers = make([]appservice.RuntimeEnhancementProvider, enhancementMaxProviders+1)
				f.encode()
			case "edges":
				f.rows = []appservice.RuntimeEnhancementObject{}
				f.header.Roots = []appservice.RuntimeEnhancementRoot{}
				for i := 0; i < 9; i++ {
					row := enhancementFixtureGroup(i, fmt.Sprintf("g%02d", i), "URLTest", "native_auto", "", make([]string, 4096), "n9")
					for j := range row.EffectiveMembers {
						row.EffectiveMembers[j] = "n9"
					}
					f.rows = append(f.rows, row)
					f.header.Roots = append(f.header.Roots, appservice.RuntimeEnhancementRoot{Name: row.Name, ObjectID: row.ObjectID})
				}
				f.rows = append(f.rows, enhancementFixtureLeaf(9, "DIRECT", "Direct", "direct"))
				f.header.ObjectCount = 10
				f.header.SemanticSHA256 = refreezeEnhancementFixture(f.rows, f.header.Roots)
				f.encode()
			}
			if _, err := f.read(); !errors.Is(err, appservice.ErrRuntimeCatalogCapacity) || f.r.enhancementCapture != nil {
				t.Fatal("capacity overflow became an observation")
			}
		})
	}
}
