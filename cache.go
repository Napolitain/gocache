package gocache

import "sync"

// Cache is a single-threaded memoization wrapper. Fastest — no synchronization overhead.
// K must be comparable (used directly as a map key — no hashing, no collisions).
// For multi-argument functions, use a struct as K.
func Cache[K comparable, V any](f func(K) V) func(K) V {
	cache := make(map[K]V)
	return func(k K) V {
		if v, ok := cache[k]; ok {
			return v
		}
		v := f(k)
		cache[k] = v
		return v
	}
}

// CachePtr is like Cache but returns a stable *V pointer.
// After the first call, the caller can store the pointer and access fields directly
// in the hot path — zero map lookups, just a pointer dereference (~1ns).
//
// Go's GC is non-moving, so the pointer is valid for the lifetime of the cache.
//
// Usage:
//
//	resolve := CachePtr(func(id int) PrimeData { ... })
//	entry := resolve(97)  // slow path: map lookup, runs f once
//	// hot path: entry.IsPrime — no map, no function call, pure memory access
func CachePtr[K comparable, V any](f func(K) V) func(K) *V {
	cache := make(map[K]*V)
	return func(k K) *V {
		if v, ok := cache[k]; ok {
			return v
		}
		v := f(k)
		cache[k] = &v
		return cache[k]
	}
}

// CacheSync is the thread-safe variant of Cache.
// Uses a RWMutex with double-checked locking so concurrent reads never block each other.
func CacheSync[K comparable, V any](f func(K) V) func(K) V {
	var mu sync.RWMutex
	cache := make(map[K]V)
	return func(k K) V {
		mu.RLock()
		if v, ok := cache[k]; ok {
			mu.RUnlock()
			return v
		}
		mu.RUnlock()

		// Compute outside any lock — allows recursive calls back into CacheSync.
		// Two goroutines may race to compute the same key; that's acceptable for pure functions.
		v := f(k)

		mu.Lock()
		cache[k] = v
		mu.Unlock()
		return v
	}
}
