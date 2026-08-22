package mihomo

import (
	"errors"
	"github.com/seanbao/netpilot/internal/model"
	"gopkg.in/yaml.v3"
)

// AppVpnScopeFromConfig reads only the exact supplied artifact. It never reads
// current Core state, so restart and rollback preserve the admitted scope.
func AppVpnScopeFromConfig(config string) (model.AppVpnScope, error) {
	var root map[string]any
	if len(config) > 8*1024*1024 || yaml.Unmarshal([]byte(config), &root) != nil {
		return model.AppVpnScope{}, errors.New("app VPN scope config is invalid")
	}
	tun, err := mapValue(root["tun"], "tun")
	if err != nil {
		return model.AppVpnScope{}, err
	}
	scope := model.AppVpnScope{Mode: model.AppVpnScopeAll, PackageNames: []string{}}
	for _, field := range []struct {
		key  string
		mode model.AppVpnScopeMode
	}{
		{"include-package", model.AppVpnScopeInclude}, {"exclude-package", model.AppVpnScopeExclude},
	} {
		value, exists := tun[field.key]
		if !exists || value == nil {
			continue
		}
		list, ok := value.([]any)
		if !ok {
			return model.AppVpnScope{}, errors.New("app VPN scope package list must be a sequence")
		}
		if len(list) == 0 {
			continue
		}
		if scope.Mode != model.AppVpnScopeAll {
			return model.AppVpnScope{}, errors.New("app VPN scope cannot combine include and exclude lists")
		}
		scope.Mode = field.mode
		for _, item := range list {
			name, ok := item.(string)
			if !ok {
				return model.AppVpnScope{}, errors.New("app VPN scope package must be a string")
			}
			scope.PackageNames = append(scope.PackageNames, name)
		}
	}
	return scope.Canonical()
}

// WithAppVpnScope is used only on Core-compiled artifacts. The resulting YAML
// is hashed and persisted through the normal immutable artifact path.
func WithAppVpnScope(config string, scope model.AppVpnScope) (string, error) {
	canonical, err := scope.Canonical()
	if err != nil {
		return "", err
	}
	var root map[string]any
	if err := yaml.Unmarshal([]byte(config), &root); err != nil {
		return "", err
	}
	tun, err := mapValue(root["tun"], "tun")
	if err != nil {
		return "", err
	}
	if tun == nil {
		tun = map[string]any{}
	}
	delete(tun, "include-package")
	delete(tun, "exclude-package")
	if canonical.Mode == model.AppVpnScopeInclude {
		tun["include-package"] = canonical.PackageNames
	}
	if canonical.Mode == model.AppVpnScopeExclude {
		tun["exclude-package"] = canonical.PackageNames
	}
	root["tun"] = tun
	out, err := yaml.Marshal(root)
	return string(out), err
}
