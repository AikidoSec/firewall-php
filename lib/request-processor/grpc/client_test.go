package grpc

import (
	"context"
	"io"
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
	"google.golang.org/protobuf/proto"
)

type subscriptionAgent struct {
	protos.AikidoClient
	requests []*protos.Config
	stream   *testConfigStream
}

func (a *subscriptionAgent) SubscribeCloudConfig(ctx context.Context, req *protos.Config, _ ...grpc.CallOption) (grpc.ServerStreamingClient[protos.CloudConfig], error) {
	a.requests = append(a.requests, req)
	a.stream = &testConfigStream{ctx: ctx, snapshots: make(chan *protos.CloudConfig, 1)}
	return a.stream, nil
}

type testConfigStream struct {
	grpc.ServerStreamingClient[protos.CloudConfig]
	ctx       context.Context
	snapshots chan *protos.CloudConfig
}

func (s *testConfigStream) Recv() (*protos.CloudConfig, error) {
	select {
	case cfg, ok := <-s.snapshots:
		if !ok {
			return nil, io.EOF
		}
		return cfg, nil
	case <-s.ctx.Done():
		return nil, s.ctx.Err()
	}
}

func TestSiteSharesSubscriptionAndResubscribesAfterDisconnect(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		agent := &subscriptionAgent{}
		c := &configClient{agent: agent, ctx: ctx, env: aikido_types.EnvironmentConfigData{ServerPID: 42}}
		site := globals.NewServerData()
		site.AikidoConfig = aikido_types.AikidoConfigData{Token: "AIK_TEST", PlatformName: "fpm-fcgi", Packages: map[string]string{"app/example": "1.2.3"}}

		started := make(chan struct{}, 2)
		for range 2 {
			go func() { c.syncSite(site); started <- struct{}{} }()
		}
		synctest.Wait()
		require.Len(t, agent.requests, 1)
		require.Empty(t, started)
		agent.stream.snapshots <- &protos.CloudConfig{}
		synctest.Wait()
		require.Len(t, started, 2)
		require.Equal(t, utils.NoConfig, utils.GetBlockingMode(site))
		agent.stream.snapshots <- &protos.CloudConfig{ConfigUpdatedAt: 2, Block: true}
		synctest.Wait()
		time.Sleep(time.Minute)
		require.EqualValues(t, 2, site.CloudConfig.ConfigUpdatedAt)
		require.Len(t, agent.requests, 1)

		close(agent.stream.snapshots)
		synctest.Wait()
		require.Equal(t, 1, site.CloudConfig.Block)
		time.Sleep(configReconnectDelay)
		synctest.Wait()
		require.Len(t, agent.requests, 2)
		req := agent.requests[1]
		require.Equal(t, site.AikidoConfig.Token, req.Token)
		require.Equal(t, site.AikidoConfig.PlatformName, req.PlatformName)
		require.Equal(t, c.env.ServerPID, req.ServerPid)
		require.Equal(t, site.AikidoConfig.Packages, req.Packages)
		agent.stream.snapshots <- &protos.CloudConfig{}
		synctest.Wait()
		require.EqualValues(t, 2, site.CloudConfig.ConfigUpdatedAt)
		require.Equal(t, 1, utils.GetBlockingMode(site))
		agent.stream.snapshots <- &protos.CloudConfig{ConfigUpdatedAt: 4}
		synctest.Wait()
		require.EqualValues(t, 4, site.CloudConfig.ConfigUpdatedAt)
		require.Zero(t, site.CloudConfig.Block)
		cancel()
		time.Sleep(time.Minute)
		require.Len(t, agent.requests, 2)
	})
}

type largeCloudConfigServer struct {
	protos.UnimplementedAikidoServer
	config *protos.CloudConfig
}

func (s *largeCloudConfigServer) SubscribeCloudConfig(_ *protos.Config, stream grpc.ServerStreamingServer[protos.CloudConfig]) error {
	if err := stream.Send(s.config); err != nil {
		return err
	}
	<-stream.Context().Done()
	return stream.Context().Err()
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
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	c := &configClient{agent: protos.NewAikidoClient(connection), ctx: ctx}
	worker := globals.NewServerData()
	worker.AikidoConfig.Token = "AIK_LARGE_CONFIG_TEST"
	c.syncSite(worker)
	require.Equal(t, int64(1), worker.CloudConfig.ConfigUpdatedAt)
	require.Equal(t, 1, worker.CloudConfig.Block)
	blocked, _ := utils.IsIpBlocked(nil, worker, "198.51.100.42")
	require.True(t, blocked, "the geo rule must be enforced after receiving the large config")
	monitored, _ := utils.IsIpMonitored(nil, worker, "2001:db8::1")
	require.True(t, monitored, "the large list must also be applied")
}
