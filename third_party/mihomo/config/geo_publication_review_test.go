package config_test

import (
	"bytes"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/metacubex/mihomo/common/ruleauthority"
	"github.com/metacubex/mihomo/component/geodata"
	"github.com/metacubex/mihomo/component/geodata/router"
	"github.com/metacubex/mihomo/component/mmdb"
	"github.com/metacubex/mihomo/component/updater"
	"github.com/metacubex/mihomo/config"
	C "github.com/metacubex/mihomo/constant"
	RC "github.com/metacubex/mihomo/rules/common"
	"github.com/oschwald/maxminddb-golang"
	"google.golang.org/protobuf/proto"
)

func TestGeoPreparedCommitPreservesCompletedUpdaterOnFailure(t *testing.T) {
	isolatedGeoHome(t)
	ipA, _ := proto.Marshal(ipFixture(113))
	ipB, _ := proto.Marshal(ipFixture(114))
	siteA, _ := proto.Marshal(siteFixture("candidate.example"))
	originalIP, originalSite := []byte("original invalid IP asset"), []byte("original invalid site asset")
	if err := os.WriteFile(C.Path.GeoIP(), originalIP, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(C.Path.GeoSite(), originalSite, 0o600); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ipA":
			_, _ = w.Write(ipA)
		case "/ipB":
			_, _ = w.Write(ipB)
		case "/siteA":
			_, _ = w.Write(siteA)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	cfg, err := config.Parse([]byte(fmt.Sprintf("geodata-mode: true\ngeox-url:\n  geoip: %s/ipA\n  geosite: %s/siteA\nrules:\n  - GEOIP,cn,DIRECT\n  - GEOSITE,cn,DIRECT\n", server.URL, server.URL)))
	if err != nil {
		t.Fatal(err)
	}
	prepared, err := cfg.Geodata.PreparePublish()
	if err != nil {
		t.Fatal(err)
	}
	defer prepared.Close()
	geodata.SetGeoIpUrl(server.URL + "/ipB")
	if err := updater.UpdateGeoIp(); err != nil {
		t.Fatal(err)
	}
	if current, err := os.ReadFile(C.Path.GeoIP()); err != nil || !bytes.Equal(current, ipB) {
		t.Fatalf("real updater B did not install valid bytes: %v", err)
	}
	installedInfo, err := os.Stat(C.Path.GeoIP())
	if err != nil {
		t.Fatal(err)
	}
	liveB, err := RC.NewGEOIP("cn", "DIRECT", false, true)
	if err != nil {
		t.Fatal(err)
	}
	matcherB, err := liveB.GetIPMatcher()
	if err != nil {
		t.Fatal(err)
	}
	// Actual updater B changed an original request-start target. Preflight must
	// reject A before SourceBegin, without retiring B or restoring A's preimage.
	token := ruleauthority.Read()
	err = prepared.Commit()
	if err == nil {
		t.Fatal("failed candidate commit unexpectedly succeeded")
	}
	if !errors.Is(err, geodata.ErrGeoPublicationTargetChanged) {
		t.Fatalf("stale target did not return explicit drift error: %v", err)
	}
	if current, err := os.ReadFile(C.Path.GeoIP()); err != nil || !bytes.Equal(current, ipB) {
		t.Fatalf("candidate rollback overwrote completed real updater B with prepare-era data: current=%x want=%x error=%v", current, ipB, err)
	}
	currentInfo, statErr := os.Stat(C.Path.GeoIP())
	if statErr != nil || !os.SameFile(installedInfo, currentInfo) || currentInfo.Mode() != installedInfo.Mode() || !currentInfo.ModTime().Equal(installedInfo.ModTime()) {
		t.Fatalf("preflight-rejected candidate touched updater B's inode/mode/mtime: %v", statErr)
	}
	if !ruleauthority.Current(token) {
		t.Fatal("preflight-rejected candidate retired completed updater B's authority")
	}
	if current, err := os.ReadFile(C.Path.GeoSite()); err != nil || !bytes.Equal(current, originalSite) {
		t.Fatalf("stale candidate changed the untouched Site target: %v", err)
	}
	if current, err := liveB.GetIPMatcher(); err != nil || current != matcherB {
		t.Fatalf("rejected stale candidate reset completed updater B's real matcher cache: %v", err)
	}
	geodata.ClearGeoIPCache()
	live, err := RC.NewGEOIP("cn", "DIRECT", false, true)
	if err != nil {
		t.Fatal(err)
	}
	if !live.MatchIp(netip.MustParseAddr("203.0.114.8")) || live.MatchIp(netip.MustParseAddr("203.0.113.8")) {
		t.Fatal("completed updater B's actual live predicate was lost")
	}
}

func TestGeoWriterSerializesVisibleCommitAndInvalidation(t *testing.T) {
	isolatedGeoHome(t)
	oldIP := writeGeoFixture(t, C.Path.GeoIP(), ipFixture(113))
	oldSite := writeGeoFixture(t, C.Path.GeoSite(), siteFixture("before-commit.example"))
	newIP, _ := proto.Marshal(ipFixture(114))
	newSite, _ := proto.Marshal(siteFixture("after-commit.example"))
	ipPublication, err := geodata.PrepareDatabase(C.Path.GeoIP(), newIP)
	if err != nil {
		t.Fatal(err)
	}
	defer ipPublication.Close()
	sitePublication, err := geodata.PrepareDatabase(C.Path.GeoSite(), newSite)
	if err != nil {
		t.Fatal(err)
	}
	defer sitePublication.Close()
	token := ruleauthority.Read()
	entered, release := make(chan struct{}), make(chan struct{})
	firstResult, secondResult, secondEntered := make(chan error, 1), make(chan error, 1), make(chan struct{})
	go func() {
		end := ruleauthority.Begin(ruleauthority.Configuration)
		err := ipPublication.CommitWithInvalidation(func() { close(entered); <-release; geodata.ClearGeoIPCache() })
		end()
		firstResult <- err
	}()
	<-entered
	go func() {
		end := ruleauthority.Begin(ruleauthority.Configuration)
		close(secondEntered)
		err := sitePublication.CommitWithInvalidation(geodata.ClearGeoSiteCache)
		end()
		secondResult <- err
	}()
	<-secondEntered
	select {
	case err := <-secondResult:
		close(release)
		<-firstResult
		t.Fatalf("second real writer passed first writer's visible commit/invalidation lock: %v", err)
	case <-time.After(50 * time.Millisecond):
	}
	if current, _ := os.ReadFile(C.Path.GeoIP()); !bytes.Equal(current, newIP) || bytes.Equal(current, oldIP) {
		t.Error("first real writer did not reach actual visible commit before held invalidation")
	}
	if current, _ := os.ReadFile(C.Path.GeoSite()); !bytes.Equal(current, oldSite) {
		t.Error("second real writer changed its target while first writer still held publication lock")
	}
	if ruleauthority.Current(token) {
		t.Error("overlapping actual writers left old authority current")
	}
	close(release)
	if err := <-firstResult; err != nil {
		t.Fatal(err)
	}
	if err := <-secondResult; err != nil {
		t.Fatal(err)
	}
	if current, _ := os.ReadFile(C.Path.GeoSite()); !bytes.Equal(current, newSite) {
		t.Fatal("second real writer failed after exclusive writer lock was released")
	}
}

func TestGeoPublishedContextAdoptsUpdaterSinceCandidateParse(t *testing.T) {
	isolatedGeoHome(t)
	writeGeoFixture(t, C.Path.GeoIP(), ipFixture(113))
	writeGeoFixture(t, C.Path.GeoSite(), siteFixture("before-update.example"))
	cfg, err := config.Parse([]byte(`geodata-mode: true
geodata-loader: memconservative
geosite-matcher: mph
rule-providers:
  geo:
    type: inline
    behavior: classical
    payload: ["GEOSITE,cn"]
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
`))
	if err != nil {
		t.Fatal(err)
	}
	ipB, _ := proto.Marshal(ipFixture(114))
	siteB, _ := proto.Marshal(siteFixture("after-update.example"))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/ip" {
			_, _ = w.Write(ipB)
		} else {
			_, _ = w.Write(siteB)
		}
	}))
	defer server.Close()
	geodata.SetGeoIpUrl(server.URL + "/ip")
	geodata.SetGeoSiteUrl(server.URL + "/site")
	if err := updater.UpdateGeoIp(); err != nil {
		t.Fatal(err)
	}
	if err := updater.UpdateGeoSite(); err != nil {
		t.Fatal(err)
	}
	if err := cfg.Geodata.Publish(); err != nil {
		t.Fatal(err)
	}
	check := func(rule C.Rule, metadata *C.Metadata, expected bool) {
		t.Helper()
		if got, _ := rule.Match(metadata, C.RuleMatchHelper{}); got != expected {
			t.Errorf("published context retained Parse-era snapshot for %+v: got %t want %t", metadata, got, expected)
		}
	}
	check(cfg.Rules[0], &C.Metadata{DstIP: netip.MustParseAddr("203.0.113.8")}, false)
	check(cfg.Rules[0], &C.Metadata{DstIP: netip.MustParseAddr("203.0.114.8")}, true)
	check(cfg.Rules[1], &C.Metadata{Host: "before-update.example"}, false)
	check(cfg.Rules[1], &C.Metadata{Host: "after-update.example"}, true)
	if !cfg.DNS.FallbackIPFilter[0].MatchIp(netip.MustParseAddr("203.0.113.8")) || cfg.DNS.FallbackIPFilter[0].MatchIp(netip.MustParseAddr("203.0.114.8")) {
		t.Error("DNS fallback retained Parse-era country snapshot")
	}
	if !cfg.RuleProviders["geo"].Match(&C.Metadata{Host: "after-update.example"}, C.RuleMatchHelper{}) || cfg.RuleProviders["geo"].Match(&C.Metadata{Host: "before-update.example"}, C.RuleMatchHelper{}) {
		t.Error("classical provider retained Parse-era Site snapshot")
	}
}

