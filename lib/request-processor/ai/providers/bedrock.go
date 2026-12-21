package providers

import (
	"main/ipc/protos"
	"strings"
)

type bedrockConverseResponse struct {
	Model string `json:"model"`
	Usage *struct {
		Input      int64 `json:"inputTokens"`
		Output     int64 `json:"outputTokens"`
		CacheRead  int64 `json:"cacheReadInputTokens"`
		CacheWrite int64 `json:"cacheWriteInputTokens"`
	} `json:"usage"`
}

func ParseBedrockConverse(body []byte, usage *protos.AIUsage) bool {
	var response *bedrockConverseResponse
	if unmarshalResponse(body, &response) != nil || response == nil || response.Usage == nil {
		return false
	}
	rawUsage := response.Usage
	// Bedrock's inputTokens excludes cache reads and writes.
	usage.Model = bedrockModel(usage.Model, response.Model)
	usage.Input = rawUsage.Input + rawUsage.CacheRead + rawUsage.CacheWrite
	usage.Output = rawUsage.Output
	usage.CacheRead = rawUsage.CacheRead
	usage.CacheWrite = rawUsage.CacheWrite
	return true
}

func ParseBedrockInvoke(body []byte, usage *protos.AIUsage) bool {
	response := decodeAnthropic(body)
	if response == nil {
		return false
	}
	rawUsage := response.Usage
	usage.Model = bedrockModel(usage.Model, response.Model)
	usage.Input = rawUsage.Input + rawUsage.CacheRead + rawUsage.CacheWrite
	usage.Output = rawUsage.Output
	usage.CacheRead = rawUsage.CacheRead
	usage.CacheWrite = rawUsage.CacheWrite
	return true
}

func bedrockModel(model, responseModel string) string {
	if strings.HasPrefix(model, "arn:") && responseModel != "" {
		return responseModel
	}
	return model
}
