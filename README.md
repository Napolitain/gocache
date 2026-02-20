# gocache

Go generics memoization. Inspired by Python's `functools.cache`.

Uses `comparable` map keys directly — no hashing library, no reflection, no collisions.  
For multi-argument functions, pack args into a struct key.

## Functions

| Function | Thread-safe | Returns | Use when |
|---|---|---|---|
| `Cache[K, V]` | ❌ | `V` (copy) | single-threaded, simplest |
| `CacheSync[K, V]` | ✅ | `V` (copy) | concurrent access |
| `CachePtr[K, V]` | ❌ | `*V` (pointer) | hot path, pointer held between calls |

## Usage

```go
// single-threaded
fib := gocache.Cache(func(n int) int { ... })
fib(50) // computed once, cached forever

// thread-safe
fib := gocache.CacheSync(func(n int) int { ... })

// pointer variant
resolve := gocache.CachePtr(func(n int) int { ... })
entry := resolve(50) // *int — store this, never call resolve again in the hot path
```

### Recursive functions

Declare the var first so the closure can reference the memoized version of itself:

```go
var fib func(int) int
fib = gocache.Cache(func(n int) int {
    if n <= 1 { return n }
    return fib(n-1) + fib(n-2) // calls the memoized wrapper, not raw recursion
})
```

### Multi-argument functions

Use a struct as the key:

```go
type Key struct{ A, B int }

add := gocache.Cache(func(k Key) int { return k.A + k.B })
add(Key{1, 2}) // 3
```

## Cold path vs Hot path (`CachePtr`)

`CachePtr` returns a stable `*V` pointer (Go's GC is non-moving, so it's valid for the lifetime of the cache).  
This lets you bypass the map entirely in the hot path.

**Cold path** — key not cached yet, `f(k)` runs and result is stored:
```go
fresh := gocache.CachePtr(func(id int) PlayerStats { return fetchStats(id) })
entry := fresh(42) // slow: computes f(k), stores *V, returns pointer
```

**Warm cold path** — key is cached but map is still hit on every call:
```go
for range ticks {
    entry = resolve(42) // cache hit, but still: hash key → probe map → return *V
}
```

**Hot path** — pointer stored once, loop never touches the map:
```go
// startup (cold — once)
entry := resolve(42)

// tight loop (hot — thousands of times)
for range ticks {
    if entry.Health <= 0 { // just: load from address, ~0.2ns
        triggerDeath()
    }
}
```

The moment you save `*V` and stop calling the cache function, you're in the hot path.

Real-world examples where this matters:
- **Game loop**: resolve entity stats once per frame setup, read thousands of times per frame
- **HFT**: resolve instrument config once at session start, read on every market tick
- **HTTP server**: resolve route handler once at startup, call on every request

If your access pattern is different keys on every call (e.g. random keys), `CachePtr` gives no hot path benefit — you're always on the cold path.

## Benchmarks

Run on Intel i7-14700K:

```
BenchmarkFibPlain          20,856 ns/op   no cache, O(2^n) recursion
BenchmarkFibCache           5.9   ns/op   map lookup, returns int copy
BenchmarkFibCacheSync      11.1   ns/op   map lookup + RWMutex
BenchmarkFibCachePtr        3.7   ns/op   map lookup, returns *int
BenchmarkFibCachePtrHot     0.18  ns/op   pointer held, pure dereference
```

```
go test -bench=BenchmarkFib -benchtime=200ms
```
