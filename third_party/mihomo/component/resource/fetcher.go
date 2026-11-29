package resource

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"sync"
	"time"

	"github.com/metacubex/mihomo/common/ruleauthority"
	"github.com/metacubex/mihomo/common/utils"
	"github.com/metacubex/mihomo/component/profile/cachefile"
	"github.com/metacubex/mihomo/component/slowdown"
	P "github.com/metacubex/mihomo/constant/provider"
	"github.com/metacubex/mihomo/log"

	"github.com/metacubex/fswatch"
	"github.com/samber/lo"
)

type Parser[V any] func([]byte) (V, error)
type BundleFile func() (fs.File, error)

type effectsReadStamp struct {
	generation, activation uint64
	hash                   utils.HashType
}

type Fetcher[V any] struct {
	ctx          context.Context
	ctxCancel    context.CancelFunc
	lifecycleMu  sync.Mutex
	closed       bool
	started      bool
	closeOnce    sync.Once
	closeErr     error
	inFlight     sync.WaitGroup
	resourceType string
	name         string
	vehicle      P.Vehicle
	bundleFile   BundleFile
	updatedAt    time.Time
	hash         utils.HashType
	parser       Parser[V]
	interval     time.Duration
	onUpdate     func(V)
	watcher      *fswatch.Watcher
	loadBufMutex sync.Mutex
	backoff      slowdown.Backoff
	effects      *CandidateEffectsContext
	initialized  bool
	initializing chan struct{}
	contents     V
}

func (f *Fetcher[V]) Name() string {
	return f.name
}

func (f *Fetcher[V]) Vehicle() P.Vehicle {
	return f.vehicle
}

func (f *Fetcher[V]) VehicleType() P.VehicleType {
	return f.vehicle.Type()
}

func (f *Fetcher[V]) UpdatedAt() time.Time {
	f.loadBufMutex.Lock()
	defer f.loadBufMutex.Unlock()
	return f.updatedAt
}

func (f *Fetcher[V]) Initialized() bool {
	f.loadBufMutex.Lock()
	defer f.loadBufMutex.Unlock()
	return f.initialized
}

func (f *Fetcher[V]) Initial() (V, error) {
	return f.InitialContext(f.ctx)
}

func (f *Fetcher[V]) InitialContext(ctx context.Context) (value V, initialErr error) {
	if !f.admitOperation() {
		return lo.Empty[V](), context.Canceled
	}
	defer f.inFlight.Done()
	ctx, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(f.ctx, cancel)
	defer func() { stop(); cancel() }()
	if err := ctx.Err(); err != nil {
		return lo.Empty[V](), err
	}
	for {
		f.loadBufMutex.Lock()
		if f.initialized {
			value := f.contents
			f.loadBufMutex.Unlock()
			return value, nil
		}
		other := f.initializing
		if other == nil {
			f.initializing = make(chan struct{})
			f.loadBufMutex.Unlock()
			break
		}
		f.loadBufMutex.Unlock()
		select {
		case <-other:
		case <-ctx.Done():
			return lo.Empty[V](), ctx.Err()
		}
	}
	defer func() {
		f.loadBufMutex.Lock()
		f.initialized = initialErr == nil
		close(f.initializing)
		f.initializing = nil
		f.loadBufMutex.Unlock()
	}()

	var initialTarget *PublicationTarget
	var initialData []byte
	if f.effects != nil {
		target, data, err := f.readEffectsTarget()
		if err != nil {
			return lo.Empty[V](), err
		}
		initialTarget, initialData = &target, data
	}
	var modTime time.Time
	var cachePresent bool
	if initialTarget != nil {
		cachePresent, modTime = initialTarget.Exists(), initialTarget.ModTime()
	} else if stat, err := os.Stat(f.vehicle.Path()); err == nil {
		initialData, err = os.ReadFile(f.vehicle.Path())
		cachePresent, modTime = err == nil, stat.ModTime()
	}
	if cachePresent {
		buf := initialData
		contents, _, err := f.loadBufEffects(buf, utils.MakeHash(buf), false, initialTarget, nil)
		f.loadBufMutex.Lock()
		f.updatedAt = modTime // reset updatedAt to the original file's modTime
		f.loadBufMutex.Unlock()

		if err == nil {
			err = f.startPullLoop(time.Since(modTime) > f.interval)
			if err != nil {
				return lo.Empty[V](), err
			}
			return contents, nil
		}
	}

	// parse local file error, fallback to bundle file
	if f.bundleFile != nil {
		// bundle file exists, use it first
		if file, fErr := f.bundleFile(); fErr == nil {
			defer file.Close()
			buf, err := io.ReadAll(file)
			var modTime time.Time
			if stat, sErr := file.Stat(); sErr == nil {
				modTime = stat.ModTime()
			}
			contents, _, err := f.loadBufEffects(buf, utils.MakeHash(buf), true, initialTarget, nil)
			f.loadBufMutex.Lock()
			f.updatedAt = modTime // reset updatedAt to file's modTime
			f.loadBufMutex.Unlock()

			if err == nil {
				log.Infoln("[Provider] %s extract successful from bundle file", f.Name())
				err = f.startPullLoop(time.Since(modTime) > f.interval)
				if err != nil {
					return lo.Empty[V](), err
				}
				return contents, nil
			}
			log.Warnln("[Provider] %s read bundle file error: %s", f.Name(), err.Error())
		} else {
			log.Warnln("[Provider] %s read bundle file error: %s", f.Name(), fErr.Error())
		}
	}

	// parse local file error, fallback to remote
	contents, _, updateErr := f.updateTarget(ctx, initialTarget)

	// start the pull loop even if f.Update() failed
	err := f.startPullLoop(false)
	if err != nil {
		return lo.Empty[V](), err
	}

	if updateErr != nil {
		return lo.Empty[V](), updateErr
	}

	return contents, nil
}

