package context

import (
	"main/instance"
	"slices"
	"testing"
)

func TestInputSources(t *testing.T) {
	inst := LoadForUnitTests(map[string]string{
		"body":    `{"file":"shared"}`,
		"query":   "q=shared",
		"headers": `{"X-Name":"shared"}`,
		"cookies": "name=shared",
		"route":   "/shared",
	})
	defer UnloadForUnitTests()

	calls := 0
	GetContext(inst).Callback = func(inst *instance.RequestProcessorInstance, id int) string {
		calls++
		return UnitTestsCallback(inst, id)
	}
	for input := range Inputs(inst) {
		if input.Source != "body" {
			t.Fatalf("unexpected first source: %s", input.Source)
		}
		break
	}
	if calls != 1 {
		t.Fatalf("stopping after the body read %d sources", calls)
	}

	for range 2 {
		var names []string
		for input := range Inputs(inst) {
			if input.Value == "shared" {
				names = append(names, input.Source)
				if input.Source == "body" && InputPath(input) != ".file" {
					t.Fatal("wrong body location")
				}
				if input.Source == "query" && InputPath(input) != ".q" {
					t.Fatal("query reused the body location")
				}
			}
		}
		if !slices.Equal(names, []string{"body", "query", "headers", "cookies", "routeParams"}) {
			t.Fatalf("unexpected source order: %v", names)
		}
	}
	if calls != 5 {
		t.Fatalf("expected one read per source, got %d", calls)
	}
}

func TestInputCandidates(t *testing.T) {
	instance := LoadForUnitTests(map[string]string{
		"body":  `{"file":"../notes.txt"}`,
		"query": `{"file":"safe.txt"}`,
	})
	defer UnloadForUnitTests()

	total := len(slices.Collect(Inputs(instance)))
	calls := 0
	paths := NewInputCandidates(func(input string) (string, bool) {
		calls++
		return input, input == "../notes.txt"
	})

	for range 2 {
		got := slices.Collect(paths.All(instance))
		if len(got) != 1 || got[0].Source != "body" || got[0].Value != "../notes.txt" {
			t.Fatalf("unexpected candidates: %v", got)
		}
	}
	if calls != total {
		t.Fatalf("expected one check per key and value, got %d", calls)
	}

	reject := NewInputCandidates(func(string) (string, bool) { return "", false })
	if got := slices.Collect(reject.All(instance)); len(got) != 0 {
		t.Fatalf("another detector reused path traversal candidates: %v", got)
	}

	lengths := NewInputCandidates(func(input string) (int, bool) {
		return len(input), input == "../notes.txt"
	})
	for range 2 {
		if got := slices.Collect(lengths.All(instance)); len(got) != 1 || got[0].Value != len("../notes.txt") {
			t.Fatalf("unexpected lengths: %v", got)
		}
	}

	Clear(instance)
	calls = 0
	if got := slices.Collect(paths.All(instance)); calls != total || len(got) != 1 {
		t.Fatal("reused candidates from the previous request")
	}
}

func TestParsedSourceDefersIndexing(t *testing.T) {
	inst := LoadForUnitTests(map[string]string{"query": "q=hello", "route": "/items/43"})
	defer UnloadForUnitTests()
	calls := 0
	GetContext(inst).Callback = func(inst *instance.RequestProcessorInstance, id int) string {
		calls++
		return UnitTestsCallback(inst, id)
	}
	if Query.Parsed(inst)["q"] != "hello" || GetContext(inst).inputs[Query].paths != nil {
		t.Fatal("parsing the query should not index it")
	}
	if Query.inputs(inst).paths["hello"] != ".q" || Query.Raw(inst) != "q=hello" || calls != 1 {
		t.Fatal("expected query representations to share one PHP read")
	}
	if GetRoute(inst) != "/items/43" || len(RouteParams.inputs(inst).paths) == 0 || calls != 2 {
		t.Fatal("expected route parameters to reuse the route")
	}
}
