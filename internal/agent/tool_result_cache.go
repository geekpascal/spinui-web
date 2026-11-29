// Package agent: tool_result_cache.go — intra-turn cache for read-only tools.
//
// When the model calls the same read-only tool with identical arguments within a
// single agent turn, the cached result is returned without re-executing it. This
// saves LLM round-trips, filesystem I/O, and sandboxed process startup.
//
// Cache lifetime is ONE agent turn (one Chat request+response cycle). It is
// cleared at the start of each new turn by the agent loop.

package agent

import (
	"sync"
)

type toolCache struct {
	mu    sync.Mutex
	store map[string]cacheEntry
	gen   uint64 // bumped by clear(); results computed before it are dropped
}

type cacheEntry struct {
	result any
	hits   int
}

func newToolCache() *toolCache {
	return &toolCache{store: make(map[string]cacheEntry)}
}

func toolCacheKey(name, argsJSON string) string {
	return name + "\x00" + argsJSON
}

func (c *toolCache) get(name, argsJSON string) (any, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	k := toolCacheKey(name, argsJSON)
	if e, ok := c.store[k]; ok {
		e.hits++
		c.store[k] = e
		return e.result, true
	}
	return nil, false
}

func (c *toolCache) set(name, argsJSON string, result any) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.store[toolCacheKey(name, argsJSON)] = cacheEntry{result: result}
}

func (c *toolCache) clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.store = make(map[string]cacheEntry)
	c.gen++
}

func (c *toolCache) generation() uint64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.gen
}

// setAt stores result only if nothing invalidated the cache since gen was read.
func (c *toolCache) setAt(gen uint64, name, argsJSON string, result any) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.gen != gen {
		return
	}
	c.store[toolCacheKey(name, argsJSON)] = cacheEntry{result: result}
}

func (c *toolCache) stats() (entries, hits int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, e := range c.store {
		entries++
		hits += e.hits
	}
	return
}
