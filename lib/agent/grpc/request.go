package grpc

import (
	. "main/aikido_types"
	"main/api_discovery"
	"main/cloud"
	"main/config"
	"main/constants"
	"main/ipc/protos"
	"main/log"
	"main/rate_limiting"
	"main/utils"
	"slices"
	"strings"
	"time"
)

func storeTotalStats(server *ServerData, route string, rateLimited bool) {
	excluded := server.CloudPolicy.ExcludesRequestFromCount(route)
	server.StatsData.StatsMutex.Lock()
	defer server.StatsData.StatsMutex.Unlock()

	if !excluded {
		server.StatsData.Requests += 1
	}
	if rateLimited {
		server.StatsData.RequestsRateLimited += 1
	}
}

func storeAttackStats(server *ServerData, req *protos.AttackDetected) {
	server.StatsData.StatsMutex.Lock()
	defer server.StatsData.StatsMutex.Unlock()

	server.StatsData.Attacks += 1
	if req.GetAttack().GetBlocked() {
		server.StatsData.AttacksBlocked += 1
	}
}

func storeAttackWaveStats(server *ServerData) {
	server.StatsData.StatsMutex.Lock()
	defer server.StatsData.StatsMutex.Unlock()

	server.StatsData.AttackWaves += 1
}

func storePackages(server *ServerData, packages map[string]string) {
	server.PackagesMutex.Lock()
	defer server.PackagesMutex.Unlock()

	for packageName, packageVersion := range packages {
		server.Packages[packageName] = Package{
			Name:       packageName,
			Version:    packageVersion,
			RequiredAt: utils.GetTime(),
		}
	}
}

func storeMonitoredListsMatches(m *map[string]int, lists []string) {
	if *m == nil {
		*m = make(map[string]int)
	}

	for _, list := range lists {
		if _, exists := (*m)[list]; !exists {
			(*m)[list] = 0
		}
		(*m)[list] += 1
	}
}

func storeSinkStats(server *ServerData, protoSinkStats *protos.MonitoredSinkStats) {
	server.StatsData.StatsMutex.Lock()
	defer server.StatsData.StatsMutex.Unlock()

	sink := protoSinkStats.GetSink()
	monitoredSinkTimings, found := server.StatsData.MonitoredSinkTimings[sink]
	if !found {
		monitoredSinkTimings = MonitoredSinkTimings{}
	}

	monitoredSinkTimings.Kind = protoSinkStats.Kind
	monitoredSinkTimings.AttacksDetected.Total += int(protoSinkStats.GetAttacksDetected())
	monitoredSinkTimings.AttacksDetected.Blocked += int(protoSinkStats.GetAttacksBlocked())
	monitoredSinkTimings.InterceptorThrewError += int(protoSinkStats.GetInterceptorThrewError())
	monitoredSinkTimings.WithoutContext += int(protoSinkStats.GetWithoutContext())
	monitoredSinkTimings.Total += int(protoSinkStats.GetTotal())

	server.StatsData.MonitoredSinkTimings[sink] = monitoredSinkTimings
}

func getApiSpecData(apiSpec *protos.APISpec) (*protos.DataSchema, string, *protos.DataSchema, []*protos.APIAuthType) {
	if apiSpec == nil {
		return nil, "", nil, nil
	}

	var bodyDataSchema *protos.DataSchema = nil
	var bodyType string = ""
	if apiSpec.Body != nil {
		bodyDataSchema = apiSpec.Body.Schema
		bodyType = apiSpec.Body.Type
	}

	return bodyDataSchema, bodyType, apiSpec.Query, apiSpec.Auth
}

func getMergedApiSpec(currentApiSpec *protos.APISpec, newApiSpec *protos.APISpec) *protos.APISpec {
	if newApiSpec == nil {
		return currentApiSpec
	}
	if currentApiSpec == nil {
		return newApiSpec
	}

	currentBodySchema, currentBodyType, currentQuerySchema, currentAuth := getApiSpecData(currentApiSpec)
	newBodySchema, newBodyType, newQuerySchema, newAuth := getApiSpecData(newApiSpec)

	mergedBodySchema := api_discovery.MergeDataSchemas(currentBodySchema, newBodySchema)
	mergedQuerySchema := api_discovery.MergeDataSchemas(currentQuerySchema, newQuerySchema)
	mergedAuth := api_discovery.MergeApiAuthTypes(currentAuth, newAuth)
	if mergedBodySchema == nil && mergedQuerySchema == nil && mergedAuth == nil {
		return nil
	}

	mergedBodyType := newBodyType
	if mergedBodyType == "" {
		mergedBodyType = currentBodyType
	}

	return &protos.APISpec{
		Body: &protos.APIBodyInfo{
			Type:   mergedBodyType,
			Schema: mergedBodySchema,
		},
		Query: mergedQuerySchema,
		Auth:  mergedAuth,
	}
}

