package grpc

import (
	"context"
	"main/aikido_types"
	"main/globals"
	"main/ipc/protos"
	"main/utils"
	"net"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
)

type registrationClient struct {
	protos.AikidoClient
	pollErr         error
	successfulPolls int
	configs         []*protos.Config
	packages        []*protos.Packages
}

func (c *registrationClient) GetCloudConfig(context.Context, *protos.CloudConfigUpdatedAt, ...grpc.CallOption) (*protos.CloudConfig, error) {
	if c.pollErr != nil {
		return nil, c.pollErr
	}
	c.successfulPolls++
	return &protos.CloudConfig{}, nil
}

func (c *registrationClient) OnConfig(_ context.Context, req *protos.Config, _ ...grpc.CallOption) (*protos.Empty, error) {
	c.configs = append(c.configs, req)
	c.pollErr = nil
	return &protos.Empty{}, nil
}

func (c *registrationClient) OnPackages(_ context.Context, req *protos.Packages, _ ...grpc.CallOption) (*protos.Empty, error) {
	c.packages = append(c.packages, req)
	return &protos.Empty{}, nil
}

func TestBackgroundPollRestoresMissingRegistration(t *testing.T) {
	previousClient := client
	agent := &registrationClient{}
	client = agent
	t.Cleanup(func() { client = previousClient })
	previousEnv := globals.EnvironmentConfig
	globals.EnvironmentConfig.ServerPID = 42
	globals.EnvironmentConfig.RequestProcessorPID = 123
	t.Cleanup(func() { globals.EnvironmentConfig = previousEnv })

	config := aikido_types.AikidoConfigData{Token: "AIK_RECOVERY", PlatformName: "fpm-fcgi", Packages: map[string]string{"app/example": "1.2.3"}}
	worker := globals.GetOrCreateServer(config.Token, config)
	t.Cleanup(func() { delete(globals.Servers, config.Token) })
	worker.CloudConfig.ConfigUpdatedAt = 42
	worker.CloudConfig.Block = 1

	for _, code := range []codes.Code{codes.OK, codes.Canceled, codes.DeadlineExceeded, codes.Unavailable} {
		agent.pollErr = status.Error(code, "config poll")
		RefreshCloudConfigForAllServers(time.Second)
	}
	require.Empty(t, agent.configs)
	require.Equal(t, 1, agent.successfulPolls)

	agent.pollErr = status.Error(codes.NotFound, "server not found")
	require.ErrorIs(t, RefreshCloudConfig(worker, time.Second), agent.pollErr)
	require.Empty(t, agent.configs)
	require.Empty(t, agent.packages)

	synctest.Test(t, func(t *testing.T) {
		StartCloudConfigRoutine()
		defer stopCloudConfigRoutine()
		time.Sleep(workerConfigPollInterval)
		synctest.Wait()
		require.Len(t, agent.packages, 1)
		time.Sleep(workerConfigPollInterval)
		synctest.Wait()
	})

	require.Len(t, agent.configs, 1)
	require.Equal(t, config.Token, agent.configs[0].Token)
	require.Equal(t, config.PlatformName, agent.configs[0].PlatformName)
	require.Equal(t, globals.EnvironmentConfig.ServerPID, agent.configs[0].ServerPid)
	require.Equal(t, globals.EnvironmentConfig.RequestProcessorPID, agent.configs[0].RequestProcessorPid)
	require.Equal(t, 2, agent.successfulPolls)
	require.EqualValues(t, 42, worker.CloudConfig.ConfigUpdatedAt)
	require.Equal(t, 1, worker.CloudConfig.Block)
	require.Len(t, agent.packages, 1)
	require.Equal(t, config.Token, agent.packages[0].Token)
	require.Equal(t, globals.EnvironmentConfig.ServerPID, agent.packages[0].ServerPid)
	require.Equal(t, config.Packages, agent.packages[0].Packages)
}

type largeCloudConfigServer struct {
	protos.UnimplementedAikidoServer
	config *protos.CloudConfig
}

func (s *largeCloudConfigServer) GetCloudConfig(context.Context, *protos.CloudConfigUpdatedAt) (*protos.CloudConfig, error) {
	return s.config, nil
}

func TestClientReceivesAndAppliesLargeCloudConfig(t *testing.T) {
	ips := make([]string, 300000)
	for i := range ips {
		ips[i] = "2001:0db8:0000:0000:0000:0000:0000:0001/128"
	}
	config := &protos.CloudConfig{
		ConfigUpdatedAt: 1,
		Block:           true,
		BlockedIps: map[string]*protos.IpList{
			"geoip/test": {Description: "Geo restrictions", Ips: []string{"198.51.100.0/24"}},
		},
		MonitoredIps: map[string]*protos.IpList{"large-list": {Ips: ips}},
	}
	require.Greater(t, proto.Size(config), 10*1024*1024)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })
	transport := grpc.NewServer(grpc.MaxSendMsgSize(maxMessageSize))
	protos.RegisterAikidoServer(transport, &largeCloudConfigServer{config: config})
	go transport.Serve(listener)
	t.Cleanup(transport.Stop)
	connection, err := dialAgent(listener.Addr().String())
	require.NoError(t, err)
	t.Cleanup(func() { _ = connection.Close() })
	previousClient := client
	client = protos.NewAikidoClient(connection)
	t.Cleanup(func() { client = previousClient })

	worker := globals.NewServerData()
	worker.AikidoConfig.Token = "AIK_LARGE_CONFIG_TEST"
	require.NoError(t, RefreshCloudConfig(worker, 10*time.Second))
	require.Equal(t, int64(1), worker.CloudConfig.ConfigUpdatedAt)
	require.Equal(t, 1, worker.CloudConfig.Block)
	blocked, _ := utils.IsIpBlocked(nil, worker, "198.51.100.42")
	require.True(t, blocked, "the geo rule must be enforced after receiving the large config")
	monitored, _ := utils.IsIpMonitored(nil, worker, "2001:db8::1")
	require.True(t, monitored, "the large list must also be applied")
}
