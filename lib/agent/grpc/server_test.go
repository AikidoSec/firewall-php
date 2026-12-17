package grpc

import (
	"context"
	"fmt"
	. "main/aikido_types"
	"main/cloud"
	"main/constants"
	"main/globals"
	"main/ipc/protos"
	"main/log"
	"main/server_utils"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/protobuf/proto"
)

func TestRegistrationReusesCachedCloudPolicy(t *testing.T) {
	log.Init()
	t.Cleanup(log.Uninit)
	var polls, downloads, lists atomic.Int32
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case constants.ConfigUpdatedAtAPI:
			polls.Add(1)
			fmt.Fprint(w, `{"configUpdatedAt":1}`)
		case constants.ConfigAPI:
			downloads.Add(1)
			fmt.Fprint(w, `{"configUpdatedAt":1,"requestCountExclusions":{"suffix":["/healthz"]},"endpoints":[{"method":"GET","route":"/pets","rateLimiting":{"enabled":true,"windowSizeInMS":60000,"maxRequests":10}}]}`)
		case "/" + constants.ListsAPI:
			fmt.Fprintf(w, `{"blockedUserAgents":"bot-%d"}`, lists.Add(1))
		case "/api/runtime/sidequest/config":
			fmt.Fprint(w, `{"updatedAt":7,"enabled":true,"sidequestIPs":[],"responseTimeoutMs":250,"maxBodySizeBytes":4096,"maxInflightRequests":10}`)
		default:
			fmt.Fprint(w, "{}")
		}
	}))
	t.Cleanup(api.Close)
	first := ServerKey{Token: "AIK_SHARED_POLICY", ServerPID: 1}
	second := ServerKey{Token: first.Token, ServerPID: 2}
	register := func(key ServerKey, endpoint, configEndpoint string, blocking bool) *ServerData {
		t.Helper()
		server, created := server_utils.Register(&protos.Config{
			Token: key.Token, ServerPid: key.ServerPID, Endpoint: endpoint, ConfigEndpoint: configEndpoint, Blocking: blocking,
		})
		require.True(t, created)
		server_utils.Start(server)
		t.Cleanup(func() { server_utils.Unregister(key) })
		return server
	}
	a := register(first, api.URL, api.URL, false)
	require.EqualValues(t, 7, a.CloudPolicy.Sidequest.UpdatedAt)
	b := register(second, api.URL, api.URL, true)
	require.NotSame(t, a, b)
	require.Same(t, a.CloudPolicy, b.CloudPolicy)
	require.EqualValues(t, 1, polls.Load())
	require.EqualValues(t, 1, downloads.Load())
	require.EqualValues(t, 1, lists.Load())
	configA, _ := subscribedConfig(a)
	configB, _ := subscribedConfig(b)
	require.Equal(t, "bot-1", configB.GetBlockedUserAgents())
	require.False(t, configA.GetBlock())
	require.True(t, configB.GetBlock())

	route := RateLimitingKey{Method: "GET", Route: "/pets"}
	require.NotNil(t, a.RateLimitingMap[route])
	require.NotNil(t, b.RateLimitingMap[route])
	require.NotSame(t, a.RateLimitingMap[route], b.RateLimitingMap[route])
	storeTotalStats(b, "/api/healthz", 1, 0)
	require.Zero(t, cloud.GetStatsAndClear(b).Requests.Total)
	require.True(t, cloud.StoreCloudConfig(a, []byte(`{"configUpdatedAt":2}`)))
	storeTotalStats(b, "/api/healthz", 1, 0)
	require.Equal(t, 1, cloud.GetStatsAndClear(b).Requests.Total)
	configB, _ = subscribedConfig(b)
	require.Equal(t, "bot-2", configB.GetBlockedUserAgents())
	require.NotContains(t, b.RateLimitingMap, route)

	otherAPI := httptest.NewServer(api.Config.Handler)
	t.Cleanup(otherAPI.Close)
	require.NotSame(t, a.CloudPolicy, register(ServerKey{Token: "AIK_OTHER_POLICY", ServerPID: first.ServerPID}, api.URL, api.URL, false).CloudPolicy)
	require.NotSame(t, a.CloudPolicy, register(ServerKey{Token: first.Token, ServerPID: 4}, otherAPI.URL, api.URL, false).CloudPolicy)
	require.NotSame(t, a.CloudPolicy, register(ServerKey{Token: first.Token, ServerPID: 5}, api.URL, otherAPI.URL, false).CloudPolicy)
}

