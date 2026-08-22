package appservice

import (
	"github.com/seanbao/netpilot/internal/importer/clash"
	"github.com/seanbao/netpilot/internal/model"
)

// Derived fields in older stored profiles used a naive comma split. Rebuild
// only a recognized projection whose Raw also matches the immutable source
// content at the same rule ordinal. Current reads avoid reparsing the YAML.
// No persisted profile, configuration revision or consent identity is changed.
func projectProfileReadModel(profile *model.Profile, content string) *model.Profile {
	projected := cloneProfile(profile)
	if projected == nil {
		return nil
	}
	legacyLight := len(projected.Rules) == 0 && (len(projected.Nodes) != 0 || len(projected.ProxyGroups) != 0)
	needsRepair := legacyLight
	for _, rule := range projected.Rules {
		current, known := clash.ReprojectLegacyRule(rule)
		needsRepair = needsRepair || known && current != rule
	}
	if !needsRepair || len(content) > MaxProfileContentBytes ||
		validateProfileContentStringBody(content, model.ProfileContentDescriptor{
			ContentSizeBytes: projected.ContentSizeBytes, ContentSHA256: projected.ContentSHA256,
		}) != nil {
		return projected
	}
	source, cfg, err := clash.ImportProfile(projected.SourceName, []byte(content))
	if err == nil && legacyLight && cfg.LocalDirectDefault {
		projected.Rules, projected.ProxyGroups, projected.Warnings = source.Rules, source.ProxyGroups, source.Warnings
		return projected
	}
	if err != nil || len(source.Rules) != len(projected.Rules) {
		return projected
	}
	for i, rule := range projected.Rules {
		if source.Rules[i].Raw == rule.Raw {
			projected.Rules[i], _ = clash.ReprojectLegacyRule(rule)
		}
	}
	return projected
}
