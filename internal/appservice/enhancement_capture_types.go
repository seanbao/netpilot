package appservice

import (
	"context"
	"time"
)

// RuntimeEnhancementCaptureReader is an optional trusted, in-process composition
// port. Callers submit only previously read capture references, never native
// facts. These observations are not consent, a dial handle or an execution lease.
type RuntimeEnhancementCaptureReader interface {
	ReadRuntimeEnhancementCapture(context.Context, string, RuntimeCatalogPublication) (RuntimeEnhancementCapture, error)
	ValidateRuntimeEnhancementCapture(context.Context, string, string, RuntimeCatalogPublication) error
}

// RuntimeEnhancementAdmissionCaptureReader handles one trusted setup read.
// It may replace near-expiry metadata only under the original catalog. No
// preview, saved authorization, observation or scheduled timer uses this path.
// The boolean distinguishes replacing still-valid metadata from a cache hit
// or the normal recovery of expired metadata. It is diagnostic only.
type RuntimeEnhancementAdmissionCaptureReader interface {
	ReadRuntimeEnhancementAdmissionCapture(context.Context, string, RuntimeCatalogPublication, time.Duration) (RuntimeEnhancementCapture, bool, error)
}

// Refresh is an explicit trusted composition operation, not a renewal of an
// old consent lease. It acquires new native metadata for the same current
// parent catalog and makes the previous capture reference unusable.
type RuntimeEnhancementCaptureRefresher interface {
	RefreshRuntimeEnhancementCapture(context.Context, string, RuntimeCatalogPublication) (RuntimeEnhancementCapture, error)
}

// A new explicit review needs its own native issuance, without replacing the
// capture used by choices or already installed execution. The returned trusted
// reader retains the same parent and owns only this review's private read slot.
// Validation and confirmation never call this factory or renew that slot.
type RuntimeEnhancementReviewReaderFactory interface {
	NewRuntimeEnhancementReviewReader(context.Context, string, RuntimeCatalogPublication) (RuntimeCatalogReader, error)
}

// New choices are an explicit metadata acquisition, unlike continuation,
// receipt queries or validation of a previously reviewed capture. The trusted
// reader may replace a naturally expired child only under the same valid parent;
// it must not recover arbitrary source failures or renew execution authority.
type RuntimeEnhancementChoicesCaptureReader interface {
	ReadRuntimeEnhancementChoicesCapture(context.Context, string, RuntimeCatalogPublication) (RuntimeEnhancementCapture, error)
}

// This exact-reference check includes native issuance and deadline, not just
// the opaque ID. Refreshing metadata cannot resurrect a previous read/consent
// reference even if a native transport incorrectly reuses an ID.
type RuntimeEnhancementCaptureBindingValidator interface {
	ValidateRuntimeEnhancementCaptureBinding(context.Context, RuntimeEnhancementCapture) error
}

// A capture belongs to exactly one current rule catalog and native publication.
// Any source mutation or native read-slot expiry invalidates it. Semantic
// equality cannot extend its lifetime or credit it across a process restart.
type RuntimeEnhancementCapture struct {
	SchemaVersion    uint32
	CaptureID        string
	CatalogCaptureID string
	Publication      RuntimeCatalogPublication
	IssuedAtUnixMS   int64 // Native issuance, not the time Core read this copy.
	ValidUntilUnixMS int64 // Native hard deadline; reads/validation never renew it.
	ObjectCount      uint32
	Complete         bool
	SemanticSHA256   string
	Roots            []RuntimeEnhancementRoot
	Objects          []RuntimeEnhancementObject
}

type RuntimeEnhancementRoot struct {
	Name     string `json:"name"`
	ObjectID string `json:"object_id"`
}

// Every field is a frozen scalar or copied ordered reference. In particular no
// native Proxy, health getter, selected dial, bearer or mutable adapter escapes.
// A group's TCP/UDP booleans are not inferred selected-leaf capabilities;
// Direction and AddressFamily may legitimately be unknown for a group.
type RuntimeEnhancementObject struct {
	ObjectID            string                       `json:"object_id"`
	Name                string                       `json:"name"`
	Kind                string                       `json:"kind"`
	RuntimeIdentity     string                       `json:"runtime_identity"`
	Complete            bool                         `json:"complete"`
	SemanticSHA256      string                       `json:"semantic_sha256"`
	ConfigurationSHA256 string                       `json:"configuration_sha256"`
	Direction           string                       `json:"direction"`
	TCP                 bool                         `json:"tcp"`
	UDP                 bool                         `json:"udp"`
	AddressFamily       string                       `json:"address_family"`
	DialerProxy         string                       `json:"dialer_proxy"`
	DialerObjectID      string                       `json:"dialer_object_id"`
	ProviderName        string                       `json:"provider_name"`
	IsGroup             bool                         `json:"is_group"`
	Strategy            string                       `json:"strategy"`
	SelectionMode       string                       `json:"selection_mode"`
	RawSelected         string                       `json:"raw_selected"`
	DisableUDP          bool                         `json:"disable_udp"`
	SettingsSHA256      string                       `json:"settings_sha256"`
	MemberSetSHA256     string                       `json:"member_set_sha256"`
	EffectiveMembers    []string                     `json:"effective_members"`
	Providers           []RuntimeEnhancementProvider `json:"providers"`
	EmptyFallbackID     string                       `json:"empty_fallback_id"`
	EmptyFallbackUsed   bool                         `json:"empty_fallback_used"`
}

type RuntimeEnhancementProvider struct {
	Name             string `json:"name"`
	Type             string `json:"type"`
	Vehicle          string `json:"vehicle"`
	Version          uint32 `json:"version"`
	AuthorityTracked bool   `json:"authority_tracked"`
}
