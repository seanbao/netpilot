package config_test

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"reflect"
	"sort"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/metacubex/mihomo/common/ruleauthority"
	"github.com/metacubex/mihomo/component/geodata"
	"github.com/metacubex/mihomo/component/geodata/router"
	"github.com/metacubex/mihomo/component/mmdb"
	"github.com/metacubex/mihomo/component/resource"
	"github.com/metacubex/mihomo/component/updater"
	"github.com/metacubex/mihomo/config"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/hub/executor"
	"github.com/metacubex/mihomo/listener/inner"
	RC "github.com/metacubex/mihomo/rules/common"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/oschwald/maxminddb-golang"
	"google.golang.org/protobuf/proto"
)

func isolatedGeoHome(t *testing.T) {
	t.Helper()
	oldHome, oldMode, oldLoader, oldMatcher := C.Path.HomeDir(), geodata.GeodataMode(), geodata.LoaderName(), geodata.SiteMatcherName()
	oldIPURL, oldSiteURL, oldMMDBURL, oldASNURL := geodata.GeoIpUrl(), geodata.GeoSiteUrl(), geodata.MmdbUrl(), geodata.ASNUrl()
	t.Cleanup(func() {
		C.SetHomeDir(oldHome)
		geodata.SetGeodataMode(oldMode)
		geodata.SetLoader(oldLoader)
		geodata.SetSiteMatcher(oldMatcher)
		geodata.SetGeoIpUrl(oldIPURL)
		geodata.SetGeoSiteUrl(oldSiteURL)
		geodata.SetMmdbUrl(oldMMDBURL)
		geodata.SetASNUrl(oldASNURL)
		mmdb.ReloadIP()
		mmdb.ReloadASN()
		geodata.ClearGeoIPCache()
		geodata.ClearGeoSiteCache()
	})
	C.SetHomeDir(t.TempDir())
	geodata.SetGeodataMode(true)
	geodata.SetLoader("standard")
	geodata.SetSiteMatcher("succinct")
	geodata.ClearGeoIPCache()
	geodata.ClearGeoSiteCache()
}

func ipFixture(lastByte byte) *router.GeoIPList {
	return &router.GeoIPList{Entry: []*router.GeoIP{{CountryCode: "CN", Cidr: []*router.CIDR{{Ip: []byte{203, 0, lastByte, 0}, Prefix: 24}, {Ip: netip.MustParseAddr("2001:db8::").AsSlice(), Prefix: 32}}}}}
}

func siteFixture(domain string) *router.GeoSiteList {
	return &router.GeoSiteList{Entry: []*router.GeoSite{{CountryCode: "CN", Domain: []*router.Domain{{Type: router.Domain_Full, Value: domain}}}, {CountryCode: "US", Domain: []*router.Domain{{Type: router.Domain_Full, Value: "provider-update.example"}}}}}
}

func writeGeoFixture(t *testing.T, name string, message proto.Message) []byte {
	t.Helper()
	data, err := proto.Marshal(message)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return data
}

func TestNativeCandidateGeoParsePreservesActiveMatchers(t *testing.T) {
	isolatedGeoHome(t)
	writeGeoFixture(t, C.Path.GeoIP(), &router.GeoIPList{Entry: []*router.GeoIP{{CountryCode: "CN", Cidr: []*router.CIDR{{Ip: []byte{203, 0, 113, 0}, Prefix: 24}}}}})
	writeGeoFixture(t, C.Path.GeoSite(), &router.GeoSiteList{Entry: []*router.GeoSite{{CountryCode: "CN", Domain: []*router.Domain{{Type: router.Domain_Full, Value: "active.example"}}}}})
	geodata.ClearGeoIPCache()
	geodata.ClearGeoSiteCache()
	ip, err := RC.NewGEOIP("cn", "DIRECT", false, true)
	if err != nil {
		t.Fatal(err)
	}
	site, err := RC.NewGEOSITE("cn", "DIRECT")
	if err != nil {
		t.Fatal(err)
	}
	original, err := site.GetDomainMatcher()
	if err != nil {
		t.Fatal(err)
	}
	fallback := ip.DnsFallbackFilter()
	address := netip.MustParseAddr("203.0.113.8")
	for _, rejected := range []bool{false, true} {
		t.Run(fmt.Sprintf("rejected-%t", rejected), func(t *testing.T) {
			// The real updater invalidates caches even when the rule objects remain
			// installed. Exercise that cold-cache state without changing their data.
			geodata.ClearGeoIPCache()
			geodata.ClearGeoSiteCache()
			rules := "  - GEOIP,cn,DIRECT\n  - GEOSITE,cn,DIRECT\n"
			if rejected {
				rules += "  - MATCH,missing-candidate-proxy\n"
			}
			_, err := config.Parse([]byte("geodata-mode: true\ngeodata-loader: memconservative\ngeosite-matcher: mph\nrules:\n" + rules))
			if (err != nil) != rejected {
				t.Fatalf("candidate parse branch: %v", err)
			}
			current, err := site.GetDomainMatcher()
			if err != nil {
				t.Fatal(err)
			}
			if reflect.TypeOf(current) != reflect.TypeOf(original) {
				t.Errorf("candidate matcher implementation polluted active cache: before=%T after=%T", original, current)
			}
			if !ip.MatchIp(address) || fallback.MatchIp(address) || !site.MatchDomain("active.example") || site.MatchDomain("candidate.example") {
				t.Fatal("candidate parse changed actual active GeoIP/GeoSite/DNS fallback predicates")
			}
		})
	}
}

