package utils

import (
	. "main/aikido_types"
	"slices"
)

func GetWildcardEndpointsConfigsForMethod(server *ServerData, method string) []WildcardEndpointData {
	wildcardRoutesForMethod, found := server.CloudConfig.WildcardEndpoints[method]
	if !found {
		return []WildcardEndpointData{}
	}
	return wildcardRoutesForMethod
}

func GetWildcardEndpointsConfigs(server *ServerData, method string, route string) []EndpointData {
	if server == nil {
		return []EndpointData{}
	}
	server.CloudConfigMutex.Lock()
	defer server.CloudConfigMutex.Unlock()

	// We prioritize defined methods over wildcard methods
	wildcardRoutes := GetWildcardEndpointsConfigsForMethod(server, method)
	wildcardRoutes = append(wildcardRoutes, GetWildcardEndpointsConfigsForMethod(server, "*")...)

	matchedEndpointsData := []EndpointData{}
	for _, wildcardEndpointData := range wildcardRoutes {
		if wildcardEndpointData.RouteRegex.MatchString(route) {
			matchedEndpointsData = append(matchedEndpointsData, wildcardEndpointData.Data)
		}
	}
	return matchedEndpointsData
}

func GetExactEndpointConfigs(server *ServerData, method, path, route string) []EndpointData {
	if server == nil {
		return nil
	}
	server.CloudConfigMutex.Lock()
	defer server.CloudConfigMutex.Unlock()

	var matches []EndpointData
	routes := slices.Compact([]string{path, route})
	for _, m := range slices.Compact([]string{method, "*"}) {
		for _, candidate := range routes {
			matches = append(matches, server.CloudConfig.Endpoints[EndpointKey{Method: m, Route: candidate}]...)
		}
	}
	return matches
}

func GetCloudConfigUpdatedAt(server *ServerData) int64 {
	server.CloudConfigMutex.Lock()
	defer server.CloudConfigMutex.Unlock()

	return server.CloudConfig.ConfigUpdatedAt
}
