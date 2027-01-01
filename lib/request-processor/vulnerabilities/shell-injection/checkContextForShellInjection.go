package shell_injection

import (
	"main/context"
	"main/helpers"
	"main/instance"
	"main/utils"
)

func CheckContextForShellInjection(instance *instance.RequestProcessorInstance, command string, operation string) *utils.InterceptorResult {
	trimmedCommand := helpers.TrimInvisible(command)
	for input := range context.Inputs(instance) {
		trimmedInputString := helpers.TrimInvisible(input.Value)
		if detectShellInjection(trimmedCommand, trimmedInputString) {
			return &utils.InterceptorResult{
				Operation:     operation,
				Kind:          utils.Shell_injection,
				Source:        input.Source,
				PathToPayload: context.InputPath(input),
				Metadata: map[string]string{
					"command": command,
				},
				Payload: input.Value,
			}
		}
	}

	return nil
}
