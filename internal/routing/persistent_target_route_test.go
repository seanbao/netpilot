package routing

import (
	"reflect"
	"strings"
	"testing"
)

func persistentExecutionFixture(t *testing.T) (TemporaryTargetRouteContext, PersistentTargetRouteExecution) {
	t.Helper()
	in, temporary := temporaryTargetFixture(t)
	e, err := BuildPersistentTargetRouteExecution(in.Context, PersistentTargetRouteExecution{
		RecordID: "prr1:" + strings.Repeat("a", 32), RecordRevision: 2, RecordIdentitySHA256: routeCatalogTestHash("b"),
		SavedAtUnixMS: in.Context.NowUnixMS, SourceBindingSHA256: routeCatalogTestHash("c"),
		Scope:          PersistentTargetRouteScope{Domains: []string{in.MatchScope.ExactTarget.Value}, DomainSuffixes: []string{}, AddressPrefixes: []string{"8.8.8.0/24"}, AddressProviders: []string{}},
		VerifiedTarget: *in.MatchScope.ExactTarget, VerifiedAddress: "8.8.8.8", Authority: temporary.Authority, SelectedPath: temporary.SelectedPath,
		IssuedAtUnixMS: in.Context.NowUnixMS, ValidUntilUnixMS: in.Context.NowUnixMS + MaxPersistentTargetExecutionMS,
	})
	if err != nil {
		t.Fatal(err)
	}
	return in.Context, e
}

