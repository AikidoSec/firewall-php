package ssrf

import (
	"main/helpers"
	"testing"
)

func TestFindHostnameInUserInput(t *testing.T) {
	tests := []struct {
		userInput string
		hostname  string
		port      uint32
		expected  bool
	}{
		{"https://m%C3%BCnchen.de", "münchen.de", 0, true},
		{"https://münchen.de", "xn--mnchen-3ya.de", 0, true},
		{"https://xn--mnchen-3ya.de", "münchen.de", 0, true},
		{"hTTps://lOcalhosT:8081", "Localhost", 8081, true},
		{"MÜNCHEN.DE", "münchen.de", 0, true},
		{"HTTP://localhost", "loCalhost", 0, true},
		{"http://LOCALHOST", "loCalhOst", 0, true},
		{"", "", 0, false},
		{"", "example.com", 0, false},
		{"http://example.com", "", 0, false},
		{"http://localhost", "localhost", 0, true},
		{"http://localhost", "localhost", 0, true},
		{"http://localhost/path", "localhost", 0, true},
		//{"http:/localhost", "localhost", 0, true},
		//{"http:localhost", "localhost", 0, true},
		//{"http:/localhost/path/path", "localhost", 0, true},
		{"localhost/path/path", "localhost", 0, true},
		{"ftp://localhost", "localhost", 0, true},
		{"localhost", "localhost", 0, true},
		{"http://", "localhost", 0, false},
		{"localhost", "localhost localhost", 0, false},
		{"http://169.254.169.254/latest/meta-data/", "169.254.169.254", 0, true},
		{"http://2130706433", "2130706433", 0, true},
		{"http://127.1", "127.1", 0, true},
		{"http://127.0.1", "127.0.1", 0, true},
		{"http://localhost", "localhost", 8080, false},
		{"http://localhost:8080", "localhost", 8080, true},
		{"http://localhost:8080", "localhost", 0, true},
		{"http://localhost:8080", "localhost", 4321, false},
		{"https://example.com", "example.com", 443, true},
		{"https://example.com", "example.com", 80, false},
		{"example.org/path", "example.org", 80, true},
		{"example.org/path", "example.org", 443, true},
		{"example.org/path", "example.org", 8443, false},
		{"example.org:8443/path", "example.org", 8443, true},
		{"example.org:80/path", "example.org", 443, false},
		{"example.org:0/path", "example.org", 80, false},
		{"my-site.example.org/path", "my-site.example.org", 443, true},
		{"https://example.com", "google.com", 443, false},
		{"http://wikipedia.com", "wikipedia.com", 80, true},
		{"http://aikido.dev:9090/", "aikido.dev", 9090, true},
		{"php://filter/resource=http://127.0.0.1:8081/resource=https://example.com", "127.0.0.1", 8081, true},
		{"php://filter/resource=php://filter/resource=http://127.0.0.1:8081/resource=https://example.com", "127.0.0.1", 8081, true},
		{"php://filter/resource=http://127.0.0.1:8081/resource=https://example.com", "example.com", 0, false},
	}

	for _, test := range tests {
		host := helpers.TryParseURL("http://" + test.hostname)
		candidate, ok := ssrfCandidate(test.userInput)
		result := host != nil && ok && candidate.matches(host.Hostname(), test.port)
		if result != test.expected {
			t.Errorf("For input '%s' and hostname '%s' with port %d, expected %v but got %v",
				test.userInput, test.hostname, test.port, test.expected, result)
		}
	}
}
