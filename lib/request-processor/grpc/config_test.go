package grpc

import (
	"main/context"
	"main/globals"
	"main/ipc/protos"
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
