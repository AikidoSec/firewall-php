package ssrf

import (
	"main/context"
	"testing"
)

func TestCheckContextForSSRF(t *testing.T) {
	instance := context.LoadForUnitTests(map[string]string{
		"query": `{"target":"http://127.0.0.1:8081/"}`,
	})
	t.Cleanup(context.UnloadForUnitTests)

	result := CheckContextForSSRF(instance, "127.0.0.1", 8081, "curl_exec")
	if result == nil || result.Source != "query" || result.PathToPayload != ".target" {
		t.Fatalf("expected a match for the target query parameter, got %#v", result)
	}

	if result := CheckContextForSSRF(instance, "invalid host", 8081, "curl_exec"); result != nil {
		t.Fatalf("expected no match for an invalid hostname, got %#v", result)
	}
}

func TestSSRFReusesHostnamesAcrossDestinations(t *testing.T) {
	instance := context.LoadForUnitTests(map[string]string{
		"query": `{"target":" 127.0.0.1:8443/path "}`,
	})
	t.Cleanup(context.UnloadForUnitTests)

	if got := CheckContextForSSRF(instance, "example.org", 443, "curl_exec"); got != nil {
		t.Fatalf("unexpected match for a different host: %+v", got)
	}

	ctx := context.GetContext(instance)
	if ctx.QueryParsedFlattened == nil {
		t.Fatal("first check did not load the query inputs")
	}
	ctx.QueryParsedFlattened = nil

	if got := CheckContextForSSRF(instance, "127.0.0.1", 443, "curl_exec"); got != nil {
		t.Fatalf("unexpected match for a different port: %+v", got)
	}
	if ctx.QueryParsedFlattened != nil {
		t.Fatal("second check reloaded the query inputs")
	}

	got := CheckContextForSSRF(instance, "127.0.0.1", 8443, "curl_exec")
	if got == nil || got.Payload != " 127.0.0.1:8443/path " || got.PathToPayload != ".target" {
		t.Fatalf("expected a match with the original input and path, got %+v", got)
	}
}
