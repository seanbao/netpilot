package logic

import C "github.com/metacubex/mihomo/constant"

// RouteNativeInspectionCounts reads exact immutable lengths before the strict
// inspector authorizes any array copies. It never evaluates/inspects children.
func (l *Logic) RouteNativeInspectionCounts() (predicates, referenced int, available bool) {
	if l == nil {
		return
	}
	predicates = len(l.rules)
	switch l.ruleType {
	case C.SubRules:
		rows, ok := l.subRules[l.adapter]
		referenced, available = len(rows), ok
	case C.AND, C.OR, C.NOT:
		available = true
	}
	return
}

// RouteNativeInspectionParts exposes immutable actual parse parts without
// calling predicates' interface methods. The strict built-in inspector is
// responsible for recognizing every child before rendering the native value.
// In particular Payload() is not safe here: it dispatches child C.Rule getters.
func (l *Logic) RouteNativeInspectionParts() (kind C.RuleType, payload, adapter string, predicates, referenced []C.Rule, available bool) {
	if l == nil {
		return
	}
	kind, adapter = l.ruleType, l.adapter
	predicates = append([]C.Rule(nil), l.rules...)
	switch kind {
	case C.SubRules:
		payload = l.payload
		rows, ok := l.subRules[l.adapter]
		referenced, available = append([]C.Rule(nil), rows...), ok
	case C.AND, C.OR, C.NOT:
		available = true
	}
	return
}