func TestNativeCandidateGeoDownloadIsPrivateDuringParseAndRejection(t *testing.T) {
	isolatedGeoHome(t)
	writeGeoFixture(t, C.Path.GeoIP(), ipFixture(113))
	siteBytes := writeGeoFixture(t, C.Path.GeoSite(), siteFixture("active.example"))
	ip, err := RC.NewGEOIP("cn", "DIRECT", false, true)
	if err != nil {
		t.Fatal(err)
	}
	site, err := RC.NewGEOSITE("cn", "DIRECT")
	if err != nil {
		t.Fatal(err)
	}
	ipMatcher, _ := ip.GetIPMatcher()
	siteMatcher, _ := site.GetDomainMatcher()
	address := netip.MustParseAddr("203.0.113.8")
	data, err := proto.Marshal(siteFixture("candidate.example"))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		rejected  bool
		userAgent string
	}{
		{false, "candidate-isolation-fixture"}, {true, "candidate-isolation-fixture"},
		{false, ""}, {true, ""},
	} {
		rejected := tc.rejected
		t.Run(fmt.Sprintf("ua-%q/rejected-%t", tc.userAgent, rejected), func(t *testing.T) {
			// A corrupt asset can coexist with already loaded active matchers.
			// Candidate validation may repair its private resource, not this file.
			corrupt := []byte("invalid geosite fixture")
			if err := os.WriteFile(C.Path.GeoSite(), corrupt, 0o600); err != nil {
				t.Fatal(err)
			}
			reached, release := make(chan string, 1), make(chan struct{})
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				reached <- r.UserAgent()
				<-release
				_, _ = w.Write(data)
			}))
			defer server.Close()
			defer func() { _ = os.WriteFile(C.Path.GeoSite(), siteBytes, 0o600) }()
			rule := "GEOSITE,cn,DIRECT"
			if rejected {
				rule += "\n  - MATCH,missing-candidate-proxy"
			}
			result := make(chan struct {
				cfg *config.Config
				err error
			}, 1)
			originalGeneral := executor.GetGeneral()
			token := ruleauthority.Read()
			go func() {
				cfg, err := config.Parse([]byte(fmt.Sprintf("geodata-mode: false\ngeodata-loader: memconservative\ngeosite-matcher: mph\nglobal-ua: %q\ngeox-url:\n  geosite: %s\nrules:\n  - %s\n", tc.userAgent, server.URL, rule)))
				result <- struct {
					cfg *config.Config
					err error
				}{cfg, err}
			}()
			select {
			case ua := <-reached:
				if ua != tc.userAgent {
					t.Errorf("candidate request UA: %q", ua)
				}
			case <-time.After(3 * time.Second):
				close(release)
				t.Fatal("candidate did not request local legal Geo data")
			}
			if geodata.GeodataMode() != originalGeneral.GeodataMode || geodata.LoaderName() != originalGeneral.GeodataLoader || geodata.SiteMatcherName() != originalGeneral.GeositeMatcher || !ruleauthority.Current(token) {
				t.Error("candidate changed installed Geo settings or existing authority while download was held")
			} else if !ip.MatchIp(address) || ip.DnsFallbackFilter().MatchIp(address) || !site.MatchDomain("active.example") || site.MatchDomain("candidate.example") {
				t.Error("actual active predicates changed while candidate download was held")
			}
			close(release)
			outcome := <-result
			if (outcome.err != nil) != rejected {
				t.Fatalf("candidate branch: %v", outcome.err)
			}
			if !rejected {
				if matched, _ := outcome.cfg.Rules[0].Match(&C.Metadata{Host: "candidate.example"}, C.RuleMatchHelper{}); !matched {
					t.Fatal("candidate's native downloaded Geo rule was not validated/usable")
				}
			}
			installed, err := os.ReadFile(C.Path.GeoSite())
			if err != nil || !bytes.Equal(installed, corrupt) {
				t.Fatalf("candidate repaired the installed asset: %v", err)
			}
			currentIP, _ := ip.GetIPMatcher()
			currentSite, _ := site.GetDomainMatcher()
			if currentIP != ipMatcher || currentSite != siteMatcher || !ruleauthority.Current(token) {
				t.Fatal("candidate replaced active cache or retired original token")
			}
		})
	}
}

