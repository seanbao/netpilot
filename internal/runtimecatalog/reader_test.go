package runtimecatalog

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"testing"

	"github.com/seanbao/netpilot/internal/routing"
)

func readerFixture(t *testing.T) (*nativeRuntimeCatalogReader, *string, *string, *string, *int) {
	t.Helper()
	sha := func(c string) string { return "sha256:" + strings.Repeat(c, 64) }
	ownerBytes, _ := json.Marshal(catalogOwnerWire{OwnerEpoch: "rm1:" + strings.Repeat("a", 32) + ":1", ArtifactSHA256: sha("b"), RuntimeToken: strings.Repeat("c", 32)})
	owner := string(ownerBytes)
	page := `{"schema_version":2,"capture_id":"` + strings.Repeat("d", 32) + `","offset":0,"rows":[{"binding_ordinal":0,"rule_kind":"Domain","rule_value":"example.com","rule_descriptor_known":true,"rule_space":"main","rule_index":0,"rule_fingerprint":"` + sha("e") + `","resolution_kind":"concrete_rule","original_adapter":"DIRECT","adapter_kind":"Direct","adapter_is_group":false,"disposition":"route","disabled":false,"dependencies":[]}]}`
	h := catalogHeaderWire{SchemaVersion: readSchemaVersion, CaptureID: strings.Repeat("d", 32), ArtifactSHA256: sha("b"), RuntimeToken: strings.Repeat("c", 32), Mode: "rule", RuleObjectCount: 1, BindingCount: 1, Complete: true, TotalPageBytes: uint32(len(page))}
	h.Source.NativeEpoch, h.Source.RuleRevision, h.Source.ProxyRevision = 2, sha("e"), sha("f")
	digest := sha256.Sum256([]byte(page))
	h.Pages = append(h.Pages, struct {
		Offset    uint32 `json:"offset"`
		Count     uint32 `json:"count"`
		SizeBytes uint32 `json:"size_bytes"`
		SHA256    string `json:"sha256"`
	}{Count: 1, SizeBytes: uint32(len(page)), SHA256: "sha256:" + hex.EncodeToString(digest[:])})
	headerBytes, _ := json.Marshal(h)
	header := string(headerBytes)
	begins := 0
	r := NewReader(NativePort{Owner: func() (string, error) { return owner, nil }, Begin: func() (string, error) { begins++; return header, nil }, Page: func(string, int32) (string, error) { return page, nil }, Validate: func(string) (string, error) { return header, nil }}).(*nativeRuntimeCatalogReader)
	return r, &owner, &header, &page, &begins
}

func TestTrustedReaderFreezesOneActualCaptureAndRejectsOwnerChange(t *testing.T) {
	r, owner, _, _, begins := readerFixture(t)
	capture, err := r.ReadRuntimeRouteCatalog(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if capture.Publication.NativeEpoch != 2 || len(capture.Rules) != 1 || capture.Rules[0].RuleIndex != 0 || capture.Rules[0].OriginalAdapter != "DIRECT" ||
		capture.Rules[0].BindingOrdinal != 0 || capture.Rules[0].RuleKind != "Domain" || capture.Rules[0].RuleValue != "example.com" || !capture.Rules[0].RuleDescriptorKnown {
		t.Fatalf("actual source lost: %+v", capture)
	}
	capture.Rules[0].Dependencies = append(capture.Rules[0].Dependencies, routing.RouteCatalogDependency{Name: "caller-mutation"})
	again, err := r.ReadRuntimeRouteCatalog(context.Background())
	if err != nil || len(again.Rules[0].Dependencies) != 0 || *begins != 1 {
		t.Fatalf("implicit recapture or alias: %+v %v", again, err)
	}
	*owner = strings.Replace(*owner, strings.Repeat("a", 32), strings.Repeat("b", 32), 1)
	if err := r.ValidateRuntimeRouteCatalog(context.Background(), again.CaptureID, again.Publication); err == nil {
		t.Fatal("foreign Host owner accepted")
	}
	if _, err := r.ReadRuntimeRouteCatalog(context.Background()); err == nil || *begins != 1 {
		t.Fatal("stale reader auto-acquired a new owner")
	}
}

func TestTrustedReaderRejectsPageTamperAndMixedNativeSource(t *testing.T) {
	for _, kind := range []string{"page-byte-tamper", "loaded-artifact", "publication-during-page", "cancelled"} {
		t.Run(kind, func(t *testing.T) {
			r, _, header, page, _ := readerFixture(t)
			ctx := context.Background()
			switch kind {
			case "page-byte-tamper":
				*page = strings.Replace(*page, "DIRECT", "OTHER", 1)
			case "loaded-artifact":
				*header = strings.Replace(*header, "sha256:"+strings.Repeat("b", 64), "sha256:"+strings.Repeat("e", 64), 1)
			case "publication-during-page":
				old := r.port.Page
				r.port.Page = func(id string, offset int32) (string, error) {
					raw, err := old(id, offset)
					*header = strings.Replace(*header, `"native_epoch":2`, `"native_epoch":4`, 1)
					return raw, err
				}
			case "cancelled":
				cancelCtx, cancel := context.WithCancel(ctx)
				cancel()
				ctx = cancelCtx
			}
			if _, err := r.ReadRuntimeRouteCatalog(ctx); err == nil {
				t.Fatal("incomplete or foreign native capture accepted")
			}
		})
	}
}
