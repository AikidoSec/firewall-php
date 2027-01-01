package sql_injection

import (
	"fmt"
	"main/context"
	"slices"
	"strconv"
	"testing"
)

func BenchmarkSQLInputCache(b *testing.B) {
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
	run := func(name string, statements []string) {
		b.Run(name, func(b *testing.B) {
			for b.Loop() {
				context.Clear(instance)
				context.GetContext(instance).BodyParsedFlattened = &inputs
				for _, query := range statements {
					if CheckContextForSqlInjection(instance, query, "query", "mysql") != nil {
						b.Fatal("unexpected detection")
					}
				}
			}
		})
	}
	for _, n := range []int{1, 5, 10, 20} {
		run(fmt.Sprintf("%d_queries", n), queries[:n])
	}
	run("20_queries_5_distinct", slices.Repeat(queries[:5], 4))
}