func storeRoute(server *ServerData, method string, route string, apiSpec *protos.APISpec, rateLimited bool) {
	server.RoutesMutex.Lock()
	defer server.RoutesMutex.Unlock()

	if _, ok := server.Routes[route]; !ok {
		server.Routes[route] = make(map[string]*Route)
		utils.RemoveOldestFromMapIfMaxExceeded(&server.Routes, &server.RoutesQueue, route)
	}

	routeData, ok := server.Routes[route][method]
	if !ok {
		routeData = &Route{Path: route, Method: method}
		server.Routes[route][method] = routeData
	}

	routeData.Hits++
	routeData.ApiSpec = getMergedApiSpec(routeData.ApiSpec, apiSpec)
	if rateLimited {
		routeData.RateLimitedCount += 1
	}
}

// incrementSlidingWindowEntry ensures a SlidingWindow exists for the given key and increments it.
func incrementSlidingWindowEntry(m map[string]*SlidingWindow, key string) *SlidingWindow {
	if key == "" {
		return nil
	}

	entry, exists := m[key]
	if !exists {
		if len(m) >= constants.MaxSlidingWindowEntries {
			return nil
		}
		entry = NewSlidingWindow()
		m[key] = entry
	}

	entry.Increment()
	return entry
}

// updateAttackWaveCountsAndDetect implements the attack wave detection logic:
//  1. Validates the request is from a web scanner and has a valid IP address
//  2. Increments the sliding window counter for this IP and collects request samples
//  3. Applies throttling: if an event was recently sent for this IP (within minBetween window),
//     returns early without checking threshold or sending another event
//  4. Checks if the total count within the sliding window exceeds the threshold
//  5. If threshold exceeded: records the event time on the queue, logs the detection, and sends event with samples to cloud
func updateAttackWaveCountsAndDetect(server *ServerData, isWebScanner bool, ip string, userId string, userAgent string, method string, url string) bool {
	if !isWebScanner || ip == "" {
		return false
	}

	now := utils.GetTime()

	server.AttackWaveMutex.Lock()
	defer server.AttackWaveMutex.Unlock()

	// increment for this request
	queue := incrementSlidingWindowEntry(server.AttackWave.IpQueues, ip)

	// apply throttling: skip if an event for this IP was recently sent (within MinBetween window)
	if lastSentTime, exists := server.AttackWave.LastSent[ip]; exists && now-lastSentTime < server.AttackWave.MinBetween {
		return false
	}

	// Add this request as a sample
	if queue != nil {
		queue.AddSample(method, url, server.AttackWave.MaxSamplesPerIP)
	}

	// check threshold within window
	if queue == nil || queue.Total < server.AttackWave.Threshold {
		return false // threshold not reached
	}

	// threshold reached -> record event and send to cloud
	server.AttackWave.LastSent[ip] = now
	if server.Logger != nil {
		log.Infof(server.Logger, "Attack wave detected from IP: %s", ip)
	}

	storeAttackWaveStats(server)

	// report event to cloud
	cloud.ScheduleAttackDetectedEvent(server, &protos.AttackDetected{
		Token:   server.AikidoConfig.Token,
		Request: &protos.Request{IpAddress: ip, UserAgent: userAgent},
		Attack: &protos.Attack{
			Metadata: []*protos.Metadata{{
				Key:   "samples",
				Value: utils.JsonMarshal(queue.Samples),
			}},
			UserId: userId,
		},
	}, "detected_attack_wave")
	return true
}

func getRateLimitingValue(server *ServerData, method, route string) *RateLimitingValue {
	rateLimitingDataForEndpoint, exists := server.RateLimitingMap[RateLimitingKey{Method: method, Route: route}]
	if !exists {
		return nil
	}
	return rateLimitingDataForEndpoint
}

