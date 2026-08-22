package constant

// An execution capability rechecks current committed membership immediately
// before each new adapter attempt; it never authorizes replay of payload bytes.
type PersistentRouteAdmission interface {
	Allows(*Metadata, string) bool
}
