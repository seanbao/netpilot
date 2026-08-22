package runtimecatalog

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"testing"
)

// These port fixtures check exact current transport, not native provenance,
// actual matching, consent, enhanced sockets or Android.
func refreezeRuleDescriptorPage(t *testing.T, header, page *string, raw string, count uint32) {
	t.Helper()
	var h catalogHeaderWire
	if err := json.Unmarshal([]byte(*header), &h); err != nil {
		t.Fatal(err)
	}
	*page = raw
	digest := sha256.Sum256([]byte(raw))
	h.TotalPageBytes, h.BindingCount = uint32(len(raw)), count
	h.Pages[0].Count, h.Pages[0].SizeBytes, h.Pages[0].SHA256 = count, uint32(len(raw)), "sha256:"+hex.EncodeToString(digest[:])
	b, err := json.Marshal(h)
	if err != nil {
		t.Fatal(err)
	}
	*header = string(b)
}

func TestTrustedReaderRequiresCurrentNativeRuleDescriptors(t *testing.T) {
	for name, alter := range map[string]func(string) string{
		"missing_ordinal": func(s string) string { return strings.Replace(s, `"binding_ordinal":0,`, "", 1) },
		"null_ordinal":    func(s string) string { return strings.Replace(s, `"binding_ordinal":0`, `"binding_ordinal":null`, 1) },
		"wrong_ordinal":   func(s string) string { return strings.Replace(s, `"binding_ordinal":0`, `"binding_ordinal":1`, 1) },
		"missing_kind":    func(s string) string { return strings.Replace(s, `"rule_kind":"Domain",`, "", 1) },
		"null_kind":       func(s string) string { return strings.Replace(s, `"rule_kind":"Domain"`, `"rule_kind":null`, 1) },
		"invented_kind": func(s string) string {
			return strings.Replace(s, `"rule_kind":"Domain"`, `"rule_kind":"native_rule"`, 1)
		},
		"match_mislabeled_concrete": func(s string) string {
			s = strings.Replace(s, `"rule_kind":"Domain"`, `"rule_kind":"Match"`, 1)
			return strings.Replace(s, `"rule_value":"example.com"`, `"rule_value":""`, 1)
		},
		"concrete_mislabeled_fallback": func(s string) string {
			return strings.Replace(s, `"resolution_kind":"concrete_rule"`, `"resolution_kind":"profile_fallback"`, 1)
		},
		"missing_value": func(s string) string { return strings.Replace(s, `"rule_value":"example.com",`, "", 1) },
		"null_value":    func(s string) string { return strings.Replace(s, `"rule_value":"example.com"`, `"rule_value":null`, 1) },
		"empty_domain":  func(s string) string { return strings.Replace(s, `"rule_value":"example.com"`, `"rule_value":""`, 1) },
		"control_value": func(s string) string {
			return strings.Replace(s, `"rule_value":"example.com"`, `"rule_value":"example\u0000.com"`, 1)
		},
		"missing_known": func(s string) string { return strings.Replace(s, `"rule_descriptor_known":true,`, "", 1) },
		"null_known": func(s string) string {
			return strings.Replace(s, `"rule_descriptor_known":true`, `"rule_descriptor_known":null`, 1)
		},
		"unknown_with_asserted_descriptor": func(s string) string {
			return strings.Replace(s, `"rule_descriptor_known":true`, `"rule_descriptor_known":false`, 1)
		},
		"duplicate_known": func(s string) string {
			return strings.Replace(s, `"rule_descriptor_known":true`, `"rule_descriptor_known":false,"rule_descriptor_known":true`, 1)
		},
		"folded_duplicate_known": func(s string) string {
			return strings.Replace(s, `"rule_descriptor_known":true`, `"rule_descriptor_known":false,"RULE_DESCRIPTOR_KNOWN":true`, 1)
		},
		"single_case_alias": func(s string) string {
			return strings.Replace(s, `"rule_descriptor_known":true`, `"RULE_DESCRIPTOR_KNOWN":true`, 1)
		},
		"single_unicode_fold_alias": func(s string) string {
			return strings.Replace(s, `"schema_version":2`, `"ſchema_version":2`, 1)
		},
		"escaped_unicode_fold_alias": func(s string) string {
			return strings.Replace(s, `"schema_version":2`, `"\u017fchema_version":2`, 1)
		},
		"unicode_fold_duplicate": func(s string) string {
			return strings.Replace(s, `"schema_version":2`, `"ſchema_version":1,"schema_version":2`, 1)
		},
		"missing_dependencies": func(s string) string {
			return strings.Replace(s, `,"dependencies":[]`, "", 1)
		},
		"null_dependencies": func(s string) string {
			return strings.Replace(s, `"dependencies":[]`, `"dependencies":null`, 1)
		},
		"duplicate_ordinal": func(s string) string {
			return strings.Replace(s, `"binding_ordinal":0`, `"binding_ordinal":1,"binding_ordinal":0`, 1)
		},
		"old_page": func(s string) string { return strings.Replace(s, `"schema_version":2`, `"schema_version":1`, 1) },
	} {
		t.Run(name, func(t *testing.T) {
			r, _, header, page, _ := readerFixture(t)
			refreezeRuleDescriptorPage(t, header, page, alter(*page), 1)
			if _, err := r.ReadRuntimeRouteCatalog(context.Background()); err == nil {
				t.Fatal("invalid descriptor accepted with a fresh matching page hash")
			}
			if r.capture != nil {
				t.Fatal("rejected current descriptor retained an accepted capture")
			}
		})
	}
	for _, name := range []string{"old_header", "duplicate_header_version"} {
		t.Run(name, func(t *testing.T) {
			r, _, header, _, _ := readerFixture(t)
			if name == "old_header" {
				*header = strings.Replace(*header, `"schema_version":2`, `"schema_version":1`, 1)
			} else {
				*header = strings.Replace(*header, `"schema_version":2`, `"schema_version":1,"schema_version":2`, 1)
			}
			if _, err := r.ReadRuntimeRouteCatalog(context.Background()); err == nil {
				t.Fatal("old or ambiguous header accepted")
			}
		})
	}
}

