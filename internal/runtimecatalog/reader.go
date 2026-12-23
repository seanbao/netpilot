package runtimecatalog

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/seanbao/netpilot/internal/appservice"
	"github.com/seanbao/netpilot/internal/routing"
)

// A reader instance owns one immutable native capture. It is composed here,
// in the same Go runtime as Mihomo, and is never supplied by a control request.
// In particular Kotlin/Flutter cannot submit catalog bytes as attestation.
type nativeRuntimeCatalogReader struct {
	// Only acquisition and replacement need exclusive access. Read-only
	// ports must support concurrent calls against the same publication.
	mu                     sync.RWMutex
	port                   NativePort
	capture                *appservice.RuntimeCatalogCapture
	header                 string
	owner                  string
	enhancementCapture     *appservice.RuntimeEnhancementCapture
	enhancementHeader      string
	enhancementCatalogID   string
	enhancementIssuedFloor int64 // Retired native issuance cannot be recaptured.
	privateReview          bool  // Only a trusted factory can omit TARGET choices.
}

type NativePort struct {
	// Only explicit permission preview uses a fresh private read session. This
	// factory must not replace the native execution/choices inspection slot.
	NewEnhancementReviewPort func() EnhancementReviewNativePort
	// ExecutionSourceValidate is a trusted, pure in-process fence. Unlike the
	// read transport, it must not block on a lock, serialize pages or refresh.
	ExecutionSourceValidate func(context.Context, appservice.RuntimeEnhancementExecutionSourceReference) error
	// Only actual installed scoped cohorts can retain an older exact private
	// execution source until its original deadline. Public read tokens stay strict.
	RetainedExecutionSourceValidate func(context.Context, appservice.RuntimeEnhancementExecutionSourceReference) error
	ObservationSourceValidate       func(context.Context, appservice.RuntimeEnhancementExecutionSourceReference) error
	TargetCaptureRead               func(context.Context, appservice.RuntimeEnhancementTargetCaptureRequest) (appservice.RuntimeEnhancementTargetCapture, error)
	TargetCaptureValidate           func(context.Context, appservice.RuntimeEnhancementTargetCapture) error
	TargetChoicesRead               func(context.Context, appservice.RuntimeEnhancementTargetChoicesCaptureRequest) ([]appservice.RuntimeEnhancementTargetCapture, error)
	TransferCurrentRead             func(context.Context, appservice.RuntimeEnhancementTargetTransferCurrentRequest) (appservice.RuntimeEnhancementTargetTransferCurrentObservation, error)
	TransferPathRetirements         func() (string, error)
	PersistentRepairBinding         func(string, string, string) (string, error)
	PersistentRepairInspection      func(string, string, string) (string, error)
	Owner                           func() (string, error)
	Begin                           func() (string, error)
	Page                            func(string, int32) (string, error)
	Validate                        func(string) (string, error)
	InspectionBegin                 func(string) (string, error)
	InspectionPage                  func(string, int32) (string, error)
	InspectionValidate              func(string, string) (string, error)
}

type EnhancementReviewNativePort struct {
	InspectionBegin       func(string) (string, error)
	InspectionPage        func(string, int32) (string, error)
	InspectionValidate    func(string, string) (string, error)
	TargetCaptureRead     func(context.Context, appservice.RuntimeEnhancementTargetCaptureRequest) (appservice.RuntimeEnhancementTargetCapture, error)
	TargetCaptureValidate func(context.Context, appservice.RuntimeEnhancementTargetCapture) error
}

func NewReader(port NativePort) appservice.RuntimeCatalogReader {
	return &nativeRuntimeCatalogReader{port: port}
}

const (
	readSchemaVersion            = 2
	enhancementReadSchemaVersion = 1
	readMaxPageBytes             = 64 * 1024
	readMaxBytes                 = 8 * 1024 * 1024
	readMaxPages                 = 512
)

type catalogOwnerWire struct {
	OwnerEpoch     string `json:"owner_epoch"`
	ArtifactSHA256 string `json:"artifact_sha256"`
	RuntimeToken   string `json:"native_runtime_token"`
}

type catalogHeaderWire struct {
	SchemaVersion uint32 `json:"schema_version"`
	CaptureID     string `json:"capture_id"`
	Source        struct {
		NativeEpoch   uint64 `json:"native_epoch"`
		RuleRevision  string `json:"rule_revision"`
		ProxyRevision string `json:"proxy_revision"`
	} `json:"source"`
	ArtifactSHA256   string `json:"loaded_artifact_sha256"`
	RuntimeToken     string `json:"native_runtime_token"`
	Mode             string `json:"mode"`
	RuleObjectCount  uint32 `json:"rule_object_count"`
	BindingCount     uint32 `json:"binding_count"`
	Complete         bool   `json:"complete"`
	OmittedRuleCount uint32 `json:"omitted_rule_count"`
	TotalPageBytes   uint32 `json:"total_page_bytes"`
	Pages            []struct {
		Offset    uint32 `json:"offset"`
		Count     uint32 `json:"count"`
		SizeBytes uint32 `json:"size_bytes"`
		SHA256    string `json:"sha256"`
	} `json:"pages"`
}

