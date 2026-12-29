package sql_injection

import (
	"main/helpers"
	"strings"
	"testing"
)

func TestIsSQLCandidate(t *testing.T) {
	for _, tt := range []struct {
		input string
		want  bool
	}{
		{"User_ID42", false},
		{"\tUser_ID42 ", true},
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

func TestSQLCheckSkipsTrimmedInputs(t *testing.T) {
	const query = "select 'user_id42'"
	for _, raw := range []string{"", " ' ", "\tUser_ID42 "} {
		if isSQLCandidate(raw) && !skipSQLCheck(query, helpers.TrimInvisible(raw), len(query)) {
			t.Errorf("expected to skip %q", raw)
		}
	}
}

func TestNumericInputsReachSQLDetector(t *testing.T) {
	const query = "select * from users where id in (1, 2, 3) and phone = '123 456'"
	for _, input := range []string{"1, 2, 3", "123 456"} {
		if !isSQLCandidate(input) || skipSQLCheck(query, input, len(query)) {
			t.Errorf("expected the SQL detector to inspect %q", input)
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
