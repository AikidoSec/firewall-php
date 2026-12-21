package ai

import (
	"main/ai/providers"
	"main/ipc/protos"
	"main/utils"
	"math"
	"regexp"
	"strings"
)

const maxBodyBytes = 2 * 1024 * 1024

var modelID = regexp.MustCompile(`^\w[\w.:+-]*(/[\w.:+-]+)*(@\d+)?$`)

func validModelID(model string) bool {
	if len(model) > 256 || !modelID.MatchString(model) {
		return false
	}
	// The secret detector skips hyphenated strings, including keys with a prefix.
	for part := range strings.FieldsFuncSeq(model, func(r rune) bool { return strings.ContainsRune(".:/@+-_", r) }) {
		if utils.LooksLikeASecret(part) {
			return false
		}
	}
	return true
}

func ParseResponse(kind ResponseKind, usage *protos.AIUsage, body string) *protos.AIUsage {
	if usage == nil || len(body) > maxBodyBytes {
		return nil
	}
	var parsed bool
	switch kind {
	case openAIChat:
		parsed = providers.ParseOpenAIChat([]byte(body), usage)
	case openAIResponses:
		parsed = providers.ParseOpenAIResponses([]byte(body), usage)
	case anthropic:
		parsed = providers.ParseAnthropic([]byte(body), usage)
	case gemini:
		parsed = providers.ParseGemini([]byte(body), usage)
	case geminiInteraction:
		parsed = providers.ParseGeminiInteraction([]byte(body), usage)
	case bedrockConverse:
		parsed = providers.ParseBedrockConverse([]byte(body), usage)
	case bedrockInvoke:
		parsed = providers.ParseBedrockInvoke([]byte(body), usage)
	}
	if !parsed || !validModelID(usage.Model) {
		return nil
	}
	if usage.Input < 0 || usage.Output < 0 || usage.CacheRead < 0 || usage.CacheWrite < 0 {
		return nil
	}
	if usage.Input > math.MaxInt64-usage.Output {
		return nil
	}
	return usage
}
