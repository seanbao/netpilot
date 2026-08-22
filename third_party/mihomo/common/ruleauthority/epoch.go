// Package ruleauthority versions published routing structure. It does not
// describe predicate contents, grant routing permission, or freeze group dials.
package ruleauthority

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"sync"
	"sync/atomic"
)

type Change uint8

const (
	Rules Change = 1 << iota
	Proxies
	Configuration = Rules | Proxies
)

// Source is a process-local structural publication identity. The two revisions
// hash the process incarnation and actual publication counters, not YAML or a
// complete predicate snapshot. Epoch never revives after an A -> B -> A change.
type Source struct {
	NativeEpoch   uint64 `json:"native_epoch"`
	RuleRevision  string `json:"rule_revision"`
	ProxyRevision string `json:"proxy_revision"`
}

type state struct {
	source Source
	stable bool
}

// Token retains an immutable publication. A zero/unstable token has no source.
type Token struct{ state *state }

func (t Token) Source() Source {
	if t.state == nil || !t.state.stable {
		return Source{}
	}
	return t.state.source
}

// Clock permits overlapping and nested writers without holding a global lock
// across provider/config locks, DNS, callbacks or I/O. Readers only load an
// immutable atomic pointer. A writer must Begin BEFORE its first visible write
// and End AFTER its last write; no intermediate publication becomes stable.
type Clock struct {
	mu          sync.Mutex
	incarnation string
	epoch       uint64
	rules       uint64
	proxies     uint64
	writers     uint64
	exhausted   bool
	current     atomic.Pointer[state]
}

func newClock(incarnation string) *Clock {
	c := &Clock{incarnation: incarnation, epoch: 1, rules: 1, proxies: 1}
	c.publishLocked()
	return c
}

func newProcessClock() *Clock {
	var nonce [32]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		// Native routing remains usable; an identity we cannot mint must never
		// authorize adaptive work under a guessed process incarnation.
		return newClock("")
	}
	return newClock(hex.EncodeToString(nonce[:]))
}

func (c *Clock) revision(kind string, generation uint64) string {
	sum := sha256.Sum256([]byte(c.incarnation + "\x00" + kind + "\x00" + strconv.FormatUint(generation, 10)))
	return "sha256:" + hex.EncodeToString(sum[:])
}

func (c *Clock) publishLocked() {
	c.current.Store(&state{source: Source{NativeEpoch: c.epoch,
		RuleRevision: c.revision("rules", c.rules), ProxyRevision: c.revision("proxies", c.proxies)},
		stable: c.writers == 0 && c.incarnation != "" && !c.exhausted})
}

func (c *Clock) advance(value *uint64) {
	if *value == ^uint64(0) {
		c.exhausted = true
		return
	}
	*value++
}

// Begin returns an idempotent completion function. Even equivalent replacement
// objects invalidate old tokens. No callback or catalog rebuild runs here.
func (c *Clock) Begin(change Change) func() {
	c.mu.Lock()
	c.writers++
	c.advance(&c.epoch)
	if change&Rules != 0 {
		c.advance(&c.rules)
	}
	if change&Proxies != 0 {
		c.advance(&c.proxies)
	}
	c.publishLocked()
	c.mu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			c.mu.Lock()
			c.writers--
			c.advance(&c.epoch)
			c.publishLocked()
			c.mu.Unlock()
		})
	}
}

func (c *Clock) Read() Token { return Token{state: c.current.Load()} }

func (c *Clock) Current(t Token) bool {
	return t.state != nil && t.state.stable && c.current.Load() == t.state
}

func (c *Clock) IsCurrent(source Source) bool {
	s := c.current.Load()
	return s != nil && s.stable && s.source == source
}

var process = newProcessClock()

func Begin(change Change) func() { return process.Begin(change) }
func Read() Token                { return process.Read() }
func Current(t Token) bool       { return process.Current(t) }
func IsCurrent(s Source) bool    { return process.IsCurrent(s) }
