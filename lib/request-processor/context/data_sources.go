package context

// #include "../../API.h"
import "C"
import (
	"iter"
	"main/helpers"
	"main/instance"
	"main/utils"
)

type Source int

const (
	Body Source = iota
	Query
	Headers
	Cookies
	RouteParams
)

var sources = [...]struct {
	name  string
	id    int
	parse func(string) map[string]any
}{
	Body:        {"body", C.CONTEXT_BODY, utils.ParseBody},
	Query:       {"query", C.CONTEXT_QUERY, utils.ParseQuery},
	Headers:     {"headers", C.CONTEXT_HEADERS, utils.ParseHeaders},
	Cookies:     {"cookies", C.CONTEXT_COOKIES, utils.ParseCookies},
	RouteParams: {"routeParams", C.CONTEXT_ROUTE, utils.ParseRouteParams},
}

type inputSource struct {
	raw        *string
	parsed     *map[string]any
	paths      map[string]string
	candidates []candidateList
}

type candidateList struct {
	detector any
	values   any
}

func (s Source) Raw(inst *instance.RequestProcessorInstance) string {
	ctx := GetContext(inst)
	data := &ctx.inputs[s]
	ContextSetString(inst, sources[s].id, &data.raw)
	if data.raw == nil {
		return ""
	}
	return *data.raw
}

func (s Source) Parsed(inst *instance.RequestProcessorInstance) map[string]any {
	data := &GetContext(inst).inputs[s]
	if data.parsed == nil {
		raw := s.Raw(inst)
		if data.raw == nil {
			return nil
		}
		parsed := sources[s].parse(raw)
		data.parsed = &parsed
	}
	return *data.parsed
}

func (s Source) inputs(inst *instance.RequestProcessorInstance) *inputSource {
	data := &GetContext(inst).inputs[s]
	if data.paths != nil {
		return data
	}
	if s == Body && data.parsed == nil {
		if index, ok := helpers.IndexJSONBody(s.Raw(inst)); ok {
			data.paths = index
			return data
		}
	}
	parsed := s.Parsed(inst)
	if data.parsed != nil {
		data.paths = helpers.ExtractStringsFromUserInput(parsed)
	}
	return data
}

type Input[T any] struct {
	Source string
	Value  T
	paths  map[string]string
}

func InputPath(input Input[string]) string {
	return input.paths[input.Value]
}

func Inputs(inst *instance.RequestProcessorInstance) iter.Seq[Input[string]] {
	return func(yield func(Input[string]) bool) {
		for id, source := range sources {
			paths := Source(id).inputs(inst).paths
			for value := range paths {
				if !yield(Input[string]{source.name, value, paths}) {
					return
				}
			}
		}
	}
}

type InputCandidates[T any] struct {
	candidate func(string) (T, bool)
}

// Create one per detector so repeated checks reuse the same candidates.
// Candidates must be valid for every operation in the request.
func NewInputCandidates[T any](candidate func(string) (T, bool)) *InputCandidates[T] {
	return &InputCandidates[T]{candidate: candidate}
}

func (c *InputCandidates[T]) All(inst *instance.RequestProcessorInstance) iter.Seq[Input[T]] {
	return func(yield func(Input[T]) bool) {
		for id, source := range sources {
			data := Source(id).inputs(inst)
			if len(data.paths) == 0 {
				continue
			}
			for _, value := range c.get(data) {
				if !yield(Input[T]{source.name, value, data.paths}) {
					return
				}
			}
		}
	}
}

func (c *InputCandidates[T]) get(source *inputSource) []T {
	for _, list := range source.candidates {
		if list.detector == c {
			return list.values.([]T)
		}
	}

	var candidates []T
	for input := range source.paths {
		if candidate, ok := c.candidate(input); ok {
			candidates = append(candidates, candidate)
		}
	}
	source.candidates = append(source.candidates, candidateList{c, candidates})
	return candidates
}
