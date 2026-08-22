package routing

// RoutePlanSnapshotRefreshDeadline is the first time a publication needs to be
// rebuilt. Core cache reuse and the native Host wake-up/install fence share this
// deadline. It is not the authorization deadline of every rule: an installed
// catalog may still select its live cold template after a hot target expires.
// Per-flow execution must continue to check its own plan and source authority.
func RoutePlanSnapshotRefreshDeadline(snapshot RoutePlanSnapshot) int64 {
	deadline := snapshot.DefaultEntry.Plan.ValidUntilUnixMS
	if snapshot.DefaultEntryAbsent && snapshot.CatalogExecution != nil {
		deadline = snapshot.CatalogExecution.ValidUntilUnixMS
	}
	for _, entry := range snapshot.Entries {
		deadline = min(deadline, entry.Plan.ValidUntilUnixMS)
	}
	if execution := snapshot.CatalogExecution; execution != nil {
		if execution.FixedRouteOperations != nil {
			deadline = min(deadline, execution.FixedRouteOperations.ValidUntilUnixMS)
		}
		for _, hot := range execution.TargetPlans {
			deadline = min(deadline, hot.Plan.ValidUntilUnixMS)
		}
		if execution.TemporaryTargetRoutes != nil {
			for _, entry := range execution.TemporaryTargetRoutes.Entries {
				deadline = min(deadline, entry.ValidUntilUnixMS)
			}
		}
		if execution.PersistentTargetRoutes != nil {
			for _, entry := range execution.PersistentTargetRoutes.Entries {
				deadline = min(deadline, entry.ValidUntilUnixMS)
			}
		}
	}
	return deadline
}
