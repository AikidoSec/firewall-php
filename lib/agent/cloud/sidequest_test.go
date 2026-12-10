package cloud

import (
	"fmt"
	. "main/aikido_types"
	"main/log"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"
)

func TestSidequestIPSync(t *testing.T) {
	const token = "AIK_RUNTIME_SIDEQUEST_TEST"
	var snapshot atomic.Value
	setSnapshot := func(revision int64, enabled bool, ips string) {
		snapshot.Store(fmt.Sprintf(`{"updatedAt":%d,"enabled":%t,"sidequestIPs":%s,"responseTimeoutMs":250,"maxBodySizeBytes":4096,"maxInflightRequests":10}`, revision, enabled, ips))
	}
	setSnapshot(1000, true, `["192.0.2.1"]`)
	var fetches atomic.Int32
	var regularChecks atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("GET /config", func(w http.ResponseWriter, r *http.Request) {
		regularChecks.Add(1)
		fmt.Fprint(w, `{"configUpdatedAt":50}`)
	})
	mux.HandleFunc("GET /api/runtime/sidequest/config", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != token || r.Header.Get("X-Agent-Platform") != "php" {
			t.Error("Sidequest request is missing agent credentials or headers")
		}
		fetches.Add(1)
		fmt.Fprint(w, snapshot.Load())
	})
	api := httptest.NewUnstartedServer(mux)
	// Closing each connection lets the simulated clock advance between real HTTP requests.
	api.Config.SetKeepAlivesEnabled(false)
	api.Start()
	defer api.Close()

	synctest.Test(t, func(t *testing.T) {
		server := NewServerData()
		server.Logger = log.CreateLogger("test", "ERROR", false)
		server.AikidoConfig = AikidoConfigData{Token: token, Endpoint: api.URL, ConfigEndpoint: api.URL}
		server.CloudPolicy.CloudConfig = CloudConfigData{ConfigUpdatedAt: 50, ReceivedAnyStats: true}

		changeIPs := func(data string) {
			handleConfigStreamEvent(server, sseEvent{name: "sidequest-ips-changed", data: data})
		}
		assertIPs := func(revision int64, ips ...string) {
			t.Helper()
			synctest.Wait()
			want := map[netip.Addr]bool{}
			for _, ip := range ips {
				want[netip.MustParseAddr(ip)] = true
			}
			require.Equal(t, revision, server.CloudPolicy.Sidequest.UpdatedAt)
			require.Equal(t, want, server.CloudPolicy.Sidequest.IPs)
		}

		changeIPs(`{"updatedAt":2000,"added":["192.0.2.99"],"removed":[]}`)
		Init(server)
		stop := sync.OnceFunc(func() { Uninit(server) })
		defer stop()
		FetchSidequestConfig(server)
		assertIPs(1000, "192.0.2.1")
		require.True(t, *server.CloudPolicy.Sidequest.Enabled)
		initialSnapshot := server.CloudPolicy.WorkerSidequest

		changeIPs(`{"updatedAt":1002,"added":["2001:db8::1"],"removed":["::ffff:192.0.2.1"]}`)
		changeIPs(`{"updatedAt":1001,"added":[],"removed":["2001:db8::1"]}`)
		changeIPs(`{"updatedAt":1003,"added":["192.0.2.2"],"removed":["::ffff:192.0.2.2"]}`)
		changeIPs(`{"updatedAt":1003,"added":["192.0.2.2","invalid"],"removed":["2001:db8::1"]}`)
		assertIPs(1002, "2001:db8::1")
		require.Equal(t, map[string]bool{"192.0.2.1": true}, initialSnapshot.Ips)
		currentSnapshot := server.CloudPolicy.WorkerSidequest
		require.Equal(t, map[string]bool{"2001:db8::1": true}, currentSnapshot.Ips)
		require.EqualValues(t, 1, fetches.Load())

		time.Sleep(10 * time.Second)
		configUpdated := sseEvent{name: "config-updated", data: `{"configUpdatedAt":50}`}
		handleConfigStreamEvent(server, configUpdated)
		assertIPs(1002, "2001:db8::1")
		require.Same(t, currentSnapshot, server.CloudPolicy.WorkerSidequest)
		require.EqualValues(t, 2, fetches.Load())

		setSnapshot(1003, true, `[]`)
		handleConfigStreamEvent(server, configUpdated)
		assertIPs(1002, "2001:db8::1")
		require.EqualValues(t, 2, fetches.Load())
		time.Sleep(10 * time.Second)
		handleConfigStreamEvent(server, configUpdated)
		assertIPs(1003)

		snapshot.Store(`{"updatedAt":1005,"enabled":true,"sidequestIPs":[]}`)
		time.Sleep(40 * time.Second)
		assertIPs(1003)
		require.EqualValues(t, 4, fetches.Load())

		snapshot.Store(`{"updatedAt":1005,"sidequestIPs":[],"responseTimeoutMs":250,"maxBodySizeBytes":4096,"maxInflightRequests":10}`)
		time.Sleep(time.Minute)
		assertIPs(1003)

		setSnapshot(1004, false, `["192.0.2.1"]`)
		time.Sleep(time.Minute)
		assertIPs(1004, "192.0.2.1")
		settings := server.CloudPolicy.Sidequest
		require.False(t, *settings.Enabled)
		require.Equal(t, 250, settings.ResponseTimeoutMs)
		require.Equal(t, 4096, settings.MaxBodySizeBytes)
		require.Equal(t, 10, settings.MaxInflightRequests)

		stop()
		time.Sleep(time.Minute)
		synctest.Wait()
		require.EqualValues(t, 6, fetches.Load())
		require.EqualValues(t, 3, regularChecks.Load())
	})
}