type catalogPageWire struct {
	SchemaVersion uint32 `json:"schema_version"`
	CaptureID     string `json:"capture_id"`
	Offset        uint32 `json:"offset"`
	Rows          []struct {
		BindingOrdinal             *uint32                          `json:"binding_ordinal"`
		RuleKind                   *string                          `json:"rule_kind"`
		RuleValue                  *string                          `json:"rule_value"`
		RuleProviderSemanticSHA256 string                           `json:"rule_provider_semantic_sha256,omitempty"`
		RuleDescriptorKnown        *bool                            `json:"rule_descriptor_known"`
		RuleSpace                  string                           `json:"rule_space"`
		RuleIndex                  uint32                           `json:"rule_index"`
		RuleFingerprint            string                           `json:"rule_fingerprint"`
		ResolutionKind             routing.RuleResolutionKind       `json:"resolution_kind"`
		OriginalAdapter            string                           `json:"original_adapter"`
		AdapterKind                string                           `json:"adapter_kind"`
		AdapterIsGroup             bool                             `json:"adapter_is_group"`
		Disposition                routing.RouteCatalogDisposition  `json:"disposition"`
		Disabled                   bool                             `json:"disabled"`
		Dependencies               []routing.RouteCatalogDependency `json:"dependencies"`
	} `json:"rows"`
}

