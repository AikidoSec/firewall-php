package context

import (
	"main/aikido_types"
	"main/globals"
	"main/instance"
	"main/utils"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestOverlappingWorkersApplyCustomRouteAllowlist(t *testing.T) {
	allowed, err := utils.BuildIpSet([]string{"8.8.8.8"})
	require.NoError(t, err)
	TestServer = globals.NewServerData()
	defer UnloadForUnitTests()
	TestServer.CloudConfig.Endpoints = map[aikido_types.EndpointKey][]aikido_types.EndpointData{
		{Method: "GET", Route: "/posts/:tenant"}: {{AllowedIPAddresses: allowed}},
	}
	request := map[string]string{"method": "GET", "route": "/posts/aikido-123", "remoteAddress": "1.1.1.1"}
	workers := []*instance.RequestProcessorInstance{LoadForUnitTests(request), LoadForUnitTests(request)}
	for _, worker := range workers {
		require.Equal(t, utils.NoConfig, GetEndpointIpAllowed(worker))
	}

	for _, worker := range workers {
		changed, err := RegisterParamMatcher(worker, "tenant", "aikido-{digits}")
		require.NoError(t, err)
		require.True(t, changed)
		require.Equal(t, utils.NotFound, GetEndpointIpAllowed(worker))
	}
}