func TestPublishedGeoContextAndClassicalProviderFollowRealUpdater(t *testing.T) {
	isolatedGeoHome(t)
	writeGeoFixture(t, C.Path.GeoIP(), ipFixture(113))
	writeGeoFixture(t, C.Path.GeoSite(), siteFixture("active.example"))
	var providerPayload atomic.Value
	providerPayload.Store("payload:\n  - GEOSITE,cn\n")
	newIP, _ := proto.Marshal(ipFixture(114))
	newSite, _ := proto.Marshal(siteFixture("updated.example"))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ip":
			_, _ = w.Write(newIP)
		case "/site":
			_, _ = w.Write(newSite)
		case "/provider":
			_, _ = w.Write([]byte(providerPayload.Load().(string)))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	cfg, err := config.Parse([]byte(fmt.Sprintf(`geodata-mode: true
geodata-loader: memconservative
geosite-matcher: mph
rule-providers:
  geo:
    type: http
    behavior: classical
    url: %s/provider
    path: provider.yaml
rules:
  - GEOIP,cn,DIRECT
  - GEOSITE,cn,DIRECT
dns:
  enable: true
  nameserver: [1.1.1.1]
  fallback: [8.8.8.8]
  fallback-filter:
    geoip: true
    geoip-code: cn
`, server.URL)))
	if err != nil {
		t.Fatal(err)
	}
	provider := cfg.RuleProviders["geo"]
	if closer, ok := provider.(interface{ Close() error }); ok {
		defer closer.Close()
	}
	if err := provider.Initial(); err != nil {
		t.Fatal(err)
	}
	if err := cfg.Geodata.Publish(); err != nil {
		t.Fatal(err)
	}
	if !provider.Match(&C.Metadata{Host: "active.example"}, C.RuleMatchHelper{}) {
		t.Fatal("initial provider lost its candidate Geo parser")
	}
	geodata.SetGeoIpUrl(server.URL + "/ip")
	geodata.SetGeoSiteUrl(server.URL + "/site")
	ipToken := ruleauthority.Read()
	if err := updater.UpdateGeoIp(); err != nil {
		t.Fatal(err)
	}
	if ruleauthority.Current(ipToken) {
		t.Fatal("real GeoIP update did not retire original data authority")
	}
	siteToken := ruleauthority.Read()
	if err := updater.UpdateGeoSite(); err != nil {
		t.Fatal(err)
	}
	if ruleauthority.Current(siteToken) {
		t.Fatal("real GeoSite update did not retire original data authority")
	}
	check := func(rule C.Rule, metadata *C.Metadata, expected bool) {
		t.Helper()
		if got, _ := rule.Match(metadata, C.RuleMatchHelper{}); got != expected {
			t.Fatalf("actual published predicate for %+v: got %t want %t", metadata, got, expected)
		}
	}
	check(cfg.Rules[0], &C.Metadata{DstIP: netip.MustParseAddr("203.0.113.8")}, false)
	check(cfg.Rules[0], &C.Metadata{DstIP: netip.MustParseAddr("203.0.114.8")}, true)
	check(cfg.Rules[0], &C.Metadata{DstIP: netip.MustParseAddr("2001:db8::8")}, true)
	check(cfg.Rules[1], &C.Metadata{Host: "active.example"}, false)
	check(cfg.Rules[1], &C.Metadata{Host: "updated.example"}, true)
	if !cfg.DNS.FallbackIPFilter[0].MatchIp(netip.MustParseAddr("203.0.113.8")) || cfg.DNS.FallbackIPFilter[0].MatchIp(netip.MustParseAddr("203.0.114.8")) {
		t.Fatal("DNS GeoIP fallback froze before updater")
	}
	if provider.Match(&C.Metadata{Host: "active.example"}, C.RuleMatchHelper{}) || !provider.Match(&C.Metadata{Host: "updated.example"}, C.RuleMatchHelper{}) {
		t.Fatal("existing provider Geo rule did not follow updater")
	}
	providerPayload.Store("payload:\n  - GEOSITE,us\n")
	if err := provider.Update(); err != nil {
		t.Fatal(err)
	}
	if !provider.Match(&C.Metadata{Host: "provider-update.example"}, C.RuleMatchHelper{}) || provider.Match(&C.Metadata{Host: "updated.example"}, C.RuleMatchHelper{}) {
		t.Fatal("provider Update lost its retained Geo parser context")
	}
	if geodata.LoaderName() != "standard" || geodata.SiteMatcherName() != "succinct" {
		t.Fatal("candidate parser required replacing global loader/matcher")
	}
}

