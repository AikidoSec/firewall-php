package context

import (
	"main/globals"
	"main/instance"
	"strconv"
	"testing"
)

func TestProxyTrustChangesBetweenRequestsSharingOneServer(t *testing.T) {
	requestInstance := LoadForUnitTests(map[string]string{
		"remoteAddress":  "9.9.9.9",
		"clientIpHeader": "8.8.8.8",
	})
	defer UnloadForUnitTests()
	requestInstance.SetCurrentServer(globals.NewServerData())

	callback := GetContext(requestInstance).Callback
	callbackCalls := 0
	GetContext(requestInstance).Callback = func(processor *instance.RequestProcessorInstance, contextID int) string {
		callbackCalls++
		return callback(processor, contextID)
	}

	for _, testCase := range []struct {
		trustProxy bool
		ip         string
	}{
		{true, "8.8.8.8"},
		{false, "9.9.9.9"},
		{true, "8.8.8.8"},
	} {
		TestContext["trustProxy"] = strconv.FormatBool(testCase.trustProxy)
		Clear(requestInstance)
		if ip := GetIp(requestInstance); ip != testCase.ip {
			t.Fatalf("trust proxy %v: got IP %q, expected %q", testCase.trustProxy, ip, testCase.ip)
		}
		callsAfterIp := callbackCalls
		if trustProxy := GetTrustProxy(requestInstance); trustProxy != testCase.trustProxy {
			t.Fatalf("got trust proxy %v, expected %v", trustProxy, testCase.trustProxy)
		}
		if callbackCalls != callsAfterIp {
			t.Fatal("trust proxy was fetched again in the same request")
		}
	}
}
