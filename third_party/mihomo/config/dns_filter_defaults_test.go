package config_test

import (
	"net/netip"
	"testing"

	"github.com/metacubex/mihomo/config"
	C "github.com/metacubex/mihomo/constant"
)

func TestDNSFilterDefaults(t *testing.T) {
	raw := config.DefaultRawConfig().DNS
	if raw.FallbackFilter.GeoIP || raw.FallbackFilter.GeoIPCode != "" || len(raw.FakeIPFilter) != 0 {
		t.Fatal("default DNS settings must not select a region or special-case hosts")
	}
	for _, tt := range []struct {
		name, filter, code string
		enabled            bool
	}{
		{"omitted", "", "", false},
		{"empty", "{}", "", false},
		{"only domains", "{domain: [resolver.example]}", "", false},
		{"explicit opt-in", "{geoip: true}", "CN", true},
		{"code alone", "{geoip-code: US}", "US", true},
		{"explicit code", "{geoip: true, geoip-code: DE}", "DE", true},
		{"explicit opt-out", "{geoip-code: CN, geoip: false}", "CN", false},
		{"merged opt-out", "{<<: {geoip-code: US}, geoip: false}", "US", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			source := "dns:\n  enable: true\n  fallback: [192.0.2.53]\n"
			if tt.filter != "" {
				source += "  fallback-filter: " + tt.filter + "\n"
			}
			cfg, err := config.UnmarshalRawConfig([]byte(source))
			if err != nil {
				t.Fatal(err)
			}
			got := cfg.DNS.FallbackFilter
			if got.GeoIP != tt.enabled || got.GeoIPCode != tt.code {
				t.Fatalf("unexpected fallback-filter %+v", got)
			}
		})
	}
}

func TestDNSFilterCompiledMatchers(t *testing.T) {
	isolatedGeoHome(t)
	writeGeoFixture(t, C.Path.GeoIP(), ipFixture(113))
	writeGeoFixture(t, C.Path.GeoSite(), siteFixture("listed.example"))
	const base = `geodata-mode: true
geodata-loader: standard
dns:
  enable: true
  enhanced-mode: fake-ip
  nameserver: [192.0.2.1]
  fallback: [192.0.2.53]
`
	parse := func(extra string) *config.DNS {
		t.Helper()
		cfg, err := config.Parse([]byte(base + extra))
		if err != nil {
			t.Fatal(err)
		}
		return cfg.DNS
	}
	d := parse("")
	if len(d.FallbackIPFilter) != 0 || len(d.FallbackDomainFilter) != 0 {
		t.Fatal("a fallback resolver alone enabled filtering")
	}
	for _, host := range []string{"dns.msftnsci.com", "www.msftnsci.com", "www.msftconnecttest.com"} {
		if d.FakeIPSkipper.ShouldSkipped(host) {
			t.Fatalf("implicit fake-IP exception for %q", host)
		}
	}
	d = parse(`  fallback-filter:
    ipcidr: [198.51.100.0/24]
    domain: [manual.example]
    geosite: [cn]
  fake-ip-filter: [www.msftconnecttest.com]
`)
	if len(d.FallbackIPFilter) != 1 || !d.FallbackIPFilter[0].MatchIp(netip.MustParseAddr("198.51.100.1")) ||
		len(d.FallbackDomainFilter) != 2 || !d.FallbackDomainFilter[0].MatchDomain("manual.example") ||
		!d.FallbackDomainFilter[1].MatchDomain("listed.example") {
		t.Fatal("explicit CIDR/domain/GeoSite filters changed")
	}
	if !d.FakeIPSkipper.ShouldSkipped("www.msftconnecttest.com") || d.FakeIPSkipper.ShouldSkipped("www.msftnsci.com") {
		t.Fatal("explicit fake-IP exception changed")
	}
	d = parse(`  fallback-filter: {geoip-code: cn, geoip: false}
  fake-ip-filter-mode: rule
  fake-ip-filter: ["DOMAIN,manual.example,real-ip", "MATCH,fake-ip"]
`)
	if len(d.FallbackIPFilter) != 0 || !d.FakeIPSkipper.ShouldSkipped("manual.example") || d.FakeIPSkipper.ShouldSkipped("other.example") {
		t.Fatal("explicit GeoIP opt-out or fake-IP rules changed")
	}
	for _, setting := range []string{"geoip-code: cn", "geoip: true", "geoip: true, geoip-code: cn"} {
		d = parse("  fallback-filter: {" + setting + "}\n")
		if len(d.FallbackIPFilter) != 1 || d.FallbackIPFilter[0].MatchIp(netip.MustParseAddr("203.0.113.1")) ||
			!d.FallbackIPFilter[0].MatchIp(netip.MustParseAddr("198.51.100.1")) {
			t.Fatalf("explicit GeoIP setting did not control fallback: %s", setting)
		}
	}
}