func decodeNativeCatalogJSON(raw string, limit int, out any) error {
	if len(raw) == 0 || len(raw) > limit {
		return appservice.ErrRuntimeCatalogCapacity
	}
	if err := validateNativeCatalogJSONKeys(raw); err != nil {
		return err
	}
	decoder := json.NewDecoder(bytes.NewBufferString(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(out); err != nil {
		return err
	}
	if err := decoder.Decode(new(any)); !errors.Is(err, io.EOF) {
		return appservice.ErrRuntimeCatalogSource
	}
	return nil
}

// Duplicate keys cannot become a canonical native assertion. This bounded
// control-lane scan does not interpret routing predicates.
func validateNativeCatalogJSONKeys(raw string) error {
	d := json.NewDecoder(strings.NewReader(raw))
	var value func(int) error
	value = func(depth int) error {
		if depth > 64 {
			return appservice.ErrRuntimeCatalogCapacity
		}
		token, err := d.Token()
		if err != nil {
			return err
		}
		delim, composite := token.(json.Delim)
		if !composite {
			return nil
		}
		switch delim {
		case '{':
			seen := map[string]bool{}
			for d.More() {
				key, err := d.Token()
				if err != nil {
					return err
				}
				name, ok := key.(string)
				// Native current-schema keys are ASCII JSON names. Go's Unicode
				// case folding also accepts aliases such as long-s for ASCII s.
				if !ok || !nativeCatalogJSONKey(name) || seen[name] {
					return appservice.ErrRuntimeCatalogSource
				}
				seen[name] = true
				if err := value(depth + 1); err != nil {
					return err
				}
			}
		case '[':
			for d.More() {
				if err := value(depth + 1); err != nil {
					return err
				}
			}
		default:
			return appservice.ErrRuntimeCatalogSource
		}
		_, err = d.Token()
		return err
	}
	if err := value(0); err != nil {
		return err
	}
	if _, err := d.Token(); !errors.Is(err, io.EOF) {
		return appservice.ErrRuntimeCatalogSource
	}
	return nil
}

func nativeCatalogJSONKey(name string) bool {
	if len(name) == 0 {
		return false
	}
	for j := 0; j < len(name); j++ {
		b := name[j]
		if !('a' <= b && b <= 'z' || '0' <= b && b <= '9' || b == '_') {
			return false
		}
	}
	return true
}

func (r *nativeRuntimeCatalogReader) ReadRuntimeRouteCatalog(ctx context.Context) (appservice.RuntimeCatalogCapture, error) {
	r.mu.RLock()
	if r.capture == nil {
		r.mu.RUnlock()
		r.mu.Lock()
		defer r.mu.Unlock()
	} else {
		defer r.mu.RUnlock()
	}
	if err := ctx.Err(); err != nil {
		return appservice.RuntimeCatalogCapture{}, err
	}
	if r.capture != nil {
		if err := r.validateLocked(ctx, r.capture.CaptureID, r.capture.Publication); err != nil {
			return appservice.RuntimeCatalogCapture{}, err
		}
		return cloneNativeCatalogCapture(*r.capture), nil
	}
	ownerRaw, err := r.port.Owner()
	if err != nil {
		return appservice.RuntimeCatalogCapture{}, err
	}
	var owner catalogOwnerWire
	if err := decodeNativeCatalogJSON(ownerRaw, 4096, &owner); err != nil {
		return appservice.RuntimeCatalogCapture{}, err
	}
	headerRaw, err := r.port.Begin()
	if err != nil {
		return appservice.RuntimeCatalogCapture{}, err
	}
	var header catalogHeaderWire
	if err := decodeNativeCatalogJSON(headerRaw, readMaxPageBytes, &header); err != nil {
		return appservice.RuntimeCatalogCapture{}, err
	}
	if header.SchemaVersion != readSchemaVersion || header.Mode != "rule" || !header.Complete || header.OmittedRuleCount != 0 ||
		header.ArtifactSHA256 != owner.ArtifactSHA256 || header.RuntimeToken != owner.RuntimeToken ||
		header.RuleObjectCount > routing.MaxRouteCatalogRules || header.BindingCount > routing.MaxRouteCatalogBindings || len(header.Pages) > readMaxPages ||
		len(headerRaw)+int(header.TotalPageBytes) > readMaxBytes {
		return appservice.RuntimeCatalogCapture{}, appservice.ErrRuntimeCatalogSource
	}
	capture := appservice.RuntimeCatalogCapture{CaptureID: header.CaptureID, Publication: appservice.RuntimeCatalogPublication{
		OwnerEpoch: owner.OwnerEpoch, ArtifactSHA256: owner.ArtifactSHA256, NativeEpoch: header.Source.NativeEpoch,
		RuleRevision: header.Source.RuleRevision, ProxyRevision: header.Source.ProxyRevision,
	}, RuleObjectCount: header.RuleObjectCount, Complete: true, Rules: []appservice.RuntimeCatalogNativeRule{}}
	bytesRead := 0
	for _, descriptor := range header.Pages {
		if err := ctx.Err(); err != nil {
			return appservice.RuntimeCatalogCapture{}, err
		}
		if descriptor.Offset != uint32(len(capture.Rules)) || descriptor.Count == 0 || descriptor.Count > 128 || descriptor.SizeBytes == 0 || descriptor.SizeBytes > readMaxPageBytes {
			return appservice.RuntimeCatalogCapture{}, appservice.ErrRuntimeCatalogSource
		}
		raw, err := r.port.Page(header.CaptureID, int32(descriptor.Offset))
		if err != nil {
			return appservice.RuntimeCatalogCapture{}, err
		}
		if len(raw) > readMaxPageBytes || len(raw) == 0 {
			return appservice.RuntimeCatalogCapture{}, appservice.ErrRuntimeCatalogCapacity
		}
		digest := sha256.Sum256([]byte(raw))
		if uint32(len(raw)) != descriptor.SizeBytes || "sha256:"+hex.EncodeToString(digest[:]) != descriptor.SHA256 {
			return appservice.RuntimeCatalogCapture{}, appservice.ErrRuntimeCatalogSource
		}
		var page catalogPageWire
		if err := decodeNativeCatalogJSON(raw, readMaxPageBytes, &page); err != nil {
			return appservice.RuntimeCatalogCapture{}, err
		}
		if page.SchemaVersion != header.SchemaVersion || page.CaptureID != header.CaptureID || page.Offset != descriptor.Offset || uint32(len(page.Rows)) != descriptor.Count {
			return appservice.RuntimeCatalogCapture{}, appservice.ErrRuntimeCatalogSource
		}
		for _, row := range page.Rows {
			if row.BindingOrdinal == nil || *row.BindingOrdinal != uint32(len(capture.Rules)) || row.RuleKind == nil ||
				row.RuleValue == nil || row.RuleDescriptorKnown == nil || row.Dependencies == nil || !validNativeRuleDescriptor(*row.RuleDescriptorKnown, *row.RuleKind, *row.RuleValue) {
				return appservice.RuntimeCatalogCapture{}, appservice.ErrRuntimeCatalogSource
			}
			if row.RuleProviderSemanticSHA256 != "" && !enhancementHash(row.RuleProviderSemanticSHA256) {
				return appservice.RuntimeCatalogCapture{}, appservice.ErrRuntimeCatalogSource
			}
			if *row.RuleDescriptorKnown && ((*row.RuleKind == "Match") != (row.ResolutionKind == routing.RuleResolutionProfileFallback)) {
				return appservice.RuntimeCatalogCapture{}, appservice.ErrRuntimeCatalogSource
			}
			capture.Rules = append(capture.Rules, appservice.RuntimeCatalogNativeRule{BindingOrdinal: *row.BindingOrdinal, RuleKind: *row.RuleKind,
				RuleValue: *row.RuleValue, RuleDescriptorKnown: *row.RuleDescriptorKnown, RuleProviderSemanticSHA256: row.RuleProviderSemanticSHA256, RuleSpace: row.RuleSpace, RuleIndex: row.RuleIndex,
				RuleFingerprint: row.RuleFingerprint, ResolutionKind: row.ResolutionKind, OriginalAdapter: row.OriginalAdapter,
				AdapterKind: row.AdapterKind, AdapterIsGroup: row.AdapterIsGroup, Disposition: row.Disposition,
				Disabled: row.Disabled, Dependencies: append([]routing.RouteCatalogDependency{}, row.Dependencies...)})
		}
		bytesRead += len(raw)
		if len(capture.Rules) > routing.MaxRouteCatalogBindings || bytesRead+len(headerRaw) > readMaxBytes {
			return appservice.RuntimeCatalogCapture{}, appservice.ErrRuntimeCatalogCapacity
		}
	}
	if uint32(len(capture.Rules)) != header.BindingCount || uint32(bytesRead) != header.TotalPageBytes {
		return appservice.RuntimeCatalogCapture{}, appservice.ErrRuntimeCatalogSource
	}
	r.capture, r.header, r.owner = &capture, headerRaw, ownerRaw
	if err := r.validateLocked(ctx, capture.CaptureID, capture.Publication); err != nil {
		r.capture = nil
		return appservice.RuntimeCatalogCapture{}, err
	}
	return cloneNativeCatalogCapture(capture), nil
}

func validNativeRuleDescriptor(known bool, kind, value string) bool {
	if !known {
		return kind == "" && value == ""
	}
	if len(value) > 64*1024 || !utf8.ValidString(value) || strings.IndexFunc(value, unicode.IsControl) >= 0 {
		return false
	}
	switch kind {
	case "Domain", "DomainSuffix", "DomainKeyword", "DomainRegex", "DomainWildcard", "GeoSite", "GeoIP", "SrcGeoIP",
		"IPASN", "SrcIPASN", "IPCIDR", "SrcIPCIDR", "IPSuffix", "SrcIPSuffix", "SrcPort", "DstPort", "InPort", "DSCP",
		"InUser", "InName", "InType", "ProcessName", "ProcessPath", "ProcessNameRegex", "ProcessPathRegex", "ProcessNameWildcard",
		"ProcessPathWildcard", "RematchName", "RuleSet", "Network", "Uid", "SubRules", "AND", "OR", "NOT":
		return value != ""
	case "Match":
		return value == ""
	default:
		return false
	}
}

func (r *nativeRuntimeCatalogReader) ValidateRuntimeRouteCatalog(ctx context.Context, captureID string, publication appservice.RuntimeCatalogPublication) error {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.validateLocked(ctx, captureID, publication)
}

func (r *nativeRuntimeCatalogReader) validateLocked(ctx context.Context, captureID string, publication appservice.RuntimeCatalogPublication) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if r.capture == nil || captureID != r.capture.CaptureID || publication != r.capture.Publication {
		return appservice.ErrRuntimeCatalogSource
	}
	owner, err := r.port.Owner()
	if err != nil || owner != r.owner {
		return appservice.ErrRuntimeCatalogSource
	}
	header, err := r.port.Validate(captureID)
	if errors.Is(err, appservice.ErrRuntimeCatalogReadUnavailable) {
		// A concurrent owner/runtime withdrawal remains a parent change even
		// when the bounded read slot was replaced during this validation.
		owner, ownerErr := r.port.Owner()
		if ownerErr != nil || owner != r.owner {
			return appservice.ErrRuntimeCatalogSource
		}
		if cancelled := ctx.Err(); cancelled != nil {
			return cancelled
		}
		return err
	}
	if err != nil || header != r.header {
		return appservice.ErrRuntimeCatalogSource
	}
	owner, err = r.port.Owner()
	if err != nil || owner != r.owner {
		return appservice.ErrRuntimeCatalogSource
	}
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("catalog validation: %w", err)
	}
	return nil
}

func cloneNativeCatalogCapture(capture appservice.RuntimeCatalogCapture) appservice.RuntimeCatalogCapture {
	capture.Rules = append([]appservice.RuntimeCatalogNativeRule{}, capture.Rules...)
	for i := range capture.Rules {
		capture.Rules[i].Dependencies = append([]routing.RouteCatalogDependency{}, capture.Rules[i].Dependencies...)
	}
	return capture
}
