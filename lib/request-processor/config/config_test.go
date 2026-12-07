package config

import (
	"main/aikido_types"
	"main/globals"
	"main/instance"
	"sync"
	"testing"
)

func TestInitSelectsServerPID(t *testing.T) {
	previousConfig := globals.EnvironmentConfig
	t.Cleanup(func() {
		globals.EnvironmentConfig = previousConfig
	})

	for _, tc := range []struct {
		name                                    string
		startupPID, currentPID, parentPID, want int32
	}{
		{"server is PID 1", 1, 1, 0, 1},
		{"server handles its own requests", 10, 10, 2, 10},
		{"worker of a daemonized master", 10, 12, 11, 11},
	} {
		t.Run(tc.name, func(t *testing.T) {
			Init("test-sapi", tc.startupPID, tc.currentPID, tc.parentPID)
			if got := globals.EnvironmentConfig.ServerPID; got != tc.want {
				t.Errorf("ServerPID = %d, want %d", got, tc.want)
			}
		})
	}
}

func TestReloadClearsTokenlessSiteAndRestoresCachedServer(t *testing.T) {
	previousServers := globals.Servers
	globals.Servers = make(map[string]*aikido_types.ServerData)
	t.Cleanup(func() { globals.Servers = previousServers })

	processor := instance.NewRequestProcessorInstance(1)
	var siteA *aikido_types.ServerData
	for _, testCase := range []struct{ token, logLevel string }{
		{"site-a", "WARN"},
		{"site-a", "WARN"},
		{"site-b", "WARN"},
		{"", "INFO"},
		{"", "INFO"},
		{"site-a", "WARN"},
		{"", "info"},
		{"", "info"},
		{"site-a", "WARN"},
		{"site-c", "info"},
	} {
		token := testCase.token
		configJson := `{"token":"` + token + `","log_level":"` + testCase.logLevel + `"}`
		conf := aikido_types.AikidoConfigData{}
		if !ReloadAikidoConfig(processor, &conf, configJson) {
			t.Fatalf("token %q, log level %q: reload failed", token, testCase.logLevel)
		}
		if testCase.logLevel == "INFO" && globals.CurrentLogLevel != globals.LogInfoLevel {
			t.Fatal("valid log level was ignored for tokenless config")
		}
		if processor.GetCurrentToken() != token {
			t.Fatalf("token %q: retained token %q", token, processor.GetCurrentToken())
		}
		server := processor.GetCurrentServer()
		if token == "" {
			if server != nil || processor.IsInitialized() {
				t.Fatal("tokenless site retained the previous server")
			}
		} else if server == nil || server.AikidoConfig.Token != token {
			t.Fatalf("token %q: selected the wrong server", token)
		}
		if token == "site-a" {
			if siteA != nil && server != siteA {
				t.Fatal("returning to site A did not reuse its cached server")
			}
			siteA = server
		}
	}
}

func TestConcurrentReloadUsesOneServerPerToken(t *testing.T) {
	previousServers := globals.Servers
	globals.Servers = make(map[string]*aikido_types.ServerData)
	t.Cleanup(func() { globals.Servers = previousServers })

	const workers = 64
	servers := make(chan *aikido_types.ServerData, workers)
	var ready sync.WaitGroup
	ready.Add(workers)

	globals.ServersMutex.Lock()
	for i := 0; i < workers; i++ {
		go func(threadID uint64) {
			ready.Done()
			processor := instance.NewRequestProcessorInstance(threadID)
			conf := aikido_types.AikidoConfigData{}
			ReloadAikidoConfig(processor, &conf, `{"token":"shared-site","log_level":"WARN"}`)
			servers <- processor.GetCurrentServer()
		}(uint64(i + 1))
	}
	ready.Wait()
	globals.ServersMutex.Unlock()

	expected := <-servers
	for i := 1; i < workers; i++ {
		if server := <-servers; server != expected {
			t.Errorf("processor selected server %p, expected %p", server, expected)
		}
	}
	if server := globals.GetServer("shared-site"); server != expected {
		t.Fatalf("stored server %p, expected %p", server, expected)
	}
}
