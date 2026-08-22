package updater

import (
	"context"
	"errors"
	"fmt"
	"os"
	"runtime"
	"time"

	"github.com/metacubex/mihomo/common/atomic"
	"github.com/metacubex/mihomo/common/utils"
	"github.com/metacubex/mihomo/component/geodata"
	_ "github.com/metacubex/mihomo/component/geodata/standard"
	"github.com/metacubex/mihomo/component/mmdb"
	"github.com/metacubex/mihomo/component/resource"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/log"

	"golang.org/x/sync/errgroup"
)

var (
	autoUpdate     bool
	updateInterval int

	updatingGeo atomic.Bool
)

func GeoAutoUpdate() bool {
	return autoUpdate
}

func GeoUpdateInterval() int {
	return updateInterval
}

func SetGeoAutoUpdate(newAutoUpdate bool) {
	autoUpdate = newAutoUpdate
}

func SetGeoUpdateInterval(newGeoUpdateInterval int) {
	updateInterval = newGeoUpdateInterval
}

// A verified unchanged body/conditional response may still carry accepted
// metadata. Its original file version stays observed; no file touch or route
// source publication is implied by committing those control-plane effects.
func commitUnchangedGeoReceipt(target resource.PublicationTarget, receipt *resource.HTTPReceipt) error {
	publication, err := geodata.PrepareDatabaseObservation(target)
	if err != nil {
		return err
	}
	defer publication.Close()
	if err := publication.PrepareHTTPReceipt(receipt); err != nil {
		return err
	}
	return publication.Commit()
}

func UpdateMMDB() (err error) {
	vehicle := resource.NewHTTPVehicle(geodata.MmdbUrl(), C.Path.MMDB(), "", nil, defaultHttpTimeout, 0)
	target, original, err := resource.ReadPublicationTargetWithParents(vehicle.Path())
	if err != nil {
		return fmt.Errorf("can't capture MMDB database file: %w", err)
	}
	var oldHash utils.HashType
	if target.Exists() {
		oldHash = utils.MakeHash(original)
	}
	data, hash, receipt, err := vehicle.ReadWithReceipt(context.Background(), oldHash, "")
	if err != nil {
		return fmt.Errorf("can't download MMDB database file: %w", err)
	}
	if oldHash.Equal(hash) { // same hash, ignored
		if err := mmdb.VerifyBytes(original); err != nil {
			return fmt.Errorf("invalid unchanged MMDB database file: %w", err)
		}
		return commitUnchangedGeoReceipt(target, receipt)
	}
	if len(data) == 0 {
		return fmt.Errorf("can't download MMDB database file: no data")
	}

	if err := mmdb.VerifyBytes(data); err != nil {
		return fmt.Errorf("invalid MMDB database file: %s", err)
	}

	publication, err := geodata.PrepareDatabaseTarget(target, data)
	if err != nil {
		return fmt.Errorf("can't prepare MMDB database file: %w", err)
	}
	defer publication.Close()
	if err := publication.PrepareHTTPReceipt(receipt); err != nil {
		return err
	}
	// Atomic replacement keeps existing mmap readers valid during publication.
	// Reload directs new lookups to the replacement without closing connections.
	if err = publication.CommitWithInvalidation(mmdb.ReloadIP); err != nil {
		return fmt.Errorf("can't save MMDB database file: %w", err)
	}
	return nil
}

func UpdateASN() (err error) {
	vehicle := resource.NewHTTPVehicle(geodata.ASNUrl(), C.Path.ASN(), "", nil, defaultHttpTimeout, 0)
	target, original, err := resource.ReadPublicationTargetWithParents(vehicle.Path())
	if err != nil {
		return fmt.Errorf("can't capture ASN database file: %w", err)
	}
	var oldHash utils.HashType
	if target.Exists() {
		oldHash = utils.MakeHash(original)
	}
	data, hash, receipt, err := vehicle.ReadWithReceipt(context.Background(), oldHash, "")
	if err != nil {
		return fmt.Errorf("can't download ASN database file: %w", err)
	}
	if oldHash.Equal(hash) { // same hash, ignored
		if err := mmdb.VerifyBytes(original); err != nil {
			return fmt.Errorf("invalid unchanged ASN database file: %w", err)
		}
		return commitUnchangedGeoReceipt(target, receipt)
	}
	if len(data) == 0 {
		return fmt.Errorf("can't download ASN database file: no data")
	}

	if err := mmdb.VerifyBytes(data); err != nil {
		return fmt.Errorf("invalid ASN database file: %s", err)
	}

	publication, err := geodata.PrepareDatabaseTarget(target, data)
	if err != nil {
		return fmt.Errorf("can't prepare ASN database file: %w", err)
	}
	defer publication.Close()
	if err := publication.PrepareHTTPReceipt(receipt); err != nil {
		return err
	}
	if err = publication.CommitWithInvalidation(mmdb.ReloadASN); err != nil {
		return fmt.Errorf("can't save ASN database file: %w", err)
	}
	return nil
}