func persistentCollectionFixture(t *testing.T, e PersistentTargetRouteExecution, epoch uint64, entries ...PersistentTargetRouteExecution) PersistentTargetRouteCollection {
	t.Helper()
	c, err := BuildPersistentTargetRouteCollection(PersistentTargetRouteCollection{Epoch: epoch, Source: e.Authority.Source, CatalogIdentitySHA256: e.Authority.CatalogIdentitySHA256, Network: e.Authority.Network, Entries: entries})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestPersistentExecutionRefreshPreservesMembershipAndRevocation(t *testing.T) {
	ctx, e := persistentExecutionFixture(t)
	first := persistentCollectionFixture(t, e, 2, e)
	ctx.NowUnixMS += 100
	refresh := e
	refresh.IssuedAtUnixMS, refresh.ValidUntilUnixMS = ctx.NowUnixMS, ctx.NowUnixMS+MaxPersistentTargetExecutionMS
	refresh, err := BuildPersistentTargetRouteExecution(ctx, refresh)
	if err != nil {
		t.Fatal(err)
	}
	second := persistentCollectionFixture(t, e, 2, refresh)
	if first.IdentitySHA256 == second.IdentitySHA256 || ValidatePersistentTargetSuccessor(first, second) != nil {
		t.Fatal("lease refresh changed membership")
	}
	empty := persistentCollectionFixture(t, e, 3)
	if ValidatePersistentTargetSuccessor(second, empty) != nil {
		t.Fatal("empty revocation rejected")
	}
	for _, epoch := range []uint64{2, 3, 4} {
		if ValidatePersistentTargetSuccessor(empty, persistentCollectionFixture(t, e, epoch, refresh)) == nil {
			t.Fatal("removed record replayed")
		}
	}
	newEntry := refresh
	newEntry.RecordID, newEntry.RecordRevision = "prr1:"+strings.Repeat("d", 32), 4
	newEntry.ActivationRevision = 4
	newEntry, err = BuildPersistentTargetRouteExecution(ctx, newEntry)
	if err != nil {
		t.Fatal(err)
	}
	if ValidatePersistentTargetSuccessor(empty, persistentCollectionFixture(t, e, 4, newEntry)) != nil {
		t.Fatal("new reviewed record rejected")
	}
	if ValidatePersistentTargetSuccessor(first, persistentCollectionFixture(t, e, 2)) == nil {
		t.Fatal("membership changed without new epoch")
	}
}

func TestPersistentExecutionRefreshCannotRewriteReviewedScopeOrAnchor(t *testing.T) {
	_, e := persistentExecutionFixture(t)
	first := persistentCollectionFixture(t, e, 2, e)
	for name, change := range map[string]func(*PersistentTargetRouteExecution){
		"scope":              func(v *PersistentTargetRouteExecution) { v.Scope.AddressPrefixes = []string{"8.8.0.0/16"} },
		"original row":       func(v *PersistentTargetRouteExecution) { v.Authority.Rule.RuleIndex++ },
		"source definitions": func(v *PersistentTargetRouteExecution) { v.SourceBindingSHA256 = routeCatalogTestHash("d") },
		"reviewed path":      func(v *PersistentTargetRouteExecution) { v.SelectedPath = v.Authority.Rule.OriginalPath },
		"saved identity":     func(v *PersistentTargetRouteExecution) { v.RecordIdentitySHA256 = routeCatalogTestHash("d") },
	} {
		t.Run(name, func(t *testing.T) {
			v := e
			change(&v)
			v.IdentitySHA256, _ = persistentExecutionIdentity(v)
			// Independently valid hashes must not authorize an immutable rewrite.
			next := persistentCollectionFixture(t, e, 3, v)
			if ValidatePersistentTargetSuccessor(first, next) == nil {
				t.Fatal("refresh rewrote reviewed record")
			}
		})
	}
}

func TestPersistentReactivationUsesNewAdmissionWithoutChangingPriority(t *testing.T) {
	ctx, original := persistentExecutionFixture(t)
	newer := original
	newer.RecordID, newer.RecordRevision, newer.ActivationRevision = "prr1:"+strings.Repeat("c", 32), 3, 3
	newer, err := BuildPersistentTargetRouteExecution(ctx, newer)
	if err != nil {
		t.Fatal(err)
	}
	before := persistentCollectionFixture(t, original, 3, original, newer)
	disabled := persistentCollectionFixture(t, original, 4, newer)
	if err := ValidatePersistentTargetSuccessor(before, disabled); err != nil {
		t.Fatal(err)
	}
	resumed := original
	resumed.ActivationRevision = 5
	resumed, err = BuildPersistentTargetRouteExecution(ctx, resumed)
	if err != nil {
		t.Fatal(err)
	}
	after := persistentCollectionFixture(t, resumed, 5, newer, resumed)
	if err := ValidatePersistentTargetSuccessor(disabled, after); err != nil {
		t.Fatal(err)
	}
	if after.Entries[0].RecordID != newer.RecordID || after.Entries[1].RecordRevision != original.RecordRevision || resumed.RecordIdentitySHA256 != original.RecordIdentitySHA256 {
		t.Fatal("resume changed original priority or reviewed identity")
	}
	if ValidatePersistentTargetSuccessor(after, persistentCollectionFixture(t, original, 6, newer, original)) == nil {
		t.Fatal("older activation replaced explicit resume")
	}
}

func TestPersistentExecutionRejectsFixedOrForbiddenPermissionAndUnboundedLease(t *testing.T) {
	ctx, e := persistentExecutionFixture(t)
	for name, change := range map[string]func(*TemporaryTargetRouteContext, *PersistentTargetRouteExecution){
		"fixed": func(c *TemporaryTargetRouteContext, v *PersistentTargetRouteExecution) {
			c.Constraint.Class = RuleConstraintFixed
		},
		"forbidden candidate": func(c *TemporaryTargetRouteContext, v *PersistentTargetRouteExecution) {
			c.Constraint.ForbiddenPaths = []BoundPathRef{v.SelectedPath}
		},
		"global prohibition": func(c *TemporaryTargetRouteContext, v *PersistentTargetRouteExecution) {
			c.Policy.ForbiddenPaths = []BoundPathRef{v.SelectedPath}
		},
		"old issuance": func(c *TemporaryTargetRouteContext, v *PersistentTargetRouteExecution) { v.IssuedAtUnixMS-- },
		"overlong":     func(c *TemporaryTargetRouteContext, v *PersistentTargetRouteExecution) { v.ValidUntilUnixMS++ },
		"local": func(c *TemporaryTargetRouteContext, v *PersistentTargetRouteExecution) {
			v.VerifiedAddress = "127.0.0.1"
		},
		"missing address intersection": func(c *TemporaryTargetRouteContext, v *PersistentTargetRouteExecution) {
			v.Scope.AddressPrefixes = []string{}
		},
	} {
		t.Run(name, func(t *testing.T) {
			c, v := ctx, e
			change(&c, &v)
			if _, err := BuildPersistentTargetRouteExecution(c, v); err == nil {
				t.Fatal("invalid execution issued")
			}
		})
	}
}

func TestPersistentCollectionOwnsNestedScopeAndOrdersNewestFirst(t *testing.T) {
	ctx, e := persistentExecutionFixture(t)
	newer := e
	newer.RecordID, newer.RecordRevision = "prr1:"+strings.Repeat("b", 32), 3
	newer.ActivationRevision = 3
	newer, err := BuildPersistentTargetRouteExecution(ctx, newer)
	if err != nil {
		t.Fatal(err)
	}
	c := persistentCollectionFixture(t, e, 3, e, newer)
	if c.Entries[0].RecordID != newer.RecordID {
		t.Fatal("priority reversed")
	}
	e.Scope.Domains[0] = "changed.example"
	if reflect.DeepEqual(c.Entries[1].Scope, e.Scope) {
		t.Fatal("caller mutated retained scope")
	}
	if _, err := BuildPersistentTargetRouteCollection(PersistentTargetRouteCollection{Epoch: 3, Source: c.Source, CatalogIdentitySHA256: c.CatalogIdentitySHA256, Network: c.Network, Entries: []PersistentTargetRouteExecution{newer, newer}}); err == nil {
		t.Fatal("duplicate membership accepted")
	}
}
