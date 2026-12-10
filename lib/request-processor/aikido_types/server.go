package aikido_types

import (
	"main/ipc/protos"
	"regexp"
	"sync"
)

type ServerData struct {
	AikidoConfig        AikidoConfigData
	CloudConfig         CloudConfigData
	Sidequest           *protos.SidequestConfig
	CloudConfigMutex    sync.Mutex
	MiddlewareInstalled bool
	ParamMatchers       map[string]*regexp.Regexp
}
