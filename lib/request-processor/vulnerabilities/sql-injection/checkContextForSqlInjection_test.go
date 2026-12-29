package sql_injection

import (
	"strings"
	"testing"
)

func TestIsSQLCandidate(t *testing.T) {
	for _, tt := range []struct {
		input string
		want  bool
	}{
		{"", false},
		{" ' ", false},
		{"\tUser_ID42 ", false},
		{"O'Reilly", true},
		{"café", true},
		{strings.Repeat("a", maxSQLCandidateScanLength), false},
		{strings.Repeat("a", maxSQLCandidateScanLength+1), true},
	} {
		if got := isSQLCandidate(tt.input); got != tt.want {
			t.Errorf("isSQLCandidate(%q) = %v, want %v", tt.input, got, tt.want)
		}
	}
}

func TestSQLCandidateCanMatchALaterQuery(t *testing.T) {
	input := strings.Repeat("x", maxSQLCandidateScanLength) + "'"
	if !isSQLCandidate(input) {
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