func TestGeoVisibleCommitRollsBackFilesWithoutResurrectingAuthority(t *testing.T) {
	isolatedGeoHome(t)
	ipData, _ := proto.Marshal(ipFixture(113))
	siteData, _ := proto.Marshal(siteFixture("candidate.example"))
	originalIP, originalSite := []byte("invalid IP asset to repair"), []byte("invalid site asset to repair")
	if err := os.WriteFile(C.Path.GeoIP(), originalIP, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(C.Path.GeoSite(), originalSite, 0o600); err != nil {
		t.Fatal(err)
	}
	originalInfo, err := os.Stat(C.Path.GeoIP())
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/ip" {
			_, _ = w.Write(ipData)
		} else {
			_, _ = w.Write(siteData)
		}
	}))
	defer server.Close()
	cfg, err := config.Parse([]byte(fmt.Sprintf("geodata-mode: true\ngeox-url:\n  geoip: %s/ip\n  geosite: %s/site\nrules:\n  - GEOIP,cn,DIRECT\n  - GEOSITE,cn,DIRECT\n", server.URL, server.URL)))
	if err != nil {
		t.Fatal(err)
	}
	token := ruleauthority.Read()
	publication, err := cfg.Geodata.PreparePublish()
	if err != nil {
		t.Fatal(err)
	}
	defer publication.Close()
	if !ruleauthority.Current(token) {
		t.Fatal("private staging retired active authority")
	}
	if data, _ := os.ReadFile(C.Path.GeoIP()); !bytes.Equal(data, originalIP) {
		t.Fatal("private staging changed installed bytes")
	}
	// Locate the exact second candidate stage. The generic transaction validates
	// every stage before SourceBegin, so remove it only in BeforeVisible: the
	// first actual replacement must then roll back when the second stage is gone.
	entries, err := os.ReadDir(C.Path.HomeDir())
	if err != nil {
		t.Fatal(err)
	}
	stagePath := ""
	for _, entry := range entries {
		if !strings.HasPrefix(entry.Name(), ".mihomo-resource-") {
			continue
		}
		path := C.Path.Resolve(entry.Name())
		if data, err := os.ReadFile(path); err == nil && bytes.Equal(data, siteData) {
			if stagePath != "" {
				t.Fatal("multiple stages contain exact candidate Site bytes")
			}
			stagePath = path
		}
	}
	if stagePath == "" {
		t.Fatal("exact candidate Site staging file was not found")
	}
	func() {
		ruleauthority.ControlWriter.Lock()
		defer ruleauthority.ControlWriter.Unlock()
		err = publication.CommitWithHooksLocked(resource.PublicationHooks{
			BeforeVisible: func() (func(), error) {
				end := ruleauthority.Begin(ruleauthority.Configuration)
				if ruleauthority.Current(token) {
					t.Error("visible publication began before old authority was withdrawn")
				}
				return end, os.Remove(stagePath)
			},
		})
	}()
	if err == nil {
		t.Fatal("commit unexpectedly succeeded with its exact second stage removed")
	}
	if data, readErr := os.ReadFile(C.Path.GeoIP()); readErr != nil || !bytes.Equal(data, originalIP) {
		t.Fatalf("visible first replacement did not restore original bytes: %v", readErr)
	}
	if data, readErr := os.ReadFile(C.Path.GeoSite()); readErr != nil || !bytes.Equal(data, originalSite) {
		t.Fatalf("failed second replacement changed its original bytes: %v", readErr)
	}
	restoredInfo, statErr := os.Stat(C.Path.GeoIP())
	if statErr != nil || restoredInfo.Mode() != originalInfo.Mode() || !restoredInfo.ModTime().Equal(originalInfo.ModTime()) {
		t.Fatalf("rollback lost original mode/mtime: %v", statErr)
	}
	if os.SameFile(originalInfo, restoredInfo) {
		t.Fatal("first target was never actually replaced and recovered")
	}
	if ruleauthority.Current(token) {
		t.Fatal("rollback resurrected authority after visible data mutation")
	}
}

