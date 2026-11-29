package geodata

import (
	"context"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/metacubex/mihomo/common/ruleauthority"
	"github.com/metacubex/mihomo/component/geodata/router"
	mihomoHttp "github.com/metacubex/mihomo/component/http"
	"github.com/metacubex/mihomo/component/mmdb"
	"github.com/metacubex/mihomo/component/profile/cachefile"
	"github.com/metacubex/mihomo/component/resource"
	C "github.com/metacubex/mihomo/constant"
	"github.com/oschwald/maxminddb-golang"
)

// Settings belong to one parsed configuration. Candidate parsing never installs
// these values in the running geodata environment.
type Settings struct {
	Mode                                             bool
	Loader, Matcher                                  string
	GeoIPURL, GeoSiteURL, MMDBURL, ASNURL, UserAgent string
}

type candidateAsset struct {
	path       string
	data       []byte
	downloaded bool
	target     resource.PublicationTarget
}

// Context owns candidate data and matcher caches. Publication enables the same
// updater invalidation used by ordinary rules, rather than freezing matchers at
// construction time. Rejected/unpublished contexts never follow live updates.
type Context struct {
	preparation               context.Context
	prepareHTTP               func(context.Context) (context.Context, error)
	settings                  Settings
	home                      string
	mu                        sync.Mutex
	published                 bool
	prepared                  bool
	usedIP, usedSite, usedASN bool
	cache                     *matcherCache
	ipRevision, siteRevision  uint64
	assets                    map[string]*candidateAsset
}

func NewContext(settings Settings) *Context {
	return NewCandidateContext(context.Background(), settings, nil)
}

func NewCandidateContext(ctx context.Context, settings Settings, prepareHTTP func(context.Context) (context.Context, error)) *Context {
	if settings.Loader == "memc" {
		settings.Loader = "memconservative"
	}
	if settings.Matcher == "mph" || settings.Matcher == "hybrid" {
		settings.Matcher = "mph"
	} else {
		settings.Matcher = "succinct"
	}
	return &Context{preparation: ctx, prepareHTTP: prepareHTTP, settings: settings, home: C.Path.HomeDir(), cache: newMatcherCache(),
		ipRevision: geoIPRevision.Load(), siteRevision: geoSiteRevision.Load(), assets: make(map[string]*candidateAsset)}
}

func (c *Context) GeodataMode() bool {
	if c == nil {
		return GeodataMode()
	}
	return c.settings.Mode
}

// Locked by c.mu. Only a published context can observe updater invalidation.
func (c *Context) refresh() {
	ip, site := geoIPRevision.Load(), geoSiteRevision.Load()
	if c.published && (ip != c.ipRevision || site != c.siteRevision) {
		c.cache = newMatcherCache()
		if ip != c.ipRevision {
			delete(c.assets, "ip")
		}
		if site != c.siteRevision {
			delete(c.assets, "site")
		}
		c.ipRevision, c.siteRevision = ip, site
	}
}

func (c *Context) LoadGeoIPMatcher(country string) (router.IPMatcher, error) {
	if c == nil {
		return LoadGeoIPMatcher(country)
	}
	c.mu.Lock()
	c.refresh()
	cache := c.cache
	c.mu.Unlock()
	return loadGeoIPMatcher(country, cache, func(country string) ([]*router.CIDR, error) {
		loader, err := GetGeoDataLoader(c.settings.Loader)
		if err != nil {
			return nil, err
		}
		data, err := c.asset("ip")
		if err != nil {
			return nil, err
		}
		return loader.LoadIPByBytes(data, country)
	})
}

func (c *Context) LoadGeoSiteMatcher(country string) (router.DomainMatcher, error) {
	if c == nil {
		return LoadGeoSiteMatcher(country)
	}
	c.mu.Lock()
	c.refresh()
	cache := c.cache
	c.mu.Unlock()
	return loadGeoSiteMatcher(country, cache, c.settings.Matcher, func(list string) ([]*router.Domain, error) {
		loader, err := GetGeoDataLoader(c.settings.Loader)
		if err != nil {
			return nil, err
		}
		data, err := c.asset("site")
		if err != nil {
			return nil, err
		}
		return loader.LoadSiteByBytes(data, list)
	})
}

func (c *Context) InitGeoIP() error {
	if c == nil {
		return InitGeoIP()
	}
	c.mu.Lock()
	c.usedIP = true
	published := c.published
	c.mu.Unlock()
	if published {
		// Provider refresh may introduce a Geo rule after publication. Its
		// resource initialization is now real runtime work, and must still
		// enable/download the installed database through the normal path.
		if err := InitGeoIP(); err != nil {
			return err
		}
	}
	if c.settings.Mode {
		_, err := c.LoadGeoIPMatcher("CN")
		return err
	}
	_, err := c.asset("mmdb")
	return err
}

