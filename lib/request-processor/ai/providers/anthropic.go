package providers

import "main/ipc/protos"

type anthropicResponse struct {
	Model string `json:"model"`
	Usage *struct {
		Input      int64 `json:"input_tokens"`
		Output     int64 `json:"output_tokens"`
		CacheRead  int64 `json:"cache_read_input_tokens"`
		CacheWrite int64 `json:"cache_creation_input_tokens"`
	} `json:"usage"`
}

func ParseAnthropic(body []byte, usage *protos.AIUsage) bool {
	response := decodeAnthropic(body)
	if response == nil {
		return false
	}
	rawUsage := response.Usage
	// Anthropic's input_tokens excludes cache reads and writes.
	usage.Model = response.Model
	usage.Input = rawUsage.Input + rawUsage.CacheRead + rawUsage.CacheWrite
	usage.Output = rawUsage.Output
	usage.CacheRead = rawUsage.CacheRead
	usage.CacheWrite = rawUsage.CacheWrite
	return true
}

func decodeAnthropic(body []byte) *anthropicResponse {
	var response *anthropicResponse
	if unmarshalResponse(body, &response) != nil || response == nil || response.Usage == nil {
		return nil
	}
	return response
}