// Build a minimal, legal MaxMind DB: one 24-bit search node points both IPv4
// halves at a real typed record. The native reader's Verify checks the entire
// tree, separator, record and metadata before any matching assertion uses it.
func mmdbFixture(t *testing.T, databaseType string, record map[string]any) []byte {
	t.Helper()
	var encode func(any) []byte
	encode = func(value any) []byte {
		switch item := value.(type) {
		case string:
			if len(item) < 29 {
				return append([]byte{byte(2<<5 | len(item))}, []byte(item)...)
			}
			if len(item) >= 285 {
				t.Fatal("fixture string exceeds supported encoding")
			}
			return append([]byte{byte(2<<5 | 29), byte(len(item) - 29)}, []byte(item)...)
		case uint16:
			var number [2]byte
			binary.BigEndian.PutUint16(number[:], item)
			data := bytes.TrimLeft(number[:], "\x00")
			return append([]byte{byte(5<<5 | len(data))}, data...)
		case uint32:
			var number [4]byte
			binary.BigEndian.PutUint32(number[:], item)
			data := bytes.TrimLeft(number[:], "\x00")
			return append([]byte{byte(6<<5 | len(data))}, data...)
		case uint64:
			var number [8]byte
			binary.BigEndian.PutUint64(number[:], item)
			data := bytes.TrimLeft(number[:], "\x00")
			return append([]byte{byte(len(data)), 2}, data...)
		case []string:
			data := []byte{byte(len(item)), 4}
			for _, value := range item {
				data = append(data, encode(value)...)
			}
			return data
		case map[string]any:
			data := []byte{byte(7<<5 | len(item))}
			keys := make([]string, 0, len(item))
			for key := range item {
				keys = append(keys, key)
			}
			sort.Strings(keys)
			for _, key := range keys {
				data = append(data, encode(key)...)
				data = append(data, encode(item[key])...)
			}
			return data
		default:
			t.Fatalf("unsupported fixture record type %T", item)
			return nil
		}
	}
	data := append([]byte{0, 0, 17, 0, 0, 17}, make([]byte, 16)...)
	data = append(data, encode(record)...)
	data = append(data, []byte("\xab\xcd\xefMaxMind.com")...)
	data = append(data, encode(map[string]any{
		"binary_format_major_version": uint16(2), "binary_format_minor_version": uint16(0),
		"build_epoch": uint64(1), "database_type": databaseType, "description": map[string]any{"en": "legal local fixture"},
		"ip_version": uint16(4), "languages": []string{"en"}, "node_count": uint32(1), "record_size": uint16(24),
	})...)
	reader, err := maxminddb.FromBytes(data)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	if err := reader.Verify(); err != nil {
		t.Fatalf("fixture is not a valid real MMDB: %v", err)
	}
	return data
}

