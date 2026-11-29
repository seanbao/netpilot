package appservice

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/netip"
	"net/url"
	"reflect"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/seanbao/netpilot/internal/importer/clash"
	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/policycatalog"
	"github.com/seanbao/netpilot/internal/rulerepair"
)

const (
	MaxProfileTransferBytes = 4 << 20
	maxProfileRevisions     = 5
	maxProfileHistoryBytes  = 32 << 20
	maxBackupRuleOverlays   = 1024
)

var (
	ErrProfileConfigurationChanged = errors.New("profile configuration changed; refresh the preview")
	errProfileBackupTransferLimit  = profileBackupTransferLimitError{}
)

type profileBackupTransferLimitError struct{}

func (profileBackupTransferLimitError) Error() string {
	return "profile backup exceeds the supported 4 MiB transfer limit"
}

func (profileBackupTransferLimitError) FieldLocation() string { return "backup_size" }

// History keeps only compact metadata and a content-addressed backup root in
// the business transaction. Immutable backup bytes share the existing blob
// durability/GC mechanism; no raw YAML enters the mutation journal.
type storedProfileRevision struct {
	Summary       model.ProfileRevisionSummary   `json:"summary"`
	BackupRef     model.ProfileContentDescriptor `json:"backup_ref"`
	BackupContent string                         `json:"-"`
}

type portableProfileBackup struct {
	EnhancementInputs  []model.EnhancementGrantRecord           `json:"enhancement_inputs,omitempty"`
	RepairInputs       []rulerepair.PersistentRepairInput       `json:"repair_inputs,omitempty"`
	ScopedRepairInputs []rulerepair.ScopedPersistentRepairInput `json:"scoped_repair_inputs,omitempty"`
	Format             string                                   `json:"format"`
	Version            uint32                                   `json:"version"`
	SourceName         string                                   `json:"source_name"`
	Content            string                                   `json:"content"`
	ContentSHA256      string                                   `json:"content_sha256"`
	RoutingPolicy      model.RoutingPolicyBundle                `json:"routing_policy"`
	RuleOverlays       []model.RuleOverlay                      `json:"rule_overlays"`
	AppScope           *model.AppVpnScope                       `json:"app_scope,omitempty"`
}

func backupForProfile(state stateFile, profileID string) (portableProfileBackup, error) {
	stored, ok := state.Profiles[profileID]
	if !ok || stored.Profile == nil {
		return portableProfileBackup{}, ErrProfileNotFound
	}
	backup := portableProfileBackup{
		Format: "netpilot-profile-backup", Version: 3,
		EnhancementInputs: enhancementInputsForProfile(state, profileID),
		SourceName:        stored.Profile.SourceName, Content: stored.Content,
		ContentSHA256: stored.ContentRef.ContentSHA256,
		RoutingPolicy: model.CloneRoutingPolicyBundle(state.RoutingPolicy[profileID]),
		RuleOverlays:  cloneStateRuleOverlays(state.RuleOverlays[profileID]),
	}
	var err error
	backup.RepairInputs, err = backupProfileRepairInputs(state, profileID)
	if err != nil {
		return portableProfileBackup{}, err
	}
	backup.ScopedRepairInputs, err = backupProfileScopedRepairInputs(state, profileID)
	if err != nil {
		return portableProfileBackup{}, err
	}
	if len(backup.ScopedRepairInputs) != 0 {
		backup.Version = 4
	}
	if len(backup.RepairInputs)+len(backup.ScopedRepairInputs) > maxProfileRepairInputs {
		return portableProfileBackup{}, ErrRuntimePersistentRepairCapacity
	}
	if scope, exists := state.AppVpnScopes[profileID]; exists {
		cloned := scope.Clone()
		backup.AppScope = &cloned
	}
	return backup, nil
}

