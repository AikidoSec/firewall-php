package context

import (
	"main/instance"
	"main/utils"
)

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
	source string
	kind   utils.Kind
}

// InputCandidates reuses the first filtered list for each detector and source throughout the request.
// Use one filter per kind and exclude only inputs that cannot match any operation.
func (s Source) InputCandidates(instance *instance.RequestProcessorInstance, kind utils.Kind, isCandidate func(string) bool) []string {
	ctx := GetContext(instance)
	key := candidateKey{s.Name, kind}
	if cached, ok := ctx.inputCandidates[key]; ok {
		return cached
	}

	var candidates []string
	for input := range s.CacheGet(instance) {
		if isCandidate(input) {
			candidates = append(candidates, input)
		}
	}
	if ctx.inputCandidates == nil {
		ctx.inputCandidates = make(map[candidateKey][]string)
	}
	ctx.inputCandidates[key] = candidates
	return candidates
}
