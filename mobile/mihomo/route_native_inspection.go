package mihomo

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"

	"github.com/metacubex/mihomo/common/ruleauthority"
	"github.com/metacubex/mihomo/tunnel"
)

const routeNativeInspectionReadLifetime = 30 * time.Second

type routeNativeInspectionHeader struct {
	SchemaVersion         uint32                             `json:"schema_version"`
	CaptureID             string                             `json:"capture_id"`
	CatalogCaptureID      string                             `json:"catalog_capture_id"`
	Source                ruleauthority.Source               `json:"source"`
	LoadedArtifactSHA256  string                             `json:"loaded_artifact_sha256"`
	NativeRuntimeToken    string                             `json:"native_runtime_token"`
	OwnerEpoch            string                             `json:"owner_epoch"`
	Mode                  string                             `json:"mode"`
	IssuedAtUnixMS        int64                              `json:"issued_at_unix_ms"`
	ValidUntilUnixMS      int64                              `json:"valid_until_unix_ms"`
	ObjectCount           uint32                             `json:"object_count"`
	Complete              bool                               `json:"complete"`
	IncompleteObjectCount uint32                             `json:"incomplete_object_count"`
	SemanticSHA256        string                             `json:"semantic_sha256"`
	Roots                 []tunnel.RouteNativeRoot           `json:"roots"`
	TotalPageBytes        uint32                             `json:"total_page_bytes"`
	Pages                 []routeAuthorityReadPageDescriptor `json:"pages"`
}

type routeNativeInspectionPage struct {
	SchemaVersion uint32            `json:"schema_version"`
	CaptureID     string            `json:"capture_id"`
	Offset        uint32            `json:"offset"`
	Rows          []json.RawMessage `json:"rows"`
}

// One bounded, short-lived control slot, paired to the actual original rule
// catalog and exact retained Host owner. Read bytes are never routing consent.
type routeNativeInspectionSession struct {
	inspection *tunnel.RouteNativeInspection
	catalog    *routeAuthorityReadSession
	owner      *routeAuthorityOwner
	header     routeNativeInspectionHeader
	encoded    string
	pages      map[uint32]string
	created    time.Time
	deadline   time.Time
	revoked    bool // operations mutex; an expired slot cannot revive on clock rollback.
}

var currentRouteNativeInspection *routeNativeInspectionSession

// BeginRouteNativeInspectionReadJSON accepts only the opaque existing catalog
// ID. No supplied group/member/node JSON can become native attestation. A
// failed capture never replaces a newer valid slot or changes native routing.
func BeginRouteNativeInspectionReadJSON(catalogCaptureID string) (string, error) {
	if !dnsPublicationTokenPattern.MatchString(catalogCaptureID) {
		return "", errors.New("invalid native inspection catalog identity")
	}
	operations.Lock()
	defer operations.Unlock()
	s, err := captureRouteNativeInspectionLocked(catalogCaptureID)
	if err != nil {
		return "", err
	}
	currentRouteNativeInspection = s
	return s.encoded, nil
}

// The existing operations lock protects capture and its exact parent/owner.
// Constructing a review snapshot must not publish it as the execution slot.
func captureRouteNativeInspectionLocked(catalogCaptureID string) (*routeNativeInspectionSession, error) {
	catalog, owner := currentRouteAuthorityRead, currentRouteAuthorityOwner.Load()
	if catalog == nil || catalog.header.CaptureID != catalogCaptureID || !catalog.currentLocked() || !owner.currentLocked() {
		return nil, errRouteAuthorityReadStale
	}
	// The lifetime includes native capture and encoding work. A slow capture
	// cannot receive an extra thirty seconds by dating issuance at publication.
	issued := time.Now()
	inspection, err := tunnel.CaptureRouteNativeInspection()
	if err != nil {
		return nil, err
	}
	if inspection.Source() != catalog.header.Source {
		return nil, errRouteAuthorityReadStale
	}
	roots, err := inspection.Roots()
	if err != nil {
		return nil, err
	}
	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return nil, err
	}
	s := &routeNativeInspectionSession{inspection: inspection, catalog: catalog, owner: owner,
		pages: make(map[uint32]string), created: issued, deadline: issued.Add(routeNativeInspectionReadLifetime)}
	s.header = routeNativeInspectionHeader{SchemaVersion: tunnel.RouteNativeInspectionSchemaVersion,
		CaptureID: hex.EncodeToString(nonce[:]), CatalogCaptureID: catalogCaptureID, Source: inspection.Source(),
		LoadedArtifactSHA256: owner.ArtifactSHA256, NativeRuntimeToken: owner.RuntimeToken, OwnerEpoch: owner.OwnerEpoch,
		IssuedAtUnixMS: s.created.UnixMilli(), ValidUntilUnixMS: s.deadline.UnixMilli(),
		Mode: "rule", ObjectCount: uint32(inspection.Len()), Complete: inspection.Complete(), IncompleteObjectCount: inspection.IncompleteCount(),
		SemanticSHA256: inspection.SemanticSHA256(), Roots: roots, Pages: []routeAuthorityReadPageDescriptor{}}
	if err := s.buildPages(); err != nil {
		return nil, err
	}
	encoded, err := json.Marshal(s.header)
	if err != nil {
		return nil, err
	}
	if len(encoded) > RouteAuthorityReadMaxPageBytes || len(encoded)+int(s.header.TotalPageBytes) > RouteAuthorityReadMaxBytes {
		return nil, errRouteAuthorityReadCapacity
	}
	s.encoded = string(encoded)
	if !s.currentLocked() {
		return nil, errRouteAuthorityReadStale
	}
	return s, nil
}