func (f *Fetcher[V]) Update() (V, bool, error) {
	if !f.admitOperation() {
		return lo.Empty[V](), false, context.Canceled
	}
	defer f.inFlight.Done()

	return f.update()
}

func (f *Fetcher[V]) update() (V, bool, error) {
	return f.updateTarget(f.ctx, nil)
}

func (f *Fetcher[V]) updateTarget(ctx context.Context, target *PublicationTarget) (V, bool, error) {
	f.loadBufMutex.Lock()
	oldHash := f.hash
	var generation, activation uint64
	if f.effects != nil {
		generation, activation = f.effects.generation.Load(), f.effects.owner.Activation()
	}
	f.loadBufMutex.Unlock()
	var targetData []byte
	if f.effects != nil && target == nil {
		captured, data, err := f.readEffectsTarget()
		if err != nil {
			return lo.Empty[V](), false, err
		}
		target = &captured
		targetData = data
	}
	var buf []byte
	var hash utils.HashType
	var receipt *HTTPReceipt
	var err error
	if _, ok := f.vehicle.(*FileVehicle); ok && f.effects != nil && targetData != nil {
		buf, hash = targetData, utils.MakeHash(targetData)
	} else if http, ok := f.vehicle.(*HTTPVehicle); ok && f.effects != nil {
		var reserved int64
		defer func() { providerDownloads.Release(reserved) }()
		buf, hash, receipt, err = http.readWithReceipt(ctx, oldHash, f.effects.subscriptionName, &reserved)
	} else {
		buf, hash, err = f.vehicle.Read(ctx, oldHash)
	}
	if err != nil {
		f.loadBufMutex.Lock()
		f.backoff.AddAttempt() // add a failed attempt to backoff
		f.loadBufMutex.Unlock()
		return lo.Empty[V](), false, err
	}
	if f.effects != nil && !f.effects.owner.ActivationMatches(activation) {
		return lo.Empty[V](), false, ErrCandidateEffectsChanged
	}
	if f.effects != nil {
		return f.acceptEffects(buf, hash, f.vehicle.Type() != P.File, target, receipt, &effectsReadStamp{generation: generation, activation: activation, hash: oldHash})
	}
	return f.loadBufEffects(buf, hash, f.vehicle.Type() != P.File, target, receipt)
}