func getWildcardRateLimitingValues(server *ServerData, method, route string) []*RateLimitingValue {
	wildcardRatelimitingValues := []*RateLimitingValue{}

	for key, r := range server.RateLimitingWildcardMap {
		if key.Method != method {
			continue
		}
		if r.RouteRegex.MatchString(route) {
			wildcardRatelimitingValues = append(wildcardRatelimitingValues, r.RateLimitingValue)
		}
	}
	return wildcardRatelimitingValues
}

func getWildcardMatchingRateLimitingValues(server *ServerData, method, route, routeParsed string) []*RateLimitingValue {
	rateLimitingDataArray := []*RateLimitingValue{}
	wildcardMethodRateLimitingData := getRateLimitingValue(server, "*", routeParsed)
	if wildcardMethodRateLimitingData != nil {
		rateLimitingDataArray = append(rateLimitingDataArray, wildcardMethodRateLimitingData)
	}
	rateLimitingDataArray = append(rateLimitingDataArray, getWildcardRateLimitingValues(server, method, route)...)
	rateLimitingDataArray = append(rateLimitingDataArray, getWildcardRateLimitingValues(server, "*", route)...)

	slices.SortFunc(rateLimitingDataArray, func(i, j *RateLimitingValue) int {
		// Sort endpoints based on the amount of * in the route
		return strings.Count(j.Route, "*") - strings.Count(i.Route, "*")
	})
	return rateLimitingDataArray
}

func getRateLimitingDataForEndpoint(server *ServerData, method, route, routeParsed string) *RateLimitingValue {
	server.RateLimitingMutex.RLock()
	defer server.RateLimitingMutex.RUnlock()

	// Check for exact match first
	rateLimitingDataMatch := getRateLimitingValue(server, method, routeParsed)
	if rateLimitingDataMatch != nil {
		return rateLimitingDataMatch
	}

	// If no exact match, check for the most restrictive wildcard match
	wildcardMatches := getWildcardMatchingRateLimitingValues(server, method, route, routeParsed)
	if len(wildcardMatches) == 0 {
		return nil
	}

	slices.SortFunc(wildcardMatches, func(i, j *RateLimitingValue) int {
		aRate := float64(i.Config.MaxRequests) / float64(i.Config.WindowSizeInMinutes)
		bRate := float64(j.Config.MaxRequests) / float64(j.Config.WindowSizeInMinutes)
		return int(aRate - bRate)
	})

	return wildcardMatches[0]
}

func getRateLimitingStatus(server *ServerData, method, route, routeParsed, user, ip, rateLimitGroup string) *protos.RateLimitingStatus {
	if server == nil {
		return nil
	}

	endpoint := getRateLimitingDataForEndpoint(server, method, route, routeParsed)
	if endpoint == nil {
		return &protos.RateLimitingStatus{Block: false}
	}

	// Rate limit by group first, then user, then IP.
	countsMap := endpoint.IpCounts
	key := ip
	trigger := "ip"
	if rateLimitGroup != "" {
		countsMap = endpoint.RateLimitGroupCounts
		key = rateLimitGroup
		trigger = "group"
	} else if user != "" {
		countsMap = endpoint.UserCounts
		key = user
		trigger = "user"
	}

	// Keep the threshold check and increment atomic across concurrent requests.
	endpoint.Mutex.Lock()
	now := time.Now()
	rate_limiting.AdvanceEndpointQueues(endpoint, now)

	window := countsMap[key]
	if window == nil || window.Total < endpoint.Config.MaxRequests {
		incrementSlidingWindowEntry(countsMap, key)
		endpoint.Mutex.Unlock()
		return &protos.RateLimitingStatus{Block: false}
	}

	retryAfter := window.RetryAfter(
		endpoint.Config.WindowSizeInMinutes,
		endpoint.Config.MaxRequests,
		endpoint.NextResetAt,
		now,
	)
	requestCount := window.Total
	endpoint.Mutex.Unlock()

	log.Infof(server.Logger,
		"Rate limited request for %s %s - %s %s - count %d",
		trigger, key, method, routeParsed, requestCount)

	return &protos.RateLimitingStatus{
		Block:      true,
		Trigger:    trigger,
		RetryAfter: retryAfter,
	}
}

