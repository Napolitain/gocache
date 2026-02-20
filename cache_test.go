package gocache_test

import (
	"fmt"
	"testing"

	gocache "gocache"
)

// --- plain recursive (no cache) ---

func fibPlain(n int) int {
	if n <= 1 {
		return n
	}
	return fibPlain(n-1) + fibPlain(n-2)
}

// --- cached (single-threaded) ---

var fibCached func(int) int

func init() {
	fibCached = gocache.Cache(func(n int) int {
		if n <= 1 {
			return n
		}
		return fibCached(n-1) + fibCached(n-2)
	})
}

// --- cached (thread-safe) ---

var fibCachedSync func(int) int

func init() {
	fibCachedSync = gocache.CacheSync(func(n int) int {
		if n <= 1 {
			return n
		}
		return fibCachedSync(n-1) + fibCachedSync(n-2)
	})
}

// --- cached ptr ---

var fibCachedPtr func(int) *int

func init() {
	fibCachedPtr = gocache.CachePtr(func(n int) int {
		if n <= 1 {
			return n
		}
		return *fibCachedPtr(n-1) + *fibCachedPtr(n-2)
	})
}

// --- correctness ---

func TestFibCorrectness(t *testing.T) {
	expected := []int{0, 1, 1, 2, 3, 5, 8, 13, 21, 34}
	for i, want := range expected {
		if got := fibCached(i); got != want {
			t.Errorf("fibCached(%d) = %d, want %d", i, got, want)
		}
		if got := fibCachedSync(i); got != want {
			t.Errorf("fibCachedSync(%d) = %d, want %d", i, got, want)
		}
		if got := *fibCachedPtr(i); got != want {
			t.Errorf("fibCachedPtr(%d) = %d, want %d", i, got, want)
		}
	}
}

func TestFibLarge(t *testing.T) {
	// fib(50) would take ~hours with plain recursion — instant with cache
	got := fibCached(50)
	fmt.Printf("fib(50) = %d\n", got)
	if got != 12586269025 {
		t.Errorf("fibCached(50) = %d, want 12586269025", got)
	}
}

// --- benchmarks: all use fib(50), identical workload ---

var sink int
var sinkPtr *int

func BenchmarkFibPlain(b *testing.B) {
	for range b.N {
		sink = fibPlain(20) // fib(50) would never finish; 20 shows O(2^n) cost
	}
}

func BenchmarkFibCache(b *testing.B) {
	for range b.N {
		sink = fibCached(50)
	}
}

func BenchmarkFibCacheSync(b *testing.B) {
	for range b.N {
		sink = fibCachedSync(50)
	}
}

// BenchmarkFibCachePtr: same map lookup as Cache/CacheSync but returns *int
func BenchmarkFibCachePtr(b *testing.B) {
	for range b.N {
		sinkPtr = fibCachedPtr(50)
	}
}

// BenchmarkFibCachePtrHot: hot path — pointer resolved once, no map in the loop
func BenchmarkFibCachePtrHot(b *testing.B) {
	entry := fibCachedPtr(50) // resolve once
	for range b.N {
		sink = *entry
	}
}
