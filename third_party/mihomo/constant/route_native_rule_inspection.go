package constant

// RouteNativeRuleInspection is a pure description of one recognized installed
// rule object. It is not proof that its condition matched and grants no routing
// authority. ReferencedRules are copied SUB-RULE route table references, never
// expanded provider predicates or independently matched logical conditions.
type RouteNativeRuleInspection struct {
	Kind            RuleType
	Value           string
	Adapter         string
	Disabled        bool
	SourceIP        bool
	NoResolveIP     bool
	SemanticSHA256  string
	ProviderNames   []string
	ReferencedRules []Rule
}
