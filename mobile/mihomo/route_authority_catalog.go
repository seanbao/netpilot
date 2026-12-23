package mihomo

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/metacubex/mihomo/common/ruleauthority"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/appservice"
)

const (
	RouteAuthorityReadSchemaVersion = 2
	RouteAuthorityReadMaxPageBytes  = 64 * 1024
	RouteAuthorityReadMaxBytes      = 8 * 1024 * 1024
	RouteAuthorityReadMaxPages      = 512
)

type routeAuthorityReadPageDescriptor struct {
	Offset    uint32 `json:"offset"`
	Count     uint32 `json:"count"`
	SizeBytes uint32 `json:"size_bytes"`
	SHA256    string `json:"sha256"`
}

type routeAuthorityReadHeader struct {
	SchemaVersion        uint32                             `json:"schema_version"`
	CaptureID            string                             `json:"capture_id"`
	Source               ruleauthority.Source               `json:"source"`
	LoadedArtifactSHA256 string                             `json:"loaded_artifact_sha256"`
	NativeRuntimeToken   string                             `json:"native_runtime_token"`
	Mode                 string                             `json:"mode"`
	RuleObjectCount      uint32                             `json:"rule_object_count"`
	BindingCount         uint32                             `json:"binding_count"`
	Complete             bool                               `json:"complete"`
	OmittedRuleCount     uint32                             `json:"omitted_rule_count"`
	TotalPageBytes       uint32                             `json:"total_page_bytes"`
	Pages                []routeAuthorityReadPageDescriptor `json:"pages"`
}

type routeAuthorityReadPage struct {
	SchemaVersion uint32            `json:"schema_version"`
	CaptureID     string            `json:"capture_id"`
	Offset        uint32            `json:"offset"`
	Rows          []json.RawMessage `json:"rows"`
}

// One bounded control-plane read session. It owns no TUN descriptor and never
// closes the retained identity; keeping that object alive prevents pointer ABA
// after Stop/Start. Readers share the published immutable session.
type routeAuthorityReadSession struct {
	catalog *tunnel.RouteAuthorityCatalog
	tun     io.Closer
	header  routeAuthorityReadHeader
	encoded string
	pages   map[uint32]string
}

var currentRouteAuthorityRead *routeAuthorityReadSession

var errRouteAuthorityReadStale = errors.New("native route authority read is unavailable or changed")
var errRouteAuthorityReadCapacity = errors.New("native route authority read exceeds transport capacity")

// BeginRouteAuthorityCatalogReadJSON captures and installs a structural catalog
// on the control lane. It is NOT a stateless read or a routing authorization.
// It never runs from a flow callback, matches predicates, changes rules, probes,
// ACKs observations, or applies native configuration. A new successful Begin
// replaces only this bounded read slot; old capture IDs cannot resume it.
func BeginRouteAuthorityCatalogReadJSON() (string, error) {
	operations.RLock()
	previous := currentRouteAuthorityRead
	operations.RUnlock()
	session, err := freezeRouteAuthorityCatalog()
	if err != nil {
		return "", err
	}
	// Keep the potentially large page encoding off the lifecycle lane.
	if err = session.buildPages(); err != nil {
		return "", err
	}
	header, err := json.Marshal(session.header)
	if err != nil {
		return "", err
	}
	if len(header) > RouteAuthorityReadMaxPageBytes || len(header)+int(session.header.TotalPageBytes) > RouteAuthorityReadMaxBytes {
		return "", errRouteAuthorityReadCapacity
	}
	session.encoded = string(header)
	operations.Lock()
	defer operations.Unlock()
	if currentRouteAuthorityRead != previous || !session.currentLocked() {
		return "", errRouteAuthorityReadStale
	}
	currentRouteAuthorityRead = session
	return session.encoded, nil
}

func freezeRouteAuthorityCatalog() (*routeAuthorityReadSession, error) {
	operations.RLock()
	defer operations.RUnlock()
	state.mu.RLock()
	tun := state.tun
	active := state.initialized && state.configLoaded && tun != nil
	state.mu.RUnlock()
	if !active || !reflect.TypeOf(tun).Comparable() || dnsLoadedArtifactSHA256 == "" || dnsRuntimeToken == "" {
		return nil, errRouteAuthorityReadStale
	}
	catalog, err := tunnel.CaptureRouteAuthorityCatalog()
	if err != nil {
		return nil, err
	}
	var nonce [16]byte
	if _, err = rand.Read(nonce[:]); err != nil {
		return nil, fmt.Errorf("capture identity unavailable: %w", err)
	}
	session := &routeAuthorityReadSession{catalog: catalog, tun: tun, pages: make(map[uint32]string)}
	session.header = routeAuthorityReadHeader{SchemaVersion: RouteAuthorityReadSchemaVersion,
		CaptureID: hex.EncodeToString(nonce[:]), Source: catalog.Source(), LoadedArtifactSHA256: dnsLoadedArtifactSHA256,
		NativeRuntimeToken: dnsRuntimeToken, Mode: "rule", RuleObjectCount: uint32(catalog.RuleObjectCount()), BindingCount: uint32(catalog.Len()), Complete: true,
		Pages: []routeAuthorityReadPageDescriptor{}}
	return session, nil
}

