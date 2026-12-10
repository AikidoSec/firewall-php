package cloud

import (
	. "main/aikido_types"
	"main/constants"
	"main/log"
	"main/utils"
	"sync/atomic"
	"time"
)

func GetHostnamesAndClear(server *ServerData) []Hostname {
	server.HostnamesMutex.Lock()
	defer server.HostnamesMutex.Unlock()

	var hostnames []Hostname
	for domain := range server.Hostnames {
		for port := range server.Hostnames[domain] {
			hostnames = append(hostnames, Hostname{URL: domain, Port: port, Hits: server.Hostnames[domain][port]})
		}
	}

	server.Hostnames = make(map[string]map[uint32]uint64)
	server.HostnamesQueue.Clear()
	return hostnames
}

func GetRoutesAndClear(server *ServerData) []Route {
	server.RoutesMutex.Lock()
	defer server.RoutesMutex.Unlock()

	var routes []Route
	for _, methodsMap := range server.Routes {
		for _, routeData := range methodsMap {
			if routeData.Hits == 0 {
				continue
			}
			routes = append(routes, *routeData)
			routeData.Hits = 0
		}
	}

	// Clear routes data
	server.Routes = make(map[string]map[string]*Route)
	server.RoutesQueue.Clear()
	return routes
}

func GetUsersAndClear(server *ServerData) []User {
	server.UsersMutex.Lock()
	defer server.UsersMutex.Unlock()

	var users []User
	for _, user := range server.Users {
		users = append(users, user)
	}

	server.Users = make(map[string]User)
	server.UsersQueue.Clear()
	return users
}

func GetAIUsageAndClear(server *ServerData) []AIStats {
	server.AIMutex.Lock()
	defer server.AIMutex.Unlock()

	calls := make([]AIStats, 0, len(server.AI))
	for _, call := range server.AI {
		calls = append(calls, call)
	}
	clear(server.AI)
	return calls
}

func GetMonitoredSinkStatsAndClear(server *ServerData) map[string]MonitoredSinkStats {
	monitoredSinkStats := make(map[string]MonitoredSinkStats)
	for sink, stats := range server.StatsData.MonitoredSinkTimings {
		monitoredSinkStats[sink] = MonitoredSinkStats{
			Kind:                  stats.Kind,
			AttacksDetected:       stats.AttacksDetected,
			InterceptorThrewError: stats.InterceptorThrewError,
			WithoutContext:        stats.WithoutContext,
			Total:                 stats.Total,
		}
	}
	clear(server.StatsData.MonitoredSinkTimings)
	return monitoredSinkStats
}

func GetPackages(server *ServerData) []Package {
	server.PackagesMutex.Lock()
	defer server.PackagesMutex.Unlock()

	packages := []Package{}
	for _, p := range server.Packages {
		packages = append(packages, p)
	}

	return packages
}

func GetIpsBreakdownAndClear(server *ServerData) MonitoredListsBreakdown {
	m := MonitoredListsBreakdown{
		Breakdown: server.StatsData.IpAddressesMatches,
	}
	server.StatsData.IpAddressesMatches = make(map[string]int)
	return m
}

func GetUserAgentsBreakdownAndClear(server *ServerData) MonitoredListsBreakdown {
	m := MonitoredListsBreakdown{
		Breakdown: server.StatsData.UserAgentsMatches,
	}
	server.StatsData.UserAgentsMatches = make(map[string]int)
	return m
}

func GetStatsAndClear(server *ServerData) Stats {
	server.StatsData.StatsMutex.Lock()
	defer server.StatsData.StatsMutex.Unlock()

	stats := Stats{
		Operations: GetMonitoredSinkStatsAndClear(server),
		StartedAt:  server.StatsData.StartedAt,
		EndedAt:    utils.GetTime(),
		Requests: Requests{
			Total:       server.StatsData.Requests,
			RateLimited: server.StatsData.RequestsRateLimited,
			Aborted:     server.StatsData.RequestsAborted,
			AttacksDetected: AttacksDetected{
				Total:   server.StatsData.Attacks,
				Blocked: server.StatsData.AttacksBlocked,
			},
			AttackWaves: AttacksDetected{
				Total:   server.StatsData.AttackWaves,
				Blocked: server.StatsData.AttackWavesBlocked,
			},
		},
		UserAgents:  GetUserAgentsBreakdownAndClear(server),
		IpAddresses: GetIpsBreakdownAndClear(server),
	}

	server.StatsData.StartedAt = utils.GetTime()
	server.StatsData.Requests = 0
	server.StatsData.RequestsAborted = 0
	server.StatsData.RequestsRateLimited = 0
	server.StatsData.Attacks = 0
	server.StatsData.AttacksBlocked = 0
	server.StatsData.AttackWaves = 0
	server.StatsData.AttackWavesBlocked = 0

	return stats
}

func GetMiddlewareInstalled(server *ServerData) bool {
	return atomic.LoadUint32(&server.MiddlewareInstalled) == 1
}

func ResetHeartbeatTicker(server *ServerData) {
	if !server.CloudPolicy.CloudConfig.ReceivedAnyStats {
		log.Info(server.Logger, "Resetting HeartbeatTicker to 1m!")
		server.PollingData.HeartbeatTicker.Reset(1 * time.Minute)
	} else {
		if server.CloudPolicy.CloudConfig.HeartbeatIntervalInMS >= constants.MinHeartbeatIntervalInMS {
			log.Infof(server.Logger, "Resetting HeartbeatTicker to %dms!", server.CloudPolicy.CloudConfig.HeartbeatIntervalInMS)
			server.PollingData.HeartbeatTicker.Reset(time.Duration(server.CloudPolicy.CloudConfig.HeartbeatIntervalInMS) * time.Millisecond)
		}
	}
}

func SendHeartbeatEvent(server *ServerData) {
	heartbeatEvent := Heartbeat{
		Type:                "heartbeat",
		Agent:               GetAgentInfo(server),
		Time:                utils.GetTime(),
		Stats:               GetStatsAndClear(server),
		Hostnames:           GetHostnamesAndClear(server),
		Routes:              GetRoutesAndClear(server),
		Users:               GetUsersAndClear(server),
		Packages:            GetPackages(server),
		AI:                  GetAIUsageAndClear(server),
		MiddlewareInstalled: GetMiddlewareInstalled(server),
	}

	response, err := SendCloudRequest(server, server.AikidoConfig.Endpoint, constants.EventsAPI, constants.EventsAPIMethod, heartbeatEvent, constants.CloudRequestTimeoutInMs)
	if err != nil {
		LogCloudRequestError(server, "Error in sending heartbeat event: ", err)
		return
	}
	StoreCloudConfig(server, response)
}