func TestRequestCountExclusionsInHeartbeat(t *testing.T) {
	key := ServerKey{Token: "AIK_REQUEST_COUNTS", ServerPID: 1}
	server := globals.CreateServer(key)
	t.Cleanup(func() {
		globals.ServersMutex.Lock()
		delete(globals.Servers, key)
		globals.ServersMutex.Unlock()
	})
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, "{}")
	}))
	t.Cleanup(api.Close)
	server.Logger = log.CreateLogger("test", "ERROR", false)
	server.AikidoConfig = AikidoConfigData{Token: key.Token, Endpoint: api.URL}

	report := func(path, parsed string, rateLimited bool) {
		synctest.Test(t, func(t *testing.T) {
			_, err := (&GrpcServer{}).OnRequestShutdown(t.Context(), &protos.RequestMetadataShutdown{
				Token: key.Token, ServerPid: key.ServerPID, Method: "GET", Route: path, RouteParsed: parsed,
				ShouldDiscoverRoute: !rateLimited, RateLimited: rateLimited,
			})
			require.NoError(t, err)
		})
	}
	require.True(t, cloud.StoreCloudConfig(server, []byte(`{"configUpdatedAt":1,"requestCountExclusions":{"exact":["/workers/:number"],"suffix":["/healthz",""]}}`)))
	report("/workers/42", "/workers/:number", false)
	report("/api/healthz", "/api/healthz", true)
	report("/api/HEALTHZ", "/api/HEALTHZ", false)
	report("/api/workers/42", "/api/workers/:number", true)

	stats := cloud.GetStatsAndClear(server).Requests
	require.Equal(t, 2, stats.Total)
	require.Equal(t, 2, stats.RateLimited)
	require.EqualValues(t, 1, server.Routes["/workers/:number"]["GET"].Hits)
	require.EqualValues(t, 1, server.Routes["/api/healthz"]["GET"].RateLimitedCount)

	for _, tc := range []struct {
		config string
		total  int
	}{
		{`{"configUpdatedAt":2,"requestCountExclusions":null}`, 1},
		{`{"configUpdatedAt":3,"requestCountExclusions":{"exact":["/api/healthz"]}}`, 0},
		{`{"configUpdatedAt":4}`, 1},
		{`{"configUpdatedAt":5,"requestCountExclusions":{"exact":[],"suffix":["/healthz"]}}`, 0},
		{`{"configUpdatedAt":6,"requestCountExclusions":{"exact":null}}`, 1},
	} {
		require.True(t, cloud.StoreCloudConfig(server, []byte(tc.config)))
		report("/api/healthz", "/api/healthz", false)
		require.Equal(t, tc.total, cloud.GetStatsAndClear(server).Requests.Total, tc.config)
	}
}

func TestRequestBatchInHeartbeat(t *testing.T) {
	register := func(token string) *ServerData {
		key := ServerKey{Token: token, ServerPID: 42}
		t.Cleanup(func() { globals.DeleteServer(key) })
		return globals.CreateServer(key)
	}
	first, second := register("first"), register("second")
	first.CloudPolicy.CloudConfig.RequestCountExclusions.Exact = []string{"/healthz"}
	query := func(kind string) *protos.APISpec {
		return &protos.APISpec{Query: &protos.DataSchema{Type: []string{kind}}}
	}
	_, err := (&GrpcServer{}).OnRequestBatch(t.Context(), &protos.RequestBatch{
		ServerPid: 42,
		Routes: []*protos.RouteStats{
			{Token: "first", Method: "GET", RouteParsed: "/pets/:number", Hits: 12, RateLimited: 2, ApiSpec: query("string")},
			{Token: "first", Method: "GET", RouteParsed: "/healthz", Hits: 7, RateLimited: 3},
			{Token: "expired", Method: "GET", RouteParsed: "/healthz", Hits: 9},
			{Token: "second", Method: "GET", RouteParsed: "/healthz", Hits: 4},
			{Token: "first", Method: "GET", RouteParsed: "/pets/:number", Hits: 6, ApiSpec: query("number")},
		},
	})
	require.NoError(t, err)
	stats := cloud.GetStatsAndClear(first).Requests
	require.Equal(t, 18, stats.Total)
	require.Equal(t, 5, stats.RateLimited)
	require.EqualValues(t, 7, first.Routes["/healthz"]["GET"].Hits)
	pets := first.Routes["/pets/:number"]["GET"]
	require.EqualValues(t, 18, pets.Hits)
	require.EqualValues(t, 2, pets.RateLimitedCount)
	require.ElementsMatch(t, []string{"string", "number"}, pets.ApiSpec.Query.Type)
	require.Equal(t, 4, cloud.GetStatsAndClear(second).Requests.Total)
	require.Len(t, cloud.GetRoutesAndClear(second), 1)
}

