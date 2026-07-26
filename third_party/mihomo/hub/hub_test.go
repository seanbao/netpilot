package hub

import (
	"errors"
	"testing"

	"github.com/metacubex/mihomo/config"
	"github.com/metacubex/mihomo/hub/executor"
)

func TestApplyConfigSkipsRouteForPrePublicationFailure(t *testing.T) {
	originalApplyEngineConfig := applyEngineConfig
	originalApplyRouteConfig := applyRouteConfig
	t.Cleanup(func() {
		applyEngineConfig = originalApplyEngineConfig
		applyRouteConfig = originalApplyRouteConfig
	})

	preparationErr := errors.New("candidate provider failed")
	applyEngineConfig = func(*config.Config, bool) error {
		return preparationErr
	}
	routeCalls := 0
	applyRouteConfig = func(*config.Config) {
		routeCalls++
	}

	err := ApplyConfig(&config.Config{})
	if !errors.Is(err, preparationErr) {
		t.Fatalf("ApplyConfig error = %v, want preparation failure", err)
	}
	if routeCalls != 0 {
		t.Fatalf("route apply calls = %d, want 0", routeCalls)
	}
}

func TestApplyConfigAppliesRouteAndReturnsPostPublicationFailure(t *testing.T) {
	originalApplyEngineConfig := applyEngineConfig
	originalApplyRouteConfig := applyRouteConfig
	t.Cleanup(func() {
		applyEngineConfig = originalApplyEngineConfig
		applyRouteConfig = originalApplyRouteConfig
	})

	retirementErr := errors.New("retired provider close failed")
	applyEngineConfig = func(*config.Config, bool) error {
		return executor.NewPostPublishError(retirementErr)
	}
	routeCalls := 0
	applyRouteConfig = func(*config.Config) {
		routeCalls++
	}

	err := ApplyConfig(&config.Config{})
	if !errors.Is(err, retirementErr) {
		t.Fatalf("ApplyConfig error = %v, want retirement failure", err)
	}
	if !executor.IsPostPublishError(err) {
		t.Fatalf("ApplyConfig error = %v, want post-publication classification", err)
	}
	if routeCalls != 1 {
		t.Fatalf("route apply calls = %d, want 1", routeCalls)
	}
}
