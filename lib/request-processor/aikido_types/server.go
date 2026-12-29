package aikido_types

import (
	"main/ipc/protos"
	"net/netip"
	"regexp"
	"sync"
)

type ServerData struct {
	AikidoConfig        AikidoConfigData
	CloudConfig         CloudConfigData
	Sidequest           *protos.SidequestConfig
	CloudConfigMutex    sync.Mutex
	MiddlewareInstalled bool
	ParamMatchersMutex  sync.RWMutex
	ParamMatchers       map[string]*regexp.Regexp
}

func (s *ServerData) IsSidequestIP(ip string) bool {
	s.CloudConfigMutex.Lock()
	config := s.Sidequest
	s.CloudConfigMutex.Unlock()
	if !config.GetEnabled() || len(config.Ips) == 0 {
		return false
	}

	addr, err := netip.ParseAddr(ip)
	return err == nil && config.Ips[addr.Unmap().String()]
}