func (c *Context) InitGeoSite() error {
	if c == nil {
		return InitGeoSite()
	}
	c.mu.Lock()
	c.usedSite = true
	published := c.published
	c.mu.Unlock()
	if published {
		if err := InitGeoSite(); err != nil {
			return err
		}
	}
	_, err := c.LoadGeoSiteMatcher("CN")
	return err
}

func (c *Context) InitASN() error {
	if c == nil {
		return InitASN()
	}
	c.mu.Lock()
	c.usedASN = true
	published := c.published
	c.mu.Unlock()
	if published {
		if err := InitASN(); err != nil {
			return err
		}
	}
	_, err := c.asset("asn")
	return err
}

// asset validates the actual file bytes, independently of running matcher or
// init caches. A missing/invalid file is downloaded and checked in memory; Parse
// cannot delete, repair, or replace the installed resource.
func (c *Context) asset(kind string) ([]byte, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.refresh()
	if asset := c.assets[kind]; asset != nil {
		return asset.data, nil
	}
	if c.prepared && !c.published {
		return nil, fmt.Errorf("candidate geodata plan is already prepared: %s", kind)
	}
	path, url := c.assetLocation(kind)
	// An invalid loader is a candidate configuration error, not an indication
	// that the installed data should be repaired or downloaded.
	if kind == "ip" || kind == "site" {
		if _, err := GetGeoDataLoader(c.settings.Loader); err != nil {
			return nil, err
		}
	}
	target, data, err := resource.ReadPublicationTargetWithParents(path)
	if err != nil {
		return nil, fmt.Errorf("capture candidate geodata %s: %w", kind, err)
	}
	if !target.Exists() {
		err = os.ErrNotExist
	}
	downloaded := false
	if err == nil {
		err = c.verifyAsset(kind, data)
	}
	if err != nil {
		if c.published {
			return nil, fmt.Errorf("load published geodata %s: %w", kind, err)
		}
		if c.prepareHTTP != nil {
			preparation, err := c.prepareHTTP(c.preparation)
			if err != nil {
				return nil, err
			}
			c.preparation, c.prepareHTTP = preparation, nil
		}
		ctx, cancel := context.WithTimeout(c.preparation, 90*time.Second)
		defer cancel()
		// Explicit candidate headers avoid installing a draft HTTP User-Agent.
		response, requestErr := mihomoHttp.HttpRequest(ctx, url, "GET", map[string][]string{"User-Agent": {c.settings.UserAgent}}, nil)
		if requestErr != nil {
			return nil, fmt.Errorf("download candidate geodata %s: %w", kind, requestErr)
		}
		defer response.Body.Close()
		if response.StatusCode < 200 || response.StatusCode >= 300 {
			return nil, fmt.Errorf("download candidate geodata %s: HTTP %d", kind, response.StatusCode)
		}
		data, err = io.ReadAll(response.Body)
		if err != nil {
			return nil, err
		}
		if err := c.verifyAsset(kind, data); err != nil {
			return nil, fmt.Errorf("invalid downloaded candidate geodata %s: %w", kind, err)
		}
		downloaded = true
	}
	c.assets[kind] = &candidateAsset{path: path, data: data, downloaded: downloaded, target: target}
	return data, nil
}

func (c *Context) verifyAsset(kind string, data []byte) error {
	switch kind {
	case "ip":
		return verifyGeoIPBytes(data, c.settings.Loader)
	case "site":
		return verifyGeoSiteBytes(data, c.settings.Loader, c.settings.Matcher)
	case "mmdb", "asn":
		return mmdb.VerifyBytes(data)
	default:
		return fmt.Errorf("unknown geodata asset: %s", kind)
	}
}

func (c *Context) assetLocation(kind string) (string, string) {
	var names []string
	var fallback, url string
	switch kind {
	case "ip":
		names, fallback, url = []string{"GeoIP.dat"}, "GeoIP.dat", c.settings.GeoIPURL
	case "site":
		names, fallback, url = []string{"GeoSite.dat"}, "GeoSite.dat", c.settings.GeoSiteURL
	case "mmdb":
		names, fallback, url = []string{"Country.mmdb", "geoip.db", "geoip.metadb"}, "geoip.metadb", c.settings.MMDBURL
	case "asn":
		names, fallback, url = []string{"ASN.mmdb"}, "ASN.mmdb", c.settings.ASNURL
	}
	entries, _ := os.ReadDir(c.home)
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		for _, name := range names {
			if strings.EqualFold(entry.Name(), name) {
				return filepath.Join(c.home, entry.Name()), url
			}
		}
	}
	return filepath.Join(c.home, fallback), url
}

