package geodata

import "github.com/metacubex/mihomo/component/geodata/router"

func verifyGeoIPBytes(data []byte, loaderName string) error {
	loader, err := GetGeoDataLoader(loaderName)
	if err != nil {
		return err
	}
	cidrs, err := loader.LoadIPByBytes(data, "CN")
	if err != nil {
		return err
	}
	_, err = router.NewGeoIPMatcher(cidrs)
	return err
}

func VerifyGeoIPBytes(data []byte) error {
	return verifyGeoIPBytes(data, "standard")
}

func verifyGeoSiteBytes(data []byte, loaderName, matcherName string) error {
	loader, err := GetGeoDataLoader(loaderName)
	if err != nil {
		return err
	}
	domains, err := loader.LoadSiteByBytes(data, "CN")
	if err != nil {
		return err
	}
	if matcherName == "mph" || matcherName == "hybrid" {
		_, err = router.NewMphMatcherGroup(domains)
	} else {
		_, err = router.NewSuccinctMatcherGroup(domains)
	}
	return err
}

func VerifyGeoSiteBytes(data []byte, matcherName string) error {
	return verifyGeoSiteBytes(data, "standard", matcherName)
}
