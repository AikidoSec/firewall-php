package context

import (
	"encoding/base64"
	"reflect"
	"strings"
	"testing"

	"main/helpers"
	"main/instance"
	"main/utils"
)

func TestBodyIndexMatchesParsedBody(t *testing.T) {
	jwt := "header." + base64.RawURLEncoding.EncodeToString([]byte(`{"claim":"nested value"}`)) + ".sig"
	for _, tc := range []struct {
		name   string
		body   string
		direct bool
	}{
		{"object", `{"outer":{"records":[{"id":"one"},{"id":"two"}]},"x":"` + jwt + `","escaped\u0020key":"a\nb"}`, true},
		{"flat array", `{"arr":["a",2,true,false,null,"b"]}`, true},
		{"nested array", `["before",["inner","values"],"after"]`, true},
		{"object in array", `["before",{"key":"value"},"after"]`, true},
		{"mixed array", ` [[],{},null,false,true,4.50e+07,-0,9007199254740993,"text",["nested","list"]] `, true},
		{"empty keys and array entries", `{"":{"":[""]},"zero":[],"empty":{}}`, true},
		{"large exponent", `{"number":-1e9999}`, true},
		{"large body", `{"text":"` + strings.Repeat("x", 1024*1024) + `"}`, true},
		{"duplicate key", `{"name":"old","na\u006de":"new"}`, false},
		{"invalid encoding", "{\"key\":\"\xff\"}", false},
		{"trailing data", `{"key":"discard"} trailing`, false},
		{"truncated array", `{"x":["drop",`, false},
		{"form", "name=hello&color=red", false},
		{"depth limit", strings.Repeat("[", 1025) + `"deep"` + strings.Repeat("]", 1025), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			parsed := utils.ParseBody(tc.body)
			want := helpers.ExtractStringsFromUserInput(parsed)
			for _, parsedFirst := range []bool{false, true} {
				inst := LoadForUnitTests(nil)
				ctx := GetContext(inst)
				calls := 0
				ctx.Callback = func(*instance.RequestProcessorInstance, int) string {
					calls++
					return tc.body
				}
				if parsedFirst {
					Body.Parsed(inst)
				}
				got := Body.inputs(inst).paths
				if !reflect.DeepEqual(got, want) {
					t.Fatalf("got index %v, want %v", got, want)
				}
				if !parsedFirst && (ctx.inputs[Body].parsed == nil) != tc.direct {
					t.Fatalf("unexpected parsed-body cache after indexing")
				}
				if ctx.inputs[Body].raw == nil || *ctx.inputs[Body].raw != tc.body {
					t.Fatal("expected the original request body in the cache")
				}
				if !reflect.DeepEqual(Body.Parsed(inst), parsed) || !reflect.DeepEqual(Body.inputs(inst).paths, want) || calls != 1 {
					t.Fatalf("inconsistent cached body or callback count %d", calls)
				}
				UnloadForUnitTests()
			}
		})
	}
}
