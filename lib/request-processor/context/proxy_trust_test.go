package context

import (
	"main/globals"
	"main/instance"
	"testing"
)

func TestProxyTrustChangesBetweenRequestsSharingOneServer(t *testing.T) {
	for _, firstRead := range []string{"IP", "proxy trust"} {
		t.Run(firstRead, func(t *testing.T) {
			requestInstance := LoadForUnitTests(map[string]string{"clientIpHeader": "8.8.8.8"})
			defer UnloadForUnitTests()
			requestInstance.SetCurrentServer(globals.NewServerData())

			callback := GetContext(requestInstance).Callback
			callbackCalls := 0
			GetContext(requestInstance).Callback = func(processor *instance.RequestProcessorInstance, contextID int, maxBytes ...int64) string {
				callbackCalls++
				return callback(processor, contextID, maxBytes...)
			}

			for _, testCase := range []struct {
				trustProxy, peer, ip string
				trusted              bool
			}{
				{"true", "9.9.9.9", "8.8.8.8", true},
				{"false", "9.9.9.9", "9.9.9.9", false},
				{"9.9.9.0/24", "9.9.9.9", "8.8.8.8", true},
				{"9.9.9.0/24", "7.7.7.7", "7.7.7.7", false},
				{"9.9.9.0/24", "9.9.9.9", "8.8.8.8", true},
				{"10.0.0.0/8", "9.9.9.9", "9.9.9.9", false},
				{"1", "9.9.9.9", "8.8.8.8", true},
				{"2", "9.9.9.9", "9.9.9.9", true},
				{"", "9.9.9.9", "9.9.9.9", false},
				{"true", "9.9.9.9", "8.8.8.8", true},
			} {
				TestContext["trustProxy"] = testCase.trustProxy
				TestContext["remoteAddress"] = testCase.peer
				Clear(requestInstance)
				if firstRead == "proxy trust" {
					IsBehindTrustedProxy(requestInstance)
				}
				if ip := GetIp(requestInstance); ip != testCase.ip {
					t.Fatalf("trust proxy %q, peer %q: got IP %q, expected %q", testCase.trustProxy, testCase.peer, ip, testCase.ip)
				}
				callsAfterIp := callbackCalls
				if trusted := IsBehindTrustedProxy(requestInstance); trusted != testCase.trusted {
					t.Fatalf("trust proxy %q, peer %q: got trusted %v, expected %v", testCase.trustProxy, testCase.peer, trusted, testCase.trusted)
				}
				GetIp(requestInstance)
				if callbackCalls != callsAfterIp {
					t.Fatal("IP or proxy trust was fetched again in the same request")
				}
			}
		})
	}
}
