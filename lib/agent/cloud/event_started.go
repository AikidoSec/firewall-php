package cloud

import (
	. "main/aikido_types"
	"main/constants"
	"main/utils"
)

func SendStartEvent(server *ServerData) {
	startedEvent := Started{
		Type:  "started",
		Agent: GetAgentInfo(server),
		Time:  utils.GetTime(),
		SupportedFeatures: []string{
			"sidequest",
			"request_count_exclusions",
			"rate_limit_user_exclusions",
			"packages",
			"ai_monitoring",
			"wildcard_outbound_domains",
		},
	}

	response, err := SendCloudRequest(server, server.AikidoConfig.Endpoint, constants.EventsAPI, constants.EventsAPIMethod, startedEvent, constants.CloudRequestTimeoutInMs)
	if err != nil {
		LogCloudRequestError(server, "Error in sending start event: ", err)
		return
	}
	StoreCloudConfig(server, response)
}