func encodePortableProfileBackup(backup portableProfileBackup) ([]byte, error) {
	// Portable files are UTF-8 JSON, not HTML or canonical mutation payloads.
	// HTML escaping alone can inflate a supported 1 MiB YAML past the 4 MiB
	// transfer budget. Keep ordinary JSON escaping and check its actual size.
	// Stored history keeps its original bytes and digest; only new backups use
	// this representation.
	var output bytes.Buffer
	encoder := json.NewEncoder(&output)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(backup); err != nil {
		return nil, errors.New("profile backup exceeds the supported 4 MiB transfer limit")
	}
	encoded := bytes.TrimSuffix(output.Bytes(), []byte{'\n'})
	if len(encoded) > MaxProfileTransferBytes {
		return nil, errProfileBackupTransferLimit
	}
	return encoded, nil
}

func decodePortableProfileBackup(body []byte) (portableProfileBackup, error) {
	var backup portableProfileBackup
	if len(body) == 0 || len(body) > MaxProfileTransferBytes || !utf8.Valid(body) {
		return backup, errors.New("profile backup transfer size or encoding is invalid")
	}
	if err := validateProfileBackupJSON(body); err != nil {
		return backup, err
	}
	if err := decodeStrictJSON(body, &backup); err != nil {
		// Decoder errors may quote values from credentials-bearing configuration.
		return backup, errors.New("profile backup is not a supported configuration document")
	}
	if backup.Format != "netpilot-profile-backup" || backup.Version < 1 || backup.Version > 4 ||
		len(backup.Content) == 0 || len(backup.Content) > MaxProfileContentBytes ||
		!utf8.ValidString(backup.Content) || profileContentDescriptor(backup.Content).ContentSHA256 != backup.ContentSHA256 ||
		len(backup.RuleOverlays) > maxBackupRuleOverlays {
		return backup, errors.New("profile backup format, content digest, or configuration size is invalid")
	}
	if backup.Version == 1 && len(backup.RepairInputs) != 0 {
		return backup, errors.New("version 1 backup cannot contain repair inputs")
	}
	if backup.Version < 3 && len(backup.EnhancementInputs) != 0 {
		return backup, errors.New("older backup cannot contain enhancement inputs")
	}
	if backup.Version < 4 && len(backup.ScopedRepairInputs) != 0 {
		return backup, errors.New("older backup cannot contain scoped repair inputs")
	}
	if len(backup.RepairInputs)+len(backup.ScopedRepairInputs) > maxProfileRepairInputs {
		return backup, ErrRuntimePersistentRepairCapacity
	}
	if err := validatePortableScopedRepairInputs(backup.ScopedRepairInputs); err != nil {
		return backup, err
	}
	if err := validatePortableEnhancementInputs(backup.EnhancementInputs); err != nil {
		return backup, err
	}
	if err := validatePortableRepairInputs(backup.RepairInputs); err != nil {
		return backup, err
	}
	if err := validateCanonicalProfileSourceName(backup.SourceName); err != nil {
		return backup, errors.New("profile backup source name is invalid")
	}
	if len(backup.RoutingPolicy.RuntimePolicy.CandidatePaths) > model.MaxRuntimePolicyPaths {
		profile, config, err := clash.ImportProfile(backup.SourceName, []byte(backup.Content))
		if err != nil {
			return backup, errors.New("profile backup configuration is invalid")
		}
		bounded, err := boundPreviousDefaultPolicy(&backup.RoutingPolicy, profile)
		// Backups from before node-only profiles acquired local backup groups
		// enumerated just DIRECT and the real nodes. Never drop source groups.
		sourceGroups, _ := config.Raw["proxy-groups"].([]any)
		if !bounded && err == nil && config.LocalDirectDefault && len(sourceGroups) == 0 {
			profile.ProxyGroups = nil
			_, err = boundPreviousDefaultPolicy(&backup.RoutingPolicy, profile)
		}
		if err != nil {
			return backup, errors.New("profile backup routing policy fields are invalid")
		}
	}
	policy := backup.RoutingPolicy.RuntimePolicy
	policyCommand := runtimePolicyMutationCommand{Enabled: &policy.Enabled, CandidatePaths: backupMutationPaths(policy.CandidatePaths),
		Strategy: "RUNTIME_STRATEGY_" + strings.ToUpper(policy.Strategy), LogLevel: "RUNTIME_LOG_LEVEL_" + strings.ToUpper(policy.LogLevel),
		CacheTTLSeconds: uint64(policy.CacheTTLSeconds), SuspectThreshold: uint32(policy.SuspectThreshold), ProbeTimeoutMS: uint32(policy.ProbeTimeoutMS),
		ProbeExpected: policy.ProbeExpected, BandwidthBytes: uint64(policy.BandwidthBytes)}
	if policy.SuspectThreshold < 0 || policy.ProbeTimeoutMS < 0 || uint64(policy.SuspectThreshold) > uint64(maxRuntimeSuspectThreshold) || uint64(policy.ProbeTimeoutMS) > uint64(maxRuntimeProbeTimeoutMS) || validateRuntimePolicyCommand(policyCommand) != nil {
		return backup, errors.New("profile backup routing policy fields are invalid")
	}
	if backup.AppScope != nil {
		canonical, err := backup.AppScope.Canonical()
		if err != nil || !reflect.DeepEqual(canonical, *backup.AppScope) {
			return backup, errors.New("profile backup application selection is invalid")
		}
	}
	seen := make(map[string]bool, len(backup.RuleOverlays))
	for _, rule := range backup.RuleOverlays {
		if rule.ID == "" || len(rule.ID) > 256 || seen[rule.ID] || len(rule.Name) > maxRuntimeCommandText ||
			len(rule.Value) > maxRuntimeCommandText || len(rule.CandidatePaths) > maxRuntimeCommandPaths ||
			rule.CacheTTLSeconds < 0 || rule.CacheTTLSeconds > int64(maxRuntimeCacheTTLSeconds) {
			return backup, errors.New("profile backup contains an invalid rule")
		}
		seen[rule.ID] = true
		kind := "RUNTIME_MATCH_KIND_" + strings.ReplaceAll(strings.ToUpper(rule.Kind), "-", "_")
		if err := validateRuntimeMatch(kind, rule.Value, true); err != nil {
			return backup, errors.New("profile backup contains an invalid rule match")
		}
		command := ruleOverlayMutationCommand{Enabled: &rule.Enabled, Name: rule.Name, Kind: kind, Value: rule.Value,
			CandidatePaths: backupMutationPaths(rule.CandidatePaths), Strategy: "RUNTIME_STRATEGY_" + strings.ToUpper(rule.Strategy), CacheTTLSeconds: uint64(rule.CacheTTLSeconds)}
		if rule.FixedPath != nil {
			value := backupMutationPaths([]model.PathRef{*rule.FixedPath})[0]
			command.FixedPath = &value
		}
		if validateRuleOverlayCommand(command) != nil {
			return backup, errors.New("profile backup contains an invalid rule configuration")
		}
	}
	return backup, nil
}

