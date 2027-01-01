package context

// #include "../../API.h"
import "C"
import (
	"main/aikido_types"
	"main/instance"
	"main/log"
	"main/utils"
	"strconv"
)

/*
	Context caching functions are present in this package.
	These cache data for each request instance.
	In this way, the code can request data on demand from the request context cache,
	and if the data it not yet initialized, only than it is requested from PHP (C++ extension) via callback.
	This allows to copy data from PHP only once per request and only when needed.
*/

func ContextSetString(instance *instance.RequestProcessorInstance, context_id int, m **string) {
	if *m != nil {
		return
	}

	c := GetContext(instance)
	if c.Callback == nil {
		return
	}

	temp := c.Callback(instance, context_id)
	*m = &temp
}

func ContextSetStatusCode(instance *instance.RequestProcessorInstance) {
	c := GetContext(instance)
	if c.StatusCode != nil {
		return
	}
	if c.Callback == nil {
		return
	}
	status_code_str := c.Callback(instance, C.CONTEXT_STATUS_CODE)
	status_code, err := strconv.Atoi(status_code_str)
	if err != nil {
		log.Warnf(instance, "Error parsing status code %v: %v", status_code_str, err)
		return
	}
	c.StatusCode = &status_code
}

func ContextSetParsedRoute(instance *instance.RequestProcessorInstance) {
	parsedRoute := utils.BuildRouteFromURL(instance, GetRoute(instance))
	c := GetContext(instance)
	c.RouteParsed = &parsedRoute
}

func ContextSetMethod(instance *instance.RequestProcessorInstance) {
	c := GetContext(instance)
	ContextSetString(instance, C.CONTEXT_METHOD, &c.Method)
}

func ContextSetUrl(instance *instance.RequestProcessorInstance) {
	c := GetContext(instance)
	ContextSetString(instance, C.CONTEXT_URL, &c.URL)
}

func ContextSetUserAgent(instance *instance.RequestProcessorInstance) {
	c := GetContext(instance)
	ContextSetString(instance, C.CONTEXT_HEADER_USER_AGENT, &c.UserAgent)
}

func ContextSetIp(instance *instance.RequestProcessorInstance) {
	c := GetContext(instance)
	if c.IP != nil {
		return
	}
	if c.Callback == nil || c.instance.GetCurrentServer() == nil {
		return
	}
	var trustProxy aikido_types.TrustProxyConfig
	if value := c.Callback(instance, C.CONTEXT_TRUST_PROXY); value != "" {
		trustProxy = utils.ParseTrustProxy(value)
	}
	remoteAddress := c.Callback(instance, C.CONTEXT_REMOTE_ADDRESS)
	clientIpHeader := c.Callback(instance, C.CONTEXT_HEADER_CLIENT_IP)

	ip, isBehindTrustedProxy := utils.GetIpFromRequest(trustProxy, remoteAddress, clientIpHeader)
	c.IP = &ip
	c.IsBehindTrustedProxy = &isBehindTrustedProxy
}

func ContextSetIsIpBypassed(instance *instance.RequestProcessorInstance) {
	c := GetContext(instance)
	if c.IsIpBypassed != nil {
		return
	}

	server := c.instance.GetCurrentServer()
	isIpBypassed := utils.IsIpBypassed(instance, server, GetIp(instance))
	c.IsIpBypassed = &isIpBypassed
}

func ContextSetRateLimitGroup(instance *instance.RequestProcessorInstance) {
	c := GetContext(instance)
	if c.RateLimitGroup != nil {
		return
	}
	if c.Callback == nil {
		return
	}
	rateLimitGroup := c.Callback(instance, C.CONTEXT_RATE_LIMIT_GROUP)
	c.RateLimitGroup = &rateLimitGroup
}

func ContextSetExactEndpointConfigs(instance *instance.RequestProcessorInstance) {
	c := GetContext(instance)
	if c.ExactEndpointConfigs != nil {
		return
	}

	server := c.instance.GetCurrentServer()
	if server == nil {
		return
	}

	configs := utils.GetExactEndpointConfigs(server, GetMethod(instance), GetRoute(instance), GetParsedRoute(instance))
	c.ExactEndpointConfigs = &configs
}

func ContextSetWildcardEndpointsConfigs(instance *instance.RequestProcessorInstance) {
	c := GetContext(instance)
	if c.WildcardEndpointsConfigs != nil {
		return
	}

	// Per-thread isolation via sync.Map prevents context bleeding
	server := c.instance.GetCurrentServer()
	if server == nil {
		return
	}

	wildcardEndpointsConfigs := utils.GetWildcardEndpointsConfigs(server, GetMethod(instance), GetParsedRoute(instance))
	c.WildcardEndpointsConfigs = &wildcardEndpointsConfigs
}

func ContextSetIsEndpointProtectionTurnedOff(instance *instance.RequestProcessorInstance) {
	c := GetContext(instance)
	if c.IsEndpointProtectionTurnedOff != nil {
		return
	}

	isEndpointProtectionTurnedOff := false

	for endpoint := range matchingEndpointConfigs(instance) {
		if endpoint.ForceProtectionOff {
			isEndpointProtectionTurnedOff = true
			break
		}
	}
	c.IsEndpointProtectionTurnedOff = &isEndpointProtectionTurnedOff
}

func ContextSetIsEndpointConfigured(instance *instance.RequestProcessorInstance) {
	c := GetContext(instance)
	if c.IsEndpointConfigured != nil {
		return
	}

	IsEndpointConfigured := false

	for range matchingEndpointConfigs(instance) {
		IsEndpointConfigured = true
		break
	}
	c.IsEndpointConfigured = &IsEndpointConfigured
}

func ContextSetIsEndpointRateLimitingEnabled(instance *instance.RequestProcessorInstance) {
	c := GetContext(instance)
	if c.IsEndpointRateLimitingEnabled != nil {
		return
	}

	IsEndpointRateLimitingEnabled := false

	for endpoint := range matchingEndpointConfigs(instance) {
		if endpoint.RateLimitingEnabled {
			IsEndpointRateLimitingEnabled = true
			break
		}
	}
	c.IsEndpointRateLimitingEnabled = &IsEndpointRateLimitingEnabled
}

func ContextSetIsEndpointIpAllowed(instance *instance.RequestProcessorInstance) {
	c := GetContext(instance)
	if c.IsEndpointIpAllowed != nil {
		return
	}

	ip := GetIp(instance)

	isEndpointIpAllowed := utils.NoConfig

	server := c.instance.GetCurrentServer()
	for endpoint := range matchingEndpointConfigs(instance) {
		result := utils.IsIpAllowedOnEndpoint(instance, server, endpoint.AllowedIPAddresses, ip)
		if result == utils.Found {
			isEndpointIpAllowed = utils.Found
			break
		}
		if result == utils.NotFound {
			isEndpointIpAllowed = utils.NotFound
		}
	}

	c.IsEndpointIpAllowed = &isEndpointIpAllowed
}

func ContextSetIsEndpointRateLimited(instance *instance.RequestProcessorInstance) {
	c := GetContext(instance)
	c.IsEndpointRateLimited = true
}
