package sql_injection

import (
	"main/context"
	"main/helpers"
	"main/utils"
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

	CheckContextForSqlInjection(instance, "SELECT 1", "query", "mysql")
	ctx := context.GetContext(instance)
	if ctx.BodyParsedFlattened == nil {
		t.Fatal("first query did not load the body inputs")
	}

	// Clear only the body index so a second pass over the inputs would rebuild it.
	ctx.BodyParsedFlattened = nil
	CheckContextForSqlInjection(instance, "SELECT 2", "query", "mysql")
	if ctx.BodyParsedFlattened != nil {
		t.Fatal("second query reloaded the body inputs")
	}
}

func TestSQLQueryCacheIsRequestScoped(t *testing.T) {
	instance := context.LoadForUnitTests(map[string]string{"body": `{"email":"a@b.c"}`})
	defer context.UnloadForUnitTests()

	const query = "SELECT 'other@example.com'"
	key := sqlQuery{query, int(utils.MySQL)}
	CheckContextForSqlInjection(instance, query, "query", "mysql")
	ctx := context.GetContext(instance)
	if !sqlCache.For(instance).Missed(key) {
		t.Fatal("expected to cache the query without matching inputs")
	}

	context.Clear(instance)
	context.TestContext["body"] = `{"email":"other@example.com"}`
	CheckContextForSqlInjection(instance, query, "query", "mysql")
	if ctx.BodyParsedFlattened == nil {
		t.Fatal("the query should be checked against the new request's inputs")
	}
	if !sqlCache.For(instance).Missed(key) {
		t.Fatal("a matching input should still allow caching when no attack was reported")
	}
}

func TestSQLCacheSeparatesDialects(t *testing.T) {
	instance := context.LoadForUnitTests(nil)
	defer context.UnloadForUnitTests()

	const sql = "SELECT 1"
	cache := sqlCache.For(instance)
	cache.RememberMiss(sqlQuery{sql, int(utils.MySQL)})
	CheckContextForSqlInjection(instance, sql, "query", "postgres")
	if !cache.Missed(sqlQuery{sql, int(utils.PostgreSQL)}) {
		t.Fatal("PostgreSQL reused a MySQL result")
	}
}

func TestCachedSQLQuerySkipsInputSearch(t *testing.T) {
	instance := context.LoadForUnitTests(map[string]string{"body": `{"email":"a@b.c"}`})
	defer context.UnloadForUnitTests()

	ctx := context.GetContext(instance)
	sqlCache.For(instance).RememberMiss(sqlQuery{"SELECT 1", int(utils.MySQL)})
	CheckContextForSqlInjection(instance, "SELECT 1", "query", "mysql")
	if ctx.BodyParsedFlattened != nil {
		t.Fatal("a cached query should not load the body")
	}
}

func TestSQLQueryCacheLengthLimit(t *testing.T) {
	instance := context.LoadForUnitTests(nil)
	defer context.UnloadForUnitTests()

	query := strings.Repeat("x", maxCachedSQLQueryLength)
	CheckContextForSqlInjection(instance, query, "query", "mysql")
	if !sqlCache.For(instance).Missed(sqlQuery{query, int(utils.MySQL)}) {
		t.Fatal("query at the length limit was not cached")
	}
	CheckContextForSqlInjection(instance, query+"x", "query", "mysql")
	if sqlCache.For(instance).Missed(sqlQuery{query + "x", int(utils.MySQL)}) {
		t.Fatal("oversized query was cached")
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
