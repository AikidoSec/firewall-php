package context

import "testing"

func TestInputCandidates(t *testing.T) {
	instance := LoadForUnitTests(map[string]string{
		"body":  `{"file":"../notes.txt"}`,
		"query": `{"file":"safe.txt"}`,
	})
	defer UnloadForUnitTests()

	body := Source{"body", GetBodyParsedFlattened}
	query := Source{"query", GetQueryParsedFlattened}
	calls := 0
	paths := NewInputCandidates(func(input string) (string, bool) {
		calls++
		return input, input == "../notes.txt"
	})

	for range 2 {
		if got := paths.Get(instance, body); len(got) != 1 || got[0] != "../notes.txt" {
			t.Fatalf("unexpected body candidates: %v", got)
		}
		if got := paths.Get(instance, query); len(got) != 0 {
			t.Fatalf("unexpected query candidates: %v", got)
		}
	}
	if calls != 4 {
		t.Fatalf("expected one check per key and value, got %d", calls)
	}

	reject := NewInputCandidates(func(string) (string, bool) { return "", false })
	if got := reject.Get(instance, body); len(got) != 0 {
		t.Fatalf("another detector reused path traversal candidates: %v", got)
	}

	lengths := NewInputCandidates(func(input string) (int, bool) {
		return len(input), input == "../notes.txt"
	})
	for range 2 {
		if got := lengths.Get(instance, body); len(got) != 1 || got[0] != len("../notes.txt") {
			t.Fatalf("unexpected lengths: %v", got)
		}
	}

	Clear(instance)
	calls = 0
	paths.Get(instance, body)
	if calls == 0 {
		t.Fatal("reused candidates from the previous request")
	}
}
