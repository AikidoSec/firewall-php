package config

import (
	"encoding/json"
	. "main/aikido_types"
	"main/globals"
	"main/grpc"
	"main/instance"
	"main/log"
	"main/utils"
)

func ReloadAikidoConfig(instance *instance.RequestProcessorInstance, conf *AikidoConfigData, initJson string) bool {
	err := json.Unmarshal([]byte(initJson), conf)
	if err != nil {
		return false
	}

	// Invalid logging config must not prevent switching to the site's server.
	_ = log.SetLogLevel(conf.LogLevel)

	if conf.Disabled || conf.Token == "" {
		// The worker may still hold the previous site's policy and reporting token.
		instance.SetCurrentServer(nil)
		return true
	}

	if instance.GetCurrentToken() == conf.Token {
		log.Debugf(instance, "Token is the same as previous one, skipping config reload...")
		return true
	}

	server := globals.GetOrCreateServer(conf.Token, *conf)
	instance.SetCurrentServer(server)
	log.Infof(instance, "Token changed to \"AIK_RUNTIME_***%s\"", utils.AnonymizeToken(conf.Token))
	grpc.SyncCloudConfig(server)
	return true
}

func Init(platformName string, serverPID int32) {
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