func (c *Context) LookupCode(ip net.IP) []string {
	if c == nil {
		return mmdb.IPInstance().LookupCode(ip)
	}
	c.mu.Lock()
	published := c.published
	c.mu.Unlock()
	if published {
		return mmdb.IPInstance().LookupCode(ip)
	}
	data, err := c.asset("mmdb")
	if err != nil {
		return nil
	}
	reader, err := maxminddb.FromBytes(data)
	if err != nil {
		return nil
	}
	defer reader.Close()
	switch reader.Metadata.DatabaseType {
	case "sing-geoip":
		var code string
		if reader.Lookup(ip, &code) == nil && code != "" {
			return []string{code}
		}
	case "Meta-geoip0":
		var record any
		if reader.Lookup(ip, &record) != nil {
			return nil
		}
		switch value := record.(type) {
		case string:
			return []string{value}
		case []any:
			codes := make([]string, 0, len(value))
			for _, item := range value {
				if code, ok := item.(string); ok {
					codes = append(codes, code)
				}
			}
			return codes
		}
	default:
		var country struct {
			Country struct {
				IsoCode string `maxminddb:"iso_code"`
			} `maxminddb:"country"`
		}
		if reader.Lookup(ip, &country) == nil && country.Country.IsoCode != "" {
			return []string{strings.ToLower(country.Country.IsoCode)}
		}
	}
	return nil
}

func (c *Context) LookupASN(ip net.IP) (string, string) {
	if c == nil {
		return mmdb.ASNInstance().LookupASN(ip)
	}
	c.mu.Lock()
	published := c.published
	c.mu.Unlock()
	if published {
		return mmdb.ASNInstance().LookupASN(ip)
	}
	data, err := c.asset("asn")
	if err != nil {
		return "", ""
	}
	reader, err := maxminddb.FromBytes(data)
	if err != nil {
		return "", ""
	}
	defer reader.Close()
	return (mmdb.ASNReader{Reader: reader}).LookupASN(ip)
}

// ErrGeoPublicationTargetChanged retains the public Geo error identity while
// all Geo and provider files now use the same original-read CAS transaction.
var ErrGeoPublicationTargetChanged = resource.ErrPublicationTargetChanged

type Publication struct {
	context       *Context
	files         *resource.Publication
	metadata      *cachefile.ResourceEffectsBatch
	hasMetadata   bool
	visibleChange bool
	validators    []func() error
}

func newPublication(c *Context) *Publication {
	return &Publication{context: c, files: resource.NewPublication(), metadata: cachefile.Cache().NewResourceEffectsBatch(), visibleChange: c != nil}
}

// PrepareDatabase captures the caller's current target. Downloaders must use
// PrepareDatabaseTarget with their request-start snapshot instead.
func PrepareDatabase(path string, data []byte) (*Publication, error) {
	target, _, err := resource.ReadPublicationTargetWithParents(path)
	if err != nil {
		return nil, err
	}
	return PrepareDatabaseTarget(target, data)
}

func PrepareDatabaseTarget(target resource.PublicationTarget, data []byte) (*Publication, error) {
	p := newPublication(nil)
	p.visibleChange = true
	if err := p.files.Prepare(target, data, 0o644); err != nil {
		p.Close()
		return nil, err
	}
	return p, nil
}

// PrepareDatabaseObservation joins accepted unchanged bytes and response
// metadata without rewriting/touching the file or withdrawing routing source.
func PrepareDatabaseObservation(target resource.PublicationTarget) (*Publication, error) {
	p := newPublication(nil)
	if err := p.files.Observe(target); err != nil {
		p.Close()
		return nil, err
	}
	return p, nil
}

func (p *Publication) PrepareHTTPReceipt(receipt *resource.HTTPReceipt) error {
	if err := resource.StageHTTPReceipt(p.metadata, receipt); err != nil {
		return err
	}
	p.hasMetadata = p.hasMetadata || receipt.HasEffects()
	return nil
}

type providerEffects interface {
	PrepareEffects(*resource.Publication, *cachefile.ResourceEffectsBatch) (func() error, bool, error)
}

func (p *Publication) PrepareProviderEffects(provider any) error {
	if effects, ok := provider.(providerEffects); ok {
		validate, hasMetadata, err := effects.PrepareEffects(p.files, p.metadata)
		if err != nil {
			return err
		}
		p.validators = append(p.validators, validate)
		p.hasMetadata = p.hasMetadata || hasMetadata
	}
	return nil
}

