package geodata_test

import (
	"os"
	"testing"

	"github.com/metacubex/mihomo/common/ruleauthority"
	"github.com/metacubex/mihomo/component/geodata"
	_ "github.com/metacubex/mihomo/component/geodata/memconservative"
	"github.com/metacubex/mihomo/component/geodata/router"
	_ "github.com/metacubex/mihomo/component/geodata/standard"
	C "github.com/metacubex/mihomo/constant"
	"google.golang.org/protobuf/proto"
)

func TestCandidateGeoContextKeepsLiveEnableAndCacheStateUntilCommit(t *testing.T) {
	oldHome := C.Path.HomeDir()
	t.Cleanup(func() { C.SetHomeDir(oldHome) })
	C.SetHomeDir(t.TempDir())
	ipData, err := proto.Marshal(&router.GeoIPList{Entry: []*router.GeoIP{{CountryCode: "CN", Cidr: []*router.CIDR{{Ip: []byte{203, 0, 113, 0}, Prefix: 24}}}}})
	if err != nil {
		t.Fatal(err)
	}
	siteData, err := proto.Marshal(&router.GeoSiteList{Entry: []*router.GeoSite{{CountryCode: "CN", Domain: []*router.Domain{{Type: router.Domain_Full, Value: "candidate.example"}}}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(C.Path.GeoIP(), ipData, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(C.Path.GeoSite(), siteData, 0o600); err != nil {
		t.Fatal(err)
	}
	beforeIP, beforeSite, beforeASN := geodata.GeoIpEnable(), geodata.GeoSiteEnable(), geodata.ASNEnable()
	token := ruleauthority.Read()
	ctx := geodata.NewContext(geodata.Settings{Mode: true, Loader: "memconservative", Matcher: "mph"})
	if err := ctx.InitGeoIP(); err != nil {
		t.Fatal(err)
	}
	if err := ctx.InitGeoSite(); err != nil {
		t.Fatal(err)
	}
	if _, err := ctx.LoadGeoIPMatcher("missing-country"); err == nil {
		t.Fatal("unknown candidate country accepted")
	}
	if geodata.GeoIpEnable() != beforeIP || geodata.GeoSiteEnable() != beforeSite || geodata.ASNEnable() != beforeASN || !ruleauthority.Current(token) {
		t.Fatal("candidate initialization or rejection enabled installed updater resources or changed existing authority")
	}
	publication, err := ctx.PreparePublish()
	if err != nil {
		t.Fatal(err)
	}
	defer publication.Close()
	if geodata.GeoIpEnable() != beforeIP || geodata.GeoSiteEnable() != beforeSite || !ruleauthority.Current(token) {
		t.Fatal("private preparation published live resource state")
	}
	end := ruleauthority.Begin(ruleauthority.Configuration)
	if err := publication.Commit(); err != nil {
		end()
		t.Fatal(err)
	}
	end()
	if !geodata.GeoIpEnable() || !geodata.GeoSiteEnable() || geodata.ASNEnable() != beforeASN || ruleauthority.Current(token) {
		t.Fatal("actual publication did not enable owned Geo resources and retire original authority")
	}
}