func backupMutationPaths(paths []model.PathRef) []runtimeMutationPath {
	result := make([]runtimeMutationPath, 0, len(paths))
	for _, path := range paths {
		result = append(result, runtimeMutationPath{Type: "PATH_TYPE_" + strings.ToUpper(path.Type), Name: path.Name})
	}
	return result
}

func profileDesiredStateEqual(before, after stateFile, id string) bool {
	left, right := before.Profiles[id], after.Profiles[id]
	return left.ContentRef == right.ContentRef && left.Profile != nil && right.Profile != nil &&
		left.Profile.SourceName == right.Profile.SourceName &&
		reflect.DeepEqual(before.RoutingPolicy[id], after.RoutingPolicy[id]) &&
		reflect.DeepEqual(before.RuleOverlays[id], after.RuleOverlays[id]) &&
		reflect.DeepEqual(before.AppVpnScopes[id], after.AppVpnScopes[id]) &&
		profileRepairInputsEqual(left.RepairInputs, right.RepairInputs) &&
		enhancementProfileDesiredEqual(before, after, id)
}

func profilePortableRepairInputsEqual(before, after stateFile, id string) (bool, error) {
	left, err := backupProfileRepairInputs(before, id)
	if err != nil {
		return false, err
	}
	right, err := backupProfileRepairInputs(after, id)
	if err != nil {
		return false, err
	}
	leftScoped, err := backupProfileScopedRepairInputs(before, id)
	if err != nil {
		return false, err
	}
	rightScoped, err := backupProfileScopedRepairInputs(after, id)
	if err != nil {
		return false, err
	}
	return reflect.DeepEqual(left, right) && reflect.DeepEqual(leftScoped, rightScoped), nil
}

