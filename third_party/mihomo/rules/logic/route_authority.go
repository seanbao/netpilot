package logic

import C "github.com/metacubex/mihomo/constant"

// AuthoritySubRules exposes the actual referenced route table for off-path
// structural inspection. It never evaluates the enclosing condition or any
// child predicate. The published table is immutable; callers own the copy.
func (l *Logic) AuthoritySubRules() ([]C.Rule, bool) {
	if l.ruleType != C.SubRules {
		return nil, false
	}
	rules, ok := l.subRules[l.adapter]
	return append([]C.Rule(nil), rules...), ok
}
