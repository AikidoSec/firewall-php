package utils

import (
	. "main/aikido_types"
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

func GetEndpointConfig(server *ServerData, method, path, route string) *EndpointData {
	if server == nil {
		return nil
	}
	server.CloudConfigMutex.Lock()
	defer server.CloudConfigMutex.Unlock()

	for _, m := range []string{method, "*"} {
		for _, candidate := range []string{path, route} {
			if endpoint, ok := server.CloudConfig.Endpoints[EndpointKey{Method: m, Route: candidate}]; ok {
				return &endpoint
			}
		}
	}
	return nil
}

func GetCloudConfigUpdatedAt(server *ServerData) int64 {
	server.CloudConfigMutex.Lock()
	defer server.CloudConfigMutex.Unlock()

	return server.CloudConfig.ConfigUpdatedAt
}