func TestPublishedMMDBAndASNUpdaterRetireAuthorityAndKeepOldReaders(t *testing.T) {
	isolatedGeoHome(t)
	geodata.SetGeodataMode(false)
	country := func(code string) []byte {
		return mmdbFixture(t, "GeoLite2-Country", map[string]any{"country": map[string]any{"iso_code": code}})
	}
	asn := func(number uint32) []byte {
		return mmdbFixture(t, "GeoLite2-ASN", map[string]any{"autonomous_system_number": number, "autonomous_system_organization": "fixture"})
	}
	if err := os.WriteFile(C.Path.MMDB(), country("CN"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(C.Path.ASN(), asn(64512), 0o600); err != nil {
		t.Fatal(err)
	}
	mmdb.ReloadIP()
	mmdb.ReloadASN()
	address := netip.MustParseAddr("203.0.113.8")
	oldIP, oldASN := mmdb.IPInstance(), mmdb.ASNInstance()
	if codes := oldIP.LookupCode(address.AsSlice()); !reflect.DeepEqual(codes, []string{"cn"}) {
		t.Fatalf("real MMDB fixture country: %v", codes)
	}
	if number, _ := oldASN.LookupASN(address.AsSlice()); number != "64512" {
		t.Fatalf("real ASN fixture: %s", number)
	}
	cfg, err := config.Parse([]byte("geodata-mode: false\nrules:\n  - GEOIP,cn,DIRECT\n  - IP-ASN,64512,DIRECT\ndns:\n  enable: true\n  nameserver: [1.1.1.1]\n  fallback: [8.8.8.8]\n  fallback-filter:\n    geoip: true\n    geoip-code: cn\n"))
	if err != nil {
		t.Fatal(err)
	}
	// Candidate matching uses its own real readers, without initializing or
	// replacing the original runtime mmap readers.
	for _, rule := range cfg.Rules {
		if got, _ := rule.Match(&C.Metadata{DstIP: address}, C.RuleMatchHelper{}); !got {
			t.Fatal("private MMDB/ASN candidate predicate invalid")
		}
	}
	if mmdb.IPInstance().Reader != oldIP.Reader || mmdb.ASNInstance().Reader != oldASN.Reader {
		t.Fatal("candidate replaced runtime mmap reader")
	}
	if err := cfg.Geodata.Publish(); err != nil {
		t.Fatal(err)
	}
	newCountry, newASN := country("US"), asn(64513)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/country" {
			_, _ = w.Write(newCountry)
		} else {
			_, _ = w.Write(newASN)
		}
	}))
	defer server.Close()
	geodata.SetMmdbUrl(server.URL + "/country")
	geodata.SetASNUrl(server.URL + "/asn")
	ipToken := ruleauthority.Read()
	if err := updater.UpdateMMDB(); err != nil {
		t.Fatal(err)
	}
	if ruleauthority.Current(ipToken) {
		t.Fatal("MMDB update retained obsolete authority")
	}
	asnToken := ruleauthority.Read()
	if err := updater.UpdateASN(); err != nil {
		t.Fatal(err)
	}
	if ruleauthority.Current(asnToken) {
		t.Fatal("ASN update retained obsolete authority")
	}
	for _, rule := range cfg.Rules {
		if got, _ := rule.Match(&C.Metadata{DstIP: address}, C.RuleMatchHelper{}); got {
			t.Fatal("published MMDB/ASN rule froze old database")
		}
	}
	if !cfg.DNS.FallbackIPFilter[0].MatchIp(address) {
		t.Fatal("MMDB DNS fallback froze old country")
	}
	if codes := oldIP.LookupCode(address.AsSlice()); !reflect.DeepEqual(codes, []string{"cn"}) {
		t.Fatalf("old mmap country reader was closed or overwritten: %v", codes)
	}
	if number, _ := oldASN.LookupASN(address.AsSlice()); number != "64512" {
		t.Fatal("old ASN reader was closed or overwritten")
	}
	if number, _ := mmdb.ASNInstance().LookupASN(address.AsSlice()); number != "64513" {
		t.Fatal("new ASN lookup did not read replacement")
	}
}

