package constant

// RuleInspection is a bounded, read-only description of an installed rule.
// Type/Payload/Adapter describe the native object; Kind is only the subset of
// destination semantics an offline explainer can reproduce. Opaque is never false.
type RuleInspection struct {
	Type     string           `json:"type"`
	Payload  string           `json:"payload"`
	Adapter  string           `json:"adapter"`
	Kind     string           `json:"kind"`
	Value    string           `json:"value,omitempty"`
	Flags    []string         `json:"flags,omitempty"`
	Disabled bool             `json:"disabled,omitempty"`
	Children []RuleInspection `json:"children,omitempty"`
}

// RuleInspectable exposes actual parsed children/options, not reparsed display
// strings (Logic.Payload is a diagnostic rendering, not configuration syntax).
type RuleInspectable interface {
	InspectionParts() (kind, value string, flags []string, children []Rule)
}

func InspectRule(rule Rule, budget *int, depth int) RuleInspection {
	if rule == nil || budget == nil || *budget <= 0 || depth > 8 {
		return RuleInspection{Kind: "opaque"}
	}
	*budget--
	out := RuleInspection{Type: rule.RuleType().String(), Payload: rule.Payload(), Adapter: rule.Adapter(), Kind: "opaque"}
	if wrapped, ok := rule.(RuleWrapper); ok {
		out = InspectRule(wrapped.Unwrap(), budget, depth+1)
		out.Disabled = out.Disabled || wrapped.IsDisabled()
		return out
	}
	if inspected, ok := rule.(RuleInspectable); ok {
		kind, value, flags, children := inspected.InspectionParts()
		out.Kind, out.Value, out.Flags = kind, value, append([]string(nil), flags...)
		if len(children) > 64 || len(children) > *budget {
			out.Kind = "opaque"
			return out
		}
		for _, child := range children {
			out.Children = append(out.Children, InspectRule(child, budget, depth+1))
		}
	}
	return out
}

// ContentRevision hashes the installed provider content, not its URL, name,
// update timestamp or rule count. Empty revision means unavailable/budgeted out.
type RuleProviderInspection struct {
	Name            string           `json:"name"`
	Behavior        string           `json:"behavior"`
	ContentRevision string           `json:"content_revision,omitempty"`
	Rules           []RuleInspection `json:"rules,omitempty"`
	UnknownReason   string           `json:"unknown_reason,omitempty"`
	Generation      uint64           `json:"-"`
}

type RuleProviderInspectable interface {
	InspectRules(limit int) RuleProviderInspection
	InspectionGeneration() uint64
}