func recordProfileRevisionTransitions(before stateFile, after *stateFile, now time.Time) error {
	var changed []string
	repairsChanged := !reflect.DeepEqual(before.RuntimePersistentRepairs, after.RuntimePersistentRepairs)
	for id, current := range after.Profiles {
		if current.Profile == nil {
			continue
		}
		_, existed := before.Profiles[id]
		desiredChanged := !existed || !profileDesiredStateEqual(before, *after, id)
		if !desiredChanged {
			if !repairsChanged {
				continue
			}
			// Live repair intent also travels in backups, while reports and
			// native-use facts do not. Compare that portable projection before
			// encoding; preserve the existing editable-history semantics.
			equal, err := profilePortableRepairInputsEqual(before, *after, id)
			if err != nil {
				return err
			}
			if equal {
				continue
			}
		}
		// Admit only desired-state changes whose complete portable document
		// fits. Otherwise the last accepted edit can strand every later edit
		// that must retain it in history. Runtime/journal-only changes do not
		// encode unchanged configurations.
		backup, err := backupForProfile(*after, id)
		if err != nil {
			return err
		}
		if _, err := encodePortableProfileBackup(backup); err != nil {
			return err
		}
		if desiredChanged {
			changed = append(changed, id)
		}
	}
	for _, id := range changed {
		previous, exists := before.Profiles[id]
		if !exists || previous.Profile == nil {
			continue
		}
		current := after.Profiles[id]
		backup, err := backupForProfile(before, id)
		if err != nil {
			return err
		}
		body, err := encodePortableProfileBackup(backup)
		if err != nil {
			return err
		}
		descriptor := profileContentDescriptor(string(body))
		revision := storedProfileRevision{BackupRef: descriptor, BackupContent: string(body), Summary: model.ProfileRevisionSummary{
			RevisionID: descriptor.ContentSHA256, SourceName: previous.Profile.SourceName,
			ContentSHA256: previous.ContentRef.ContentSHA256, SavedUnixSeconds: now.Unix(),
			NodeCount: uint32(len(previous.Profile.Nodes)), RuleCount: uint32(len(backup.RuleOverlays)),
		}}
		history := []storedProfileRevision{revision}
		for _, old := range previous.History {
			if old.Summary.RevisionID != revision.Summary.RevisionID {
				history = append(history, old)
			}
		}
		if len(history) > maxProfileRevisions {
			history = history[:maxProfileRevisions]
		}
		current.History = history
		after.Profiles[id] = current
	}
	pruneProfileRevisionBudget(after)
	return nil
}

func pruneProfileRevisionBudget(state *stateFile) {
	type entry struct {
		profileID, revisionID string
		at                    int64
		bytes                 uint64
	}
	var entries []entry
	var total uint64
	for id, stored := range state.Profiles {
		for _, revision := range stored.History {
			entries = append(entries, entry{id, revision.Summary.RevisionID, revision.Summary.SavedUnixSeconds, revision.BackupRef.ContentSizeBytes})
			total += revision.BackupRef.ContentSizeBytes
		}
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].at != entries[j].at {
			return entries[i].at < entries[j].at
		}
		if entries[i].profileID != entries[j].profileID {
			return entries[i].profileID < entries[j].profileID
		}
		return entries[i].revisionID < entries[j].revisionID
	})
	for _, item := range entries {
		if total <= maxProfileHistoryBytes {
			break
		}
		stored := state.Profiles[item.profileID]
		kept := make([]storedProfileRevision, 0, len(stored.History))
		for _, revision := range stored.History {
			if revision.Summary.RevisionID != item.revisionID {
				kept = append(kept, revision)
			}
		}
		stored.History = kept
		state.Profiles[item.profileID] = stored
		total -= item.bytes
	}
}

