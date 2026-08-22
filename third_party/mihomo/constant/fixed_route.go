package constant

// FixedRouteAdmission is the process-local capability for one explicitly
// configured fixed operation, after the original native rule has matched.
// Implementations must use bounded nonblocking reads and bind the immutable
// target, original publication and operation; JSON labels alone grant nothing.
// The capability is checked again immediately before every adapter attempt.
type FixedRouteAdmission interface {
	Allows(metadata *Metadata, candidate string) bool
}