func UpdateGeoIp() (err error) {
	vehicle := resource.NewHTTPVehicle(geodata.GeoIpUrl(), C.Path.GeoIP(), "", nil, defaultHttpTimeout, 0)
	target, original, err := resource.ReadPublicationTargetWithParents(vehicle.Path())
	if err != nil {
		return fmt.Errorf("can't capture GeoIP database file: %w", err)
	}
	var oldHash utils.HashType
	if target.Exists() {
		oldHash = utils.MakeHash(original)
	}
	data, hash, receipt, err := vehicle.ReadWithReceipt(context.Background(), oldHash, "")
	if err != nil {
		return fmt.Errorf("can't download GeoIP database file: %w", err)
	}
	if oldHash.Equal(hash) { // same hash, ignored
		if err := geodata.VerifyGeoIPBytes(original); err != nil {
			return fmt.Errorf("invalid unchanged GeoIP database file: %w", err)
		}
		return commitUnchangedGeoReceipt(target, receipt)
	}
	if len(data) == 0 {
		return fmt.Errorf("can't download GeoIP database file: no data")
	}

	if err = geodata.VerifyGeoIPBytes(data); err != nil {
		return fmt.Errorf("invalid GeoIP database file: %s", err)
	}

	publication, err := geodata.PrepareDatabaseTarget(target, data)
	if err != nil {
		return fmt.Errorf("can't prepare GeoIP database file: %w", err)
	}
	defer publication.Close()
	if err := publication.PrepareHTTPReceipt(receipt); err != nil {
		return err
	}
	if err = publication.CommitWithInvalidation(geodata.ClearGeoIPCache); err != nil {
		return fmt.Errorf("can't save GeoIP database file: %w", err)
	}
	return nil
}

func UpdateGeoSite() (err error) {
	vehicle := resource.NewHTTPVehicle(geodata.GeoSiteUrl(), C.Path.GeoSite(), "", nil, defaultHttpTimeout, 0)
	target, original, err := resource.ReadPublicationTargetWithParents(vehicle.Path())
	if err != nil {
		return fmt.Errorf("can't capture GeoSite database file: %w", err)
	}
	var oldHash utils.HashType
	if target.Exists() {
		oldHash = utils.MakeHash(original)
	}
	data, hash, receipt, err := vehicle.ReadWithReceipt(context.Background(), oldHash, "")
	if err != nil {
		return fmt.Errorf("can't download GeoSite database file: %w", err)
	}
	if oldHash.Equal(hash) { // same hash, ignored
		if err := geodata.VerifyGeoSiteBytes(original, geodata.SiteMatcherName()); err != nil {
			return fmt.Errorf("invalid unchanged GeoSite database file: %w", err)
		}
		return commitUnchangedGeoReceipt(target, receipt)
	}
	if len(data) == 0 {
		return fmt.Errorf("can't download GeoSite database file: no data")
	}

	if err = geodata.VerifyGeoSiteBytes(data, geodata.SiteMatcherName()); err != nil {
		return fmt.Errorf("invalid GeoSite database file: %s", err)
	}

	publication, err := geodata.PrepareDatabaseTarget(target, data)
	if err != nil {
		return fmt.Errorf("can't prepare GeoSite database file: %w", err)
	}
	defer publication.Close()
	if err := publication.PrepareHTTPReceipt(receipt); err != nil {
		return err
	}
	if err = publication.CommitWithInvalidation(geodata.ClearGeoSiteCache); err != nil {
		return fmt.Errorf("can't save GeoSite database file: %w", err)
	}
	return nil
}

func updateGeoDatabases() error {
	defer runtime.GC()

	b := errgroup.Group{}

	if geodata.GeoIpEnable() {
		if geodata.GeodataMode() {
			b.Go(UpdateGeoIp)
		} else {
			b.Go(UpdateMMDB)
		}
	}

	if geodata.ASNEnable() {
		b.Go(UpdateASN)
	}

	if geodata.GeoSiteEnable() {
		b.Go(UpdateGeoSite)
	}

	return b.Wait()
}

var ErrGetDatabaseUpdateSkip = errors.New("GEO database is updating, skip")

func UpdateGeoDatabases() error {
	log.Infoln("[GEO] Start updating GEO database")

	if updatingGeo.Load() {
		return ErrGetDatabaseUpdateSkip
	}

	updatingGeo.Store(true)
	defer updatingGeo.Store(false)

	log.Infoln("[GEO] Updating GEO database")

	if err := updateGeoDatabases(); err != nil {
		log.Errorln("[GEO] update GEO database error: %s", err.Error())
		return err
	}

	return nil
}

func getUpdateTime() (time time.Time, err error) {
	filesToCheck := []string{
		C.Path.GeoIP(),
		C.Path.MMDB(),
		C.Path.ASN(),
		C.Path.GeoSite(),
	}

	for _, file := range filesToCheck {
		var fileInfo os.FileInfo
		fileInfo, err = os.Stat(file)
		if err == nil {
			return fileInfo.ModTime(), nil
		}
	}

	return
}

func RegisterGeoUpdater() {
	if updateInterval <= 0 {
		log.Errorln("[GEO] Invalid update interval: %d", updateInterval)
		return
	}

	go func() {
		ticker := time.NewTicker(time.Duration(updateInterval) * time.Hour)
		defer ticker.Stop()

		lastUpdate, err := getUpdateTime()
		if err != nil {
			log.Errorln("[GEO] Get GEO database update time error: %s", err.Error())
			return
		}

		log.Infoln("[GEO] last update time %s", lastUpdate)
		if lastUpdate.Add(time.Duration(updateInterval) * time.Hour).Before(time.Now()) {
			log.Infoln("[GEO] Database has not been updated for %v, update now", time.Duration(updateInterval)*time.Hour)
			if err := UpdateGeoDatabases(); err != nil {
				log.Errorln("[GEO] Failed to update GEO database: %s", err.Error())
				return
			}
		}

		for range ticker.C {
			log.Infoln("[GEO] updating database every %d hours", updateInterval)
			if err := UpdateGeoDatabases(); err != nil {
				log.Errorln("[GEO] Failed to update GEO database: %s", err.Error())
			}
		}
	}()
}