func TestSubscribedConfigDuringListDownload(t *testing.T) {
	server := NewServerData()
	server.Logger = log.CreateLogger("test", "ERROR", false)
	server.CloudPolicy.CloudConfig.ConfigUpdatedAt = 1
	server.CloudPolicy.CloudLists.BlockedUserAgents = "old"

	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		read := make(chan *protos.CloudConfig, 1)
		go func() {
			cfg, _ := subscribedConfig(server)
			read <- cfg
		}()
		select {
		case cfg := <-read:
			if cfg.GetConfigUpdatedAt() != 1 || cfg.GetBlockedUserAgents() != "old" {
				t.Errorf("during download got revision %d and list %q", cfg.GetConfigUpdatedAt(), cfg.GetBlockedUserAgents())
			}
		case <-time.After(time.Second):
			t.Error("cached config read waited for the firewall-list response")
		}
		_, _ = w.Write([]byte(`{"blockedUserAgents":"new"}`))
	}))
	defer api.Close()
	server.AikidoConfig = AikidoConfigData{Token: "AIK_TEST", Endpoint: api.URL}
	require.True(t, cloud.StoreCloudConfig(server, []byte(`{"configUpdatedAt":2}`)))
	cfg, _ := subscribedConfig(server)
	require.EqualValues(t, 2, cfg.GetConfigUpdatedAt())
	require.Equal(t, "new", cfg.GetBlockedUserAgents())
}

type configTestSubscriber struct {
	grpc.ServerStreamingServer[protos.WorkerConfigUpdate]
	ctx  context.Context
	sent chan *protos.WorkerConfigUpdate
}

func (s *configTestSubscriber) Context() context.Context { return s.ctx }
func (s *configTestSubscriber) Send(update *protos.WorkerConfigUpdate) error {
	select {
	case s.sent <- update:
		return nil
	case <-s.ctx.Done():
		return s.ctx.Err()
	}
}

func TestSubscriptionSendsPolicyBeforeStartEventCompletes(t *testing.T) {
	log.Init()
	t.Cleanup(log.Uninit)
	started, release := make(chan struct{}), make(chan struct{})
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == constants.EventsAPI {
			close(started)
			<-release
		}
		fmt.Fprint(w, `{"configUpdatedAt":1,"blockedUserIds":["blocked"]}`)
	}))
	defer api.Close()
	defer close(release)

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	key := ServerKey{Token: "AIK_SLOW_START", ServerPID: 42}
	t.Cleanup(func() { server_utils.Unregister(key) })
	sub := &configTestSubscriber{ctx: ctx, sent: make(chan *protos.WorkerConfigUpdate)}
	req := &protos.Config{Token: key.Token, ServerPid: key.ServerPID, Endpoint: api.URL, ConfigEndpoint: api.URL}
	done := make(chan error, 1)
	go func() { done <- (&GrpcServer{}).SubscribeWorkerConfig(req, sub) }()
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal("the daemon did not send its start event")
	}
	select {
	case update := <-sub.sent:
		require.Equal(t, []string{"blocked"}, update.GetCloudConfig().GetBlockedUserIds())
	case <-ctx.Done():
		t.Fatal("the policy was held up by the start event")
	}
	cancel()
	require.ErrorIs(t, <-done, context.Canceled)
}

