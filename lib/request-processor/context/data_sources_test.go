package context

import "testing"

func TestDetectorCacheInputs(t *testing.T) {
	instance := LoadForUnitTests(map[string]string{
		"body":  `{"file":"../notes.txt"}`,
		"query": `{"file":"safe.txt"}`,
	})
	defer UnloadForUnitTests()

	body := Source{"body", GetBodyParsedFlattened}
	query := Source{"query", GetQueryParsedFlattened}
	calls := 0
	paths := NewDetectorCache[string](func(input string) (string, bool) {
		calls++
		return input, input == "../notes.txt"
	})

	for range 2 {
		if got := paths.For(instance).Inputs(body); len(got) != 1 || got[0] != "../notes.txt" {
			t.Fatalf("unexpected body candidates: %v", got)
		}
		if got := paths.For(instance).Inputs(query); len(got) != 0 {
			t.Fatalf("unexpected query candidates: %v", got)
		}
	}
	if calls != 4 {
		t.Fatalf("expected one check per key and value, got %d", calls)
	}

	reject := NewDetectorCache[string](func(string) (string, bool) { return "", false })
	if got := reject.For(instance).Inputs(body); len(got) != 0 {
		t.Fatalf("another detector reused path traversal candidates: %v", got)
	}

	lengths := NewDetectorCache[string](func(input string) (int, bool) {
		return len(input), input == "../notes.txt"
	})
	for range 2 {
		if got := lengths.For(instance).Inputs(body); len(got) != 1 || got[0] != len("../notes.txt") {
			t.Fatalf("unexpected lengths: %v", got)
		}
	}

	Clear(instance)
	calls = 0
	paths.For(instance).Inputs(body)
	if calls == 0 {
		t.Fatal("reused candidates from the previous request")
	}
}

func TestDetectorCacheMisses(t *testing.T) {
	instance := LoadForUnitTests(nil)
	defer UnloadForUnitTests()

	type destination struct {
		host string
		port uint32
	}
	candidate := func(input string) (string, bool) { return input, true }
	first := NewDetectorCache[destination](candidate)
	second := NewDetectorCache[destination](candidate)
	https := destination{"example.org", 443}

	first.For(instance).RememberMiss(https)
	if !first.For(instance).Missed(https) || first.For(instance).Missed(destination{"example.org", 80}) {
		t.Fatal("only the exact destination should be cached")
	}
	if second.For(instance).Missed(https) {
		t.Fatal("another detector reused a cached miss")
	}

	Clear(instance)
	if first.For(instance).Missed(https) {
		t.Fatal("reused a miss from the previous request")
	}
}

func TestDetectorCacheClearsOnlyMissesWhenFull(t *testing.T) {
	instance := LoadForUnitTests(nil)
	defer UnloadForUnitTests()

	calls := 0
	candidate := func(input string) (string, bool) {
		calls++
		return input, true
	}
	cache := NewDetectorCache[int](candidate).For(instance)
	other := NewDetectorCache[int](candidate).For(instance)
	inputs := map[string]string{"value": ".field"}
	GetContext(instance).BodyParsedFlattened = &inputs
	body := Source{"body", GetBodyParsedFlattened}
	cache.Inputs(body)
	other.RememberMiss(0)

	for i := range maxCachedMisses {
		cache.RememberMiss(i)
	}
	cache.RememberMiss(0)
	if !cache.Missed(0) || !cache.Missed(maxCachedMisses-1) {
		t.Fatal("the cache cleared before a new operation arrived")
	}

	cache.RememberMiss(maxCachedMisses)
	if cache.Missed(0) || cache.Missed(maxCachedMisses-1) || !cache.Missed(maxCachedMisses) {
		t.Fatal("expected to keep only the new operation after clearing")
	}
	if !other.Missed(0) {
		t.Fatal("cleared another detector's misses")
	}
	if got := cache.Inputs(body); len(got) != 1 || got[0] != "value" || calls != 1 {
		t.Fatal("clearing misses should preserve the cached inputs")
	}
}
