package geodata

import (
	"fmt"
	"strings"
	"sync/atomic"

	"github.com/metacubex/mihomo/common/singleflight"
	"github.com/metacubex/mihomo/component/geodata/router"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/log"
)

var (
	geoMode        bool
	geoLoaderName  = "memconservative"
	geoSiteMatcher = "succinct"
)

//  geoLoaderName = "standard"

func GeodataMode() bool {
	return geoMode
}

func LoaderName() string {
	return geoLoaderName
}

func SiteMatcherName() string {
	return geoSiteMatcher
}

func SetGeodataMode(newGeodataMode bool) {
	geoMode = newGeodataMode
}

func SetLoader(newLoader string) {
	if newLoader == "memc" {
		newLoader = "memconservative"
	}
	geoLoaderName = newLoader
}

func SetSiteMatcher(newMatcher string) {
	switch newMatcher {
	case "mph", "hybrid":
		geoSiteMatcher = "mph"
	default:
		geoSiteMatcher = "succinct"
	}
}

func Verify(name string) error {
	switch name {
	case C.GeositeName:
		_, err := LoadGeoSiteMatcher("CN")
		return err
	case C.GeoipName:
		_, err := LoadGeoIPMatcher("CN")
		return err
	default:
		return fmt.Errorf("not support name")
	}
}

type matcherCache struct {
	siteLists singleflight.Group[[]*router.Domain]
	sites     singleflight.Group[router.DomainMatcher]
	ips       singleflight.Group[router.IPMatcher]
}

func newMatcherCache() *matcherCache {
	return &matcherCache{
		siteLists: singleflight.Group[[]*router.Domain]{StoreResult: true},
		sites:     singleflight.Group[router.DomainMatcher]{StoreResult: true},
		ips:       singleflight.Group[router.IPMatcher]{StoreResult: true},
	}
}

var defaultMatcherCache = newMatcherCache()
var geoIPRevision, geoSiteRevision atomic.Uint64

func LoadGeoSiteMatcher(countryCode string) (router.DomainMatcher, error) {
	return loadGeoSiteMatcher(countryCode, defaultMatcherCache, geoSiteMatcher, func(list string) ([]*router.Domain, error) {
		geoLoader, err := GetGeoDataLoader(geoLoaderName)
		if err != nil {
			return nil, err
		}
		return geoLoader.LoadGeoSite(list)
	})
}

func loadGeoSiteMatcher(countryCode string, cache *matcherCache, siteMatcher string, loadList func(string) ([]*router.Domain, error)) (router.DomainMatcher, error) {
	if countryCode == "" {
		return nil, fmt.Errorf("country code could not be empty")
	}

	not := false
	if countryCode[0] == '!' {
		not = true
		countryCode = countryCode[1:]
		if countryCode == "" {
			return nil, fmt.Errorf("country code could not be empty")
		}
	}
	countryCode = strings.ToLower(countryCode)

	parts := strings.Split(countryCode, "@")
	listName := strings.TrimSpace(parts[0])
	attrVal := parts[1:]
	attrs := parseAttrs(attrVal)

	if listName == "" {
		return nil, fmt.Errorf("empty listname in rule: %s", countryCode)
	}

	matcherName := listName
	if !attrs.IsEmpty() {
		matcherName += "@" + attrs.String()
	}
	matcher, err, shared := cache.sites.Do(matcherName, func() (router.DomainMatcher, error) {
		log.Infoln("Load GeoSite rule: %s", matcherName)
		domains, err, shared := cache.siteLists.Do(listName, func() ([]*router.Domain, error) { return loadList(listName) })
		if err != nil {
			if !shared {
				cache.siteLists.Forget(listName) // don't store the error result
			}
			return nil, err
		}

		if attrs.IsEmpty() {
			if strings.Contains(countryCode, "@") {
				log.Warnln("empty attribute list: %s", countryCode)
			}
		} else {
			filteredDomains := make([]*router.Domain, 0, len(domains))
			hasAttrMatched := false
			for _, domain := range domains {
				if attrs.Match(domain) {
					hasAttrMatched = true
					filteredDomains = append(filteredDomains, domain)
				}
			}
			if !hasAttrMatched {
				log.Warnln("attribute match no rule: geosite: %s", countryCode)
			}
			domains = filteredDomains
		}

		/**
		linear: linear algorithm
		matcher, err := router.NewDomainMatcher(domains)
		mph：minimal perfect hash algorithm
		*/
		if siteMatcher == "mph" {
			return router.NewMphMatcherGroup(domains)
		} else {
			return router.NewSuccinctMatcherGroup(domains)
		}
	})
	if err != nil {
		if !shared {
			cache.sites.Forget(matcherName) // don't store the error result
		}
		return nil, err
	}
	if not {
		matcher = router.NewNotDomainMatcherGroup(matcher)
	}

	return matcher, nil
}

func LoadGeoIPMatcher(country string) (router.IPMatcher, error) {
	return loadGeoIPMatcher(country, defaultMatcherCache, func(country string) ([]*router.CIDR, error) {
		geoLoader, err := GetGeoDataLoader(geoLoaderName)
		if err != nil {
			return nil, err
		}
		return geoLoader.LoadGeoIP(country)
	})
}

func loadGeoIPMatcher(country string, cache *matcherCache, loadList func(string) ([]*router.CIDR, error)) (router.IPMatcher, error) {
	if len(country) == 0 {
		return nil, fmt.Errorf("country code could not be empty")
	}

	not := false
	if country[0] == '!' {
		not = true
		country = country[1:]
		if country == "" {
			return nil, fmt.Errorf("country code could not be empty")
		}
	}
	country = strings.ToLower(country)

	matcher, err, shared := cache.ips.Do(country, func() (router.IPMatcher, error) {
		log.Infoln("Load GeoIP rule: %s", country)
		cidrList, err := loadList(country)
		if err != nil {
			return nil, err
		}
		return router.NewGeoIPMatcher(cidrList)
	})
	if err != nil {
		if !shared {
			cache.ips.Forget(country) // don't store the error result
			log.Warnln("Load GeoIP rule: %s", country)
		}
		return nil, err
	}
	if not {
		matcher = router.NewNotIpMatcherGroup(matcher)
	}
	return matcher, nil
}

func ClearGeoSiteCache() {
	defaultMatcherCache.siteLists.Reset()
	defaultMatcherCache.sites.Reset()
	geoSiteRevision.Add(1)
}

func ClearGeoIPCache() {
	defaultMatcherCache.ips.Reset()
	geoIPRevision.Add(1)
}
