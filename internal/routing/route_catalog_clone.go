package routing

// A plan is published independently to the native engine, to the retained
// ticket and to diagnostic readers. Preserve nil versus empty collections
// exactly. None of these functions validates or creates permission.
func CloneRouteCatalogExecution(value RouteCatalogExecution) RouteCatalogExecution {
	value.Templates = cloneSlicePreservingNil(value.Templates)
	for i := range value.Templates {
		t := &value.Templates[i]
		t.Candidates = cloneSlicePreservingNil(t.Candidates)
		t.ForbiddenPaths = cloneSlicePreservingNil(t.ForbiddenPaths)
		t.OrderedCandidates = cloneSlicePreservingNil(t.OrderedCandidates)
		t.Secondary = cloneCatalogScalar(t.Secondary)
	}
	value.ExcludedBindings = cloneSlicePreservingNil(value.ExcludedBindings)
	value.TargetPlans = cloneSlicePreservingNil(value.TargetPlans)
	for i := range value.TargetPlans {
		t := &value.TargetPlans[i]
		t.Binding.RuleIndex = cloneCatalogScalar(t.Binding.RuleIndex)
		t.TransferTrial = cloneCatalogScalar(t.TransferTrial)
		t.Constraint.AllowedPaths = cloneSlicePreservingNil(t.Constraint.AllowedPaths)
		t.Constraint.ForbiddenPaths = cloneSlicePreservingNil(t.Constraint.ForbiddenPaths)
		t.Scope.Candidates = cloneSlicePreservingNil(t.Scope.Candidates)
		t.Plan.OrderedCandidates = cloneSlicePreservingNil(t.Plan.OrderedCandidates)
		t.Plan.Secondary = cloneCatalogScalar(t.Plan.Secondary)
		if t.TransferPathGuard != nil {
			g := *t.TransferPathGuard
			g.Paths = cloneSlicePreservingNil(g.Paths)
			for j := range g.Paths {
				g.Paths[j].AdapterChain = cloneSlicePreservingNil(g.Paths[j].AdapterChain)
			}
			t.TransferPathGuard = &g
		}
	}
	if value.FixedRouteOperations != nil {
		f := *value.FixedRouteOperations
		f.Entries = cloneSlicePreservingNil(f.Entries)
		value.FixedRouteOperations = &f
	}
	if value.PersistentTargetRoutes != nil {
		p := *value.PersistentTargetRoutes
		p.Entries = cloneSlicePreservingNil(p.Entries)
		for i := range p.Entries {
			p.Entries[i].Scope = ClonePersistentTargetScope(p.Entries[i].Scope)
		}
		value.PersistentTargetRoutes = &p
	}
	if value.TemporaryTargetRoutes != nil {
		t := *value.TemporaryTargetRoutes
		t.Entries = cloneSlicePreservingNil(t.Entries)
		for i := range t.Entries {
			r := &t.Entries[i].Record
			r.MatchScope = CloneTemporaryTargetScope(r.MatchScope)
		}
		value.TemporaryTargetRoutes = &t
	}
	return value
}

func ClonePersistentTargetScope(scope PersistentTargetRouteScope) PersistentTargetRouteScope {
	scope.Domains = cloneSlicePreservingNil(scope.Domains)
	scope.DomainSuffixes = cloneSlicePreservingNil(scope.DomainSuffixes)
	scope.AddressPrefixes = cloneSlicePreservingNil(scope.AddressPrefixes)
	scope.AddressProviders = cloneSlicePreservingNil(scope.AddressProviders)
	return scope
}

func cloneCatalogScalar[T comparable](v *T) *T {
	if v == nil {
		return nil
	}
	result := *v
	return &result
}
