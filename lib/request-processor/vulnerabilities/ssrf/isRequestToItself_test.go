package ssrf

import (
	. "main/aikido_types"
	"main/context"
	"main/instance"
	"strconv"
	"testing"
)

func setupTestContext(serverURL string, trustProxy bool) (*instance.RequestProcessorInstance, func()) {
	testServer := &ServerData{}

	// Use the proper test context loader - it returns the mock instance with threadID set
	testInst := context.LoadForUnitTests(map[string]string{
		"url":        serverURL,
		"trustProxy": strconv.FormatBool(trustProxy),
	})

	// Set the server on the instance
	testInst.SetCurrentServer(testServer)

	// Return instance and cleanup function
	return testInst, func() {
		context.UnloadForUnitTests()
	}
}

func TestIsRequestToItself_ReturnsFalseIfHostnamesDifferent(t *testing.T) {
	instance, cleanup := setupTestContext("http://aikido.dev:4000", true)
	defer cleanup()

	result := IsRequestToItself(instance, "google.com", 4000)
	if result != false {
		t.Errorf("Expected false when hostnames are different, got %v", result)
	}
}

func TestIsRequestToItself_ReturnsFalseIfHostnamesDifferentHTTPS(t *testing.T) {
	instance, cleanup := setupTestContext("https://aikido.dev", true)
	defer cleanup()

	result := IsRequestToItself(instance, "google.com", 443)
	if result != false {
		t.Errorf("Expected false when hostnames are different (HTTPS), got %v", result)
	}
}

func TestIsRequestToItself_ReturnsFalseIfHostnamesDifferentWithCustomPort(t *testing.T) {
	instance, cleanup := setupTestContext("https://aikido.dev:4000", true)
	defer cleanup()

	result := IsRequestToItself(instance, "google.com", 443)
	if result != false {
		t.Errorf("Expected false when hostnames are different (custom port), got %v", result)
	}
}

func TestIsRequestToItself_ReturnsTrueIfServerDoesRequestToItself(t *testing.T) {
	tests := []struct {
		serverURL        string
		outboundHostname string
		outboundPort     uint32
		description      string
	}{
		{
			serverURL:        "https://aikido.dev",
			outboundHostname: "aikido.dev",
			outboundPort:     443,
			description:      "HTTPS to HTTPS same port",
		},
		{
			serverURL:        "http://aikido.dev:4000",
			outboundHostname: "aikido.dev",
			outboundPort:     4000,
			description:      "HTTP custom port to same custom port",
		},
		{
			serverURL:        "http://aikido.dev",
			outboundHostname: "aikido.dev",
			outboundPort:     80,
			description:      "HTTP to HTTP default port",
		},
		{
			serverURL:        "https://aikido.dev:4000",
			outboundHostname: "aikido.dev",
			outboundPort:     4000,
			description:      "HTTPS custom port to same custom port",
		},
	}

	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			instance, cleanup := setupTestContext(tt.serverURL, true)
			defer cleanup()

			result := IsRequestToItself(instance, tt.outboundHostname, tt.outboundPort)
			if result != true {
				t.Errorf("Expected true for %s, got %v", tt.description, result)
			}
		})
	}
}

func TestIsRequestToItself_ReturnsTrueForSpecialCaseHTTPHTTPS(t *testing.T) {
	tests := []struct {
		serverURL        string
		outboundHostname string
		outboundPort     uint32
		description      string
	}{
		{
			serverURL:        "http://aikido.dev",
			outboundHostname: "aikido.dev",
			outboundPort:     443,
			description:      "HTTP (port 80) to HTTPS (port 443)",
		},
		{
			serverURL:        "https://aikido.dev",
			outboundHostname: "aikido.dev",
			outboundPort:     80,
			description:      "HTTPS (port 443) to HTTP (port 80)",
		},
	}

	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			instance, cleanup := setupTestContext(tt.serverURL, true)
			defer cleanup()

			result := IsRequestToItself(instance, tt.outboundHostname, tt.outboundPort)
			if result != true {
				t.Errorf("Expected true for special case %s, got %v", tt.description, result)
			}
		})
	}
}

func TestIsRequestToItself_ReturnsFalseIfTrustProxyIsFalse(t *testing.T) {
	tests := []struct {
		serverURL        string
		outboundHostname string
		outboundPort     uint32
		description      string
	}{
		{
			serverURL:        "https://aikido.dev",
			outboundHostname: "aikido.dev",
			outboundPort:     443,
			description:      "Same hostname and port but trust proxy disabled",
		},
		{
			serverURL:        "http://aikido.dev",
			outboundHostname: "aikido.dev",
			outboundPort:     80,
			description:      "Same hostname and port (HTTP) but trust proxy disabled",
		},
	}

	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			instance, cleanup := setupTestContext(tt.serverURL, false) // Trust proxy is false
			defer cleanup()

			result := IsRequestToItself(instance, tt.outboundHostname, tt.outboundPort)
			if result != false {
				t.Errorf("Expected false when trust proxy is disabled for %s, got %v", tt.description, result)
			}
		})
	}
}

func TestIsRequestToItselfUsesCurrentRequestProxyTrust(t *testing.T) {
	requestInstance, cleanup := setupTestContext("http://aikido.dev:4000", true)
	defer cleanup()

	for _, trustProxy := range []bool{true, false, true} {
		context.TestContext["trustProxy"] = strconv.FormatBool(trustProxy)
		context.Clear(requestInstance)
		if got := IsRequestToItself(requestInstance, "aikido.dev", 4000); got != trustProxy {
			t.Fatalf("trust proxy %v: request to itself = %v", trustProxy, got)
		}
	}
}

func TestIsRequestToItselfRequiresTrustedProxyPeer(t *testing.T) {
	for _, testCase := range []struct {
		config, peer string
		trusted      bool
	}{
		{"10.0.0.0/8", "10.0.0.1", true},
		{"10.0.0.0/8", "8.8.8.8", false},
		{"10.0.0.0/8", "", false},
		{"10.0.0.0/8", "not-an-ip", false},
		{"2", "10.0.0.1", true},
		{"invalid", "10.0.0.1", false},
	} {
		t.Run(testCase.config+"/"+testCase.peer, func(t *testing.T) {
			requestInstance, cleanup := setupTestContext("https://aikido.dev", true)
			defer cleanup()
			context.TestContext["trustProxy"] = testCase.config
			context.TestContext["remoteAddress"] = testCase.peer
			if got := IsRequestToItself(requestInstance, "aikido.dev", 443); got != testCase.trusted {
				t.Fatalf("request to itself = %v, expected %v", got, testCase.trusted)
			}
		})
	}
}