func (f *Fetcher[V]) SideUpdate(buf []byte) (V, bool, error) {
	if !f.admitOperation() {
		return lo.Empty[V](), false, context.Canceled
	}
	defer f.inFlight.Done()

	return f.loadBuf(buf, utils.MakeHash(buf), true)
}

func (f *Fetcher[V]) loadBuf(buf []byte, hash utils.HashType, updateFile bool) (V, bool, error) {
	var target *PublicationTarget
	if f.effects != nil {
		value, _, err := f.readEffectsTarget()
		if err != nil {
			return lo.Empty[V](), false, err
		}
		target = &value
	}
	return f.loadBufEffects(buf, hash, updateFile, target, nil)
}

func (f *Fetcher[V]) loadBufEffects(buf []byte, hash utils.HashType, updateFile bool, target *PublicationTarget, receipt *HTTPReceipt) (V, bool, error) {
	if f.effects != nil {
		return f.acceptEffects(buf, hash, updateFile, target, receipt, nil)
	}
	f.loadBufMutex.Lock()
	defer f.loadBufMutex.Unlock()

	now := time.Now()
	if f.hash.Equal(hash) {
		if updateFile {
			_ = os.Chtimes(f.vehicle.Path(), now, now)
		}
		f.updatedAt = now
		f.backoff.Reset() // no error, reset backoff
		return lo.Empty[V](), true, nil
	}

	if buf == nil { // f.hash has been changed between f.vehicle.Read but should not happen (cause by concurrent)
		return lo.Empty[V](), true, nil
	}

	contents, err := f.parser(buf)
	if err != nil {
		f.backoff.AddAttempt() // add a failed attempt to backoff
		return lo.Empty[V](), false, err
	}
	f.backoff.Reset() // no error, reset backoff

	if updateFile {
		if err = f.vehicle.Write(buf); err != nil {
			return lo.Empty[V](), false, err
		}
	}
	f.updatedAt = now
	f.hash = hash
	f.contents = contents

	if f.onUpdate != nil {
		f.onUpdate(contents)
	}

	return contents, false, nil
}

func (f *Fetcher[V]) Close() error {
	f.closeOnce.Do(func() {
		ruleauthority.ControlWriter.Lock()
		f.lifecycleMu.Lock()
		f.closed = true
		watcher := f.watcher
		f.lifecycleMu.Unlock()
		ruleauthority.ControlWriter.Unlock()

		f.ctxCancel()
		if watcher != nil {
			f.closeErr = watcher.Close()
		}
		f.inFlight.Wait()
		f.loadBufMutex.Lock()
		if f.effects != nil {
			f.effects.data, f.effects.receipts = nil, nil
		}
		f.loadBufMutex.Unlock()
	})
	return f.closeErr
}

func (f *Fetcher[V]) pullLoop(forceUpdate bool) {
	initialInterval := f.interval - time.Since(f.UpdatedAt())
	if initialInterval > f.interval {
		initialInterval = f.interval
	}

	if forceUpdate {
		log.Warnln("[Provider] %s not updated for a long time, force refresh", f.Name())
		f.updateWithLog()
	}
	if attempt := f.backoffAttempt(); attempt > 0 { // f.Update() was failed, decrease the interval from backoff to achieve fast retry
		if duration := f.backoff.ForAttempt(attempt); duration < initialInterval {
			initialInterval = duration
		}
	}

	timer := time.NewTimer(initialInterval)
	defer timer.Stop()
	for {
		select {
		case <-timer.C:
			f.updateWithLog()
			interval := f.interval
			if attempt := f.backoffAttempt(); attempt > 0 { // f.Update() was failed, decrease the interval from backoff to achieve fast retry
				if duration := f.backoff.ForAttempt(attempt); duration < interval {
					interval = duration
				}
			}
			timer.Reset(interval)
		case <-f.ctx.Done():
			return
		}
	}
}

func (f *Fetcher[V]) backoffAttempt() float64 {
	f.loadBufMutex.Lock()
	defer f.loadBufMutex.Unlock()
	return f.backoff.Attempt()
}

