package grpc

import (
	"sync"
	"testing"
	"testing/synctest"
	"time"

	. "main/aikido_types"
	"main/api_discovery"
	"main/cloud"
	"main/ipc/protos"
	"main/log"
	"main/rate_limiting"
	"main/utils"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"
)

func TestRateLimitPrefersRequestPath(t *testing.T) {
	const path, grouped = "/records/00000000+0001", "/records/:id"
	for _, method := range []string{"GET", "*"} {
		t.Run(method, func(t *testing.T) {
			server := NewServerData()
			server.Logger = log.CreateLogger("test", "ERROR", false)
			limit := RateLimiting{Enabled: true, WindowSizeInMS: 60000, MaxRequests: 1}
			server.CloudPolicy.CloudConfig.Endpoints = []Endpoint{
				{Method: method, Route: path, RateLimiting: limit},
				{Method: method, Route: grouped, RateLimiting: limit},
				{Method: "PATCH", Route: grouped, RateLimiting: limit},
			}
			rate_limiting.UpdateConfig(server)
			blocked := func(path string) bool {
				return getRateLimitingStatus(server, "GET", path, grouped, "", "192.0.2.1", "").Block
			}
			require.False(t, blocked(path))
			require.False(t, blocked("/records/00000000-M002"))
			require.True(t, blocked("/records/00000000-X003"))
			require.True(t, blocked(path))
			require.Equal(t, "PATCH", getRateLimitingDataForEndpoint(server, "PATCH", path, grouped).Method)
		})
	}
}

func TestRateLimitByIP(t *testing.T) {
	for _, tc := range []struct {
		first, second string
		shared        bool
	}{
		{"192.0.2.1", "192.0.2.1", true},
		{"192.0.2.1", "192.0.2.2", false},
		{"2001:db8:0:1::1", "2001:0DB8:0000:0001:abcd:0:0:2", true},
		{"2001:db8:0:1::1", "2001:db8:0:2::1", false},
		{"fe80::1%en0", "fe80::2%2", true},
		{"::ffff:192.0.2.1", "192.0.2.1", true},
		{"::ffff:192.0.2.1", "0:0:0:0:0:ffff:c000:201", true},
		{"::ffff:192.0.2.1", "0:0:0:0:0:ffff:c000:202", false},
		{"2001:db8::1/64", "2001:db8::2", false},
	} {
		t.Run(tc.first+" and "+tc.second, func(t *testing.T) {
			server := NewServerData()
			server.Logger = log.CreateLogger("test", "ERROR", false)
			server.CloudPolicy.CloudConfig.Endpoints = []Endpoint{
				{Method: "GET", Route: "/", RateLimiting: RateLimiting{Enabled: true, WindowSizeInMS: 60000, MaxRequests: 1}},
			}
			rate_limiting.UpdateConfig(server)

			first := getRateLimitingStatus(server, "GET", "/", "/", "", tc.first, "")
			second := getRateLimitingStatus(server, "GET", "/", "/", "", tc.second, "")
			require.False(t, first.Block)
			require.Equal(t, tc.shared, second.Block)
			if tc.shared {
				require.Equal(t, "ip", second.Trigger)
				require.Positive(t, second.RetryAfter)
			}
		})
	}
}

func TestRateLimitSkipsExcludedUsers(t *testing.T) {
	server := NewServerData()
	server.Logger = log.CreateLogger("test", "ERROR", false)
	cloud.ApplyCloudConfig(server, CloudConfigData{
		ConfigUpdatedAt:                 1,
		ExcludedUserIdsFromRateLimiting: []string{"vip"},
		Endpoints: []Endpoint{
			{Method: "GET", Route: "/", RateLimiting: RateLimiting{Enabled: true, WindowSizeInMS: 60000, MaxRequests: 1}},
		},
	}, nil)
	status := func(user, group string) bool {
		return getRateLimitingStatus(server, "GET", "/", "/", user, "192.0.2.1", group).Block
	}
	for range 5 {
		require.False(t, status("vip", ""), "excluded user must never be limited")
		require.False(t, status("vip", "team"), "exclusion beats rate limit groups")
	}
	require.False(t, status("alice", ""))
	require.True(t, status("alice", ""), "other users are still limited")
	require.False(t, status("", "team"), "group counters are not consumed by the excluded user")
	require.True(t, status("", "team"))
}

