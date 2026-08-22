package routing

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
)

// TargetIdentityKey is the shared Core/executor key for an already normalized
// identity. The domain-separated encoding is versioned; callers must not invent
// their own delimiter concatenation or include ephemeral provenance fields.
func TargetIdentityKey(identity TargetIdentity) (string, error) {
	if err := ValidateTargetIdentity(identity); err != nil {
		return "", err
	}
	return targetCanonicalKey(struct {
		Domain   string         `json:"domain"`
		Identity TargetIdentity `json:"identity"`
	}{Domain: "netpilot-target-identity-v1", Identity: identity})
}

// TargetEvidenceScopeSHA256 hashes content identity, not a revision clock.
// ConfigurationRevision is the existing sha256:-prefixed editable-config
// revision. ScopeEpoch remains a separate monotonic lifecycle/replay fence.
func TargetEvidenceScopeSHA256(scope TargetEvidenceScope) (string, error) {
	if !validTargetEvidenceScope(scope) {
		return "", ErrTargetEvidenceFence
	}
	return targetCanonicalKey(struct {
		Domain string              `json:"domain"`
		Scope  TargetEvidenceScope `json:"scope"`
	}{Domain: "netpilot-target-evidence-scope-v1", Scope: scope})
}

func targetCanonicalKey(value any) (string, error) {
	encoded, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(encoded)
	return "sha256:" + hex.EncodeToString(digest[:]), nil
}
