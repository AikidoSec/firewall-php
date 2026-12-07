package config

import (
	"encoding/json"
	. "main/aikido_types"
	"main/globals"
	"main/grpc"
	"main/instance"
	"main/log"
	"main/utils"
	"os"
	"time"
)

func UpdateToken(instance *instance.RequestProcessorInstance, token string) bool {
	if instance.GetCurrentToken() == token {
		log.Debugf(instance, "Token is the same as previous one, skipping config reload...")
		return false
	}

	server := globals.GetServer(token)
	if server == nil {
		log.Debugf(instance, "Server not found for token \"AIK_RUNTIME_***%s\"", utils.AnonymizeToken(token))
		return false
	}
	instance.SetCurrentToken(token)
	instance.SetCurrentServer(server)
	log.Infof(instance, "Token changed to \"AIK_RUNTIME_***%s\"", utils.AnonymizeToken(token))
	return true
}

func ReloadAikidoConfig(instance *instance.RequestProcessorInstance, conf *AikidoConfigData, initJson string) bool {
	err := json.Unmarshal([]byte(initJson), conf)
	if err != nil {
		return false
	}

	// Invalid logging config must not prevent switching to the site's server.
	_ = log.SetLogLevel(conf.LogLevel)

	if conf.Token == "" {
		// A tokenless site must not retain the previous site's policy or reporting token.
		instance.SetCurrentToken("")
		instance.SetCurrentServer(nil)
		return true
	}

	globals.GetOrCreateServer(conf.Token, *conf)
	if !UpdateToken(instance, conf.Token) {
		return true
	}

	initializeServer(instance.GetCurrentServer())
	return true
}

func initializeServer(server *ServerData) {
	// A slow config poll must not block other requests initializing the same site.
	func() {
		server.ServerInitMutex.Lock()
		defer server.ServerInitMutex.Unlock()

		if !server.ServerInitialized {
			grpc.RegisterServer(server)
			server.ServerInitialized = true
		}
	}()
	grpc.RefreshCloudConfig(server, 5*time.Second)
}

func Init(platformName string, serverPID int32) {
	// PHP-FPM can daemonize after the extension records the startup PID.
	// A forked worker's parent is the master that stays alive when idle workers exit.
	if int32(os.Getpid()) != serverPID {
		serverPID = int32(os.Getppid())
	}
	globals.EnvironmentConfig.ServerPID = serverPID
	globals.EnvironmentConfig.PlatformName = platformName
}

func InitInstance(instance *instance.RequestProcessorInstance, initJson string) {
	conf := AikidoConfigData{}
	ReloadAikidoConfig(instance, &conf, initJson)
	log.Init(conf.DiskLogs)
}

func Uninit() {
	log.Uninit()
}
