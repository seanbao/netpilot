package provider

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"hash"
	"net/netip"
	"strings"

	C "github.com/metacubex/mihomo/constant"
)

func (rs *RuleSet) InspectionParts() (string, string, []string, []C.Rule) {
	flags := []string{}
	if rs.isSrc {
		flags = append(flags, "source_ip")
	}
	if rs.noResolveIP {
		flags = append(flags, "no_resolve")
	}
	if len(flags) > 0 {
		return "opaque", rs.ruleProviderName, flags, nil
	}
	return "provider", rs.ruleProviderName, nil, nil
}

type inspectionHash struct {
	hash.Hash
	remaining int
}

func (w *inspectionHash) Write(p []byte) (int, error) {
	if len(p) > w.remaining {
		return 0, errors.New("rule inspection content budget")
	}
	w.remaining -= len(p)
	return w.Hash.Write(p)
}

func inspectProvider(name string, bp *baseProvider, limit int) C.RuleProviderInspection {
	out := C.RuleProviderInspection{Name: name, Behavior: bp.behavior.String()}
	strategy, generation := bp.strategyInspectionSnapshot()
	out.Generation = generation
	if strategy == nil || limit < 1 || limit > 4096 {
		out.UnknownReason = "provider_unavailable"
		return out
	}
	h := &inspectionHash{Hash: sha256.New(), remaining: 4 * 1024 * 1024}
	_, _ = h.Write([]byte("netpilot-loaded-rule-provider-v1\x00" + out.Behavior + "\x00"))
	appendRule := func(rule C.RuleInspection) bool {
		if len(out.Rules) >= limit {
			out.UnknownReason = "provider_projection_budget"
			return false
		}
		out.Rules = append(out.Rules, rule)
		return true
	}
	switch s := strategy.(type) {
	case *domainStrategy:
		if s.domainSet == nil {
			out.UnknownReason = "provider_uninitialized"
			return out
		}
		if err := s.WriteMrs(h); err != nil {
			out.UnknownReason = "provider_content_budget"
			return out
		}
		s.domainSet.Foreach(func(key string) bool {
			kind, value := "domain", key
			if strings.HasPrefix(key, "+.") {
				kind, value = "domain_suffix", key[2:]
			}
			if strings.ContainsAny(value, "*+/") || strings.HasPrefix(value, ".") {
				kind = "opaque"
			}
			return appendRule(C.RuleInspection{Kind: kind, Value: value})
		})
	case *ipcidrStrategy:
		if s.cidrSet == nil {
			out.UnknownReason = "provider_uninitialized"
			return out
		}
		if err := s.WriteMrs(h); err != nil {
			out.UnknownReason = "provider_content_budget"
			return out
		}
		s.cidrSet.Foreach(func(prefix netip.Prefix) bool {
			return appendRule(C.RuleInspection{Kind: "ip_cidr", Value: prefix.Masked().String()})
		})
	case *classicalStrategy:
		budget := 16384
		for _, rule := range s.rules {
			if budget <= 0 {
				out.UnknownReason = "provider_content_budget"
				return out
			}
			view := C.InspectRule(rule, &budget, 0)
			if err := json.NewEncoder(h).Encode(view); err != nil {
				out.UnknownReason = "provider_content_budget"
				return out
			}
			appendRule(view)
		}
	default:
		out.UnknownReason = "provider_strategy_unknown"
		return out
	}
	out.ContentRevision = "sha256:" + hex.EncodeToString(h.Sum(nil))
	if out.UnknownReason != "" {
		out.Rules = nil
	} // never expose a truncated set as complete
	return out
}
func (rp *ruleSetProvider) InspectRules(limit int) C.RuleProviderInspection {
	return inspectProvider(rp.Name(), &rp.baseProvider, limit)
}
func (ip *inlineProvider) InspectRules(limit int) C.RuleProviderInspection {
	return inspectProvider(ip.Name(), &ip.baseProvider, limit)
}
