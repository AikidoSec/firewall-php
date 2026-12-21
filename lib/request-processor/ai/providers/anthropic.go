package providers

import (
	"encoding/json"
	"main/ipc/protos"
)

type anthropicResponse struct {
	Model string `json:"model"`
	Usage *struct {
		Input      json.RawMessage `json:"input_tokens"`
		Output     json.RawMessage `json:"output_tokens"`
		CacheRead  int64           `json:"cache_read_input_tokens"`
		CacheWrite int64           `json:"cache_creation_input_tokens"`
	} `json:"usage"`
}

func ParseAnthropic(body []byte, usage *protos.AIUsage) bool {
	response := decodeAnthropic(body)
	if response == nil {
		return false
	}
	rawUsage := response.Usage
	input, output := response.inputOutputTokens()
	// Anthropic's input_tokens excludes cache reads and writes.
	usage.Model = response.Model
	usage.Input = input + rawUsage.CacheRead + rawUsage.CacheWrite
	usage.Output = output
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

func (response *anthropicResponse) inputOutputTokens() (int64, int64) {
	return tokenCount(response.Usage.Input), tokenCount(response.Usage.Output)
}