func validateProfileLifecycleState(state *stateFile, requireBody bool) error {
	if err := validateProfileRepairInputs(state); err != nil {
		return err
	}
	var total uint64
	for _, stored := range state.Profiles {
		if len(stored.History) > maxProfileRevisions {
			return errors.New("profile revision history exceeds its retained count")
		}
		if stored.Subscription != nil {
			validated, err := profileSubscriptionMetadata(stored.Subscription.URL, stored.Subscription.TrustedLANHTTPS)
			if err != nil || validated.URLSHA256 != stored.Subscription.URLSHA256 || validated.DisplayURL != stored.Subscription.DisplayURL ||
				((stored.Subscription.SourceID != "" || stored.Subscription.TrustedLANHTTPS) && !validConfigurationRevision(stored.Subscription.SourceID)) {
				return errors.New("profile subscription metadata is invalid")
			}
		}
		seen := make(map[string]bool)
		for _, revision := range stored.History {
			if err := validateProfileContentDescriptor(revision.BackupRef); err != nil {
				return errors.New("profile revision descriptor is invalid")
			}
			if revision.Summary.RevisionID != revision.BackupRef.ContentSHA256 || seen[revision.Summary.RevisionID] ||
				!canonicalSHA256String(revision.Summary.ContentSHA256) || revision.Summary.SavedUnixSeconds <= 0 {
				return errors.New("profile revision identity is invalid")
			}
			seen[revision.Summary.RevisionID] = true
			if requireBody {
				if err := validateProfileContentStringBody(revision.BackupContent, revision.BackupRef); err != nil {
					return errors.New("profile revision body is invalid")
				}
			}
			total += revision.BackupRef.ContentSizeBytes
		}
	}
	if total > maxProfileHistoryBytes {
		return errors.New("profile revision history exceeds its retained byte budget")
	}
	return nil
}

func (s *Service) GetProfileLifecycle(ctx context.Context, profileID string) (*model.ProfileLifecycle, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	store := s.stateStore()
	store.mu.Lock()
	defer store.mu.Unlock()
	stored, ok := store.state.Profiles[profileID]
	if !ok {
		return nil, ErrProfileNotFound
	}
	revision, err := profileConfigurationRevision(store.state, profileID, store.version.Lineage)
	if err != nil {
		return nil, err
	}
	result := &model.ProfileLifecycle{ProfileID: profileID, ConfigurationRevision: revision}
	result.RepairStateRevision = profileRepairStateRevision(store.state, profileID, store.version.Lineage)
	for _, historical := range stored.History {
		result.Revisions = append(result.Revisions, historical.Summary)
	}
	if stored.Subscription != nil {
		value := *stored.Subscription
		result.Subscription = &value
	}
	return result, nil
}

type profileBackupExport struct {
	profileID, configuration string
	version                  model.StateVersion
	body                     string
	descriptor               model.ProfileContentDescriptor
	expiry                   *time.Timer
	validUntil               time.Time
}

func (store *stateStore) clearProfileExportLocked() {
	if cached := store.profileExport; cached != nil {
		cached.expiry.Stop()
		store.profileExport = nil
	}
}

func (s *Service) GetProfileRevision(ctx context.Context, request model.GetProfileRevisionRequest) (*model.ProfileRevisionChunk, error) {
	return s.stateStore().getProfileRevision(ctx, request, encodePortableProfileBackup)
}

