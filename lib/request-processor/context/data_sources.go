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

type candidateKey struct {
	source   string
	detector any
}

type InputCandidates[T any] struct {
	candidate func(string) (T, bool)
}

// Create one per detector. Its address identifies the cached list for each source.
// Candidates must be valid for every operation in the request.
func NewInputCandidates[T any](candidate func(string) (T, bool)) *InputCandidates[T] {
	return &InputCandidates[T]{candidate: candidate}
}

func (c *InputCandidates[T]) Get(instance *instance.RequestProcessorInstance, source Source) []T {
	ctx := GetContext(instance)
	key := candidateKey{source.Name, c}
	if cached, ok := ctx.inputCandidates[key]; ok {
		return cached.([]T)
	}

	var candidates []T
	for input := range source.CacheGet(instance) {
		if candidate, ok := c.candidate(input); ok {
			candidates = append(candidates, candidate)
		}
	}
	if ctx.inputCandidates == nil {
		ctx.inputCandidates = make(map[candidateKey]any)
	}
	ctx.inputCandidates[key] = candidates
	return candidates
}
