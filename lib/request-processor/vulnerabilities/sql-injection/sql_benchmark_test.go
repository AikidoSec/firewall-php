package sql_injection

import (
	"fmt"
	"main/context"
	"strconv"
	"testing"
)

func BenchmarkSQLInputCandidates(b *testing.B) {
	inputs := make(map[string]string, 5000)
	for i := range 2500 {
		id := strconv.Itoa(10000 + i)
		inputs[id] = ""
		inputs["user"+id+"@example.com"] = ""
	}
	queries := make([]string, 20)
	for i := range queries {
		queries[i] = fmt.Sprintf("SELECT email FROM users WHERE id = %d", i+1)
	}

	instance := context.LoadForUnitTests(nil)
	defer context.UnloadForUnitTests()
	for _, n := range []int{1, 5, 10, 20} {
		b.Run(fmt.Sprintf("%d_queries", n), func(b *testing.B) {
			for b.Loop() {
				context.Clear(instance)
				context.GetContext(instance).BodyParsedFlattened = &inputs
				for _, query := range queries[:n] {
					if CheckContextForSqlInjection(instance, query, "query", "mysql") != nil {
						b.Fatal("unexpected detection")
					}
				}
			}
		})
	}
}