func (store *stateStore) getProfileRevision(ctx context.Context, request model.GetProfileRevisionRequest, encode func(portableProfileBackup) ([]byte, error)) (*model.ProfileRevisionChunk, error) {
	if !validConfigurationRevision(request.ExpectedConfigurationRevision) || request.MaxChunkBytes == 0 || request.MaxChunkBytes > MaxProfileContentChunkBytes {
		return nil, errors.New("profile revision read fence or chunk size is invalid")
	}
	store.profileExportMu.Lock()
	defer store.profileExportMu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	store.mu.Lock()
	version := store.versionLocked()
	if cached := store.profileExport; request.RevisionID == "" && cached != nil && cached.version == version && cached.profileID == request.ProfileID && cached.configuration == request.ExpectedConfigurationRevision && time.Now().Before(cached.validUntil) {
		store.mu.Unlock()
		return profileBackupChunk(request, cached.body, cached.descriptor)
	}
	if !configurationRevisionMatches(store, request.ProfileID, request.ExpectedConfigurationRevision) {
		store.mu.Unlock()
		return nil, ErrProfileConfigurationChanged
	}
	if request.RevisionID != "" {
		for _, revision := range store.state.Profiles[request.ProfileID].History {
			if revision.Summary.RevisionID == request.RevisionID {
				store.mu.Unlock()
				return profileBackupChunk(request, revision.BackupContent, revision.BackupRef)
			}
		}
		store.mu.Unlock()
		return nil, errors.New("profile revision is no longer retained")
	}
	store.clearProfileExportLocked()
	backup, err := backupForProfile(store.state, request.ProfileID)
	store.mu.Unlock()
	if err != nil {
		return nil, err
	}
	encoded, err := encode(backup)
	if err != nil {
		return nil, err
	}
	body := string(encoded)
	descriptor := profileContentDescriptor(body)
	store.mu.Lock()
	defer store.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if store.versionLocked() != version {
		return nil, ErrProfileConfigurationChanged
	}
	if store.lifecycle == stateLifecycleClosed {
		return profileBackupChunk(request, body, descriptor)
	}
	const lifetime = 2 * time.Minute
	cached := &profileBackupExport{profileID: request.ProfileID, configuration: request.ExpectedConfigurationRevision,
		version: version, body: body, descriptor: descriptor, validUntil: time.Now().Add(lifetime)}
	store.profileExport = cached
	cached.expiry = time.AfterFunc(lifetime, func() {
		store.mu.Lock()
		defer store.mu.Unlock()
		if store.profileExport == cached {
			store.profileExport = nil
		}
	})
	return profileBackupChunk(request, body, descriptor)
}

func profileBackupChunk(request model.GetProfileRevisionRequest, body string, descriptor model.ProfileContentDescriptor) (*model.ProfileRevisionChunk, error) {
	if request.OffsetBytes >= uint64(len(body)) {
		return nil, errors.New("profile revision read offset is out of bounds")
	}
	end := min(request.OffsetBytes+uint64(request.MaxChunkBytes), uint64(len(body)))
	return &model.ProfileRevisionChunk{BackupDescriptor: descriptor, OffsetBytes: request.OffsetBytes, Chunk: []byte(body[request.OffsetBytes:end]), Complete: end == uint64(len(body))}, nil
}