func TestNativeCandidateGeoApplyRejectsResourceWriteBeforePublication(t *testing.T) {
	isolatedGeoHome(t)
	ipData, _ := proto.Marshal(ipFixture(113))
	siteData, _ := proto.Marshal(siteFixture("candidate.example"))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/ip" {
			_, _ = w.Write(ipData)
		} else {
			_, _ = w.Write(siteData)
		}
	}))
	defer server.Close()
	cfg, err := config.Parse([]byte(fmt.Sprintf("geodata-mode: true\ngeox-url:\n  geoip: %s/ip\n  geosite: %s/site\nrules:\n  - GEOIP,cn,DIRECT\n  - GEOSITE,cn,DIRECT\n", server.URL, server.URL)))
	if err != nil {
		t.Fatal(err)
	}
	// A real filesystem failure prevents preparing the second target. Earlier
	// prepared data must not be installed or leave transaction scratch files.
	if err := os.Mkdir(C.Path.GeoSite(), 0o700); err != nil {
		t.Fatal(err)
	}
	token := ruleauthority.Read()
	originalRules, originalProxies, originalGeneral := tunnel.Rules(), tunnel.Proxies(), executor.GetGeneral()
	err = executor.ApplyConfig(cfg, false)
	if err == nil {
		t.Fatal("actual Apply accepted an unwritable Geo resource")
	}
	if !ruleauthority.Current(token) || !reflect.DeepEqual(tunnel.Rules(), originalRules) || !reflect.DeepEqual(tunnel.Proxies(), originalProxies) {
		t.Fatal("failed Geo resource transaction published tables or replaced original authorization")
	}
	currentGeneral := executor.GetGeneral()
	if currentGeneral.Mode != originalGeneral.Mode || currentGeneral.GeodataMode != originalGeneral.GeodataMode || currentGeneral.GeodataLoader != originalGeneral.GeodataLoader || currentGeneral.GeositeMatcher != originalGeneral.GeositeMatcher {
		t.Fatal("failed resource publication changed original general settings")
	}
	if _, err := os.Stat(C.Path.GeoIP()); !os.IsNotExist(err) {
		t.Fatal("partial GeoIP asset was installed before all resources were prepared")
	}
	entries, err := os.ReadDir(C.Path.HomeDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".mihomo-geodata-") {
			t.Fatalf("failed transaction leaked scratch file %s", entry.Name())
		}
	}
}

func TestPublishedProviderCanIntroduceAndDownloadNativeGeoResource(t *testing.T) {
	isolatedGeoHome(t)
	data, _ := proto.Marshal(siteFixture("provider-first-geo.example"))
	var payload atomic.Value
	payload.Store("payload:\n  - DOMAIN,initial-provider.example\n")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/site" {
			_, _ = w.Write(data)
		} else {
			_, _ = w.Write([]byte(payload.Load().(string)))
		}
	}))
	defer server.Close()
	geodata.SetGeoSiteUrl(server.URL + "/site")
	cfg, err := config.Parse([]byte(fmt.Sprintf("geodata-mode: true\ngeodata-loader: memconservative\ngeosite-matcher: mph\nrule-providers:\n  geo:\n    type: http\n    behavior: classical\n    url: %s/provider\n    path: provider.yaml\nrules:\n  - MATCH,DIRECT\n", server.URL)))
	if err != nil {
		t.Fatal(err)
	}
	provider := cfg.RuleProviders["geo"]
	if closer, ok := provider.(interface{ Close() error }); ok {
		defer closer.Close()
	}
	if err := provider.Initial(); err != nil {
		t.Fatal(err)
	}
	if err := cfg.Geodata.Publish(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(C.Path.GeoSite()); !os.IsNotExist(err) {
		t.Fatal("initial provider unexpectedly downloaded Geo data")
	}
	token := ruleauthority.Read()
	payload.Store("payload:\n  - GEOSITE,cn\n")
	if err := provider.Update(); err != nil {
		t.Fatal(err)
	}
	if !provider.Match(&C.Metadata{Host: "provider-first-geo.example"}, C.RuleMatchHelper{}) {
		t.Fatal("published provider lost native first Geo resource initialization/download")
	}
	if installed, err := os.ReadFile(C.Path.GeoSite()); err != nil || !bytes.Equal(installed, data) {
		t.Fatalf("actual native initializer did not install validated bytes: %v", err)
	}
	if ruleauthority.Current(token) || !geodata.GeoSiteEnable() {
		t.Fatal("actual native resource publication did not retire authority/enable updater")
	}
}

