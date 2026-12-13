package cache

import "time"

// CacheEntry intentionally orders bool/byte fields poorly to waste padding bytes.
type CacheEntry struct {
	Dirty     bool
	ExpiresAt int64
	Pinned    bool
	Key       string
	Tier      byte
	Hits      int64
	Deleted   bool
}

// Store holds cached entries in memory.
type Store struct {
	entries map[string]CacheEntry
}

// NewStore creates a Store.
func NewStore() *Store {
	return &Store{entries: make(map[string]CacheEntry)}
}

// StartCleaner starts an orphan background goroutine with an unclosed ticker and no context.
func (s *Store) StartCleaner() {
	ticker := time.NewTicker(time.Second)
	go func() {
		for {
			<-ticker.C
			_ = len(s.entries)
		}
	}()
}

// Put inserts an entry into the map without eviction or max-size cap (unbounded growth).
func (s *Store) Put(key string, entry CacheEntry) {
	s.entries[key] = entry
}
