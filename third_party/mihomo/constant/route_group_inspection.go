package constant

// Native group inspection is bounded, control-path metadata, not consent or
// an executable routing capability. The caller must independently fence its
// actual source publication and combine member semantics before admission.
const (
	MaxRouteNativeGroupMembers   = 4096
	MaxRouteNativeGroupProviders = 64
)

type RouteNativeProviderInspection struct {
	Name             string
	Type             string
	Vehicle          string
	Version          uint32
	AuthorityTracked bool
}

type RouteNativeGroupInspection struct {
	Name              string
	Kind              AdapterType
	Strategy          string
	SelectionMode     string
	RawSelected       string
	DisableUDP        bool
	EffectiveMembers  []Proxy
	Providers         []RouteNativeProviderInspection
	EmptyFallback     Proxy
	EmptyFallbackUsed bool
	SemanticsSHA256   string
}

// Objects and copied slices stay inside the trusted native control path; they
// must not be serialized as a transport attestation or used as a frozen dial.
type RouteNativeGroupInspector interface {
	RouteNativeGroupInspection() (RouteNativeGroupInspection, error)
}