func (c *Context) PreparePublish() (*Publication, error) {
	p := newPublication(c)
	if c == nil {
		return p, nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.published {
		p.context = nil
		p.visibleChange = false
		return p, nil
	}
	// After this snapshot no new private download may acquire c.mu and hold it
	// across HTTP while the composite's non-failing finalization needs it.
	c.prepared = true
	keys := make([]string, 0, len(c.assets))
	for kind := range c.assets {
		keys = append(keys, kind)
	}
	sort.Strings(keys)
	for _, kind := range keys {
		asset := c.assets[kind]
		var err error
		if asset.downloaded {
			err = p.files.Prepare(asset.target, asset.data, 0o644)
		} else {
			// A read-only candidate must follow a completed live updater, not
			// overwrite it or relabel Parse-era matcher bytes as the new version.
			// Re-read and verify the actual installed asset using this candidate's
			// parser, then CAS that exact read at Commit. Downloaded replacements
			// above retain their original request-start target without rebasing.
			var target resource.PublicationTarget
			var data []byte
			target, data, err = resource.ReadPublicationTargetWithParents(asset.path)
			if err == nil && !target.Exists() {
				err = os.ErrNotExist
			}
			if err == nil {
				err = c.verifyAsset(kind, data)
			}
			if err == nil {
				err = p.files.Observe(target)
			}
		}
		if err != nil {
			p.Close()
			return nil, fmt.Errorf("geodata target must be a regular file with its original version: %w", err)
		}
	}
	return p, nil
}

func (p *Publication) Close() error  { return p.files.Close() }
func (p *Publication) Commit() error { return p.CommitWithInvalidation(nil) }

func (p *Publication) CommitWithInvalidation(invalidate func()) error {
	ruleauthority.ControlWriter.Lock()
	defer ruleauthority.ControlWriter.Unlock()
	return p.CommitWithHooksLocked(resource.PublicationHooks{Finalize: invalidate})
}

// CommitWithHooksLocked requires ControlWriter. All fallible effects finish
// before the Geo context and actual engine owners/tables are admitted.
func (p *Publication) CommitWithHooksLocked(hooks resource.PublicationHooks) error {
	return p.files.CommitWithHooksLocked(resource.PublicationHooks{
		Validate: func() error {
			for _, validate := range p.validators {
				if err := validate(); err != nil {
					return err
				}
			}
			if p.hasMetadata {
				if err := p.metadata.Validate(); err != nil {
					return err
				}
			}
			if hooks.Validate != nil {
				return hooks.Validate()
			}
			return nil
		},
		BeforeVisible: func() (func(), error) {
			if hooks.BeforeVisible != nil {
				return hooks.BeforeVisible()
			}
			if p.visibleChange {
				return ruleauthority.Begin(ruleauthority.Configuration), nil
			}
			return nil, nil
		},
		ApplyEffects: func() error {
			if hooks.ApplyEffects != nil {
				if err := hooks.ApplyEffects(); err != nil {
					return err
				}
			}
			if p.hasMetadata {
				_, err := p.metadata.Apply()
				return err
			}
			return nil
		},
		Finalize: func() {
			p.finalizeContext()
			if hooks.Finalize != nil {
				hooks.Finalize()
			}
		},
	})
}

func (p *Publication) finalizeContext() {
	c := p.context
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.published {
		return
	}
	if c.assets["mmdb"] != nil && c.assets["mmdb"].downloaded {
		mmdb.ReloadIP()
	}
	if c.assets["asn"] != nil && c.assets["asn"].downloaded {
		mmdb.ReloadASN()
	}
	if c.usedIP {
		geoIpEnable.Store(true)
	}
	if c.usedSite {
		geoSiteEnable.Store(true)
	}
	if c.usedASN {
		asnEnable.Store(true)
	}
	if c.assets["ip"] != nil && c.assets["ip"].downloaded {
		ClearGeoIPCache()
	}
	if c.assets["site"] != nil && c.assets["site"].downloaded {
		ClearGeoSiteCache()
	}
	c.preparation, c.prepareHTTP = nil, nil
	c.published = true
	c.cache = newMatcherCache()
	c.assets = make(map[string]*candidateAsset)
	c.ipRevision, c.siteRevision = geoIPRevision.Load(), geoSiteRevision.Load()
}

func (c *Context) Publish() error {
	p, err := c.PreparePublish()
	if err != nil {
		return err
	}
	defer p.Close()
	return p.Commit()
}
