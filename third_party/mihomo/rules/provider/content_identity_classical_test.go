package provider_test

import (
	"testing"

	C "github.com/metacubex/mihomo/constant"
	P "github.com/metacubex/mihomo/constant/provider"
	R "github.com/metacubex/mihomo/rules"
	RC "github.com/metacubex/mihomo/rules/common"
	RP "github.com/metacubex/mihomo/rules/provider"
)

func TestRuleProviderClassicalCompleteSourceKnownParserAndExternalBoundary(t *testing.T) {
	payload := []string{"DOMAIN,first.example", "AND,((DOMAIN-SUFFIX,example),(IP-CIDR,192.0.2.0/24,no-resolve))"}
	identity := func(rows []string, parser RC.ParseRuleFunc) string {
		provider := RP.NewInlineProvider("classical", P.Classical, rows, parser)
		if closer, ok := provider.(interface{ Close() error }); ok {
			t.Cleanup(func() { _ = closer.Close() })
		}
		value, _ := provider.(P.RuleProviderContentIdentityReader).RuleProviderContentIdentity()
		return value
	}
	first := identity(payload, R.ParseRule)
	if first == "" || first != identity(payload, R.NewParser(nil)) {
		t.Fatal("complete known classical source did not survive native parser reconstruction")
	}
	if first == identity([]string{payload[1], payload[0]}, R.ParseRule) || first == identity([]string{"DOMAIN,other.example", payload[1]}, R.ParseRule) {
		t.Fatal("complete ordered classical source or behavior changed without invalidating proof")
	}
	custom := func(string, string, string, []string, map[string][]C.Rule) (C.Rule, error) {
		return RC.NewDomain("hidden.example", ""), nil
	}
	if identity(payload, custom) != "" || identity([]string{"GEOIP,LAN"}, R.ParseRule) != "" ||
		identity([]string{"AND,((DOMAIN,first.example),(GEOIP,LAN))"}, R.ParseRule) != "" {
		t.Fatal("custom parser or external behavior borrowed complete-source proof")
	}
}