func TestGeoReadOnlyPreparedContextRejectsLaterUpdater(t *testing.T) {
	isolatedGeoHome(t)
	geodata.SetGeodataMode(true)
	writeGeoFixture(t, C.Path.GeoIP(), ipFixture(113))
	candidate := geodata.NewContext(geodata.Settings{Mode: true, Loader: "standard"})
	if err := candidate.InitGeoIP(); err != nil {
		t.Fatal(err)
	}
	prepared, err := candidate.PreparePublish()
	if err != nil {
		t.Fatal(err)
	}
	defer prepared.Close()
	ipB, _ := proto.Marshal(ipFixture(114))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write(ipB) }))
	defer server.Close()
	geodata.SetGeoIpUrl(server.URL)
	if err := updater.UpdateGeoIp(); err != nil {
		t.Fatal(err)
	}
	token := ruleauthority.Read()
	if err := prepared.Commit(); !errors.Is(err, geodata.ErrGeoPublicationTargetChanged) {
		t.Fatalf("prepared read-only snapshot adopted a later writer without revalidation: %v", err)
	}
	if !ruleauthority.Current(token) {
		t.Fatal("rejected prepared observation retired the completed updater")
	}
	if current, err := os.ReadFile(C.Path.GeoIP()); err != nil || !bytes.Equal(current, ipB) {
		t.Fatalf("rejected read-only snapshot changed updater B: %v", err)
	}
	// A fresh preparation may adopt B, but must discard A's private matcher.
	if err := candidate.Publish(); err != nil {
		t.Fatal(err)
	}
	matcher, err := candidate.LoadGeoIPMatcher("cn")
	if err != nil {
		t.Fatal(err)
	}
	if !matcher.Match(netip.MustParseAddr("203.0.114.8")) || matcher.Match(netip.MustParseAddr("203.0.113.8")) {
		t.Fatal("fresh read-only publication retained the parse-era matcher")
	}
}

