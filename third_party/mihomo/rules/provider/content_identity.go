package provider

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"hash"
	"io"
	"reflect"
	"runtime"

	C "github.com/metacubex/mihomo/constant"
	RC "github.com/metacubex/mihomo/rules/common"
	RL "github.com/metacubex/mihomo/rules/logic"
	RW "github.com/metacubex/mihomo/rules/wrapper"

	P "github.com/metacubex/mihomo/constant/provider"
)

// Only the successful full parser attaches this private transport value. The
// provider unwraps it before publishing its immutable actual strategy, so
// strategy matching and the existing typed inspection keep their real types.
type ruleStrategyContent struct {
	ruleStrategy
	contentSHA256 string
}

func unwrapRuleStrategyContent(strategy ruleStrategy, behavior P.RuleBehavior) (ruleStrategy, string) {
	prepared, ok := strategy.(*ruleStrategyContent)
	if !ok {
		return strategy, "" // Unknown updates must clear, never inherit, proof.
	}
	if prepared == nil || prepared.ruleStrategy == nil {
		return nil, ""
	}
	actual := prepared.ruleStrategy
	if actual.Behavior() != behavior || !ruleProviderCompleteStrategy(actual) || !ruleProviderContentSHA256(prepared.contentSHA256) {
		return actual, ""
	}
	return actual, prepared.contentSHA256
}

func ruleProviderKnownStrategy(strategy ruleStrategy) bool {
	switch s := strategy.(type) {
	case *domainStrategy:
		// A successful empty domain parse has no trie. Its complete-source
		// proof, unlike an uninitialised strategy, is checked separately.
		return s != nil
	case *ipcidrStrategy:
		return s != nil && s.cidrSet != nil
	case *classicalStrategy:
		return s != nil && ruleProviderKnownClassicalParser(s)
	default:
		return false
	}
}

// Validate complete classical trees once before publication, not from a
// bounded display projection or on every current-source read. The parser must
// be an actual built-in factory; an arbitrary callback cannot attest meaning
// from the same raw input. Its optional captured GEO owner is irrelevant only
// when no parsed rule below depends on that external resource.
func ruleProviderKnownClassicalParser(s *classicalStrategy) bool {
	if s == nil || s.parse == nil {
		return false
	}
	fn := runtime.FuncForPC(reflect.ValueOf(s.parse).Pointer())
	if fn == nil {
		return false
	}
	name := fn.Name()
	return name == "github.com/metacubex/mihomo/rules.ParseRule" ||
		name == "github.com/metacubex/mihomo/rules.NewParser.func1"
}

func ruleProviderCompleteStrategy(strategy ruleStrategy) bool {
	if !ruleProviderKnownStrategy(strategy) {
		return false
	}
	if classical, ok := strategy.(*classicalStrategy); ok {
		for _, rule := range classical.rules {
			if !ruleProviderClassicalRuleComplete(rule, 0) {
				return false
			}
		}
	}
	return true
}

func ruleProviderClassicalRuleComplete(rule C.Rule, depth int) bool {
	if depth > 64 || rule == nil {
		return false
	}
	value := reflect.ValueOf(rule)
	if value.Kind() != reflect.Pointer || value.IsNil() {
		return false
	}
	switch r := rule.(type) {
	case *RC.Domain, *RC.DomainSuffix, *RC.DomainKeyword, *RC.DomainRegex, *RC.DomainWildcard,
		*RC.IPCIDR, *RC.IPSuffix, *RC.Port, *RC.Process, *RC.Uid, *RC.DSCP, *RC.NetworkType,
		*RC.InName, *RC.InType, *RC.InUser:
		return true // Pure parse options are entirely in the authenticated source.
	case *RW.RuleWrapper:
		return !r.IsDisabled() && ruleProviderClassicalRuleComplete(r.Rule, depth+1)
	case *RL.Logic:
		kind, _, _, children, referenced, available := r.RouteNativeInspectionParts()
		if !available || len(referenced) != 0 || (kind != C.AND && kind != C.OR && kind != C.NOT) {
			return false
		}
		for _, child := range children {
			if !ruleProviderClassicalRuleComplete(child, depth+1) {
				return false
			}
		}
		return true
	default:
		// RULE-SET/SUB-RULE, GEOIP/GEOSITE/ASN and unknown/custom rules have
		// external or opaque behavior not certified by these source bytes.
		return false
	}
}

func ruleProviderContentSHA256(value string) bool {
	if len(value) != 71 || value[:7] != "sha256:" {
		return false
	}
	for _, c := range value[7:] {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

// The whole accepted source is hashed once during preparation, never from a
// truncated projection and never while a hot inspection holds the read lock.
func ruleProviderRawContentSHA256(behavior P.RuleBehavior, format P.RuleFormat, raw []byte) string {
	if !ruleProviderKnownBehavior(behavior) || format != P.YamlRule && format != P.TextRule && format != P.MrsRule {
		return ""
	}
	h := sha256.New()
	_, _ = io.WriteString(h, "mihomo-rule-provider-complete-source-v1\x00raw\x00")
	_, _ = io.WriteString(h, behavior.String()+"\x00"+format.String()+"\x00")
	_, _ = h.Write(raw)
	return "sha256:" + hex.EncodeToString(h.Sum(nil))
}

func ruleProviderInlineContentSHA256(behavior P.RuleBehavior, payload []string) string {
	if !ruleProviderKnownBehavior(behavior) {
		return ""
	}
	h := sha256.New()
	_, _ = io.WriteString(h, "mihomo-rule-provider-complete-source-v1\x00inline\x00")
	_, _ = io.WriteString(h, behavior.String()+"\x00Inline\x00")
	writeRuleContentLength(h, len(payload))
	for _, row := range payload {
		writeRuleContentLength(h, len(row))
		_, _ = io.WriteString(h, row)
	}
	return "sha256:" + hex.EncodeToString(h.Sum(nil))
}

func writeRuleContentLength(h hash.Hash, length int) {
	var encoded [8]byte
	binary.BigEndian.PutUint64(encoded[:], uint64(length))
	_, _ = h.Write(encoded[:])
}

func ruleProviderKnownBehavior(behavior P.RuleBehavior) bool {
	return behavior == P.Domain || behavior == P.IPCIDR || behavior == P.Classical
}

func (bp *baseProvider) RuleProviderContentIdentity() (string, uint64) {
	bp.strategyMu.RLock()
	defer bp.strategyMu.RUnlock()
	if !ruleProviderKnownStrategy(bp.strategy) || bp.strategy.Behavior() != bp.behavior || !ruleProviderContentSHA256(bp.strategyContentSHA256) {
		return "", bp.strategyGeneration
	}
	return bp.strategyContentSHA256, bp.strategyGeneration
}

var _ P.RuleProviderContentIdentityReader = (*RuleSetProvider)(nil)
var _ P.RuleProviderContentIdentityReader = (*InlineProvider)(nil)
