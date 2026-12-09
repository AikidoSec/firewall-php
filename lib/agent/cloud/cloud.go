package cloud

import (
	. "main/aikido_types"
	"main/utils"
)

func Init(server *ServerData) {
	server.CloudPolicy.ConfigCacheMutex.Lock()
	hasCachedPolicy := updateServerSettings(server)
	server.CloudPolicy.ConfigCacheMutex.Unlock()
	if !hasCachedPolicy {
		CheckConfigUpdatedAt(server)
	}

	utils.StartPollingRoutine(server.PollingData.HeartbeatRoutineChannel, server.PollingData.HeartbeatTicker, SendHeartbeatEvent, server)
	utils.StartPollingRoutine(server.PollingData.ConfigPollingRoutineChannel, server.PollingData.ConfigPollingTicker, CheckConfigUpdatedAt, server)
	utils.StartPollingRoutine(server.PollingData.ConfigPollingRoutineChannel, server.PollingData.SidequestTicker, FetchSidequestConfig, server)
}

func Uninit(server *ServerData) {
	utils.StopPollingRoutine(server.PollingData.HeartbeatRoutineChannel)
	utils.StopPollingRoutine(server.PollingData.ConfigPollingRoutineChannel)

	StopConfigStreamRoutine(server)
}
