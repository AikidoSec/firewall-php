package attack_wave_detection

import (
	"main/aikido_types"
	"testing"
)

func TestInitPreservesRequestsCountedDuringStartup(t *testing.T) {
	const ip = "192.0.2.1"
	server := aikido_types.NewServerData()
	window := aikido_types.NewSlidingWindow()
	window.Increment()
	server.AttackWave.IpQueues[ip] = window

	Init(server)
	defer Uninit(server)

	server.AttackWaveMutex.Lock()
	defer server.AttackWaveMutex.Unlock()
	if got := server.AttackWave.IpQueues[ip]; got == nil || got.Total != 1 {
		t.Fatal("startup discarded the first request in the current window")
	}
}
