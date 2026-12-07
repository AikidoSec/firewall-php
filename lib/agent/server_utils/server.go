package server_utils

import (
	"fmt"
	. "main/aikido_types"
	attack_wave_detection "main/attack-wave-detection"
	"main/cloud"
	"main/globals"
	"main/ipc/protos"
	"main/log"
	"main/rate_limiting"
	"main/utils"
	"sync/atomic"
)

func storeConfig(server *ServerData, req *protos.Config) {
	server.AikidoConfig.ConfigMutex.Lock()
	defer server.AikidoConfig.ConfigMutex.Unlock()

	server.AikidoConfig.PlatformName = req.GetPlatformName()
	server.AikidoConfig.PlatformVersion = req.GetPlatformVersion()
	server.AikidoConfig.Endpoint = req.GetEndpoint()
	server.AikidoConfig.ConfigEndpoint = req.GetConfigEndpoint()
	server.AikidoConfig.Token = req.GetToken()
	server.AikidoConfig.LogLevel = req.GetLogLevel()
	server.AikidoConfig.DiskLogs = req.GetDiskLogs()
	server.AikidoConfig.Blocking = req.GetBlocking()
	server.AikidoConfig.LocalhostAllowedByDefault = req.GetLocalhostAllowedByDefault()
	server.AikidoConfig.CollectApiSchema = req.GetCollectApiSchema()
	server.AikidoConfig.Sse = req.GetSse()
}

func Register(serverKey ServerKey, requestProcessorPID int32, req *protos.Config) {
	server, created := registerLocal(serverKey, requestProcessorPID, req)
	if created {
		startServer(server)
	}
}

func RegisterSubscriber(serverKey ServerKey, req *protos.Config) *ServerData {
	server, created := registerLocal(serverKey, req.RequestProcessorPid, req)
	if created {
		// A subscriber can receive cached policy while the start event is still in flight.
		go startServer(server)
	}
	return server
}

func registerLocal(serverKey ServerKey, requestProcessorPID int32, req *protos.Config) (*ServerData, bool) {
	globals.ServersMutex.Lock()
	server, exists := globals.GetOrCreateServer(serverKey)
	if exists {
		globals.ServersMutex.Unlock()
		log.Debugf(log.MainLogger, "Server \"AIK_RUNTIME_***%s\" already exists, skipping registration (request processor PID: %d, server PID: %d)", utils.AnonymizeToken(serverKey.Token), requestProcessorPID, serverKey.ServerPID)
		return server, false
	}
	log.Infof(log.MainLogger, "Client (request processor PID: %d) connected. Registering server \"AIK_RUNTIME_***%s\" (server PID: %d)...", requestProcessorPID, utils.AnonymizeToken(serverKey.Token), serverKey.ServerPID)

	server.StartEvent.Add(1)
	storeConfig(server, req)
	for key, other := range globals.Servers {
		if other != server && key.Token == serverKey.Token && other.AikidoConfig.Endpoint == req.GetEndpoint() && other.AikidoConfig.ConfigEndpoint == req.GetConfigEndpoint() {
			server.CloudPolicy = other.CloudPolicy
			break
		}
	}
	// One token can register several servers (one per PHP server PID), so the
	// server PID keeps their log file names apart.
	logTag := fmt.Sprintf("%s-%d", utils.AnonymizeToken(serverKey.Token), serverKey.ServerPID)
	server.Logger = log.CreateLogger(logTag, server.AikidoConfig.LogLevel, server.AikidoConfig.DiskLogs)

	log.InfofMainAndServer(server.Logger, "Server \"AIK_RUNTIME_***%s\" (server PID: %d) registered successfully!", utils.AnonymizeToken(serverKey.Token), serverKey.ServerPID)

	atomic.StoreInt64(&server.LastConnectionTime, utils.GetTime())

	// PHP workers can use the local server state before the initial cloud sync
	// finishes. Holding this lock would make them wait for network I/O and time out.
	globals.ServersMutex.Unlock()
	return server, true
}

func startServer(server *ServerData) {
	cloud.Init(server)
	cloud.SendStartEvent(server)
	server.StartEvent.Done()

	// Started after the start event, as the config it returns can be the one enabling realtime updates
	cloud.StartConfigStreamRoutine(server)

	rate_limiting.Init(server)
	attack_wave_detection.Init(server)
}

func Unregister(serverKey ServerKey) {
	log.Infof(log.MainLogger, "Unregistering server \"AIK_RUNTIME_***%s\" (server PID: %d)...", utils.AnonymizeToken(serverKey.Token), serverKey.ServerPID)
	server := globals.GetServer(serverKey)
	if server == nil {
		return
	}
	attack_wave_detection.Uninit(server)
	rate_limiting.Uninit(server)
	cloud.Uninit(server)
	globals.DeleteServer(serverKey)

	log.Infof(log.MainLogger, "Server \"AIK_RUNTIME_***%s\" (server PID: %d) unregistered successfully!", utils.AnonymizeToken(serverKey.Token), serverKey.ServerPID)
}
