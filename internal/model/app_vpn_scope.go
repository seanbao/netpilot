package model

import (
	"errors"
	"regexp"
	"sort"
)

type AppVpnScopeMode string

const (
	AppVpnScopeAll     AppVpnScopeMode = "all"
	AppVpnScopeInclude AppVpnScopeMode = "include"
	AppVpnScopeExclude AppVpnScopeMode = "exclude"
	MaxAppVpnPackages                  = 512
)

// AppVpnScope controls which Android applications enter the VPN. It does not
// assign outbound routes to individual applications.
type AppVpnScope struct {
	Mode         AppVpnScopeMode `json:"mode"`
	PackageNames []string        `json:"package_names"`
}

var androidPackageName = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]*(\.[A-Za-z][A-Za-z0-9_]*)+$`)

func (scope AppVpnScope) Canonical() (AppVpnScope, error) {
	if scope.Mode != AppVpnScopeAll && scope.Mode != AppVpnScopeInclude && scope.Mode != AppVpnScopeExclude {
		return AppVpnScope{}, errors.New("app VPN scope mode is invalid")
	}
	if len(scope.PackageNames) > MaxAppVpnPackages || (scope.Mode == AppVpnScopeAll && len(scope.PackageNames) != 0) ||
		(scope.Mode == AppVpnScopeInclude && len(scope.PackageNames) == 0) {
		return AppVpnScope{}, errors.New("app VPN scope package count is invalid")
	}
	names := make([]string, 0, len(scope.PackageNames))
	seen := make(map[string]bool)
	for _, name := range scope.PackageNames {
		if len(name) > 255 || !androidPackageName.MatchString(name) || seen[name] {
			return AppVpnScope{}, errors.New("app VPN scope contains an invalid or duplicate package")
		}
		seen[name] = true
		names = append(names, name)
	}
	sort.Strings(names)
	return AppVpnScope{Mode: scope.Mode, PackageNames: names}, nil
}

func (scope AppVpnScope) Clone() AppVpnScope {
	return AppVpnScope{Mode: scope.Mode, PackageNames: append([]string{}, scope.PackageNames...)}
}

type UpdateAppVpnScopeRequest struct {
	ProfileID                     string      `json:"profile_id"`
	Scope                         AppVpnScope `json:"scope"`
	ExpectedConfigurationRevision string      `json:"expected_configuration_revision"`
}

type GetAppVpnScopeResult struct {
	ProfileID             string      `json:"profile_id"`
	Scope                 AppVpnScope `json:"scope"`
	ConfigurationRevision string      `json:"configuration_revision"`
}
