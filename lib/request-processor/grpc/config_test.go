package grpc

import (
	"main/context"
	"main/globals"
	"main/ipc/protos"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestEndpointPolicyPrefersRequestPath(t *testing.T) {
	const path, grouped = "/records/00000000+0001", "/records/:id"
	server := globals.NewServerData()
	setCloudConfig(server, &protos.CloudConfig{ConfigUpdatedAt: 1, Endpoints: []*protos.Endpoint{
		{Method: "GET", Route: grouped, RateLimiting: &protos.RateLimiting{Enabled: true}},
		{Method: "GET", Route: path, RateLimiting: &protos.RateLimiting{}, ForceProtectionOff: true},
		{Method: "*", Route: path, RateLimiting: &protos.RateLimiting{Enabled: true}},
		{Method: "*", Route: grouped, RateLimiting: &protos.RateLimiting{}, ForceProtectionOff: true},
		{Method: "PATCH", Route: grouped, RateLimiting: &protos.RateLimiting{}, ForceProtectionOff: true},
	}})
	request := map[string]string{}
	inst := context.LoadForUnitTests(request)
	defer context.UnloadForUnitTests()
	inst.SetCurrentServer(server)
	for _, tc := range []struct {
		method, path               string
		protectionOff, rateLimited bool
	}{
		{"GET", path, true, false},
		{"GET", "/records/00000000-M002", false, true},
		{"POST", path, false, true},
		{"POST", "/records/00000000-M002", true, false},
		{"PATCH", path, true, false},
	} {
		request["method"], request["route"] = tc.method, tc.path
		context.Clear(inst)
		require.Equal(t, grouped, context.GetParsedRoute(inst))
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