func ReadRouteNativeInspectionPageJSON(captureID string, offset int32) (string, error) {
	if !dnsPublicationTokenPattern.MatchString(captureID) || offset < 0 {
		return "", errors.New("invalid native inspection page request")
	}
	operations.Lock()
	defer operations.Unlock()
	s := currentRouteNativeInspection
	if s == nil || s.header.CaptureID != captureID || !s.currentLocked() {
		return "", errRouteAuthorityReadStale
	}
	page, ok := s.pages[uint32(offset)]
	if !ok {
		return "", errors.New("offset is not a captured native inspection page boundary")
	}
	return page, nil
}

func ValidateRouteNativeInspectionReadJSON(captureID, catalogCaptureID string) (string, error) {
	if !dnsPublicationTokenPattern.MatchString(captureID) || !dnsPublicationTokenPattern.MatchString(catalogCaptureID) {
		return "", errors.New("invalid native inspection identity")
	}
	operations.Lock()
	defer operations.Unlock()
	s := currentRouteNativeInspection
	if s == nil || s.header.CaptureID != captureID || s.header.CatalogCaptureID != catalogCaptureID || !s.currentLocked() {
		return "", errRouteAuthorityReadStale
	}
	return s.encoded, nil
}

func (s *routeNativeInspectionSession) currentLocked() bool {
	if s == nil || s.revoked {
		return false
	}
	now := time.Now()
	if s.header.IssuedAtUnixMS <= 0 || s.header.IssuedAtUnixMS != s.created.UnixMilli() || s.header.ValidUntilUnixMS != s.deadline.UnixMilli() ||
		s.deadline.Sub(s.created) != routeNativeInspectionReadLifetime ||
		now.Before(s.created) || !now.Before(s.deadline) || now.UnixNano() < s.created.UnixNano() || now.UnixNano() >= s.deadline.UnixNano() ||
		!s.inspection.Current() || currentRouteAuthorityRead != s.catalog || !s.catalog.currentLocked() ||
		currentRouteAuthorityOwner.Load() != s.owner || !s.owner.currentLocked() {
		s.revoked = true
		return false
	}
	return true
}

func (s *routeNativeInspectionSession) buildPages() error {
	page := routeNativeInspectionPage{SchemaVersion: tunnel.RouteNativeInspectionSchemaVersion, CaptureID: s.header.CaptureID, Rows: []json.RawMessage{}}
	rowBytes := 0
	flush := func() error {
		if len(page.Rows) == 0 {
			return nil
		}
		encoded, err := json.Marshal(page)
		if err != nil {
			return err
		}
		if len(encoded) > RouteAuthorityReadMaxPageBytes || len(s.header.Pages) >= RouteAuthorityReadMaxPages || int(s.header.TotalPageBytes)+len(encoded) > RouteAuthorityReadMaxBytes {
			return errRouteAuthorityReadCapacity
		}
		sum := sha256.Sum256(encoded)
		s.pages[page.Offset] = string(encoded)
		s.header.Pages = append(s.header.Pages, routeAuthorityReadPageDescriptor{Offset: page.Offset, Count: uint32(len(page.Rows)), SizeBytes: uint32(len(encoded)), SHA256: "sha256:" + hex.EncodeToString(sum[:])})
		s.header.TotalPageBytes += uint32(len(encoded))
		page.Offset += uint32(len(page.Rows))
		page.Rows, rowBytes = []json.RawMessage{}, 0
		return nil
	}
	for offset := 0; offset < s.inspection.Len(); {
		rows, err := s.inspection.Page(offset, tunnel.MaxRouteAuthorityPageSize)
		if err != nil {
			return err
		}
		for _, row := range rows {
			encoded, err := json.Marshal(row)
			if err != nil {
				return err
			}
			if len(encoded)+512 > RouteAuthorityReadMaxPageBytes {
				return errRouteAuthorityReadCapacity
			}
			if len(page.Rows) == tunnel.MaxRouteAuthorityPageSize || rowBytes+len(encoded)+512 > RouteAuthorityReadMaxPageBytes {
				if err := flush(); err != nil {
					return err
				}
			}
			page.Rows = append(page.Rows, encoded)
			rowBytes += len(encoded) + 1
		}
		offset += len(rows)
	}
	return flush()
}
