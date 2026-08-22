package appservice

import (
	"reflect"
	"testing"

	"github.com/seanbao/netpilot/internal/importer/clash"
	"github.com/seanbao/netpilot/internal/model"
)

func TestImportedCommaBearingRulesRetainOriginalNodePaths(t *testing.T) {
	t.Parallel()

	content := []byte(`proxies:
  - {name: LogicalExit, type: http, server: proxy.example, port: 8080}
  - {name: RegexExit, type: http, server: proxy.example, port: 8081}
  - {name: business, type: http, server: proxy.example, port: 8082}
proxy-groups:
  - {name: SELECT, type: select, proxies: [LogicalExit, RegexExit, business]}
rules:
  - AND,((DOMAIN,example.com),(NETWORK,TCP)),LogicalExit
  - DOMAIN-REGEX,^api[0-9]{1,3}\.example$,RegexExit
  - SUB-RULE,(DOMAIN,sub.example),business
  - MATCH,SELECT
sub-rules:
  business:
    - MATCH,LogicalExit
`)
	profile, _, err := clash.ImportProfile("original-rules.yaml", content)
	if err != nil {
		t.Fatal(err)
	}
	want := []model.PathRef{{Type: "node", Name: "LogicalExit"}, {Type: "node", Name: "RegexExit"}}
	if got := runtimeOriginalRuleNodePaths(profile); !reflect.DeepEqual(got, want) {
		t.Fatalf("original node paths = %#v, want %#v", got, want)
	}
}
