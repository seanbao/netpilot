package appservice

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"

	"github.com/seanbao/netpilot/internal/model"
)

// profileConfigurationRevision identifies the exact editable configuration in
// one Core lineage. Unlike StateVersion it excludes observations, health,
// caches, transfer controls, selector overrides, receipts and other profiles.
// It is an opaque content revision, not a monotonically increasing clock; restoring identical content
// deliberately restores an equivalent editing baseline.
func profileConfigurationRevision(state stateFile, profileID, lineage string) (string, error) {
	stored, ok := state.Profiles[profileID]
	if !ok || stored.Profile == nil || lineage == "" {
		return "", fmt.Errorf("configuration revision: profile or lineage is unavailable")
	}
	identity := struct {
		Domain                      string                    `json:"domain"`
		Lineage                     string                    `json:"lineage"`
		ProfileID                   string                    `json:"profile_id"`
		ContentSHA256               string                    `json:"content_sha256"`
		SourceName                  string                    `json:"source_name"`
		RuntimePolicy               model.RuntimePolicy       `json:"runtime_policy"`
		RoutingPolicy               model.RoutingPolicyBundle `json:"routing_policy"`
		Rules                       []model.RuleOverlay       `json:"rules"`
		AppScope                    model.AppVpnScope         `json:"app_scope"`
		SubscriptionURL             string                    `json:"subscription_url"`
		SubscriptionTrustedLANHTTPS bool                      `json:"subscription_trusted_lan_https,omitempty"`
	}{
		Domain: "netpilot-editable-configuration-v1", Lineage: lineage,
		ProfileID: profileID, ContentSHA256: stored.Profile.ContentSHA256,
		SourceName:    stored.Profile.SourceName,
		RuntimePolicy: state.RuntimePolicy[profileID],
		RoutingPolicy: state.RoutingPolicy[profileID],
		Rules:         state.RuleOverlays[profileID],
		AppScope:      state.AppVpnScopes[profileID],
	}
	if stored.Subscription != nil {
		identity.SubscriptionURL = stored.Subscription.URL
		identity.SubscriptionTrustedLANHTTPS = stored.Subscription.TrustedLANHTTPS
	}
	encoded, err := json.Marshal(identity)
	if err != nil {
		return "", fmt.Errorf("configuration revision: encode identity: %w", err)
	}
	digest := sha256.Sum256(encoded)
	return "sha256:" + hex.EncodeToString(digest[:]), nil
}

func validConfigurationRevision(value string) bool {
	if len(value) != len("sha256:")+sha256.Size*2 || value[:7] != "sha256:" {
		return false
	}
	decoded, err := hex.DecodeString(value[7:])
	return err == nil && hex.EncodeToString(decoded) == value[7:]
}

// An omitted fence preserves the existing protocol for old clients. New
// editors carry this fence in the durable command itself, so a change after
// the UI's last read cannot silently overwrite a different configuration.
func configurationRevisionMatches(store *stateStore, profileID, expected string) bool {
	if expected == "" {
		return true
	}
	actual, err := profileConfigurationRevision(store.state, profileID, store.version.Lineage)
	return err == nil && actual == expected
}
