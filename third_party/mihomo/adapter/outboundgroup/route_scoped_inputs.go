package outboundgroup

// A cheap exact-built-in preflight before the scoped hot path invokes the
// bounded pure inspector. Count published inputs, not just filtered outputs.
// This performs no slice copies, touches, selection, health checks or DNS.
func (s *Selector) RouteScopedExecutionSmallInputs() bool {
	return s != nil && s.GroupBase.routeScopedExecutionSmallInputs(s.testUrl)
}

func (u *URLTest) RouteScopedExecutionSmallInputs() bool {
	return u != nil && u.selected.Load() == "" && u.GroupBase.routeScopedExecutionSmallInputs(u.testUrl)
}

func (f *Fallback) RouteScopedExecutionSmallInputs() bool {
	return f != nil && f.selected.Load() == "" && f.GroupBase.routeScopedExecutionSmallInputs(f.testUrl)
}

func (gb *GroupBase) routeScopedExecutionSmallInputs(testURL string) bool {
	if gb == nil || gb.Base == nil || len(gb.providers) == 0 || len(gb.providers) > 8 ||
		len(gb.routeFilter) > 1024 || len(gb.routeExcludeFilter) > 1024 || len(gb.routeExcludeType) > 1024 ||
		len(gb.filterRegs) > 8 || len(gb.excludeFilterRegs) > 8 || len(testURL) > 1024 {
		return false
	}
	total := 0
	for _, pd := range gb.providers {
		if _, err := routeInspectionProviderVehicle(pd); err != nil {
			return false
		}
		published := pd.Proxies() // exact recognized built-in; returns the native immutable published slice
		if len(published) > 64-total {
			return false
		}
		total += len(published)
	}
	return true
}
