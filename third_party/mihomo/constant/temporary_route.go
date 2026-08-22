package constant

// TemporaryRouteAdmission is an opaque, process-local execution capability.
// Implementations must perform bounded nonblocking reads only. It is never
// serialized and must consult current membership at every new adapter attempt.
type TemporaryRouteAdmission interface {
	Allows(metadata *Metadata, candidate string) bool
}