func TestGeoReadOnlyCandidateRejectsInvalidInstalledReplacement(t *testing.T) {
	isolatedGeoHome(t)
	writeGeoFixture(t, C.Path.GeoIP(), ipFixture(113))
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		http.Error(w, "must not download during publication", http.StatusInternalServerError)
	}))
	defer server.Close()
	candidate := geodata.NewContext(geodata.Settings{Mode: true, Loader: "standard", GeoIPURL: server.URL})
	if err := candidate.InitGeoIP(); err != nil {
		t.Fatal(err)
	}
	bad, err := proto.Marshal(&router.GeoIPList{Entry: []*router.GeoIP{{CountryCode: "CN", Cidr: []*router.CIDR{{Ip: []byte{1}, Prefix: 24}}}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(C.Path.GeoIP(), bad, 0o600); err != nil {
		t.Fatal(err)
	}
	token := ruleauthority.Read()
	prepared, err := candidate.PreparePublish()
	if prepared != nil {
		defer prepared.Close()
	}
	if err == nil {
		t.Fatal("read-only preparation accepted an invalid native CIDR replacement")
	}
	if !ruleauthority.Current(token) || requests.Load() != 0 {
		t.Fatal("read-only rejection withdrew authority or downloaded replacement bytes")
	}
	if current, err := os.ReadFile(C.Path.GeoIP()); err != nil || !bytes.Equal(current, bad) {
		t.Fatalf("read-only preparation repaired the installed target: %v", err)
	}
}

func TestGeoActualResourceValidationRejectsInvalidNativeCIDR(t *testing.T) {
	isolatedGeoHome(t)
	good := writeGeoFixture(t, C.Path.GeoIP(), ipFixture(113))
	bad, err := proto.Marshal(&router.GeoIPList{Entry: []*router.GeoIP{{CountryCode: "CN", Cidr: []*router.CIDR{{Ip: []byte{1}, Prefix: 24}}}}})
	if err != nil {
		t.Fatal(err)
	}
	loader, err := geodata.GetGeoDataLoader("standard")
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := loader.LoadIPByBytes(bad, "CN")
	if err != nil {
		t.Fatal("legal protobuf fixture must decode successfully", err)
	}
	if _, err := router.NewGeoIPMatcher(decoded); err == nil {
		t.Fatal("invalid CIDR fixture must fail actual native matcher validation")
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write(bad) }))
	defer server.Close()
	geodata.SetGeoIpUrl(server.URL)
	token := ruleauthority.Read()
	if err := updater.UpdateGeoIp(); err == nil {
		t.Error("actual updater accepted legal protobuf with unusable native CIDR")
	}
	if current, err := os.ReadFile(C.Path.GeoIP()); err != nil || !bytes.Equal(current, good) {
		t.Errorf("invalid native CIDR replaced valid actual GeoIP file: %v", err)
	}
	if !ruleauthority.Current(token) {
		t.Error("invalid native CIDR download retired old authority")
	}
	if err := os.Remove(C.Path.GeoIP()); err != nil {
		t.Fatal(err)
	}
	token = ruleauthority.Read()
	if err := geodata.InitGeoIP(); err == nil {
		t.Error("actual initializer accepted invalid native CIDR")
	}
	if _, err := os.Stat(C.Path.GeoIP()); !os.IsNotExist(err) {
		t.Error("actual initializer installed invalid native CIDR")
	}
	if !ruleauthority.Current(token) {
		t.Error("invalid native initializer download published authority")
	}
}