func TestRateLimitingCatchesUpAfterDelayedTicks(t *testing.T) {
	for _, tc := range []struct {
		name, user, group string
		tickFirst         bool
	}{
		{"IP/request first", "", "", false},
		{"IP/ticker first", "", "", true},
		{"user/request first", "alice", "", false},
		{"user/ticker first", "alice", "", true},
		{"group/request first", "alice", "team", false},
		{"group/ticker first", "alice", "team", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				endpoint := &RateLimitingValue{
					Config:               RateLimitingConfig{MaxRequests: 1, WindowSizeInMinutes: 3},
					UserCounts:           make(map[string]*SlidingWindow),
					IpCounts:             make(map[string]*SlidingWindow),
					RateLimitGroupCounts: make(map[string]*SlidingWindow),
					NextResetAt:          time.Now().Add(time.Minute),
				}
				server := &ServerData{
					Logger: log.CreateLogger("test", "ERROR", false),
					RateLimitingMap: map[RateLimitingKey]*RateLimitingValue{
						{Method: "GET", Route: "/"}: endpoint,
					},
				}
				status := func() *protos.RateLimitingStatus {
					return getRateLimitingStatus(server, "GET", "/", "/", tc.user, "203.0.113.1", tc.group)
				}
				require.False(t, status().Block)
				require.Equal(t, int64(180), status().RetryAfter)
				time.Sleep(55 * time.Second)
				rate_limiting.AdvanceRateLimitingQueues(server)
				require.Equal(t, int64(125), status().RetryAfter, "cleanup must wait for the endpoint's deadline")
				time.Sleep(135 * time.Second)
				if tc.tickFirst {
					rate_limiting.AdvanceRateLimitingQueues(server)
				}
				require.False(t, status().Block, "expired requests must not keep blocking")
				rate_limiting.AdvanceRateLimitingQueues(server)
				blocked := status()
				require.True(t, blocked.Block, "the delayed callback must preserve the new request")
				require.Equal(t, int64(170), blocked.RetryAfter)
				time.Sleep(time.Duration(blocked.RetryAfter) * time.Second)
				require.False(t, status().Block, "retry must succeed without waiting for a ticker callback")
			})
		})
	}
}

func TestStoreTotalStats(t *testing.T) {
	t.Run("counts all requests when exclusions are unset", func(t *testing.T) {
		server := NewServerData()

		storeTotalStats(server, "/healthz", 1, 0)
		assert.Equal(t, 1, server.StatsData.Requests)
		assert.Equal(t, 0, server.StatsData.RequestsRateLimited)

		storeTotalStats(server, "/healthz", 1, 1)
		assert.Equal(t, 2, server.StatsData.Requests)
		assert.Equal(t, 1, server.StatsData.RequestsRateLimited)

		storeTotalStats(server, "/orders", 1, 1)
		assert.Equal(t, 3, server.StatsData.Requests)
		assert.Equal(t, 2, server.StatsData.RequestsRateLimited)
	})
}

func TestBatchPreservesRepeatedSchemaObservations(t *testing.T) {
	schema := func(field string) *protos.APISpec {
		return &protos.APISpec{Query: api_discovery.GetDataSchema(map[string]any{field: 1}, 0)}
	}
	server := NewServerData()
	storeRoute(server, &protos.RouteStats{Method: "GET", RouteParsed: "/", Hits: 1, ApiSpec: schema("a")})
	storeRoute(server, &protos.RouteStats{Method: "GET", RouteParsed: "/", Hits: 4, ApiSpec: schema("b")})

	expected := schema("a")
	for range 4 {
		expected = getMergedApiSpec(expected, schema("b"))
	}
	actual := server.Routes["/"]["GET"]
	require.True(t, proto.Equal(expected, actual.ApiSpec), "want %v, got %v", expected, actual.ApiSpec)
	require.True(t, actual.ApiSpec.Query.Properties["a"].Optional)
	require.False(t, actual.ApiSpec.Query.Properties["b"].Optional)
	require.EqualValues(t, 5, actual.Hits)
}

