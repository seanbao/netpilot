package appservice

import (
	"strings"

	"github.com/seanbao/netpilot/internal/importer/clash"
	"github.com/seanbao/netpilot/internal/model"
)

// Recover older derived fields from the verified source at the same ordinal.
// The projection leaves persisted profile and configuration identities intact.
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
	needsGroupDefaults := false
	// A quoted YAML key can spell default-selected with escapes.
	if strings.Contains(content, "default-selected") || strings.Contains(content, `\`) {
		for _, group := range projected.ProxyGroups {
			needsGroupDefaults = needsGroupDefaults || group.DefaultSelected == ""
		}
	}
	needsRepair = needsRepair || needsGroupDefaults
	if !needsRepair || len(content) > MaxProfileContentBytes ||
		validateProfileContentStringBody(content, model.ProfileContentDescriptor{
			ContentSizeBytes: projected.ContentSizeBytes, ContentSHA256: projected.ContentSHA256,
		}) != nil {
		return projected
	}
	source, cfg, err := clash.ImportProfile(projected.SourceName, []byte(content))
	if err != nil {
		return projected
	}
	if legacyLight && cfg.LocalDirectDefault {
		projected.Rules, projected.ProxyGroups, projected.Warnings = source.Rules, source.ProxyGroups, source.Warnings
		return projected
	}
	if len(source.Rules) == len(projected.Rules) {
		for i, rule := range projected.Rules {
			if source.Rules[i].Raw == rule.Raw {
				projected.Rules[i], _ = clash.ReprojectLegacyRule(rule)
			}
		}
	}
	if needsGroupDefaults && len(source.ProxyGroups) == len(projected.ProxyGroups) {
		for i, group := range projected.ProxyGroups {
			fromSource := source.ProxyGroups[i]
			if group.DefaultSelected == "" && group.Name == fromSource.Name && group.Type == fromSource.Type {
				projected.ProxyGroups[i].DefaultSelected = fromSource.DefaultSelected
			}
		}
	}
	return projected
}