func TestNativeGeoDownloadedAssetsApplyAsOneAuthorityPublication(t *testing.T) {
	isolatedGeoHome(t)
	oldRules, oldProxies, oldProviders, oldRuleProviders, oldMode := tunnel.Rules(), tunnel.Proxies(), tunnel.Providers(), tunnel.RuleProviders(), tunnel.Mode()
	oldInner, oldStatus := inner.GetTunnel(), tunnel.Status()
	t.Cleanup(func() {
		inner.New(oldInner)
		switch oldStatus {
		case tunnel.Suspend:
			tunnel.OnSuspend()
		case tunnel.Inner:
			tunnel.OnInnerLoading()
		case tunnel.Running:
			tunnel.OnRunning()
		}
		tunnel.UpdateRules(oldRules, nil, oldRuleProviders)
		tunnel.UpdateProxies(oldProxies, oldProviders)
		tunnel.SetMode(oldMode)
	})
	ipData, _ := proto.Marshal(ipFixture(113))
	siteData, _ := proto.Marshal(siteFixture("installed.example"))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/ip" {
			_, _ = w.Write(ipData)
		} else {
			_, _ = w.Write(siteData)
		}
	}))
	defer server.Close()
	token := ruleauthority.Read()
	cfg, err := config.Parse([]byte(fmt.Sprintf("geodata-mode: true\ngeodata-loader: memconservative\ngeosite-matcher: mph\ngeox-url:\n  geoip: %s/ip\n  geosite: %s/site\nrules:\n  - GEOIP,cn,DIRECT\n  - GEOSITE,cn,DIRECT\n", server.URL, server.URL)))
	if err != nil {
		t.Fatal(err)
	}
	if !ruleauthority.Current(token) {
		t.Fatal("candidate Parse retired live authority")
	}
	for _, path := range []string{C.Path.GeoIP(), C.Path.GeoSite()} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatal("candidate Parse installed downloaded assets")
		}
	}
	if err := executor.ApplyConfig(cfg, false); err != nil {
		t.Fatal(err)
	}
	if ruleauthority.Current(token) {
		t.Fatal("actual resource/table Apply did not retire old authority")
	}
	if data, err := os.ReadFile(C.Path.GeoIP()); err != nil || !bytes.Equal(data, ipData) {
		t.Fatalf("actual GeoIP publication bytes: %v", err)
	}
	if data, err := os.ReadFile(C.Path.GeoSite()); err != nil || !bytes.Equal(data, siteData) {
		t.Fatalf("actual GeoSite publication bytes: %v", err)
	}
	if !reflect.DeepEqual(tunnel.Rules(), cfg.Rules) {
		t.Fatal("actual Apply did not publish the validated rules")
	}
	if matched, _ := tunnel.Rules()[0].Match(&C.Metadata{DstIP: netip.MustParseAddr("203.0.113.8")}, C.RuleMatchHelper{}); !matched {
		t.Fatal("installed GeoIP rule cannot match published data")
	}
	if matched, _ := tunnel.Rules()[1].Match(&C.Metadata{Host: "installed.example"}, C.RuleMatchHelper{}); !matched {
		t.Fatal("installed GeoSite rule cannot match published data")
	}
}

func TestNativeCandidateGeoRejectsUnknownCountryAndInvalidDownload(t *testing.T) {
	isolatedGeoHome(t)
	writeGeoFixture(t, C.Path.GeoIP(), ipFixture(113))
	writeGeoFixture(t, C.Path.GeoSite(), siteFixture("active.example"))
	for _, rule := range []string{"GEOIP,zz,DIRECT", "GEOSITE,zz,DIRECT", "AND,((GEOSITE,zz),(DOMAIN,example.com)),DIRECT"} {
		if _, err := config.Parse([]byte("geodata-mode: true\nrules:\n  - " + rule + "\n")); err == nil {
			t.Fatalf("native validation accepted unknown Geo entry: %s", rule)
		}
	}
	if err := os.Remove(C.Path.GeoSite()); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("invalid downloaded protobuf")) }))
	defer server.Close()
	_, err := config.Parse([]byte(fmt.Sprintf("geox-url:\n  geosite: %s\nrules:\n  - GEOSITE,cn,DIRECT\n", server.URL)))
	if err == nil || !strings.Contains(err.Error(), "invalid downloaded candidate geodata") {
		t.Fatalf("invalid local download accepted: %v", err)
	}
	if _, err := os.Stat(C.Path.GeoSite()); !os.IsNotExist(err) {
		t.Fatal("invalid downloaded data was written into installed asset")
	}
}