func TestGeoMMDBAndASNAllValidationRejectsMalformedTree(t *testing.T) {
	for _, asn := range []bool{false, true} {
		t.Run(fmt.Sprintf("asn-%t", asn), func(t *testing.T) {
			isolatedGeoHome(t)
			geodata.SetGeodataMode(false)
			good := mmdbFixture(t, "GeoLite2-Country", map[string]any{"country": map[string]any{"iso_code": "CN"}})
			path := C.Path.MMDB()
			if asn {
				good = mmdbFixture(t, "GeoLite2-ASN", map[string]any{"autonomous_system_number": uint32(64512), "autonomous_system_organization": "fixture"})
				path = C.Path.ASN()
			}
			bad := append([]byte(nil), good...)
			for index := 0; index < 6; index++ {
				bad[index] = 0xff
			}
			reader, err := maxminddb.FromBytes(bad)
			if err != nil {
				t.Fatal("corrupted tree fixture must still pass metadata-only open", err)
			}
			if err := reader.Verify(); err == nil {
				t.Fatal("corrupted pointer fixture is not rejected by actual native Verify")
			}
			_ = reader.Close()
			if err := os.WriteFile(path, good, 0o600); err != nil {
				t.Fatal(err)
			}
			mmdb.ReloadIP()
			mmdb.ReloadASN()
			var original *maxminddb.Reader
			if asn {
				original = mmdb.ASNInstance().Reader
			} else {
				original = mmdb.IPInstance().Reader
			}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write(bad) }))
			defer server.Close()
			geodata.SetMmdbUrl(server.URL)
			geodata.SetASNUrl(server.URL)
			token := ruleauthority.Read()
			if asn {
				err = updater.UpdateASN()
			} else {
				err = updater.UpdateMMDB()
			}
			if err == nil {
				t.Error("actual updater accepted native-invalid tree pointers")
			}
			if current, err := os.ReadFile(path); err != nil || !bytes.Equal(current, good) {
				t.Errorf("bad downloaded tree replaced actual valid installed database: %v", err)
			}
			if !ruleauthority.Current(token) {
				t.Error("rejected invalid database download retired active authority")
			}
			var current *maxminddb.Reader
			if asn {
				current = mmdb.ASNInstance().Reader
			} else {
				current = mmdb.IPInstance().Reader
			}
			if current != original {
				t.Error("rejected invalid download replaced original runtime reader")
			}
			if err := os.WriteFile(path, bad, 0o600); err != nil {
				t.Fatal(err)
			}
			if mmdb.Verify(path) {
				t.Error("installed-file verifier accepted native-invalid tree pointers")
			}
			candidate := geodata.NewContext(geodata.Settings{Mode: false, Loader: "standard", MMDBURL: server.URL, ASNURL: server.URL})
			if asn {
				err = candidate.InitASN()
			} else {
				err = candidate.InitGeoIP()
			}
			if err == nil {
				t.Error("private candidate validator accepted invalid installed/downloaded tree")
			}
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
			token = ruleauthority.Read()
			if asn {
				err = geodata.InitASN()
			} else {
				err = geodata.InitGeoIP()
			}
			if err == nil {
				t.Error("actual initializer accepted invalid downloaded tree")
			}
			if _, err := os.Stat(path); !os.IsNotExist(err) {
				t.Error("actual initializer installed invalid downloaded tree")
			}
			if !ruleauthority.Current(token) {
				t.Error("invalid initializer download published authority")
			}
		})
	}
}