func getIpsList(ipsList map[string]IpBlocklist) map[string]*protos.IpList {
	m := make(map[string]*protos.IpList)
	for ipBlocklistSource, ipBlocklist := range ipsList {
		m[ipBlocklistSource] = &protos.IpList{Description: ipBlocklist.Description, Ips: ipBlocklist.Ips}
	}
	return m
}

func getCloudConfig(server *ServerData, configUpdatedAt int64) *protos.CloudConfig {
	if server == nil {
		return nil
	}

	server.CloudPolicy.ConfigCacheMutex.Lock()
	defer server.CloudPolicy.ConfigCacheMutex.Unlock()

	if server.CloudPolicy.CloudConfig.ConfigUpdatedAt <= configUpdatedAt {
		return nil
	}

	return cloudConfigSnapshotLocked(server)
}

func subscribedConfig(server *ServerData) (*protos.CloudConfig, <-chan struct{}) {
	policy := server.CloudPolicy
	policy.ConfigCacheMutex.Lock()
	defer policy.ConfigCacheMutex.Unlock()
	// Capture the signal with the snapshot so an update during Send wakes this subscriber.
	if policy.ConfigChanged == nil {
		policy.ConfigChanged = make(chan struct{})
	}
	if policy.CloudConfig.ConfigUpdatedAt == 0 {
		return nil, policy.ConfigChanged
	}
	return cloudConfigSnapshotLocked(server), policy.ConfigChanged
}

func cloudConfigSnapshotLocked(server *ServerData) *protos.CloudConfig {
	blocking := config.GetBlocking(server)
	if override := server.CloudPolicy.CloudConfig.Block; override != nil {
		blocking = *override
	}
	cloudConfig := &protos.CloudConfig{
		ConfigUpdatedAt:          server.CloudPolicy.CloudConfig.ConfigUpdatedAt,
		BlockedUserIds:           server.CloudPolicy.CloudConfig.BlockedUserIds,
		BypassedIps:              server.CloudPolicy.CloudConfig.BypassedIps,
		BlockedIps:               getIpsList(server.CloudPolicy.CloudLists.BlockedIpsList),
		AllowedIps:               getIpsList(server.CloudPolicy.CloudLists.AllowedIpsList),
		BlockedUserAgents:        server.CloudPolicy.CloudLists.BlockedUserAgents,
		MonitoredIps:             getIpsList(server.CloudPolicy.CloudLists.MonitoredIpsList),
		MonitoredUserAgents:      server.CloudPolicy.CloudLists.MonitoredUserAgents,
		UserAgentDetails:         server.CloudPolicy.CloudLists.UserAgentDetails,
		Block:                    blocking,
		BlockNewOutgoingRequests: server.CloudPolicy.CloudConfig.BlockNewOutgoingRequests,
	}

	for _, endpoint := range server.CloudPolicy.CloudConfig.Endpoints {
		cloudConfig.Endpoints = append(cloudConfig.Endpoints, &protos.Endpoint{
			Method:             endpoint.Method,
			Route:              endpoint.Route,
			ForceProtectionOff: endpoint.ForceProtectionOff,
			AllowedIPAddresses: endpoint.AllowedIPAddresses,
			RateLimiting: &protos.RateLimiting{
				Enabled: endpoint.RateLimiting.Enabled,
			},
		})
	}

	for _, domain := range server.CloudPolicy.CloudConfig.OutboundDomains {
		cloudConfig.OutboundDomains = append(cloudConfig.OutboundDomains, &protos.OutboundDomain{
			Hostname: domain.Hostname,
			Block:    domain.Mode == "block",
		})
	}

	return cloudConfig
}

func onUserEvent(server *ServerData, id string, username string, ip string) {
	server.UsersMutex.Lock()
	defer server.UsersMutex.Unlock()

	if _, exists := server.Users[id]; exists {
		server.Users[id] = User{
			ID:            id,
			Name:          username,
			LastIpAddress: ip,
			FirstSeenAt:   server.Users[id].FirstSeenAt,
			LastSeenAt:    utils.GetTime(),
		}
		return
	}

	utils.RemoveOldestFromMapIfMaxExceeded(&server.Users, &server.UsersQueue, id)

	server.Users[id] = User{
		ID:            id,
		Name:          username,
		LastIpAddress: ip,
		FirstSeenAt:   utils.GetTime(),
		LastSeenAt:    utils.GetTime(),
	}

}