func TestStoreAttackStats(t *testing.T) {
	t.Run("increments Attacks on every call, and AttacksBlocked only when blocked", func(t *testing.T) {
		server := &ServerData{}

		storeAttackStats(server, &protos.AttackDetected{Attack: &protos.Attack{Blocked: false}})
		assert.Equal(t, 1, server.StatsData.Attacks)
		assert.Equal(t, 0, server.StatsData.AttacksBlocked)

		storeAttackStats(server, &protos.AttackDetected{Attack: &protos.Attack{Blocked: true}})
		assert.Equal(t, 2, server.StatsData.Attacks)
		assert.Equal(t, 1, server.StatsData.AttacksBlocked)

		storeAttackStats(server, &protos.AttackDetected{Attack: &protos.Attack{Blocked: true}})
		assert.Equal(t, 3, server.StatsData.Attacks)
		assert.Equal(t, 2, server.StatsData.AttacksBlocked)
	})
}

func TestStoreAttackWaveStats(t *testing.T) {
	t.Run("increments AttackWaves on every call", func(t *testing.T) {
		server := &ServerData{}

		storeAttackWaveStats(server)
		assert.Equal(t, 1, server.StatsData.AttackWaves)

		storeAttackWaveStats(server)
		storeAttackWaveStats(server)
		assert.Equal(t, 3, server.StatsData.AttackWaves)

		assert.Equal(t, 0, server.StatsData.AttackWavesBlocked)
	})

	t.Run("is safe for concurrent use", func(t *testing.T) {
		server := &ServerData{}

		const goroutines = 50
		var wg sync.WaitGroup
		wg.Add(goroutines)
		for i := 0; i < goroutines; i++ {
			go func() {
				defer wg.Done()
				storeAttackWaveStats(server)
			}()
		}
		wg.Wait()

		assert.Equal(t, goroutines, server.StatsData.AttackWaves)
	})
}

func TestAttackWaveThrottling(t *testing.T) {
	t.Run("returns false when event for IP was recently sent (within MinBetween window)", func(t *testing.T) {
		server := &ServerData{
			AttackWave: AttackWaveState{
				Threshold:  10,
				WindowSize: 20,
				MinBetween: 60000, // 60 seconds in milliseconds
				IpQueues:   make(map[string]*SlidingWindow),
				LastSent:   make(map[string]int64),
			},
			AttackWaveMutex: sync.Mutex{},
		}

		ip := "192.168.1.1"
		now := utils.GetTime()

		// Manually set LastSent time to recent past (30 seconds ago)
		server.AttackWave.LastSent[ip] = now - 30000

		// Create a sliding window for this IP with counts above threshold
		sw := NewSlidingWindow()
		for i := 0; i < 10; i++ {
			sw.Increment()
		}
		server.AttackWave.IpQueues[ip] = sw

		// Should return false (throttled) because last event was only 30 seconds ago (< 60s MinBetween)
		assert.False(t, updateAttackWaveCountsAndDetect(server, true, ip, "", "", "", ""))
	})

	t.Run("returns true and populates LastSent map when IP reaches threshold for first time", func(t *testing.T) {
		server := &ServerData{
			CloudPolicy: &CloudPolicy{},
			Logger:      log.CreateLogger("test", "ERROR", false),
			AttackWave: AttackWaveState{
				Threshold:  10,
				WindowSize: 20,
				MinBetween: 60000, // 60 seconds in milliseconds
				IpQueues:   make(map[string]*SlidingWindow),
				LastSent:   make(map[string]int64),
			},
			AttackWaveMutex: sync.Mutex{},
		}

		ip := "192.168.1.1"

		// Create a sliding window for this IP with counts above threshold
		sw := NewSlidingWindow()
		for i := 0; i < 9; i++ {
			sw.Increment()
		}
		server.AttackWave.IpQueues[ip] = sw

		// Verify IP doesn't exist in LastSent map initially
		_, exists := server.AttackWave.LastSent[ip]
		assert.False(t, exists, "IP should not be in LastSent map before threshold is reached")

		// Should return true (event sent) because this is the first time reaching threshold
		assert.True(t, updateAttackWaveCountsAndDetect(server, true, ip, "", "", "", ""))

		// Verify LastSent map was populated
		assert.True(t, server.AttackWave.LastSent[ip] > 0, "LastSent should be set after event is sent")

		// Verify the attack wave stats counter was incremented, so it gets reported in the heartbeat stats
		assert.Equal(t, 1, server.StatsData.AttackWaves)
	})
}
