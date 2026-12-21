package aikido_types

import (
	"main/ipc/protos"
	"math"
)

type AITokens struct {
	Input      int64 `json:"input"`
	Output     int64 `json:"output"`
	Total      int64 `json:"total"`
	CacheRead  int64 `json:"cacheRead"`
	CacheWrite int64 `json:"cacheWrite"`
}

type AIStats struct {
	Provider string   `json:"provider"`
	Model    string   `json:"model"`
	Calls    int64    `json:"calls"`
	Tokens   AITokens `json:"tokens"`
}

type AIKey struct{ Provider, Model string }

func (server *ServerData) StoreAIUsage(call *protos.AIUsage) {
	if call == nil || call.Provider == "" || call.Model == "" {
		return
	}
	server.AIMutex.Lock()
	defer server.AIMutex.Unlock()
	if server.AI == nil {
		server.AI = make(map[AIKey]AIStats)
	}
	key := AIKey{Provider: call.Provider, Model: call.Model}
	stats, found := server.AI[key]
	if !found && len(server.AI) >= MaxNumberOfStoredAIStats {
		return
	}
	stats.Provider, stats.Model = call.Provider, call.Model
	stats.Calls += safeIncrement(stats.Calls, 1)
	tokens := &stats.Tokens
	input := safeIncrement(tokens.Total, call.Input)
	output := safeIncrement(tokens.Total+input, call.Output)
	tokens.Input += input
	tokens.Output += output
	tokens.Total += input + output
	tokens.CacheRead += safeIncrement(tokens.CacheRead, call.CacheRead)
	tokens.CacheWrite += safeIncrement(tokens.CacheWrite, call.CacheWrite)
	server.AI[key] = stats
}

func safeIncrement(current, count int64) int64 {
	if count < 0 || count > math.MaxInt64-current {
		return 0
	}
	return count
}
