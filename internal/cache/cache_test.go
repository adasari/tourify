package cache

import (
	"fmt"
	"sync"
	"testing"
	"time"
)

func TestMemoryCacheTTLExpirationAndStats(t *testing.T) {
	now := time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC)
	c := NewMemoryWithClock(10*time.Minute, 16, func() time.Time { return now })

	if !c.Enabled() {
		t.Fatalf("expected MemoryCache.Enabled() == true")
	}
	if _, ok := c.Get("missing"); ok {
		t.Fatalf("expected miss on empty cache")
	}

	c.Set("site:public", "v1", 0) // uses default 10m TTL
	if got, ok := c.Get("site:public"); !ok || got != "v1" {
		t.Fatalf("expected cache hit v1, got %v %v", got, ok)
	}

	// Just before 10m expiry: still valid
	now = now.Add(9*time.Minute + 59*time.Second)
	if got, ok := c.Get("site:public"); !ok || got != "v1" {
		t.Fatalf("expected cache hit before TTL, got %v %v", got, ok)
	}

	// At exact 10m mark: expired and evicted
	now = now.Add(1 * time.Second)
	if _, ok := c.Get("site:public"); ok {
		t.Fatalf("expected cache miss after 10m TTL")
	}

	st := c.Stats()
	if st.Hits != 2 || st.Misses != 2 || st.Sets != 1 || st.Entries != 0 {
		t.Fatalf("unexpected stats: %+v", st)
	}
}

func TestMemoryCacheDeletePrefixAndMaxEntries(t *testing.T) {
	now := time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC)
	c := NewMemoryWithClock(10*time.Minute, 3, func() time.Time { return now })

	c.Set("bookings:list:30d:all", "b1", 10*time.Minute)
	now = now.Add(time.Second)
	c.Set("bookings:id:1", "b2", 10*time.Minute)
	now = now.Add(time.Second)
	c.Set("settings", "s1", 10*time.Minute)
	now = now.Add(time.Second)

	// 4th distinct key should evict oldest expiring entry ("bookings:list:30d:all")
	c.Set("photos:all", "p1", 10*time.Minute)
	if _, ok := c.Get("bookings:list:30d:all"); ok {
		t.Fatalf("expected oldest entry to be evicted when maxEntries exceeded")
	}
	if _, ok := c.Get("settings"); !ok {
		t.Fatalf("expected newer entry to remain")
	}

	c.DeletePrefix("bookings:")
	if _, ok := c.Get("bookings:id:1"); ok {
		t.Fatalf("expected bookings:* prefix to be cleared")
	}
	if _, ok := c.Get("photos:all"); !ok {
		t.Fatalf("expected non-matching keys to survive DeletePrefix")
	}

	c.Clear()
	if c.Stats().Entries != 0 {
		t.Fatalf("expected empty cache after Clear")
	}
}

func TestNoopCacheAndFactoryToggle(t *testing.T) {
	disabled := New(Config{Enabled: false, TTL: 10 * time.Minute})
	if disabled.Enabled() {
		t.Fatalf("expected disabled cache")
	}
	disabled.Set("k", "v", time.Minute)
	if _, ok := disabled.Get("k"); ok {
		t.Fatalf("NoopCache must always miss")
	}

	enabled := New(Config{Enabled: true, TTL: 10 * time.Minute})
	if !enabled.Enabled() {
		t.Fatalf("expected enabled cache")
	}
	enabled.Set("k", "v", 0)
	if got, ok := enabled.Get("k"); !ok || got != "v" {
		t.Fatalf("expected hit from enabled factory cache")
	}
}

func TestMemoryCacheConcurrentSafety(t *testing.T) {
	c := NewMemory(10 * time.Minute)
	var wg sync.WaitGroup
	for g := 0; g < 16; g++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for i := 0; i < 100; i++ {
				key := fmt.Sprintf("k:%d", i%8)
				c.Set(key, id*1000+i, 10*time.Minute)
				c.Get(key)
				if i%17 == 0 {
					c.Delete(key)
				}
				if i%31 == 0 {
					c.DeletePrefix("k:1")
				}
			}
		}(g)
	}
	wg.Wait()
}
