package cache

import (
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	DefaultTTL        = 10 * time.Minute
	DefaultMaxEntries = 512
)

type Config struct {
	Enabled    bool
	TTL        time.Duration
	MaxEntries int
}

type Stats struct {
	Hits          int64
	Misses        int64
	Sets          int64
	Invalidations int64
	Entries       int
}

type Cache interface {
	Get(key string) (any, bool)
	Set(key string, value any, ttl time.Duration)
	Delete(keys ...string)
	DeletePrefix(prefix string)
	Clear()
	Enabled() bool
	Stats() Stats
}

func New(cfg Config) Cache {
	if !cfg.Enabled {
		return NoopCache{}
	}
	ttl := cfg.TTL
	if ttl <= 0 {
		ttl = DefaultTTL
	}
	maxEntries := cfg.MaxEntries
	if maxEntries <= 0 {
		maxEntries = DefaultMaxEntries
	}
	return NewMemoryWithClock(ttl, maxEntries, time.Now)
}

type NoopCache struct{}

func (NoopCache) Get(string) (any, bool)            { return nil, false }
func (NoopCache) Set(string, any, time.Duration)    {}
func (NoopCache) Delete(...string)                  {}
func (NoopCache) DeletePrefix(string)               {}
func (NoopCache) Clear()                            {}
func (NoopCache) Enabled() bool                     { return false }
func (NoopCache) Stats() Stats                      { return Stats{} }

type entry struct {
	value     any
	createdAt time.Time
	expiresAt time.Time
}

type MemoryCache struct {
	mu         sync.RWMutex
	entries    map[string]entry
	defaultTTL time.Duration
	maxEntries int
	now        func() time.Time

	hits          atomic.Int64
	misses        atomic.Int64
	sets          atomic.Int64
	invalidations atomic.Int64
}

func NewMemory(defaultTTL time.Duration) *MemoryCache {
	return NewMemoryWithClock(defaultTTL, DefaultMaxEntries, time.Now)
}

func NewMemoryWithClock(defaultTTL time.Duration, maxEntries int, now func() time.Time) *MemoryCache {
	if defaultTTL <= 0 {
		defaultTTL = DefaultTTL
	}
	if maxEntries <= 0 {
		maxEntries = DefaultMaxEntries
	}
	if now == nil {
		now = time.Now
	}
	return &MemoryCache{
		entries:    make(map[string]entry),
		defaultTTL: defaultTTL,
		maxEntries: maxEntries,
		now:        now,
	}
}

func (m *MemoryCache) Enabled() bool { return true }

func (m *MemoryCache) Get(key string) (any, bool) {
	now := m.now()

	m.mu.RLock()
	e, ok := m.entries[key]
	m.mu.RUnlock()

	if !ok {
		m.misses.Add(1)
		return nil, false
	}
	if !now.Before(e.expiresAt) {
		// Re-check under write lock before evicting so we never delete a concurrently refreshed entry.
		m.mu.Lock()
		current, exists := m.entries[key]
		if exists {
			if !m.now().Before(current.expiresAt) {
				delete(m.entries, key)
				m.mu.Unlock()
				m.misses.Add(1)
				return nil, false
			}
			val := current.value
			m.mu.Unlock()
			m.hits.Add(1)
			return val, true
		}
		m.mu.Unlock()
		m.misses.Add(1)
		return nil, false
	}

	m.hits.Add(1)
	return e.value, true
}

func (m *MemoryCache) Set(key string, value any, ttl time.Duration) {
	if ttl <= 0 {
		ttl = m.defaultTTL
	}
	if ttl <= 0 {
		return
	}
	now := m.now()

	m.mu.Lock()
	if _, exists := m.entries[key]; !exists && len(m.entries) >= m.maxEntries {
		m.evictLocked(now)
	}
	m.entries[key] = entry{
		value:     value,
		createdAt: now,
		expiresAt: now.Add(ttl),
	}
	m.mu.Unlock()
	m.sets.Add(1)
}

func (m *MemoryCache) evictLocked(now time.Time) {
	for k, e := range m.entries {
		if !now.Before(e.expiresAt) {
			delete(m.entries, k)
		}
	}
	if len(m.entries) < m.maxEntries {
		return
	}
	var oldestKey string
	var oldestExp time.Time
	first := true
	for k, e := range m.entries {
		if first || e.expiresAt.Before(oldestExp) {
			oldestKey = k
			oldestExp = e.expiresAt
			first = false
		}
	}
	if !first {
		delete(m.entries, oldestKey)
	}
}

func (m *MemoryCache) Delete(keys ...string) {
	if len(keys) == 0 {
		return
	}
	m.mu.Lock()
	var removed int64
	for _, key := range keys {
		if _, ok := m.entries[key]; ok {
			delete(m.entries, key)
			removed++
		}
	}
	m.mu.Unlock()
	if removed > 0 {
		m.invalidations.Add(removed)
	}
}

func (m *MemoryCache) DeletePrefix(prefix string) {
	m.mu.Lock()
	var removed int64
	for k := range m.entries {
		if strings.HasPrefix(k, prefix) {
			delete(m.entries, k)
			removed++
		}
	}
	m.mu.Unlock()
	if removed > 0 {
		m.invalidations.Add(removed)
	}
}

func (m *MemoryCache) Clear() {
	m.mu.Lock()
	removed := int64(len(m.entries))
	clear(m.entries)
	m.mu.Unlock()
	if removed > 0 {
		m.invalidations.Add(removed)
	}
}

func (m *MemoryCache) Stats() Stats {
	m.mu.RLock()
	n := len(m.entries)
	m.mu.RUnlock()
	return Stats{
		Hits:          m.hits.Load(),
		Misses:        m.misses.Load(),
		Sets:          m.sets.Load(),
		Invalidations: m.invalidations.Load(),
		Entries:       n,
	}
}
