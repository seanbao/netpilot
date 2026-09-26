//go:build (linux && !android) || windows

package appservice

import "github.com/seanbao/netpilot/internal/model"

// DesktopSubscriptionSource applies the same source policy and URL identity
// as a saved profile before the platform performs any network I/O.
func DesktopSubscriptionSource(raw string, trustedLAN bool) (*model.ProfileSubscriptionMetadata, error) {
	return profileSubscriptionMetadata(raw, trustedLAN)
}

// MutationWindow extracts the canonical recovery window used by both journals.
func MutationWindow(id string) (int64, int64, error) { return parseMutationLogicalID(id) }

// DesktopPolicyAuthority captures the same Core generation as the migration
// state, including when the catalog has no profiles yet.
func (s *Service) DesktopPolicyAuthority() (model.StateVersion, bool) {
	store := s.stateStore()
	store.mu.Lock()
	defer store.mu.Unlock()
	return store.versionLocked(), store.state.RoutingPolicyAuthority.MigrationState == model.RoutingPolicyMigrationAdopted
}
