package provider

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"sync"

	P "github.com/metacubex/mihomo/constant/provider"
)

// Keep compiled, immutable rule bytes across VPN reconnects, never provider instances or their
// background workers. Every hit rehydrates a fresh strategy. Content, behavior and format all
// participate in the key; subscription refreshes cannot reuse rules from an older payload.
var reconnectRuleCache = compiledRuleCache{limit: 8 << 20}

const compiledRuleEntryLimit = 4 << 20

type compiledRuleKey struct {
	hash     [32]byte
	behavior P.RuleBehavior
	format   P.RuleFormat
}

type compiledRuleEntry struct {
	key   compiledRuleKey
	data  []byte
	count int
}

type compiledRuleCache struct {
	mu      sync.Mutex
	entries []compiledRuleEntry // Oldest first; at most 16 entries and limit bytes.
	bytes   int
	limit   int
}

func (c *compiledRuleCache) parse(buf []byte, strategy ruleStrategy, format P.RuleFormat) (ruleStrategy, error) {
	compiled, supported := strategy.(mrsRuleStrategy)
	if !supported || (format != P.YamlRule && format != P.TextRule) || len(buf) < 8<<10 {
		return rulesParse(buf, strategy, format)
	}
	key := compiledRuleKey{sha256.Sum256(buf), strategy.Behavior(), format}
	if entry, ok := c.get(key); ok {
		strategy.Reset()
		if err := compiled.FromMrs(bytes.NewReader(entry.data), entry.count); err == nil {
			return strategy, nil
		}
		// Cache failure is recoverable: original bytes remain the authority.
		c.remove(key)
	}
	parsed, err := rulesParse(buf, strategy, format)
	if err != nil {
		return nil, err
	}
	encoded := boundedRuleBuffer{limit: compiledRuleEntryLimit}
	if err := compiled.WriteMrs(&encoded); err == nil {
		c.put(compiledRuleEntry{key: key, data: encoded.Bytes(), count: parsed.Count()})
	}
	return parsed, nil
}

func (c *compiledRuleCache) get(key compiledRuleKey) (compiledRuleEntry, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for i, entry := range c.entries {
		if entry.key == key {
			copy(c.entries[i:], c.entries[i+1:])
			c.entries[len(c.entries)-1] = entry
			return entry, true
		}
	}
	return compiledRuleEntry{}, false
}

func (c *compiledRuleCache) remove(key compiledRuleKey) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.removeLocked(key)
}

func (c *compiledRuleCache) removeLocked(key compiledRuleKey) {
	for i, entry := range c.entries {
		if entry.key == key {
			c.bytes -= len(entry.data)
			copy(c.entries[i:], c.entries[i+1:])
			c.entries[len(c.entries)-1] = compiledRuleEntry{}
			c.entries = c.entries[:len(c.entries)-1]
			return
		}
	}
}

func (c *compiledRuleCache) put(entry compiledRuleEntry) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(entry.data) > c.limit {
		return
	}
	c.removeLocked(entry.key)
	for len(c.entries) > 0 && (c.bytes+len(entry.data) > c.limit || len(c.entries) >= 16) {
		c.removeLocked(c.entries[0].key)
	}
	c.entries = append(c.entries, entry)
	c.bytes += len(entry.data)
}

type boundedRuleBuffer struct {
	bytes.Buffer
	limit int
}

func (b *boundedRuleBuffer) Write(p []byte) (int, error) {
	if len(p) > b.limit-b.Len() {
		return 0, errors.New("compiled rule cache entry exceeds limit")
	}
	return b.Buffer.Write(p)
}
