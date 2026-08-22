package appservice

// RuntimeScopedCurrentStatus is one process-local read of existing opaque
// custody. It is not a serialized permission, a lease or a replacement source.
// Unavailable fails closed; it does not claim that Native is known invalid.
// Only failure to acquire the original Core store mutex is StoreBusy.
type RuntimeScopedCurrentStatus uint8

const (
	RuntimeScopedCurrentUnavailable RuntimeScopedCurrentStatus = iota
	RuntimeScopedCurrentReady
	RuntimeScopedCurrentStoreBusy
)