func TestSidequestRefreshTimeoutKeepsCachedSettings(t *testing.T) {
	var requests atomic.Int32
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if requests.Add(1) == 1 {
			select {
			case <-r.Context().Done():
				return
			case <-time.After(12 * time.Second):
			}
		}
		fmt.Fprint(w, `{"updatedAt":2,"enabled":true,"sidequestIPs":[],"responseTimeoutMs":250,"maxBodySizeBytes":4096,"maxInflightRequests":10}`)
	}))
	defer api.Close()

	server := NewServerData()
	server.AikidoConfig = AikidoConfigData{Token: "AIK_TEST", Endpoint: api.URL}
	server.CloudPolicy.Sidequest.UpdatedAt = 1
	server.Logger = log.CreateLogger("test", "WARN", false)

	started := time.Now()
	FetchSidequestConfig(server)
	require.GreaterOrEqual(t, time.Since(started), 10*time.Second)
	require.EqualValues(t, 1, server.CloudPolicy.Sidequest.UpdatedAt)

	FetchSidequestConfig(server)
	require.EqualValues(t, 2, server.CloudPolicy.Sidequest.UpdatedAt)
}

func TestSidequestPollContinuesDuringConfigFetch(t *testing.T) {
	server := NewServerData()
	var fetches atomic.Int32
	polledTwice := make(chan struct{})
	releaseConfig := make(chan struct{})
	mux := http.NewServeMux()
	mux.HandleFunc("GET /config", func(w http.ResponseWriter, _ *http.Request) {
		server.PollingData.ConfigPollingTicker.Stop()
		server.PollingData.SidequestTicker.Reset(5 * time.Millisecond)
		<-releaseConfig
		fmt.Fprint(w, `{"configUpdatedAt":0}`)
	})
	mux.HandleFunc("GET /api/runtime/sidequest/config", func(w http.ResponseWriter, _ *http.Request) {
		if fetches.Add(1) == 2 {
			server.PollingData.SidequestTicker.Stop()
			close(polledTwice)
		}
		fmt.Fprint(w, `{"updatedAt":1,"enabled":false,"sidequestIPs":[],"responseTimeoutMs":250,"maxBodySizeBytes":4096,"maxInflightRequests":10}`)
	})
	api := httptest.NewServer(mux)
	defer api.Close()
	defer close(releaseConfig)

	server.Logger = log.CreateLogger("test", "ERROR", false)
	server.AikidoConfig = AikidoConfigData{Token: "AIK_TEST", Endpoint: api.URL, ConfigEndpoint: api.URL}
	server.CloudPolicy.CloudConfig.ConfigUpdatedAt = 1
	Init(server)
	defer Uninit(server)
	server.PollingData.ConfigPollingTicker.Reset(time.Millisecond)
	select {
	case <-polledTwice:
	case <-time.After(time.Second):
		t.Fatal("Sidequest polling waited for the config response")
	}
}
