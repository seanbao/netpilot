package appservice

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/model"
)

func TestSubscriptionUpdateRejectsUnknownRuleTargetBeforeReplacement(t *testing.T) {
	ctx := context.Background()
	store, err := newFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	service := newServiceWithStore(store)
	now := time.Now()
	source := "rules: ['MATCH,DIRECT']\n"
	profile := newLifecycleProfile(t, service, source)
	url := "https://example.org/subscription"
	owner := lifecycleForTest(t, service, profile.ID).ConfigurationRevision
	attach := mutationRequestForTest(t, now, 98401, CoreMutationUpdateProfileSubscription, model.UpdateProfileSubscriptionRequest{
		ProfileID: profile.ID, ExpectedConfigurationRevision: owner, URL: &url,
	})
	if result := executeMutationForTest(t, service, attach, now); result.State != MutationStateCommitted {
		t.Fatalf("attach subscription: %v", result.Error)
	}
	before := lifecycleForTest(t, service, profile.ID)
	body := []byte("rules: ['MATCH,token=private-value']\n")
	lease := stageLifecycleBody(t, service, body, now, "invalid-rule-target")
	command := model.ProfileUpdateCommand{Kind: model.ProfileUpdateYAML, ProfileID: &profile.ID,
		ExpectedConfigurationRevision: before.ConfigurationRevision, SubscriptionURLSHA256: before.Subscription.URLSHA256, ContentDescriptor: &lease.Descriptor}
	preview, err := service.PreviewProfileUpdate(ctx, command, &lease, now)
	var invalid *ProfileUpdateRuleTargetError
	if preview != nil || !errors.As(err, &invalid) || invalid.Location != "rules[0]" {
		t.Fatalf("invalid preview: %v", err)
	}
	apply := mutationRequestForTest(t, now, 98402, CoreMutationApplyProfileUpdate, model.ApplyProfileUpdateRequest{Command: command})
	apply.ProfileContentLease = &lease
	result := executeMutationForTest(t, service, apply, now)
	if result.State != MutationStateRejectedTerminal || !strings.Contains(result.Error, "rules[0]") || strings.Contains(result.Error, "private") {
		t.Fatalf("invalid subscription was not safely rejected: %v %s", result.State, result.Error)
	}
	after := lifecycleForTest(t, service, profile.ID)
	if !reflect.DeepEqual(after, before) || store.state.Profiles[profile.ID].Content != source || store.state.LastProfileID != profile.ID {
		t.Fatal("rejected replacement changed subscription, history, current content or active profile")
	}
}

func TestSubscriptionUpdateRejectsBrokenProxyGroupBeforeReplacement(t *testing.T) {
	for _, test := range []struct {
		name, group, field string
	}{
		{"missing outbound", "proxies: [DIRECT, token=private-outbound]", "proxies[1]"},
		{"missing provider", "use: [token=private-provider]", "use[0]"},
		{"missing empty fallback", "proxies: [DIRECT], empty-fallback: token=private-fallback", "empty-fallback"},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx := t.Context()
			store, err := newFileStore(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			service := newServiceWithStore(store)
			now := time.Now()
			const source = "rules: ['MATCH,DIRECT']\n"
			profile := newLifecycleProfile(t, service, source)
			url := "https://example.org/subscription"
			owner := lifecycleForTest(t, service, profile.ID).ConfigurationRevision
			attach := mutationRequestForTest(t, now, 98401, CoreMutationUpdateProfileSubscription, model.UpdateProfileSubscriptionRequest{
				ProfileID: profile.ID, ExpectedConfigurationRevision: owner, URL: &url,
			})
			if result := executeMutationForTest(t, service, attach, now); result.State != MutationStateCommitted {
				t.Fatalf("attach subscription: %v", result.Error)
			}
			before := lifecycleForTest(t, service, profile.ID)
			body := []byte("proxy-groups: [{name: group, type: select, " + test.group + "}]\nrules: ['MATCH,group']\n")
			lease := stageLifecycleBody(t, service, body, now, "broken-proxy-group")
			command := model.ProfileUpdateCommand{Kind: model.ProfileUpdateYAML, ProfileID: &profile.ID,
				ExpectedConfigurationRevision: before.ConfigurationRevision, SubscriptionURLSHA256: before.Subscription.URLSHA256, ContentDescriptor: &lease.Descriptor}
			location := "proxy-groups[0]." + test.field
			preview, err := service.PreviewProfileUpdate(ctx, command, &lease, now)
			if preview != nil || err == nil || !strings.Contains(err.Error(), location) || strings.Contains(err.Error(), "private") {
				t.Errorf("expected a redacted preview error at %s, got %v", location, err)
			}
			apply := mutationRequestForTest(t, now, 98402, CoreMutationApplyProfileUpdate, model.ApplyProfileUpdateRequest{Command: command})
			apply.ProfileContentLease = &lease
			result := executeMutationForTest(t, service, apply, now)
			if result.State != MutationStateRejectedTerminal || !strings.Contains(result.Error, location) || strings.Contains(result.Error, "private") {
				t.Errorf("expected a redacted rejection at %s, got %v %s", location, result.State, result.Error)
			}
			after := lifecycleForTest(t, service, profile.ID)
			if !reflect.DeepEqual(after, before) || store.state.Profiles[profile.ID].Content != source || store.state.LastProfileID != profile.ID {
				t.Error("rejected replacement changed subscription, history, current content or active profile")
			}
		})
	}
}

func TestSaveProfileRejectsBrokenLocalProxyGroupBeforeReplacement(t *testing.T) {
	ctx := t.Context()
	service := New()
	const source = "rules: ['MATCH,DIRECT']\n"
	profile := newLifecycleProfile(t, service, source)
	before := lifecycleForTest(t, service, profile.ID)
	edit := model.ImportProfileRequest{
		ProfileID:                    &profile.ID,
		ExpectedProfileContentSHA256: &profile.ContentSHA256,
		SourceName:                   "edited.yaml",
		Content:                      "proxy-groups: [{name: group, type: select, proxies: [removed]}]\nrules: ['MATCH,group']\n",
	}
	for _, action := range []func(context.Context, model.ImportProfileRequest) (*model.Profile, error){
		service.ImportProfile, service.SaveProfile,
	} {
		if updated, err := action(ctx, edit); updated != nil || err == nil || !strings.Contains(err.Error(), "proxy-groups[0].proxies[0]") {
			t.Fatalf("unexpected local YAML validation result: %v", err)
		}
	}
	after := lifecycleForTest(t, service, profile.ID)
	if !reflect.DeepEqual(after, before) || service.stateStore().state.Profiles[profile.ID].Content != source {
		t.Fatal("rejected edit changed the existing profile")
	}
}