// Validation never reports the supplied URL: query strings can contain
// credentials. Host separately validates every DNS result/redirect and binds
// the fetch to the physical underlay. Core performs no network I/O.
func profileSubscriptionMetadata(raw string, trustedLANHTTPS bool) (*model.ProfileSubscriptionMetadata, error) {
	if raw == "" || len(raw) > 4096 || raw != strings.TrimSpace(raw) || !utf8.ValidString(raw) {
		return nil, errors.New("subscription URL is invalid")
	}
	for _, ch := range raw {
		if unicode.IsControl(ch) {
			return nil, errors.New("subscription URL is invalid")
		}
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Fragment != "" || u.Opaque != "" ||
		(u.Port() != "" && u.Port() != "443") {
		return nil, errors.New("subscription requires an HTTPS URL without user info, fragment, or custom port")
	}
	host := strings.ToLower(u.Hostname())
	ip, ipErr := netip.ParseAddr(host)
	displayHost := u.Hostname()
	if trustedLANHTTPS {
		name := strings.TrimSuffix(host, ".")
		if strings.ContainsAny(host, "%") || strings.Contains(raw, "#") || name == "localhost" || strings.HasSuffix(name, ".localhost") ||
			name == "metadata" || name == "instance-data" || name == "metadata.google.internal" || name == "metadata.azure.internal" ||
			(ipErr != nil && strings.Trim(host, "0123456789.") == "") ||
			(ipErr == nil && (!ip.IsPrivate() || ip.Is4In6() || awsMetadataNetwork.Contains(ip) || googleMetadataNetwork.Contains(ip))) {
			return nil, errors.New("subscription requires a private LAN HTTPS host")
		}
		if ip.Is6() {
			displayHost = "[" + displayHost + "]"
		}
	} else {
		if host == "localhost" || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".local") || !strings.Contains(host, ".") {
			return nil, errors.New("subscription host must be public")
		}
		if ipErr == nil && (!ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast()) {
			return nil, errors.New("subscription host must be public")
		}
	}
	return &model.ProfileSubscriptionMetadata{
		URL: raw, DisplayURL: "https://" + displayHost + "/…", URLSHA256: "sha256:" + sha256Hex([]byte(raw)), TrustedLANHTTPS: trustedLANHTTPS,
	}, nil
}

var (
	awsMetadataNetwork    = netip.MustParsePrefix("fd00:ec2::/32")
	googleMetadataNetwork = netip.MustParsePrefix("fd20:ce::/32")
)

func restoreBackupConfiguration(state *stateFile, profile *model.Profile, backup portableProfileBackup, now time.Time) error {
	bundle := model.CloneRoutingPolicyBundle(backup.RoutingPolicy)
	bundle.ProfileID = profile.ID
	bundle.RuntimePolicy.ProfileID = profile.ID
	bundle.ResolvedProfileContentSHA256 = profile.ContentSHA256
	if state.RoutingPolicyAuthority.MigrationState == model.RoutingPolicyMigrationAdopted {
		if bundle.DynamicRulesEnabled == nil {
			value := true
			bundle.DynamicRulesEnabled = &value
		}
		bundle.MigrationState = model.RoutingPolicyMigrationAdopted
		if bundle.Compatibility == model.RoutingPolicyCompatibilityMigrationRequired {
			bundle.Compatibility = model.RoutingPolicyCompatibilityApplicable
			bundle.Issues = nil
		}
		hash, err := policycatalog.CanonicalPolicySHA256(bundle)
		if err != nil {
			return errors.New("backup routing policy is invalid")
		}
		bundle.PolicySHA256 = hash
	} else {
		bundle = legacyRoutingPolicyBundle(profile, bundle.RuntimePolicy)
	}
	state.RoutingPolicy[profile.ID] = bundle
	state.RuntimePolicy[profile.ID] = cloneRuntimePolicy(bundle.RuntimePolicy)
	state.RuleOverlays[profile.ID] = cloneStateRuleOverlays(backup.RuleOverlays)
	for index := range state.RuleOverlays[profile.ID] {
		state.RuleOverlays[profile.ID][index].ProfileID = profile.ID
	}
	if backup.AppScope == nil {
		delete(state.AppVpnScopes, profile.ID)
	} else {
		state.AppVpnScopes[profile.ID] = backup.AppScope.Clone()
	}
	if err := restoreProfileRepairInputsWithScoped(state, profile.ID, backup.RepairInputs, backup.ScopedRepairInputs, now.UnixMilli()); err != nil {
		return err
	}
	return restoreEnhancementInputs(state, profile.ID, backup.EnhancementInputs, now.UnixMilli())
}

func profileUpdateRejection(err error) *mutationRejection {
	code := "invalid_payload"
	if errors.Is(err, ErrProfileConfigurationChanged) || errors.Is(err, ErrProfileRepairInputsChanged) {
		code = "conflict"
	}
	if errors.Is(err, ErrProfileNotFound) {
		code = "not_found"
	}
	return &mutationRejection{code: code, message: err.Error()}
}