// ReadRouteAuthorityCatalogPageJSON returns the exact frozen UTF-8 bytes whose
// size and SHA256 appear in Begin's header. Offset must be a declared page
// boundary. There is no implicit Begin, best-effort truncation or auto-retry.
func ReadRouteAuthorityCatalogPageJSON(captureID string, offset int32) (string, error) {
	if offset < 0 || !dnsPublicationTokenPattern.MatchString(captureID) {
		return "", errors.New("invalid route authority page request")
	}
	operations.RLock()
	defer operations.RUnlock()
	session := currentRouteAuthorityRead
	if session == nil || session.header.CaptureID != captureID || !session.currentLocked() {
		return "", errRouteAuthorityReadStale
	}
	page, exists := session.pages[uint32(offset)]
	if !exists {
		return "", errors.New("offset is not a captured route authority page boundary")
	}
	return page, nil
}

// ValidateRouteAuthorityCatalogReadJSON is the required final control-plane
// recheck. It returns the byte-identical original header only while actual
// loaded artifact, TUN instance and structural source are still current. This
// check is not a lease; Core/execution must check its trusted source again at
// their own admission boundary.
func ValidateRouteAuthorityCatalogReadJSON(captureID string) (string, error) {
	if !dnsPublicationTokenPattern.MatchString(captureID) {
		return "", errors.New("invalid route authority capture identity")
	}
	operations.RLock()
	defer operations.RUnlock()
	session := currentRouteAuthorityRead
	if session == nil || session.header.CaptureID != captureID {
		return "", appservice.ErrRuntimeCatalogReadUnavailable
	}
	if !session.currentLocked() {
		return "", errRouteAuthorityReadStale
	}
	return session.encoded, nil
}

func (s *routeAuthorityReadSession) currentLocked() bool {
	if s == nil || !s.catalog.Current() || s.header.LoadedArtifactSHA256 != dnsLoadedArtifactSHA256 || s.header.NativeRuntimeToken != dnsRuntimeToken {
		return false
	}
	state.mu.RLock()
	defer state.mu.RUnlock()
	return state.initialized && state.configLoaded && state.tun == s.tun
}

// Join both independent identities to exactly the same TUN and publication
// under one state read. A replacement cannot pass two separate comparisons.
func (s *routeAuthorityReadSession) currentForOwnerLocked(owner *routeAuthorityOwner) bool {
	return s != nil && owner != nil && owner.tun == s.tun &&
		owner.ArtifactSHA256 == s.header.LoadedArtifactSHA256 && owner.RuntimeToken == s.header.NativeRuntimeToken &&
		s.currentLocked()
}

func (s *routeAuthorityReadSession) buildPages() error {
	page := routeAuthorityReadPage{SchemaVersion: RouteAuthorityReadSchemaVersion, CaptureID: s.header.CaptureID, Rows: []json.RawMessage{}}
	// This fixed reserve exceeds the bounded header/offset JSON overhead. Each
	// finished encoded page is also measured exactly before publication.
	rowBytes := 0
	flush := func() error {
		if len(page.Rows) == 0 {
			return nil
		}
		encoded, err := json.Marshal(page)
		if err != nil {
			return err
		}
		if len(encoded) > RouteAuthorityReadMaxPageBytes || len(s.header.Pages) >= RouteAuthorityReadMaxPages ||
			int(s.header.TotalPageBytes)+len(encoded) > RouteAuthorityReadMaxBytes {
			return errRouteAuthorityReadCapacity
		}
		digest := sha256.Sum256(encoded)
		s.pages[page.Offset] = string(encoded)
		s.header.Pages = append(s.header.Pages, routeAuthorityReadPageDescriptor{Offset: page.Offset, Count: uint32(len(page.Rows)),
			SizeBytes: uint32(len(encoded)), SHA256: "sha256:" + hex.EncodeToString(digest[:])})
		s.header.TotalPageBytes += uint32(len(encoded))
		page.Offset += uint32(len(page.Rows))
		page.Rows = []json.RawMessage{}
		rowBytes = 0
		return nil
	}
	for offset := 0; offset < s.catalog.Len(); {
		rows, err := s.catalog.Page(offset, tunnel.MaxRouteAuthorityPageSize)
		if err != nil {
			return err
		}
		for _, row := range rows {
			if !validRouteAuthorityTransportRow(row) {
				return errors.New("native route authority identity is outside transport bounds")
			}
			// Page's defensive slice copy can represent an empty dependency set
			// as nil. The wire contract distinguishes a complete empty set ([])
			// from unknown/missing fields, so never emit JSON null here.
			if row.Dependencies == nil {
				row.Dependencies = []tunnel.RouteAuthorityDependency{}
			}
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
			page.Rows = append(page.Rows, json.RawMessage(encoded))
			rowBytes += len(encoded) + 1
		}
		offset += len(rows)
	}
	if err := flush(); err != nil {
		return err
	}
	return nil
}

func validRouteAuthorityTransportRow(row tunnel.RouteAuthorityRule) bool {
	for _, text := range []string{row.RuleSpace, row.OriginalAdapter, row.AdapterKind, row.RuleKind} {
		if !utf8.ValidString(text) || len(text) > 512 {
			return false
		}
		for _, r := range text {
			if unicode.IsControl(r) {
				return false
			}
		}
	}
	if len(row.RuleValue) > 64*1024 || !utf8.ValidString(row.RuleValue) || strings.IndexFunc(row.RuleValue, unicode.IsControl) >= 0 {
		return false
	}
	for _, dep := range row.Dependencies {
		if !utf8.ValidString(dep.Name) || len(dep.Name) > 512 {
			return false
		}
		for _, r := range dep.Name {
			if unicode.IsControl(r) {
				return false
			}
		}
	}
	return true
}
