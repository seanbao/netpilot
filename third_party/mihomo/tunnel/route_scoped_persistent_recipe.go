package tunnel

// A reviewed persistent domain/address scope pins this occurrence's already
// resolved destination. It never supplies a destination or starts resolution.
type RouteScopedActualDestinationPermit interface {
	RequiresRouteScopedActualDestinationIP() bool
}

// RecipeObjectReferences exposes only the exact retained capture-local first
// edge. It neither reconstructs an actor nor selects a leaf by display name.
func (e *RouteScopedExecution) RecipeObjectReferences() RouteScopedExecutionRequest {
	if e == nil {
		return RouteScopedExecutionRequest{}
	}
	return e.request
}