func (f *Fetcher[V]) startPullLoop(forceUpdate bool) (err error) {
	f.lifecycleMu.Lock()
	defer f.lifecycleMu.Unlock()

	if f.closed {
		return context.Canceled
	}
	if f.started {
		return nil
	}
	if f.effects != nil && !f.effects.owner.Published(f.effects.change) {
		return nil
	}

	// pull contents automatically
	if f.vehicle.Type() == P.File {
		watcher, watcherErr := fswatch.NewWatcher(fswatch.Options{
			Path:     []string{f.vehicle.Path()},
			Callback: f.updateCallback,
		})
		if watcherErr != nil {
			return watcherErr
		}
		if watcherErr = watcher.Start(); watcherErr != nil {
			_ = watcher.Close()
			return watcherErr
		}
		f.watcher = watcher
	} else if f.interval > 0 {
		// The worker admission is serialized with Close setting closed. This is
		// the same Add-before-Wait invariant used for individual operations.
		f.inFlight.Add(1)
		go func() {
			defer f.inFlight.Done()
			f.pullLoop(forceUpdate)
		}()
	}
	f.started = true
	return
}

func (f *Fetcher[V]) acceptEffects(buf []byte, hash utils.HashType, updateFile bool, target *PublicationTarget, receipt *HTTPReceipt, stamp *effectsReadStamp) (V, bool, error) {
	// Format parsing is fallible preparation and must precede the control writer.
	f.loadBufMutex.Lock()
	oldHash, generation := f.hash, f.effects.generation.Load()
	activation := f.effects.owner.Activation()
	f.loadBufMutex.Unlock()
	if stamp != nil {
		if (f.effects.owner.Published(f.effects.change) || buf == nil) && (generation != stamp.generation || !oldHash.Equal(stamp.hash)) {
			return lo.Empty[V](), false, ErrCandidateEffectsChanged
		}
		activation = stamp.activation
	}
	if generation == ^uint64(0) {
		return lo.Empty[V](), false, ErrCandidateEffectsChanged
	}
	same := oldHash.Equal(hash)
	var contents V
	var err error
	if buf != nil {
		contents, err = f.parser(buf)
		if err != nil {
			f.loadBufMutex.Lock()
			f.backoff.AddAttempt()
			f.loadBufMutex.Unlock()
			return lo.Empty[V](), false, err
		}
	}
	ruleauthority.ControlWriter.Lock()
	defer ruleauthority.ControlWriter.Unlock()
	f.loadBufMutex.Lock()
	defer f.loadBufMutex.Unlock()
	e := f.effects
	f.lifecycleMu.Lock()
	closed := f.closed
	f.lifecycleMu.Unlock()
	if closed {
		return lo.Empty[V](), false, context.Canceled
	}
	if !e.owner.ActivationMatches(activation) {
		return lo.Empty[V](), false, ErrCandidateEffectsChanged
	}
	live := e.owner.Published(e.change)
	if live || buf == nil {
		if e.generation.Load() != generation || !f.hash.Equal(oldHash) {
			return lo.Empty[V](), false, ErrCandidateEffectsChanged
		}
	} else {
		generation = e.generation.Load()
		if generation == ^uint64(0) {
			return lo.Empty[V](), false, ErrCandidateEffectsChanged
		}
		same = f.hash.Equal(hash)
	}
	retired := !live && !e.owner.ActivationMatches(e.activation)
	if target == nil {
		return lo.Empty[V](), false, errors.New("provider effects missing original resource target")
	}
	if live {
		files := NewPublication()
		defer files.Close()
		if updateFile && (!same || target.Exists()) {
			data := buf
			if same {
				_, data, err = ReadPublicationTarget(target.Path())
				if err != nil {
					return lo.Empty[V](), false, err
				}
			}
			if err = files.Prepare(*target, data, fileMode); err != nil {
				return lo.Empty[V](), false, err
			}
		} else if err = files.Observe(*target); err != nil {
			return lo.Empty[V](), false, err
		}
		batch := cachefile.Cache().NewResourceEffectsBatch()
		if err = StageHTTPReceipt(batch, receipt); err != nil {
			return lo.Empty[V](), false, err
		}
		err = files.CommitWithHooksLocked(PublicationHooks{
			Validate: func() error {
				if !e.owner.ActivationMatches(activation) || !e.owner.Published(e.change) {
					return ErrCandidateEffectsChanged
				}
				if receipt.HasEffects() {
					return batch.Validate()
				}
				return nil
			},
			BeforeVisible: func() (func(), error) {
				if !same {
					return ruleauthority.Begin(e.change), nil
				}
				return nil, nil
			},
			ApplyEffects: func() error {
				if receipt.HasEffects() {
					_, err := batch.Apply()
					return err
				}
				return nil
			},
			Finalize: func() {
				if !same && buf != nil && f.onUpdate != nil {
					f.onUpdate(contents)
				}
				if receipt != nil && e.onAccepted != nil {
					e.onAccepted(receipt)
				}
			},
		})
		if err != nil {
			return lo.Empty[V](), false, err
		}
	} else if retired {
		// An explicit refresh of a retired object may still replace its private
		// in-memory content. It cannot retain/publish file or persisted metadata
		// effects, and a request admitted before retirement was fenced above.
		if !same && buf != nil && f.onUpdate != nil {
			f.onUpdate(contents)
		}
		if receipt != nil && e.onAccepted != nil {
			e.onAccepted(receipt)
		}
	} else {
		if !e.hasTarget {
			e.target, e.hasTarget = *target, true
		}
		if !same && buf != nil {
			// Retained response headers belong to the accepted body cohort. A
			// body-only SideUpdate has no receipt and cannot publish a previous
			// HTTP body's ETag/subscription fields (or relabel them with this hash).
			e.receipts = nil
		}
		// A warm cache target is already on disk. Only keep replacement
		// bytes when the publication will actually write them.
		if (updateFile || e.write) && buf != nil && (!same || e.data == nil) {
			e.data = bytes.Clone(buf)
		}
		if updateFile {
			e.write = true
		}
		if receipt != nil {
			e.receipts = append(e.receipts, receipt)
		}
		if !same && buf != nil && f.onUpdate != nil {
			f.onUpdate(contents)
		}
		if receipt != nil && e.onAccepted != nil {
			e.onAccepted(receipt)
		}
	}
	f.updatedAt = time.Now()
	f.backoff.Reset()
	f.hash = hash
	if !same && buf != nil {
		f.contents = contents
	}
	e.generation.Store(generation + 1)
	return contents, same, nil
}