func TestTrustedReaderPreservesActualRuleValueAndGlobalBindingOrdinal(t *testing.T) {
	r, _, header, page, begins := readerFixture(t)
	var wire map[string]json.RawMessage
	if err := json.Unmarshal([]byte(*page), &wire); err != nil {
		t.Fatal(err)
	}
	var rows []map[string]any
	if err := json.Unmarshal(wire["rows"], &rows); err != nil {
		t.Fatal(err)
	}
	rows[0]["rule_kind"], rows[0]["rule_value"] = "SubRules", "(DOMAIN-SUFFIX,example.com)"
	second := map[string]any{}
	for key, value := range rows[0] {
		second[key] = value
	}
	second["binding_ordinal"], second["original_adapter"], second["adapter_kind"], second["adapter_is_group"] = 1, "GROUP", "Selector", true
	encodedRows, _ := json.Marshal(append(rows, second))
	wire["rows"] = encodedRows
	raw, _ := json.Marshal(wire)
	refreezeRuleDescriptorPage(t, header, page, string(raw), 2)
	capture, err := r.ReadRuntimeRouteCatalog(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(capture.Rules) != 2 || capture.Rules[0].RuleIndex != capture.Rules[1].RuleIndex ||
		capture.Rules[0].BindingOrdinal != 0 || capture.Rules[1].BindingOrdinal != 1 ||
		capture.Rules[1].OriginalAdapter != "GROUP" || capture.Rules[1].RuleValue != "(DOMAIN-SUFFIX,example.com)" || !capture.Rules[1].RuleDescriptorKnown {
		t.Fatal("multi-output rule lost exact payload or collapsed occurrence into RuleIndex")
	}
	capture.Rules[1].RuleValue = "caller predicate"
	again, err := r.ReadRuntimeRouteCatalog(context.Background())
	if err != nil || again.Rules[1].RuleValue != "(DOMAIN-SUFFIX,example.com)" || *begins != 1 {
		t.Fatal("reader mutation or implicit recapture")
	}
}

func TestTrustedReaderDuplicateScanIsBounded(t *testing.T) {
	for _, raw := range []string{`{"outer":{"a":1,"a":2}}`, `{"a":1} {"b":2}`, strings.Repeat("[", 66) + "0" + strings.Repeat("]", 66)} {
		if err := validateNativeCatalogJSONKeys(raw); err == nil {
			t.Fatal("ambiguous or over-depth native JSON accepted")
		}
	}
	if err := validateNativeCatalogJSONKeys(`{"a":[{"a":1},{"a":2}],"b":{"a":3}}`); err != nil {
		t.Fatal("independent object keys treated as duplicate:", err)
	}
}

func TestTrustedReaderRejectsOversizedPageBeforeHashing(t *testing.T) {
	r, _, _, page, _ := readerFixture(t)
	*page = strings.Repeat(" ", readMaxPageBytes+1)
	if _, err := r.ReadRuntimeRouteCatalog(context.Background()); err == nil || r.capture != nil {
		t.Fatal("oversized native page accepted or retained")
	}
}
