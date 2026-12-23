package runtimecatalog

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/seanbao/netpilot/internal/appservice"
)

const (
	enhancementMaxObjects    = 8192
	enhancementMaxEdges      = 32768
	enhancementMaxDepth      = 64
	enhancementMaxMembers    = 4096
	enhancementMaxProviders  = 64
	enhancementMaxLifetimeMS = 30_000
)

type enhancementSourceWire struct {
	NativeEpoch   uint64 `json:"native_epoch"`
	RuleRevision  string `json:"rule_revision"`
	ProxyRevision string `json:"proxy_revision"`
}

type enhancementPageDescriptor struct {
	Offset    uint32 `json:"offset"`
	Count     uint32 `json:"count"`
	SizeBytes uint32 `json:"size_bytes"`
	SHA256    string `json:"sha256"`
}

type enhancementHeaderWire struct {
	SchemaVersion         uint32                              `json:"schema_version"`
	CaptureID             string                              `json:"capture_id"`
	CatalogCaptureID      string                              `json:"catalog_capture_id"`
	Source                enhancementSourceWire               `json:"source"`
	ArtifactSHA256        string                              `json:"loaded_artifact_sha256"`
	RuntimeToken          string                              `json:"native_runtime_token"`
	OwnerEpoch            string                              `json:"owner_epoch"`
	Mode                  string                              `json:"mode"`
	IssuedAtUnixMS        int64                               `json:"issued_at_unix_ms"`
	ValidUntilUnixMS      int64                               `json:"valid_until_unix_ms"`
	ObjectCount           uint32                              `json:"object_count"`
	Complete              bool                                `json:"complete"`
	IncompleteObjectCount uint32                              `json:"incomplete_object_count"`
	SemanticSHA256        string                              `json:"semantic_sha256"`
	Roots                 []appservice.RuntimeEnhancementRoot `json:"roots"`
	TotalPageBytes        uint32                              `json:"total_page_bytes"`
	Pages                 []enhancementPageDescriptor         `json:"pages"`
}

type enhancementPageWire struct {
	SchemaVersion uint32                                `json:"schema_version"`
	CaptureID     string                                `json:"capture_id"`
	Offset        uint32                                `json:"offset"`
	Rows          []appservice.RuntimeEnhancementObject `json:"rows"`
}

// Native emits the current scalar DTO canonically. Re-encoding rejects missing,
// duplicate or reordered fields as well as unknown fields: no old/partial shape
// is repaired into a complete current observation.
func decodeEnhancementJSON(raw string, limit int, out any) error {
	if err := decodeNativeCatalogJSON(raw, limit, out); err != nil {
		return err
	}
	canonical, err := json.Marshal(out)
	if err != nil || string(canonical) != raw {
		return appservice.ErrRuntimeCatalogSource
	}
	return nil
}

func (r *nativeRuntimeCatalogReader) ReadRuntimeEnhancementCapture(ctx context.Context, catalogID string, publication appservice.RuntimeCatalogPublication) (appservice.RuntimeEnhancementCapture, error) {
	capture, _, err := r.enhancementSnapshot(ctx, catalogID, publication)
	return capture, err
}

// The pointer is an internal identity, never returned to a caller. A cold
// reader rechecks the slot under the writer lock before acquiring any pages.
func (r *nativeRuntimeCatalogReader) enhancementSnapshot(ctx context.Context, catalogID string, publication appservice.RuntimeCatalogPublication) (appservice.RuntimeEnhancementCapture, *appservice.RuntimeEnhancementCapture, error) {
	r.mu.RLock()
	if r.enhancementCapture == nil {
		r.mu.RUnlock()
		r.mu.Lock()
		defer r.mu.Unlock()
	} else {
		defer r.mu.RUnlock()
	}
	capture, err := r.readEnhancementCaptureLocked(ctx, catalogID, publication)
	return capture, r.enhancementCapture, err
}