func (f *Fetcher[V]) updateCallback(path string) {
	f.updateWithLog()
}

func (f *Fetcher[V]) updateWithLog() {
	_, same, err := f.Update()
	if err != nil {
		if err == context.Canceled {
			return
		}
		log.Errorln("[Provider] %s pull error: %s", f.Name(), err.Error())
		return
	}

	if same {
		log.Debugln("[Provider] %s's content doesn't change", f.Name())
		return
	}

	log.Infoln("[Provider] %s's content update", f.Name())
	return
}

func (f *Fetcher[V]) admitOperation() bool {
	f.lifecycleMu.Lock()
	defer f.lifecycleMu.Unlock()

	if f.closed {
		return false
	}

	// Close sets closed while holding lifecycleMu before it starts waiting, so
	// no positive Add can race with Wait after this admission point.
	f.inFlight.Add(1)
	return true
}

func NewFetcher[V any](name string, interval time.Duration, vehicle P.Vehicle, bundleFile BundleFile, parser Parser[V], onUpdate func(V)) *Fetcher[V] {
	ctx, cancel := context.WithCancel(context.Background())
	minBackoff := 10 * time.Second
	if interval < minBackoff {
		minBackoff = interval
	}
	return &Fetcher[V]{
		ctx:        ctx,
		ctxCancel:  cancel,
		name:       name,
		bundleFile: bundleFile,
		vehicle:    vehicle,
		parser:     parser,
		onUpdate:   onUpdate,
		interval:   interval,
		backoff: slowdown.Backoff{
			Factor: 2,
			Jitter: false,
			Min:    minBackoff,
			Max:    interval,
		},
	}
}
