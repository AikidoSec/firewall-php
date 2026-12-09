package grpc

import (
	"main/context"
	"main/globals"
	"main/ipc/protos"
	"main/utils"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestOverlappingEndpointPolicies(t *testing.T) {
	const path, grouped = "/items/42", "/items/:number"
	server := globals.NewServerData()
	setCloudConfig(server, &protos.CloudConfig{ConfigUpdatedAt: 1, Endpoints: []*protos.Endpoint{
		{Method: "GET", Route: grouped, RateLimiting: &protos.RateLimiting{Enabled: true}},
		{Method: "GET", Route: path, RateLimiting: &protos.RateLimiting{Enabled: true}},
		{Method: "*", Route: grouped, RateLimiting: &protos.RateLimiting{}, ForceProtectionOff: true},
		{Method: "GET", Route: "/items/43", RateLimiting: &protos.RateLimiting{}},
		{Method: "*", Route: "/items/44", RateLimiting: &protos.RateLimiting{Enabled: true}},
		{Method: "GET", Route: "/archive/*", RateLimiting: &protos.RateLimiting{}, ForceProtectionOff: true},
		{Method: "GET", Route: "/archive/42", RateLimiting: &protos.RateLimiting{Enabled: true}},
		{Method: "PATCH", Route: "/other/42", RateLimiting: &protos.RateLimiting{}, ForceProtectionOff: true},
	}})
	request := map[string]string{"method": "GET", "route": path}
	inst := context.LoadForUnitTests(request)
	defer context.UnloadForUnitTests()
	inst.SetCurrentServer(server)
	require.Equal(t, grouped, context.GetParsedRoute(inst))
	for _, tc := range []struct {
		method, path               string
		protectionOff, rateLimited bool
	}{
		{"GET", path, true, true},
		{"GET", "/items/43", true, true},
		{"POST", path, true, false},
		{"POST", "/items/44", true, true},
		{"GET", "/archive/42", true, true},
		{"POST", "/archive/42", false, false},
		{"PATCH", "/other/42", true, false},
		{"GET", "/other/42", false, false},
	} {
		request["method"], request["route"] = tc.method, tc.path
		context.Clear(inst)
		require.Equal(t, tc.protectionOff, context.IsEndpointProtectionTurnedOff(inst), tc)
		require.Equal(t, tc.rateLimited, context.IsEndpointRateLimitingEnabled(inst), tc)
	}
}

func TestEndpointIPAllowlistUnion(t *testing.T) {
	server := globals.NewServerData()
	rule := func(method, route string, ips ...string) *protos.Endpoint {
		return &protos.Endpoint{Method: method, Route: route, AllowedIPAddresses: ips, RateLimiting: &protos.RateLimiting{}}
	}
	setCloudConfig(server, &protos.CloudConfig{ConfigUpdatedAt: 1, Endpoints: []*protos.Endpoint{
		rule("GET", "/items/42", "192.0.2.1"),
		rule("GET", "/items/42", "192.0.2.42"),
		rule("GET", "/items/:number", "198.51.100.0/24"),
		rule("*", "/items/:number", "192.0.2.2"),
		rule("GET", "/items/*", "192.0.2.3"),
		rule("*", "/items/*", "2001:db8::1"),
		rule("GET", "/*"),
		rule("POST", "/items/42", "203.0.113.1"),
		rule("GET", "/empty"),
	}})
	request := map[string]string{"method": "GET"}
	inst := context.LoadForUnitTests(request)
	defer context.UnloadForUnitTests()
	inst.SetCurrentServer(server)
	for _, tc := range []struct {
		path, ip string
		want     int
	}{
		{"/items/42", "192.0.2.1", utils.Found},
		{"/items/42", "192.0.2.42", utils.Found},
		{"/items/42", "198.51.100.7", utils.Found},
		{"/items/42", "192.0.2.2", utils.Found},
		{"/items/42", "192.0.2.3", utils.Found},
		{"/items/42", "2001:db8::1", utils.Found},
		{"/items/42", "203.0.113.1", utils.NotFound},
		{"/items/43", "192.0.2.1", utils.NotFound},
		{"/empty", "192.0.2.1", utils.NoConfig},
	} {
		request["route"], request["remoteAddress"] = tc.path, tc.ip
		context.Clear(inst)
		require.Equal(t, tc.want, context.GetEndpointIpAllowed(inst), "%s from %s", tc.path, tc.ip)
	}
}

func TestSetCloudConfigIgnoresOlderOrRepeatedVersions(t *testing.T) {
	server := globals.NewServerData()
	setCloudConfig(server, &protos.CloudConfig{ConfigUpdatedAt: 2, Block: true})

	for _, version := range []int64{1, 2} {
		setCloudConfig(server, &protos.CloudConfig{ConfigUpdatedAt: version, Block: false})
		if server.CloudConfig.ConfigUpdatedAt != 2 || server.CloudConfig.Block != 1 {
			t.Fatalf("version %d replaced the current blocking policy", version)
		}
	}

	setCloudConfig(server, &protos.CloudConfig{ConfigUpdatedAt: 3, Block: false})
	if server.CloudConfig.ConfigUpdatedAt != 3 || server.CloudConfig.Block != 0 {
		t.Fatal("newer cloud config was not applied")
	}
}
