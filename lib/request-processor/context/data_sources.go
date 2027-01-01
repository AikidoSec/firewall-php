package context

import "main/instance"

type Source struct {
	Name     string
	CacheGet func(*instance.RequestProcessorInstance) map[string]string
}

var SOURCES = []Source{
	{"body", GetBodyParsedFlattened},
	{"query", GetQueryParsedFlattened},
	{"headers", GetHeadersParsedFlattened},
	{"cookies", GetCookiesParsedFlattened},
	{"routeParams", GetRouteParamsParsedFlattened},
}

const maxCachedMisses = 32

type DetectorCache[K comparable, T any] struct {
	candidate func(string) (T, bool)
}

// Create one cache per detector. Candidates must be valid for every operation
// in the request, and the key must distinguish operations that can match different inputs.
func NewDetectorCache[K comparable, T any](candidate func(string) (T, bool)) *DetectorCache[K, T] {
	return &DetectorCache[K, T]{candidate: candidate}
}

type requestCache[K comparable, T any] struct {
	instance  *instance.RequestProcessorInstance
	candidate func(string) (T, bool)
	inputs    map[string][]T
	misses    map[K]bool
}

func (d *DetectorCache[K, T]) For(inst *instance.RequestProcessorInstance) *requestCache[K, T] {
	ctx := GetContext(inst)
	if cached, ok := ctx.detectorCache[d]; ok {
		return cached.(*requestCache[K, T])
	}
	if ctx.detectorCache == nil {
		ctx.detectorCache = make(map[any]any)
	}
	cache := &requestCache[K, T]{
		instance:  inst,
		candidate: d.candidate,
		inputs:    make(map[string][]T),
	}
	ctx.detectorCache[d] = cache
	return cache
}

func (c *requestCache[K, T]) Inputs(source Source) []T {
	if cached, ok := c.inputs[source.Name]; ok {
		return cached
	}
	var candidates []T
	for input := range source.CacheGet(c.instance) {
		if candidate, ok := c.candidate(input); ok {
			candidates = append(candidates, candidate)
		}
	}
	c.inputs[source.Name] = candidates
	return candidates
}

func (c *requestCache[K, T]) Missed(operation K) bool {
	return c.misses[operation]
}

func (c *requestCache[K, T]) RememberMiss(operation K) {
	if c.misses == nil {
		c.misses = make(map[K]bool)
	}
	// Leave room for repeated operations that start late in the request.
	if len(c.misses) >= maxCachedMisses && !c.misses[operation] {
		clear(c.misses)
	}
	c.misses[operation] = true
}
