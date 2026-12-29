package context

import (
	"main/utils"
	"testing"
)

func TestInputCandidates(t *testing.T) {
	instance := LoadForUnitTests(map[string]string{
		"body":  `{"file":"../notes.txt"}`,
		"query": `{"file":"safe.txt"}`,
	})
	defer UnloadForUnitTests()

	body := Source{"body", GetBodyParsedFlattened}
	query := Source{"query", GetQueryParsedFlattened}
	calls := 0
	keep := func(input string) bool {
		calls++
		return input == "../notes.txt"
	}

	for range 2 {
		if got := body.InputCandidates(instance, utils.Path_traversal, keep); len(got) != 1 || got[0] != "../notes.txt" {
			t.Fatalf("unexpected body candidates: %v", got)
		}
		if got := query.InputCandidates(instance, utils.Path_traversal, keep); len(got) != 0 {
			t.Fatalf("unexpected query candidates: %v", got)
		}
	}
	if calls != 4 {
		t.Fatalf("expected one check per key and value, got %d", calls)
	}

	reject := func(string) bool { return false }
	if got := body.InputCandidates(instance, utils.Sql_injection, reject); len(got) != 0 {
		t.Fatalf("another detector reused path traversal candidates: %v", got)
	}
}
