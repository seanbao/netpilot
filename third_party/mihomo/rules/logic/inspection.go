package logic

import C "github.com/metacubex/mihomo/constant"

func (l *Logic) InspectionParts() (string, string, []string, []C.Rule) {
	kind := "opaque"
	switch l.ruleType {
	case C.AND:
		kind = "all"
	case C.OR:
		kind = "any"
	case C.NOT:
		kind = "not"
	}
	// Sub-rules can choose a different adapter, skip PASS-RULE and recurse.
	// Keep them opaque instead of pretending they are a boolean destination rule.
	if l.ruleType == C.SubRules {
		return kind, l.payload, nil, nil
	}
	return kind, "", nil, append([]C.Rule(nil), l.rules...)
}
