// Package rulerepair evaluates evidence-backed repairs for targets which hit
// concrete rules. It performs no network I/O, grants no permissions, and never
// mutates a route. Its inputs must come from the authenticated runtime owner,
// not from editable UI JSON. Hashes bind content; they are not authentication.
package rulerepair

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/netip"
	"strings"

	"github.com/seanbao/netpilot/internal/routing"
)

const (
	MaxRules                  = 4096
	MaxPredicateNodes         = 16384
	MaxProviders              = 256
	EvidenceLifetimeMS  int64 = 5 * 60 * 1000
	MaxRepairLifetimeMS int64 = 30 * 60 * 1000
)

var (
	ErrInput       = errors.New("rule repair: invalid input")
	ErrFence       = errors.New("rule repair: source context changed")
	ErrUnsupported = errors.New("rule repair: rule context is not safely explainable")
	ErrDenied      = errors.New("rule repair: repair or diagnostic path is not authorized")
	ErrEvidence    = errors.New("rule repair: comparable failure and recovery evidence is missing")
	ErrExpired     = errors.New("rule repair: evidence or authorization expired")
)

// Context joins the exact installed rules and provider CONTENT revisions with
// the runtime lifetime. An unchanged subscription URL or provider name is not
// a content revision. SnapshotIdentity is computed by FreezeSnapshot.
type Context struct {
	SnapshotIdentity string `json:"snapshot_identity"`
	OwnerEpoch       string `json:"owner_epoch"`
	NetworkContextID string `json:"network_context_id"`
	DNSContextID     string `json:"dns_context_id"`
}

func (c Context) valid() bool {
	return validHash(c.SnapshotIdentity) && token(c.OwnerEpoch, 256) && token(c.NetworkContextID, 256) && token(c.DNSContextID, 256)
}

// Target is one normalized identity AND the real address observed for this
// flow. Synthetic fake-IP values must be resolved by the authoritative mapping
// owner first. A shared IP never substitutes for a domain identity.
type Target struct {
	Identity routing.TargetIdentity `json:"identity"`
	Address  string                 `json:"address"`
}

func (t Target) valid() bool {
	if routing.ValidateTargetIdentity(t.Identity) != nil {
		return false
	}
	a, err := netip.ParseAddr(t.Address)
	if err != nil || a.Zone() != "" || a.Is4In6() || a.String() != t.Address || a.IsUnspecified() || a.IsMulticast() {
		return false
	}
	if t.Identity.Kind != routing.TargetDomain && t.Identity.Value != t.Address {
		return false
	}
	return t.Identity.Family == routing.TargetFamilyAny || (a.Is4() && t.Identity.Family == routing.TargetFamilyIPv4) || (a.Is6() && t.Identity.Family == routing.TargetFamilyIPv6)
}

func token(s string, limit int) bool {
	if s == "" || len(s) > limit || strings.TrimSpace(s) != s {
		return false
	}
	for _, c := range s {
		if c < 32 || c == 127 {
			return false
		}
	}
	return true
}

func validHash(s string) bool {
	if len(s) != 71 || !strings.HasPrefix(s, "sha256:") || strings.ToLower(s) != s {
		return false
	}
	_, err := hex.DecodeString(s[7:])
	return err == nil
}

func contentHash(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic("rulerepair: internal non-JSON value")
	}
	h := sha256.Sum256(b)
	return "sha256:" + hex.EncodeToString(h[:])
}

func clone[T any](v T) T {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	var out T
	if err := json.Unmarshal(b, &out); err != nil {
		panic(err)
	}
	return out
}