func (r *nativeRuntimeCatalogReader) NewRuntimeEnhancementReviewReader(ctx context.Context, catalogID string, publication appservice.RuntimeCatalogPublication) (appservice.RuntimeCatalogReader, error) {
	if ctx == nil {
		return nil, appservice.ErrRuntimeCatalogSource
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	if err := r.validateLocked(ctx, catalogID, publication); err != nil {
		return nil, err
	}
	if r.port.NewEnhancementReviewPort == nil {
		return nil, appservice.ErrRuntimeCatalogSource
	}
	private := r.port.NewEnhancementReviewPort()
	if private.InspectionBegin == nil || private.InspectionPage == nil || private.InspectionValidate == nil ||
		(r.port.TargetCaptureRead != nil || r.port.TargetCaptureValidate != nil) &&
			(private.TargetCaptureRead == nil || private.TargetCaptureValidate == nil) {
		return nil, appservice.ErrRuntimeCatalogSource
	}
	if err := r.validateLocked(ctx, catalogID, publication); err != nil {
		return nil, err
	}
	// Copy only the immutable parent. No execution metadata, refresh callback,
	// or graph cache is shared. Each returned reader owns one bounded native
	// session; the Core's existing four-review limit bounds their lifetime.
	parent := cloneNativeCatalogCapture(*r.capture)
	return &nativeRuntimeCatalogReader{capture: &parent, header: r.header, owner: r.owner, privateReview: true,
		port: NativePort{Owner: r.port.Owner, Validate: r.port.Validate,
			InspectionBegin: private.InspectionBegin, InspectionPage: private.InspectionPage,
			InspectionValidate: private.InspectionValidate,
			TargetCaptureRead:  private.TargetCaptureRead, TargetCaptureValidate: private.TargetCaptureValidate}}, nil
}

func (r *nativeRuntimeCatalogReader) ReadRuntimeEnhancementChoicesCapture(ctx context.Context, catalogID string, publication appservice.RuntimeCatalogPublication) (appservice.RuntimeEnhancementCapture, error) {
	return r.readEnhancementChoicesCapture(ctx, catalogID, publication, time.Now)
}

// Only a new choices read can recover the known fixed deadline of this reader's
// own child. Missing/replaced slots before that deadline, parent changes and
// cancelled reads retain their original failures. Refresh independently checks
// the original parent again and retires the old exact child reference first.
func (r *nativeRuntimeCatalogReader) readEnhancementChoicesCapture(ctx context.Context, catalogID string, publication appservice.RuntimeCatalogPublication, clock func() time.Time) (appservice.RuntimeEnhancementCapture, error) {
	capture, previous, err := r.enhancementSnapshot(ctx, catalogID, publication)
	if err == nil || ctx.Err() != nil || !errors.Is(err, appservice.ErrRuntimeCatalogSource) || previous == nil ||
		clock().UnixMilli() < previous.ValidUntilUnixMS {
		return capture, err
	}
	return r.replaceObservedEnhancement(ctx, catalogID, publication, previous)
}

// A network change can clear the actor while retaining the reader. A missed
// renewal can also leave both installed with too little time for a new socket.
// Only a trusted admission uses this rule. Plain reads do not renew a capture.
func (r *nativeRuntimeCatalogReader) ReadRuntimeEnhancementAdmissionCapture(ctx context.Context, catalogID string, publication appservice.RuntimeCatalogPublication, reserve time.Duration) (appservice.RuntimeEnhancementCapture, bool, error) {
	return r.readEnhancementAdmissionCapture(ctx, catalogID, publication, reserve, time.Now)
}

func (r *nativeRuntimeCatalogReader) readEnhancementAdmissionCapture(ctx context.Context, catalogID string, publication appservice.RuntimeCatalogPublication, reserve time.Duration, clock func() time.Time) (appservice.RuntimeEnhancementCapture, bool, error) {
	capture, previous, err := r.enhancementSnapshot(ctx, catalogID, publication)
	if ctx.Err() != nil {
		return appservice.RuntimeEnhancementCapture{}, false, ctx.Err()
	}
	if previous == nil {
		return capture, false, err
	}
	if err == nil {
		now := clock()
		if now.UnixMilli() < capture.IssuedAtUnixMS {
			return appservice.RuntimeEnhancementCapture{}, false, appservice.ErrRuntimeCatalogSource
		}
		if now.Add(reserve).UnixMilli() < capture.ValidUntilUnixMS {
			return capture, false, nil
		}
	}
	// One replacement also covers the existing explicit failed-read recovery.
	fresh, replaceErr := r.replaceObservedEnhancement(ctx, catalogID, publication, previous)
	return fresh, err == nil && replaceErr == nil && fresh.CaptureID != previous.CaptureID, replaceErr
}

func (r *nativeRuntimeCatalogReader) replaceObservedEnhancement(ctx context.Context, catalogID string, publication appservice.RuntimeCatalogPublication, previous *appservice.RuntimeEnhancementCapture) (appservice.RuntimeEnhancementCapture, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	// A competing reader may have already replaced this exact child.
	// Reuse a validated successor. Never retry a failed replacement.
	if r.enhancementCapture != previous {
		if r.enhancementCapture == nil {
			return appservice.RuntimeEnhancementCapture{}, appservice.ErrRuntimeCatalogSource
		}
		return r.readEnhancementCaptureLocked(ctx, catalogID, publication)
	}
	return r.refreshEnhancementCaptureLocked(ctx, catalogID, publication)
}

func (r *nativeRuntimeCatalogReader) readEnhancementCaptureLocked(ctx context.Context, catalogID string, publication appservice.RuntimeCatalogPublication) (appservice.RuntimeEnhancementCapture, error) {
	var zero appservice.RuntimeEnhancementCapture
	if r.port.InspectionBegin == nil || r.port.InspectionPage == nil || r.port.InspectionValidate == nil {
		return zero, appservice.ErrRuntimeCatalogSource
	}
	if r.enhancementCapture != nil {
		// Validation already brackets the child read with parent checks.
		if err := r.validateEnhancementLocked(ctx, r.enhancementCapture.CaptureID, catalogID, publication); err != nil {
			return zero, err
		}
		return cloneEnhancementCapture(*r.enhancementCapture), nil
	}
	// The only accepted parent is this reader's own previously frozen capture.
	if err := r.validateLocked(ctx, catalogID, publication); err != nil {
		return zero, err
	}
	raw, err := r.port.InspectionBegin(catalogID)
	if err != nil {
		return zero, err
	}
	var header enhancementHeaderWire
	if err := decodeEnhancementJSON(raw, readMaxPageBytes, &header); err != nil {
		return zero, err
	}
	var owner catalogOwnerWire
	if err := decodeNativeCatalogJSON(r.owner, 4096, &owner); err != nil {
		return zero, err
	}
	if header.SchemaVersion != enhancementReadSchemaVersion || !header.Complete || header.IncompleteObjectCount != 0 || header.Mode != "rule" ||
		header.IssuedAtUnixMS <= r.enhancementIssuedFloor || header.ValidUntilUnixMS <= header.IssuedAtUnixMS || header.ValidUntilUnixMS-header.IssuedAtUnixMS > enhancementMaxLifetimeMS ||
		!enhancementToken(header.CaptureID) || header.CatalogCaptureID != catalogID || !enhancementToken(catalogID) ||
		header.OwnerEpoch != publication.OwnerEpoch || header.OwnerEpoch != owner.OwnerEpoch || !enhancementOwnerEpoch(header.OwnerEpoch) ||
		header.ArtifactSHA256 != publication.ArtifactSHA256 || header.ArtifactSHA256 != owner.ArtifactSHA256 ||
		header.RuntimeToken != owner.RuntimeToken || !enhancementToken(header.RuntimeToken) ||
		header.Source.NativeEpoch != publication.NativeEpoch || header.Source.NativeEpoch == 0 ||
		header.Source.RuleRevision != publication.RuleRevision || header.Source.ProxyRevision != publication.ProxyRevision ||
		!enhancementHash(header.ArtifactSHA256) || !enhancementHash(header.Source.RuleRevision) || !enhancementHash(header.Source.ProxyRevision) ||
		!enhancementHash(header.SemanticSHA256) || header.Roots == nil || header.Pages == nil {
		return zero, appservice.ErrRuntimeCatalogSource
	}
	if header.ObjectCount > enhancementMaxObjects || len(header.Roots) > enhancementMaxObjects || len(header.Pages) > readMaxPages ||
		uint64(len(raw))+uint64(header.TotalPageBytes) > readMaxBytes {
		return zero, appservice.ErrRuntimeCatalogCapacity
	}
	capture := appservice.RuntimeEnhancementCapture{SchemaVersion: header.SchemaVersion, CaptureID: header.CaptureID,
		CatalogCaptureID: catalogID, Publication: publication, ObjectCount: header.ObjectCount, Complete: true,
		IssuedAtUnixMS: header.IssuedAtUnixMS, ValidUntilUnixMS: header.ValidUntilUnixMS,
		SemanticSHA256: header.SemanticSHA256, Roots: append([]appservice.RuntimeEnhancementRoot{}, header.Roots...), Objects: []appservice.RuntimeEnhancementObject{}}
	var bytesRead uint64
	for _, descriptor := range header.Pages {
		if err := ctx.Err(); err != nil {
			return zero, err
		}
		if descriptor.Offset != uint32(len(capture.Objects)) || descriptor.Count == 0 || descriptor.Count > 128 ||
			descriptor.SizeBytes == 0 || descriptor.SizeBytes > readMaxPageBytes || !enhancementHash(descriptor.SHA256) {
			return zero, appservice.ErrRuntimeCatalogSource
		}
		pageRaw, err := r.port.InspectionPage(header.CaptureID, int32(descriptor.Offset))
		if err != nil {
			return zero, err
		}
		if len(pageRaw) > readMaxPageBytes {
			return zero, appservice.ErrRuntimeCatalogCapacity
		}
		if uint32(len(pageRaw)) != descriptor.SizeBytes || enhancementDigestBytes([]byte(pageRaw)) != descriptor.SHA256 {
			return zero, appservice.ErrRuntimeCatalogSource
		}
		var page enhancementPageWire
		if err := decodeEnhancementJSON(pageRaw, readMaxPageBytes, &page); err != nil {
			return zero, err
		}
		if page.SchemaVersion != header.SchemaVersion || page.CaptureID != header.CaptureID || page.Offset != descriptor.Offset || page.Rows == nil || uint32(len(page.Rows)) != descriptor.Count {
			return zero, appservice.ErrRuntimeCatalogSource
		}
		capture.Objects = append(capture.Objects, page.Rows...)
		bytesRead += uint64(len(pageRaw))
		if len(capture.Objects) > enhancementMaxObjects || bytesRead+uint64(len(raw)) > readMaxBytes {
			return zero, appservice.ErrRuntimeCatalogCapacity
		}
	}
	if uint32(len(capture.Objects)) != header.ObjectCount || bytesRead != uint64(header.TotalPageBytes) {
		return zero, appservice.ErrRuntimeCatalogSource
	}
	if err := validateEnhancementGraph(capture); err != nil {
		return zero, err
	}
	// Do not publish any Core observation until catalog, owner and native slot
	// have survived all page reads and typed graph validation.
	if err := r.validateLocked(ctx, catalogID, publication); err != nil {
		return zero, err
	}
	validated, err := r.port.InspectionValidate(header.CaptureID, catalogID)
	if err != nil || validated != raw {
		return zero, appservice.ErrRuntimeCatalogSource
	}
	if err := r.validateLocked(ctx, catalogID, publication); err != nil {
		return zero, err
	}
	validated, err = r.port.InspectionValidate(header.CaptureID, catalogID)
	if err != nil || validated != raw {
		return zero, appservice.ErrRuntimeCatalogSource
	}
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	retained := cloneEnhancementCapture(capture)
	r.enhancementCapture, r.enhancementHeader, r.enhancementCatalogID = &retained, raw, catalogID
	return cloneEnhancementCapture(retained), nil
}

func (r *nativeRuntimeCatalogReader) RefreshRuntimeEnhancementCapture(ctx context.Context, catalogID string, publication appservice.RuntimeCatalogPublication) (appservice.RuntimeEnhancementCapture, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.refreshEnhancementCaptureLocked(ctx, catalogID, publication)
}

func (r *nativeRuntimeCatalogReader) refreshEnhancementCaptureLocked(ctx context.Context, catalogID string, publication appservice.RuntimeCatalogPublication) (appservice.RuntimeEnhancementCapture, error) {
	var zero appservice.RuntimeEnhancementCapture
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	previous := r.enhancementCapture
	if previous == nil || previous.CatalogCaptureID != catalogID || previous.Publication != publication {
		return zero, appservice.ErrRuntimeCatalogSource
	}
	if err := r.validateLocked(ctx, catalogID, publication); err != nil {
		return zero, err
	}
	// Retire first. A failed new acquisition must not leave a reference that
	// can revive after a transient error or clock/transport ABA.
	r.enhancementIssuedFloor = max(r.enhancementIssuedFloor, previous.IssuedAtUnixMS)
	r.enhancementCapture, r.enhancementHeader, r.enhancementCatalogID = nil, "", ""
	capture, err := r.readEnhancementCaptureLocked(ctx, catalogID, publication)
	if err != nil {
		return zero, err
	}
	if capture.CaptureID == previous.CaptureID {
		r.enhancementIssuedFloor = max(r.enhancementIssuedFloor, capture.IssuedAtUnixMS)
		r.enhancementCapture, r.enhancementHeader, r.enhancementCatalogID = nil, "", ""
		return zero, appservice.ErrRuntimeCatalogSource
	}
	return capture, nil
}

func (r *nativeRuntimeCatalogReader) ValidateRuntimeEnhancementCaptureBinding(ctx context.Context, capture appservice.RuntimeEnhancementCapture) error {
	r.mu.RLock()
	defer r.mu.RUnlock()
	current := r.enhancementCapture
	if current == nil || capture.SchemaVersion != current.SchemaVersion || capture.CaptureID != current.CaptureID ||
		capture.CatalogCaptureID != current.CatalogCaptureID || capture.Publication != current.Publication ||
		capture.IssuedAtUnixMS != current.IssuedAtUnixMS || capture.ValidUntilUnixMS != current.ValidUntilUnixMS ||
		capture.SemanticSHA256 != current.SemanticSHA256 || capture.ObjectCount != current.ObjectCount || capture.Complete != current.Complete {
		return appservice.ErrRuntimeCatalogSource
	}
	return r.validateEnhancementLocked(ctx, capture.CaptureID, capture.CatalogCaptureID, capture.Publication)
}

func (r *nativeRuntimeCatalogReader) ValidateRuntimeEnhancementCapture(ctx context.Context, captureID, catalogID string, publication appservice.RuntimeCatalogPublication) error {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.validateEnhancementLocked(ctx, captureID, catalogID, publication)
}

func (r *nativeRuntimeCatalogReader) validateEnhancementLocked(ctx context.Context, captureID, catalogID string, publication appservice.RuntimeCatalogPublication) error {
	if r.enhancementCapture == nil || captureID != r.enhancementCapture.CaptureID || catalogID != r.enhancementCatalogID ||
		publication != r.enhancementCapture.Publication || r.port.InspectionValidate == nil {
		return appservice.ErrRuntimeCatalogSource
	}
	if err := r.validateLocked(ctx, catalogID, publication); err != nil {
		return err
	}
	header, err := r.port.InspectionValidate(captureID, catalogID)
	if err != nil || header != r.enhancementHeader {
		return appservice.ErrRuntimeCatalogSource
	}
	if err := r.validateLocked(ctx, catalogID, publication); err != nil {
		return err
	}
	header, err = r.port.InspectionValidate(captureID, catalogID)
	if err != nil || header != r.enhancementHeader {
		return appservice.ErrRuntimeCatalogSource
	}
	return ctx.Err()
}

func cloneEnhancementCapture(value appservice.RuntimeEnhancementCapture) appservice.RuntimeEnhancementCapture {
	value.Roots = append([]appservice.RuntimeEnhancementRoot{}, value.Roots...)
	value.Objects = append([]appservice.RuntimeEnhancementObject{}, value.Objects...)
	for i := range value.Objects {
		value.Objects[i].EffectiveMembers = append([]string{}, value.Objects[i].EffectiveMembers...)
		value.Objects[i].Providers = append([]appservice.RuntimeEnhancementProvider{}, value.Objects[i].Providers...)
	}
	return value
}

func enhancementText(value string, empty bool) bool {
	return (empty || value != "") && len(value) <= 512 && utf8.ValidString(value) && strings.IndexFunc(value, unicode.IsControl) < 0
}

func enhancementToken(value string) bool {
	if len(value) != 32 {
		return false
	}
	for _, c := range value {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

func enhancementHash(value string) bool {
	return len(value) == 71 && strings.HasPrefix(value, "sha256:") && enhancementToken(value[7:39]) && enhancementToken(value[39:])
}

func enhancementOwnerEpoch(value string) bool {
	parts := strings.Split(value, ":")
	if len(parts) != 3 || parts[0] != "rm1" || !enhancementToken(parts[1]) || parts[1] == strings.Repeat("0", 32) {
		return false
	}
	serial, err := strconv.ParseUint(parts[2], 10, 63)
	return err == nil && serial != 0 && strconv.FormatUint(serial, 10) == parts[2]
}

func validateEnhancementGraph(capture appservice.RuntimeEnhancementCapture) error {
	bad := appservice.ErrRuntimeCatalogSource
	if len(capture.Objects) > enhancementMaxObjects || len(capture.Roots) > enhancementMaxObjects {
		return appservice.ErrRuntimeCatalogCapacity
	}
	ids, runtimeIDs := map[string]int{}, map[string]bool{}
	rootIDs := map[string]string{}
	previous := ""
	for i, root := range capture.Roots {
		if !enhancementText(root.Name, false) || i != 0 && root.Name <= previous {
			return bad
		}
		previous = root.Name
		rootIDs[root.Name] = root.ObjectID
	}
	edges := 0
	for i, row := range capture.Objects {
		if row.ObjectID != "n"+strconv.Itoa(i) || !enhancementText(row.Name, false) || !enhancementText(row.Kind, false) || row.Kind == "Unknown" ||
			!row.Complete || !enhancementHash(row.SemanticSHA256) || !strings.HasPrefix(row.RuntimeIdentity, "rn1:") || !enhancementToken(strings.TrimPrefix(row.RuntimeIdentity, "rn1:")) || runtimeIDs[row.RuntimeIdentity] ||
			!enhancementText(row.DialerProxy, true) || !enhancementText(row.ProviderName, true) || row.EffectiveMembers == nil || row.Providers == nil {
			return bad
		}
		ids[row.ObjectID], runtimeIDs[row.RuntimeIdentity] = i, true
		if len(row.EffectiveMembers) > enhancementMaxMembers || len(row.Providers) > enhancementMaxProviders {
			return appservice.ErrRuntimeCatalogCapacity
		}
		edges += len(row.EffectiveMembers)
		if row.EmptyFallbackID != "" {
			edges++
		}
		if row.DialerObjectID != "" {
			edges++
		}
		if edges > enhancementMaxEdges {
			return appservice.ErrRuntimeCatalogCapacity
		}
		if (row.DialerProxy == "") != (row.DialerObjectID == "") {
			return bad
		}
		if row.DialerProxy != "" && rootIDs[row.DialerProxy] != row.DialerObjectID {
			return bad
		}
		if row.IsGroup {
			if row.Kind != "Selector" && row.Kind != "URLTest" && row.Kind != "Fallback" && row.Kind != "LoadBalance" {
				return bad
			}
			if !enhancementHash(row.SettingsSHA256) || !enhancementHash(row.MemberSetSHA256) || row.ConfigurationSHA256 != "" && !enhancementHash(row.ConfigurationSHA256) ||
				row.Direction != "unknown" || !enhancementText(row.Strategy, false) || !enhancementText(row.RawSelected, true) || len(row.EffectiveMembers) == 0 || len(row.Providers) == 0 || row.EmptyFallbackID == "" {
				return bad
			}
			if row.SelectionMode != "selector" && row.SelectionMode != "native_auto" && row.SelectionMode != "manual_override" {
				return bad
			}
			if row.Kind == "Selector" && row.SelectionMode != "selector" || row.Kind != "Selector" && row.SelectionMode == "selector" ||
				row.SelectionMode == "native_auto" && row.RawSelected != "" || row.SelectionMode == "manual_override" && row.RawSelected == "" {
				return bad
			}
			for _, p := range row.Providers {
				if !enhancementText(p.Name, false) || p.Type != "Proxy" || !p.AuthorityTracked || p.Vehicle != "File" && p.Vehicle != "HTTP" && p.Vehicle != "Compatible" && p.Vehicle != "Inline" {
					return bad
				}
			}
		} else {
			if !enhancementLeafKind(row.Kind) ||
				!enhancementHash(row.ConfigurationSHA256) || row.SettingsSHA256 != "" || row.MemberSetSHA256 != "" || len(row.EffectiveMembers) != 0 || len(row.Providers) != 0 ||
				row.Strategy != "" || row.SelectionMode != "" || row.RawSelected != "" || row.DisableUDP || row.EmptyFallbackUsed || row.EmptyFallbackID != "" {
				return bad
			}
			if row.Direction != enhancementLeafDirection(row.Kind) {
				return bad
			}
		}
		if row.AddressFamily != "any" && row.AddressFamily != "ipv4_only" && row.AddressFamily != "ipv6_only" && !(row.IsGroup && row.AddressFamily == "unknown") {
			return bad
		}
	}
	colors, depth := make([]uint8, len(capture.Objects)), make([]int, len(capture.Objects))
	seen := 0
	var visit func(int) (int, error)
	visit = func(i int) (int, error) {
		if colors[i] == 1 {
			return 0, bad
		}
		if colors[i] == 2 {
			return depth[i], nil
		}
		if i != seen {
			return 0, bad
		} // Native first-visit/preorder local IDs.
		seen++
		colors[i] = 1
		row := capture.Objects[i]
		children := append([]string{}, row.EffectiveMembers...)
		if row.EmptyFallbackID != "" {
			children = append(children, row.EmptyFallbackID)
		}
		if row.DialerObjectID != "" {
			children = append(children, row.DialerObjectID)
		}
		maximum := 0
		for _, id := range children {
			child, ok := ids[id]
			if !ok {
				return 0, bad
			}
			childDepth, err := visit(child)
			if err != nil {
				return 0, err
			}
			maximum = max(maximum, childDepth+1)
			if maximum > enhancementMaxDepth {
				return 0, appservice.ErrRuntimeCatalogCapacity
			}
		}
		if row.EmptyFallbackID != "" && capture.Objects[ids[row.EmptyFallbackID]].IsGroup {
			return 0, bad
		}
		if row.EmptyFallbackUsed && (len(row.EffectiveMembers) != 1 || row.EffectiveMembers[0] != row.EmptyFallbackID) {
			return 0, bad
		}
		members := []string{}
		for _, id := range row.EffectiveMembers {
			members = append(members, capture.Objects[ids[id]].SemanticSHA256)
		}
		if row.IsGroup && row.MemberSetSHA256 != enhancementDigest(struct {
			Domain  string
			Ordered []string
		}{"mihomo-route-ordered-members-v1", members}) {
			return 0, bad
		}
		dependencies := []string{}
		for _, id := range []string{row.EmptyFallbackID, row.DialerObjectID} {
			if id != "" {
				dependencies = append(dependencies, capture.Objects[ids[id]].SemanticSHA256)
			}
		}
		semantic := enhancementDigest(struct {
			Domain, Name, Kind, Config, Settings, Members string
			Complete                                      bool
			Dependencies                                  []string
		}{
			"mihomo-route-object-v1", row.Name, row.Kind, row.ConfigurationSHA256, row.SettingsSHA256, row.MemberSetSHA256, row.Complete, dependencies})
		if row.SemanticSHA256 != semantic {
			return 0, bad
		}
		colors[i], depth[i] = 2, maximum
		return maximum, nil
	}
	roots := []struct{ Name, Semantic string }{}
	for _, root := range capture.Roots {
		index, ok := ids[root.ObjectID]
		if !ok {
			return bad
		}
		if _, err := visit(index); err != nil {
			return err
		}
		roots = append(roots, struct{ Name, Semantic string }{root.Name, capture.Objects[index].SemanticSHA256})
	}
	if seen != len(capture.Objects) || capture.SemanticSHA256 != enhancementDigest(struct {
		Domain string
		Roots  any
	}{"mihomo-route-native-graph-v1", roots}) {
		return bad
	}
	return nil
}

func enhancementDigest(value any) string {
	b, _ := json.Marshal(value) // Only bounded scalar/slice DTOs, never native adapters.
	return enhancementDigestBytes(b)
}

var _ appservice.RuntimeEnhancementCaptureReader = (*nativeRuntimeCatalogReader)(nil)

// Kept separate so page byte identity and graph semantics share the same
// SHA256 spelling, not a caller-supplied presentation digest.
func enhancementDigestBytes(value []byte) string {
	return fmt.Sprintf("sha256:%x", sha256.Sum256(value))
}

func enhancementLeafKind(kind string) bool {
	switch kind {
	case "Direct", "Compatible", "Reject", "RejectDrop", "Pass", "PassRule", "Rematch", "Dns",
		"Shadowsocks", "ShadowsocksR", "Snell", "Socks5", "Http", "Vmess", "Vless", "Trojan",
		"Hysteria", "Hysteria2", "WireGuard", "Tuic", "Ssh", "Mieru", "AnyTLS", "Sudoku",
		"Masque", "TrustTunnel", "OpenVPN", "Tailscale", "GostRelay":
		return true
	default:
		return false
	}
}

func enhancementLeafDirection(kind string) string {
	switch kind {
	case "Direct", "Compatible":
		return "direct"
	case "Reject", "RejectDrop":
		return "reject"
	case "Pass", "PassRule", "Rematch", "Dns":
		return "control"
	default:
		return "proxy" // Only the separately validated known proxy kinds.
	}
}
