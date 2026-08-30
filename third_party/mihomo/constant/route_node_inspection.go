package constant

// RouteNativeNodeInspection is an immutable, scalar-only description of one
// native leaf object. Capabilities describe its local implementation, never
// remote reachability, group membership, the current selection, or a grant.
// ConfigurationSHA256 hashes the accepted configuration; RuntimeIdentity is a
// process-local object identity and deliberately changes on reconstruction.
type RouteNativeNodeInspection struct {
	Name                string
	Kind                AdapterType
	ConfigurationSHA256 string
	RuntimeIdentity     string
	Direction           string
	TCP                 bool
	UDP                 bool
	AddressFamily       string
	DialerProxy         string
	DialerNetwork       string // Immutable transport for option-dependent named dialers.
	ProviderName        string
	Complete            bool
}

// RouteNativeNodeInspector is optional on Proxy. Unknown implementations must
// not be reconstructed from MarshalJSON, Type, a name, or mutable group state.
type RouteNativeNodeInspector interface {
	RouteNativeNodeInspection() (RouteNativeNodeInspection, error)
}
