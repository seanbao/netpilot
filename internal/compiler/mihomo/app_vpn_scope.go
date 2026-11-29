package mihomo

import (
	"errors"

	"github.com/seanbao/netpilot/internal/model"
	"gopkg.in/yaml.v3"
)

// AppVpnScopeFromConfig reads only the exact supplied artifact. It never reads
// current Core state, so restart and rollback preserve the admitted scope.
func AppVpnScopeFromConfig(config string) (model.AppVpnScope, error) {
	// Older persisted artifacts have no compilation receipt. Decode only their
	// TUN projection; unrelated rules and providers need no Go representation.
	var document struct {
		Tun map[string]any `yaml:"tun"`
	}
	if len(config) > 8*1024*1024 || yaml.Unmarshal([]byte(config), &document) != nil {
		return model.AppVpnScope{}, errors.New("app VPN scope config is invalid")
	}
	return appVpnScopeFromTun(document.Tun)
}

func appVpnScopeFromDocument(root map[string]any) (model.AppVpnScope, error) {
	tun, err := mapValue(root["tun"], "tun")
	if err != nil {
		return model.AppVpnScope{}, err
	}
	return appVpnScopeFromTun(tun)
}

func appVpnScopeFromTun(tun map[string]any) (model.AppVpnScope, error) {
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
		names, err := appScopePackageNames(value)
		if err != nil {
			return model.AppVpnScope{}, err
		}
		if len(names) == 0 {
			continue
		}
		if scope.Mode != model.AppVpnScopeAll {
			return model.AppVpnScope{}, errors.New("app VPN scope cannot combine include and exclude lists")
		}
		scope.Mode = field.mode
		scope.PackageNames = append(scope.PackageNames, names...)
	}
	return scope.Canonical()
}

func appScopePackageNames(value any) ([]string, error) {
	switch list := value.(type) {
	case []string:
		return list, nil
	case []any:
		names := make([]string, len(list))
		for i, item := range list {
			name, ok := item.(string)
			if !ok {
				return nil, errors.New("app VPN scope package must be a string")
			}
			names[i] = name
		}
		return names, nil
	default:
		return nil, errors.New("app VPN scope package list must be a sequence")
	}
}

// WithAppVpnScope is used only on Core-compiled artifacts. The resulting YAML
// is hashed and persisted through the normal immutable artifact path.
func WithAppVpnScope(config string, scope model.AppVpnScope) (string, error) {
	var root map[string]any
	if err := yaml.Unmarshal([]byte(config), &root); err != nil {
		return "", err
	}
	if _, err := applyAppVpnScope(root, &scope); err != nil {
		return "", err
	}
	out, err := yaml.Marshal(root)
	return string(out), err
}

func applyAppVpnScope(root map[string]any, override *model.AppVpnScope) (model.AppVpnScope, error) {
	if override == nil {
		return appVpnScopeFromDocument(root)
	}
	canonical, err := override.Canonical()
	if err != nil {
		return model.AppVpnScope{}, err
	}
	tun, err := mapValue(root["tun"], "tun")
	if err != nil {
		return model.AppVpnScope{}, err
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
	return canonical, nil
}
