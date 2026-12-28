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
