package main

import (
	"fmt"
	"main/context"
	"main/instance"
	"main/utils"
)

func OnRegisterParamMatcherEvent(instance *instance.RequestProcessorInstance) string {
	param, regex := context.GetParamMatcher(instance)
	if param == "" || regex == "" {
		return ""
	}

	if !utils.IsValidParamName(param) {
		return utils.GetMessageAction(fmt.Sprintf("Invalid param name: %s. Param names must match [a-zA-Z_]+", param))
	}

	routeChanged, err := context.RegisterParamMatcher(instance, param, regex)
	if err != nil {
		return utils.GetMessageAction(fmt.Sprintf("Error compiling param matcher %s -> regex \"%s\": %s", param, regex, err.Error()))
	}
	if routeChanged {
		return blockDisallowedEndpointIP(instance)
	}
	return ""
}
