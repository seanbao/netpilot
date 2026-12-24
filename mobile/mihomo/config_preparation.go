package mihomo

import (
	"context"
	"crypto/sha256"
	"errors"
	"sync"
	"time"

	"github.com/metacubex/mihomo/config"
	"github.com/metacubex/mihomo/hub/executor"
)

const candidateLifetime = time.Minute

// The Android start owner has a finite lifetime. Limit all provider waves
// for one candidate together, rather than restarting a timeout for each URL.
// This deadline ends at preparation; it must not cancel a later LoadConfig.
const candidateWarmupLimit = 30 * time.Second

type preparedCandidate struct {
	owner   *ConfigPreparation
	key     [sha256.Size]byte
	cfg     *config.Config
	expires time.Time
	timer   *time.Timer
}

// Register before waiting for operations so teardown also cancels queued loads.
// Only fully warmed, uniquely owned configurations enter the single ready slot.
var preparations = struct {
	sync.Mutex
	active    map[context.Context]context.CancelFunc
	teardowns int
	ready     *preparedCandidate
}{active: make(map[context.Context]context.CancelFunc)}

func beginConfigPreparation() (context.Context, func()) {
	ctx, cancel := context.WithCancel(context.Background())
	preparations.Lock()
	if preparations.teardowns != 0 {
		cancel()
	}
	preparations.active[ctx] = cancel
	preparations.Unlock()
	return ctx, func() {
		preparations.Lock()
		cancel()
		delete(preparations.active, ctx)
		preparations.Unlock()
	}
}

func takeCandidateLocked() *preparedCandidate {
	c := preparations.ready
	preparations.ready = nil
	if c != nil {
		c.timer.Stop()
	}
	return c
}

func discardCandidate(c *preparedCandidate) {
	if c != nil {
		_ = executor.DiscardConfig(c.cfg)
	}
}

func cancelPreparations(teardown bool) {
	preparations.Lock()
	if teardown {
		preparations.teardowns++
	}
	for _, cancel := range preparations.active {
		cancel()
	}
	old := takeCandidateLocked()
	preparations.Unlock()
	discardCandidate(old)
}

// CancelConfigPreparation interrupts outstanding candidate network requests and
// releases any unconsumed preparation. It never waits for the engine operation lock.
func CancelConfigPreparation() { cancelPreparations(false) }

func beginConfigTeardown() func() {
	cancelPreparations(true)
	return func() {
		preparations.Lock()
		preparations.teardowns--
		preparations.Unlock()
	}
}

// The host persists the outer message. Provider errors can contain a
// subscription URL, its credentials, a cache path and a list of endpoint
// addresses. Keep the cause available to local Go callers, not in that
// durable message. This code is emitted only after parsing succeeded.
type candidateProviderError struct{ cause error }

func (e candidateProviderError) Error() string { return "configuration provider unavailable" }
func (e candidateProviderError) Unwrap() error { return e.cause }

func prepareEmbeddedCandidate(ctx context.Context, yaml string) (*config.Config, error) {
	cfg, err := embeddedConfigWithContext(ctx, yaml)
	if err != nil {
		return nil, err
	}
	if err := executor.PrepareConfig(ctx, cfg); err != nil {
		if ctx.Err() != nil || errors.Is(err, context.Canceled) {
			return nil, err
		}
		return nil, candidateProviderError{cause: err}
	}
	return cfg, nil
}

// PrepareCandidateConfig validates and warms one exact artifact before its Host
// acquires the TUN. LoadConfig or ReloadConfig consumes it on an exact-byte hit.
func PrepareCandidateConfig(yaml string) error {
	ctx, finish := beginConfigPreparation()
	defer finish()
	return prepareCandidateConfig(ctx, yaml, nil)
}

// ConfigPreparation reserves cancellation before a Host crosses JNI. A late Stop
// can only interrupt this start and cannot discard a successor's warmed artifact.
type ConfigPreparation struct {
	ctx    context.Context
	finish func()
}

func NewConfigPreparation() *ConfigPreparation {
	ctx, finish := beginConfigPreparation()
	return &ConfigPreparation{ctx: ctx, finish: finish}
}

func (p *ConfigPreparation) CancelConfigPreparation() {
	p.finish()
	preparations.Lock()
	var old *preparedCandidate
	if preparations.ready != nil && preparations.ready.owner == p {
		old = takeCandidateLocked()
	}
	preparations.Unlock()
	discardCandidate(old)
}

func (p *ConfigPreparation) PrepareCandidateConfig(yaml string) error {
	return p.prepareWithin(yaml, candidateWarmupLimit)
}

func (p *ConfigPreparation) prepareWithin(yaml string, budget time.Duration) error {
	ctx, cancel := context.WithTimeout(p.ctx, budget)
	defer cancel()
	err := prepareCandidateConfig(ctx, yaml, p)
	// Interrupted provider errors can join source URLs and credentials.
	// Only the closed context reason may cross the host boundary.
	if err != nil && ctx.Err() != nil {
		return ctx.Err()
	}
	return err
}

// LoadConfig consumes only this owner's exact candidate. An expired or revoked
// preparation must never fall back to a cold download after Android takes the route.
func (p *ConfigPreparation) LoadConfig(yaml string) error {
	operations.Lock()
	defer operations.Unlock()
	return applyConfig(p.ctx, yaml, false, p)
}

func prepareCandidateConfig(ctx context.Context, yaml string, owner *ConfigPreparation) error {
	operations.Lock()
	defer operations.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := requireInitialized(); err != nil {
		return err
	}
	key := sha256.Sum256([]byte(yaml))
	preparations.Lock()
	old := takeCandidateLocked()
	preparations.Unlock()
	discardCandidate(old)
	cfg, err := prepareEmbeddedCandidate(ctx, yaml)
	if err != nil {
		return err
	}
	preparations.Lock()
	if err := ctx.Err(); err != nil {
		preparations.Unlock()
		return errors.Join(err, executor.DiscardConfig(cfg))
	}
	c := &preparedCandidate{owner: owner, cfg: cfg, key: key, expires: time.Now().Add(candidateLifetime)}
	preparations.ready = c
	c.timer = time.AfterFunc(candidateLifetime, func() {
		preparations.Lock()
		expired := preparations.ready == c
		if expired {
			preparations.ready = nil
		}
		preparations.Unlock()
		if expired {
			discardCandidate(c)
		}
	})
	preparations.Unlock()
	return nil
}

func candidateForApply(ctx context.Context, yaml string, owner *ConfigPreparation) (*config.Config, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	key := sha256.Sum256([]byte(yaml))
	preparations.Lock()
	if owner != nil && (preparations.ready == nil || preparations.ready.owner != owner) {
		preparations.Unlock()
		return nil, errors.New("prepared configuration is no longer available")
	}
	c := takeCandidateLocked()
	preparations.Unlock()
	if c != nil && c.key == key && time.Now().Before(c.expires) {
		return c.cfg, nil
	}
	discardCandidate(c)
	if owner != nil {
		return nil, errors.New("prepared configuration expired or differs from the supplied artifact")
	}
	return prepareEmbeddedCandidate(ctx, yaml)
}