func TestConfigSubscriptionDeliversUpdatesWhileSnapshotIsInFlight(t *testing.T) {
	log.Init()
	t.Cleanup(log.Uninit)
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		key := ServerKey{Token: "AIK_SUBSCRIBE", ServerPID: 42}
		site := globals.CreateServer(key)
		defer server_utils.Unregister(key)
		site.Logger = log.CreateLogger("subscription", "ERROR", false)

		sub := &configTestSubscriber{ctx: ctx, sent: make(chan *protos.WorkerConfigUpdate)}
		done := make(chan error, 1)
		req := &protos.Config{Token: key.Token, ServerPid: key.ServerPID, Packages: map[string]string{"app/example": "1.2.3"}}
		go func() { done <- (&GrpcServer{}).SubscribeWorkerConfig(req, sub) }()
		synctest.Wait()
		select {
		case <-sub.sent:
			t.Fatal("sent a snapshot before the initial fetch completed")
		default:
		}
		server_utils.Start(site)
		require.True(t, proto.Equal(&protos.CloudConfig{}, (<-sub.sent).GetCloudConfig()))

		otherKey := ServerKey{Token: key.Token, ServerPID: 43}
		other, _ := server_utils.Register(&protos.Config{Token: otherKey.Token, ServerPid: otherKey.ServerPID})
		defer server_utils.Unregister(otherKey)
		initial, _ := subscribedConfig(other)
		require.Nil(t, initial)
		server_utils.Start(other)
		synctest.Wait()
		select {
		case <-sub.sent:
			t.Fatal("the second server's startup sent another empty reply to the first")
		default:
		}

		cloud.ApplyCloudConfig(other, CloudConfigData{ConfigUpdatedAt: 1}, nil)
		synctest.Wait()
		cloud.ApplyCloudConfig(site, CloudConfigData{ConfigUpdatedAt: 2}, nil)
		cloud.ApplyCloudConfig(site, CloudConfigData{ConfigUpdatedAt: 3, BlockedUserIds: []string{"blocked"}}, nil)
		require.EqualValues(t, 1, (<-sub.sent).GetCloudConfig().GetConfigUpdatedAt())
		latest := (<-sub.sent).GetCloudConfig()
		require.EqualValues(t, 3, latest.ConfigUpdatedAt)
		require.Equal(t, []string{"blocked"}, latest.BlockedUserIds)
		require.Equal(t, "1.2.3", site.Packages["app/example"].Version)
		cancel()
		require.ErrorIs(t, <-done, context.Canceled)
	})
}

func TestServerSendsLargeCloudConfig(t *testing.T) {
	ips := make([]string, 300000)
	for i := range ips {
		ips[i] = "2001:0db8:0000:0000:0000:0000:0000:0001/128"
	}
	key := ServerKey{Token: "AIK_LARGE_CONFIG_TEST", ServerPID: 1}
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `{"updatedAt":1000,"enabled":true,"sidequestIPs":["::ffff:192.0.2.42"],"responseTimeoutMs":250,"maxBodySizeBytes":4096,"maxInflightRequests":10}`)
	}))
	defer api.Close()
	data := NewServerData()
	data.AikidoConfig = AikidoConfigData{Token: key.Token, Endpoint: api.URL}
	data.Logger = log.CreateLogger("test", "ERROR", false)
	data.CloudPolicy.CloudConfig.ConfigUpdatedAt = 1
	data.CloudPolicy.CloudLists = CloudListsData{
		BlockedIpsList: map[string]IpBlocklist{
			"geoip/test": {Description: "Geo restrictions", Ips: []string{"198.51.100.0/24"}},
		},
		MonitoredIpsList: map[string]IpBlocklist{"large-list": {Ips: ips}},
	}
	globals.ServersMutex.Lock()
	globals.Servers[key] = data
	globals.ServersMutex.Unlock()
	t.Cleanup(func() {
		globals.ServersMutex.Lock()
		delete(globals.Servers, key)
		globals.ServersMutex.Unlock()
	})
	expected, _ := subscribedConfig(data)
	require.Greater(t, proto.Size(expected), 10*1024*1024)

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })
	transport := newServer()
	go transport.Serve(listener)
	t.Cleanup(transport.Stop)
	connection, err := grpc.Dial(listener.Addr().String(),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithDefaultCallOptions(grpc.MaxCallRecvMsgSize(maxMessageSize)))
	require.NoError(t, err)
	t.Cleanup(func() { _ = connection.Close() })

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	client := protos.NewAikidoClient(connection)
	stream, err := client.SubscribeWorkerConfig(ctx, &protos.Config{Token: key.Token, ServerPid: key.ServerPID})
	require.NoError(t, err)
	update, err := stream.Recv()
	require.NoError(t, err)
	require.True(t, proto.Equal(expected, update.GetCloudConfig()), "the complete cloud config must reach the worker")

	cloud.FetchSidequestConfig(data)
	update, err = stream.Recv()
	require.NoError(t, err)
	wantSidequest := &protos.SidequestConfig{
		UpdatedAt: 1000, Enabled: true, Ips: map[string]bool{"192.0.2.42": true},
		ResponseTimeoutMs: 250, MaxBodySizeBytes: 4096, MaxInflightRequests: 10,
	}
	require.True(t, proto.Equal(wantSidequest, update.GetSidequest()))

	second, err := client.SubscribeWorkerConfig(ctx, &protos.Config{Token: key.Token, ServerPid: key.ServerPID})
	require.NoError(t, err)
	update, err = second.Recv()
	require.NoError(t, err)
	require.True(t, proto.Equal(expected, update.GetCloudConfig()))
	update, err = second.Recv()
	require.NoError(t, err)
	require.True(t, proto.Equal(wantSidequest, update.GetSidequest()))
}
