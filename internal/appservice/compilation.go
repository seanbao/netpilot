package appservice

import (
	"context"
	"fmt"
	"reflect"
	"strings"

	"github.com/seanbao/netpilot/internal/compiler/mihomo"
	"github.com/seanbao/netpilot/internal/importer/clash"
	"github.com/seanbao/netpilot/internal/model"
)

func (s *Service) CompileProfile(ctx context.Context, req model.CompileProfileRequest) (*model.CompileResult, error) {
	return s.compileProfile(ctx, req)
}

func (s *Service) compileProfile(ctx context.Context, req model.CompileProfileRequest) (*model.CompileResult, error) {
	return s.compileProfileWithScope(ctx, req, nil)
}

func (s *Service) compileProfileWithScope(ctx context.Context, req model.CompileProfileRequest, override *model.AppVpnScope) (*model.CompileResult, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	target := req.Target
	if target == "" {
		target = "mihomo"
	}
	if req.RuntimeEvaluationUnixSeconds < 0 {
		return nil, fmt.Errorf("compile profile: runtime evaluation time is invalid")
	}
	if req.HostExecutionCapability != nil && req.RuntimeEvaluationUnixSeconds == 0 {
		return nil, fmt.Errorf("compile profile: runtime evaluation time is required for a tunnel artifact")
	}
	content := req.Content
	if len(content) > MaxProfileContentBytes {
		return nil, fmt.Errorf("compile profile: %w", validateProfileContentInput(content))
	}
	if strings.TrimSpace(content) == "" && req.ProfileID != "" {
		var err error
		content, err = s.profileContent(req.ProfileID)
		if err != nil {
			return nil, err
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := validateProfileContentInput(content); err != nil {
		return nil, fmt.Errorf("compile profile: %w", err)
	}
	sourceName := req.SourceName
	if sourceName == "" {
		sourceName = "inline"
	}
	profile, cfg, err := clash.ImportProfile(sourceName, []byte(content))
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if profileID := strings.TrimSpace(req.ProfileID); profileID != "" {
		profile.ID = profileID
	}
	switch target {
	case "mihomo":
		if req.HostExecutionCapability == nil {
			return mihomo.Compile(profile, cfg)
		}
		smartRouting := true
		if req.SmartRouting != nil {
			smartRouting = *req.SmartRouting
		}
		runtimeOptions, err := s.runtimeOptions(profile, req)
		if err != nil {
			return nil, err
		}
		return mihomo.CompileTunnel(profile, cfg, mihomo.Options{
			SmartRouting:            smartRouting,
			AppVpnScopeOverride:     override,
			Runtime:                 runtimeOptions,
			EvaluationUnixSeconds:   req.RuntimeEvaluationUnixSeconds,
			HostExecutionCapability: req.HostExecutionCapability.Clone(),
		})
	default:
		return nil, fmt.Errorf("compile profile: unsupported target %q", target)
	}
}

func (s *Service) CompileProfileFile(ctx context.Context, path string, target string) (*model.CompileResult, error) {
	return s.CompileProfileFileAt(ctx, path, target, 0, nil)
}

func (s *Service) CompileProfileFileAt(
	ctx context.Context,
	path string,
	target string,
	runtimeEvaluationUnixSeconds int64,
	hostExecutionCapability *model.TunnelArtifactHostExecutionCapability,
) (*model.CompileResult, error) {
	content, err := readProfileContentFile(ctx, path)
	if err != nil {
		return nil, err
	}
	return s.CompileProfile(ctx, model.CompileProfileRequest{
		SourceName:                   path,
		Content:                      content,
		Target:                       target,
		RuntimeEvaluationUnixSeconds: runtimeEvaluationUnixSeconds,
		HostExecutionCapability:      hostExecutionCapability,
	})
}

func (s *Service) runtimeOptions(profile *model.Profile, req model.CompileProfileRequest) (mihomo.RuntimeOptions, error) {
	options := mihomo.RuntimeOptions{
		RuntimePolicy: req.RuntimePolicy,
		RuleOverlays:  append([]model.RuleOverlay{}, req.RuleOverlays...),
		ClashAPI:      req.ClashAPI,
	}
	if req.RuntimeStateAuthoritative {
		if profile == nil {
			return mihomo.RuntimeOptions{}, fmt.Errorf("compile profile: authoritative runtime state requires a profile")
		}
		paths := availablePaths(profile)
		if options.RuntimePolicy == nil {
			policy := defaultRuntimePolicy(profile.ID, paths)
			options.RuntimePolicy = &policy
		} else {
			policy := normalizeRuntimePolicy(*options.RuntimePolicy, profile.ID, paths)
			options.RuntimePolicy = &policy
		}
		options.RuleOverlays = normalizeRequestRuleOverlaysAt(
			profile.ID,
			paths,
			options.RuleOverlays,
			req.RuntimeEvaluationUnixSeconds,
		)
		return options, nil
	}
	store := s.stateStore()
	store.mu.Lock()
	defer store.mu.Unlock()
	if profile != nil {
		paths := availablePaths(profile)
		if err := store.mutateAndSaveIfChangedLocked(func() bool {
			_, stored := store.state.Profiles[profile.ID]
			previousPolicy, hadPolicy := store.state.RuntimePolicy[profile.ID]
			previousOverlays := cloneRuleOverlays(store.state.RuleOverlays[profile.ID])
			if options.RuntimePolicy != nil {
				policy := normalizeRuntimePolicy(*options.RuntimePolicy, profile.ID, paths)
				options.RuntimePolicy = &policy
			}
			if len(options.RuleOverlays) > 0 {
				options.RuleOverlays = normalizeRequestRuleOverlaysAt(
					profile.ID,
					paths,
					options.RuleOverlays,
					req.RuntimeEvaluationUnixSeconds,
				)
			}
			if options.RuntimePolicy == nil {
				if stored {
					policy := runtimePolicyForProfile(store, profile.ID, paths)
					store.state.RuntimePolicy[profile.ID] = policy
					options.RuntimePolicy = &policy
				} else if policy, ok := store.state.RuntimePolicy[profile.ID]; ok {
					policy = normalizeRuntimePolicy(policy, profile.ID, paths)
					options.RuntimePolicy = &policy
				}
			}
			if stored && len(options.RuleOverlays) == 0 {
				options.RuleOverlays = ruleOverlaysForProfileAt(
					store,
					profile.ID,
					paths,
					req.RuntimeEvaluationUnixSeconds,
				)
			}
			return stored && (!hadPolicy ||
				!reflect.DeepEqual(previousPolicy, store.state.RuntimePolicy[profile.ID]) ||
				!reflect.DeepEqual(previousOverlays, store.state.RuleOverlays[profile.ID]))
		}); err != nil {
			return mihomo.RuntimeOptions{}, err
		}
	}
	return options, nil
}
