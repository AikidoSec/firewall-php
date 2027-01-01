package sql_injection

import (
	"main/context"
	"main/helpers"
	"strings"
	"testing"
)

func TestSQLCandidate(t *testing.T) {
	for _, tt := range []struct {
		input string
		want  bool
	}{
		{"User_ID42", false},
		{"1, 2, 3", false},
		{"123 456", false},
		{"item_1,2", true},
		{"1,2a", true},
		{"\tUser_ID42 ", true},
		{"O'Reilly", true},
		{"café", true},
		{strings.Repeat("a", maxSQLCandidateScanLength), false},
		{strings.Repeat("a", maxSQLCandidateScanLength+1), true},
	} {
		if got, ok := sqlCandidate(tt.input); ok != tt.want || (ok && got != tt.input) {
			t.Errorf("sqlCandidate(%q) = (%q, %v), want (%q, %v)", tt.input, got, ok, tt.input, tt.want)
		}
	}
}

func TestSQLCheckSkipsTrimmedInputs(t *testing.T) {
	const query = "select 'user_id42'"
	for _, raw := range []string{"", " ' ", "\tUser_ID42 "} {
		if input, ok := sqlCandidate(raw); ok && !skipSQLCheck(query, helpers.TrimInvisible(input), len(query)) {
			t.Errorf("expected to skip %q", raw)
		}
	}
}

func TestSkipSQLCheckForNumericLists(t *testing.T) {
	for _, tt := range []struct {
		input string
		want  bool
	}{
		{"1,2,3", true},
		{"1, 2, 3", true},
		{"123 456", true},
		{",1,,", true},
		{",,", false},
		{"1,\t2", false},
		{"1, 2.5", false},
		{"1, 2a", false},
		{"1_2,3", false},
		{strings.Repeat("1,", maxSQLCandidateScanLength/2) + "2", true},
	} {
		query := "select " + tt.input
		if got := skipSQLCheck(query, tt.input, len(query)); got != tt.want {
			t.Errorf("skipSQLCheck(%q) = %v, want %v", tt.input, got, tt.want)
		}
	}
}

func TestSQLQueriesReuseBodyCandidates(t *testing.T) {
	instance := context.LoadForUnitTests(map[string]string{"body": `{"id":"12345","email":"a@b.c"}`})
	defer context.UnloadForUnitTests()

	original := sqlInputs
	defer func() { sqlInputs = original }()
	calls := 0
	sqlInputs = context.NewInputCandidates(func(input string) (string, bool) {
		calls++
		return sqlCandidate(input)
	})

	CheckContextForSqlInjection(instance, "SELECT 1", "query", "mysql")
	first := calls
	CheckContextForSqlInjection(instance, "SELECT 2", "query", "mysql")
	if first == 0 || calls != first {
		t.Fatalf("expected one pass over inputs, got %d calls then %d more", first, calls-first)
	}
}

func TestSQLCandidateCanMatchALaterQuery(t *testing.T) {
	input := strings.Repeat("x", maxSQLCandidateScanLength) + "'"
	if _, ok := sqlCandidate(input); !ok {
		t.Fatal("large input was excluded from the request")
	}
	short := "select 1"
	if !skipSQLCheck(short, input, len(short)) {
		t.Fatal("expected to skip an input longer than the query")
	}
	long := "select '" + input + "'"
	if skipSQLCheck(long, input, len(long)) {
		t.Fatal("expected to inspect the input in the longer query")
	}
}
