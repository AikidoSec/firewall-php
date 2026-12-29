package main

import (
	"encoding/json"
	"fmt"
	"html"
	"main/context"
	"main/grpc"
	"main/instance"
	"main/log"
	"main/utils"
	"time"
)

// 50 ms is the lowest tested timeout that kept rate limiting working under heavy CPU load; shorter values can let requests through.
const rateLimitingStatusTimeout = 50 * time.Millisecond

func GetAction(actionHandling, actionType, trigger, description, data string, responseCode int, retryAfter int64, message string) string {
	actionMap := map[string]interface{}{
		"action":        actionHandling,
		"type":          actionType,
		"trigger":       trigger,
		"description":   html.EscapeString(description),
		"message":       message,
		trigger:         data,
		"response_code": responseCode,
	}
	if retryAfter > 0 {
		actionMap["retry_after"] = retryAfter
	}
	actionJson, err := json.Marshal(actionMap)
	if err != nil {
		return ""
	}
	return string(actionJson)
}

func OnGetBlockingStatus(instance *instance.RequestProcessorInstance) string {
	log.Debugf(instance, "OnGetBlockingStatus called!")

	server := instance.GetCurrentServer()
	if server == nil {
		return ""
	}
	if !server.MiddlewareInstalled {
		go grpc.OnMiddlewareInstalled(server, instance.GetCurrentToken())
		server.MiddlewareInstalled = true
	}

	userId := context.GetUserId(instance)
	if utils.IsUserBlocked(server, userId) {
		log.Infof(instance, "User \"%s\" is blocked!", userId)
		return GetAction("store", "blocked", "user", "user blocked from config", userId, 403, 0,
			fmt.Sprintf("Your user (%s) is blocked due to: user blocked from config!", userId))
	}

	autoBlockingStatus := OnGetAutoBlockingStatus(instance)

	if context.IsIpBypassed(instance) {
		return ""
	}

	if context.IsEndpointRateLimitingEnabled(instance) {
		// If request is monitored for rate limiting,
		// do a sync call via gRPC to see if the request should be blocked or not
		method := context.GetMethod(instance)
		route := context.GetRoute(instance)
		ip := context.GetIp(instance)
		rateLimitGroup := context.GetRateLimitGroup(instance)
		routeParsed := context.GetParsedRoute(instance)
		if method == "" || route == "" {
			return ""
		}
		rateLimitingStatus := grpc.GetRateLimitingStatus(instance, server, method, route, routeParsed, userId, ip, rateLimitGroup, rateLimitingStatusTimeout)
		if rateLimitingStatus != nil && rateLimitingStatus.Block {
			context.ContextSetIsEndpointRateLimited(instance)
			log.Infof(instance, "Request made from IP \"%s\" is ratelimited by \"%s\"!", ip, rateLimitingStatus.Trigger)
			return GetAction("store", "ratelimited", rateLimitingStatus.Trigger, "configured rate limit exceeded by current ip", ip, 429, rateLimitingStatus.RetryAfter,
				fmt.Sprintf("Your %s (%s) is blocked due to: configured rate limit exceeded by current ip!", rateLimitingStatus.Trigger, ip))
		}
	}

	return autoBlockingStatus
}

// Resolving an allowed request's route here would cache it before the handler can register custom matchers.
// For a potential block, the normal check gives the endpoint allowlist priority over list hits.
func OnWorkerBlocking(instance *instance.RequestProcessorInstance) string {
	server := instance.GetCurrentServer()
	if server == nil || context.IsIpBypassed(instance) {
		return ""
	}
	ip := context.GetIp(instance)
	if allowed, _ := utils.IsIpAllowed(instance, server, ip); !allowed {
		return OnGetAutoBlockingStatus(instance)
	}
	if blocked, _ := utils.IsIpBlocked(instance, server, ip); blocked || server.IsSidequestIP(ip) {
		return OnGetAutoBlockingStatus(instance)
	}
	if blocked, _ := utils.IsUserAgentBlocked(server, context.GetUserAgent(instance)); blocked {
		return OnGetAutoBlockingStatus(instance)
	}
	return ""
}

func OnGetAutoBlockingStatus(instance *instance.RequestProcessorInstance) string {
	log.Debugf(instance, "OnGetAutoBlockingStatus called!")

	server := instance.GetCurrentServer()
	if server == nil {
		return ""
	}
	method := context.GetMethod(instance)
	route := context.GetParsedRoute(instance)
	if method == "" || route == "" {
		return ""
	}

	ip := context.GetIp(instance)
	userAgent := context.GetUserAgent(instance)

	// If there is a config for the endpoint and the IP is not in the list of allowed IPs, block the request
	endpointIpAllowedStatus := context.GetEndpointIpAllowed(instance)
	if endpointIpAllowedStatus != utils.NoConfig && endpointIpAllowedStatus == utils.NotFound {
		log.Infof(instance, "IP \"%s\" is not allowed to access this endpoint!", ip)
		return GetAction("exit", "blocked", "ip", "not allowed by config to access this endpoint", ip, 403, 0,
			fmt.Sprintf("Your ip (%s) is blocked due to: not allowed by config to access this endpoint!", ip))
	}

	ctx := context.GetContext(instance)
	if ctx.ListsCheckedFor == server {
		return ""
	}

	if context.IsIpBypassed(instance) {
		log.Infof(instance, "IP \"%s\" is bypassed! Skipping additional checks...", ip)
		return ""
	}

	if ipAllowed, _ := utils.IsIpAllowed(instance, server, ip); !ipAllowed {
		log.Infof(instance, "IP \"%s\" is not found in allow lists!", ip)
		return GetAction("exit", "blocked", "ip", "not in allow lists", ip, 403, 0,
			fmt.Sprintf("Your IP address is not allowed. (Your IP: %s)", ip))
	}

	if ipMonitored, ipMonitoredMatches := utils.IsIpMonitored(instance, server, ip); ipMonitored {
		log.Infof(instance, "IP \"%s\" found in monitored lists: %v!", ip, ipMonitoredMatches)
		go grpc.OnMonitoredIpMatch(server, instance.GetCurrentToken(), ipMonitoredMatches)
	}

	if ipBlocked, ipBlockedMatches := utils.IsIpBlocked(instance, server, ip); ipBlocked {
		log.Infof(instance, "IP \"%s\" found in blocked lists: %v!", ip, ipBlockedMatches)
		go grpc.OnMonitoredIpMatch(server, instance.GetCurrentToken(), ipBlockedMatches)
		return GetAction("exit", "blocked", "ip", ipBlockedMatches[0].Description, ip, 403, 0,
			fmt.Sprintf("Your ip (%s) is blocked due to: %s!", ip, ipBlockedMatches[0].Description))
	}

	if server.IsSidequestIP(ip) {
		const reason = "suspicious activity"
		return GetAction("exit", "blocked", "ip", reason, ip, 403, 0,
			fmt.Sprintf("Your ip (%s) is blocked due to: %s!", ip, reason))
	}

	if userAgentMonitored, userAgentMonitoredDescriptions := utils.IsUserAgentMonitored(server, userAgent); userAgentMonitored {
		log.Infof(instance, "User Agent \"%s\" found in monitored lists: %v!", userAgent, userAgentMonitoredDescriptions)
		go grpc.OnMonitoredUserAgentMatch(server, instance.GetCurrentToken(), userAgentMonitoredDescriptions)
	}

	if userAgentBlocked, userAgentBlockedDescriptions := utils.IsUserAgentBlocked(server, userAgent); userAgentBlocked {
		log.Infof(instance, "User Agent \"%s\" found in blocked lists: %v!", userAgent, userAgentBlockedDescriptions)
		go grpc.OnMonitoredUserAgentMatch(server, instance.GetCurrentToken(), userAgentBlockedDescriptions)

		description := "unknown"
		if len(userAgentBlockedDescriptions) > 0 {
			description = userAgentBlockedDescriptions[0]
		}
		return GetAction("exit", "blocked", "user-agent", description, userAgent, 403, 0,
			"You are not allowed to access this resource because you have been identified as a bot.")
	}

	ctx.ListsCheckedFor = server
	return ""
}

func GetBypassAction() string {
	actionMap := map[string]interface{}{
		"action": "bypassIp",
	}
	actionJson, err := json.Marshal(actionMap)
	if err != nil {
		return ""
	}
	return string(actionJson)
}

func OnGetIsIpBypassed(instance *instance.RequestProcessorInstance) string {
	log.Debugf(instance, "OnGetIsIpBypassed called!")
	if context.IsIpBypassed(instance) {
		return GetBypassAction()
	}
	return ""
}

func OnGetWhitelistedStatus(instance *instance.RequestProcessorInstance) string {
	server := instance.GetCurrentServer()
	if server == nil {
		return ""
	}

	log.Debugf(instance, "OnGetWhitelistedStatus called!")
	ip := context.GetIp(instance)

	// If the IP is in the list of allowed IPs, whitelist the request
	if context.GetEndpointIpAllowed(instance) == utils.Found {
		return GetAction("whitelisted", "endpoint-allowlist", "ip", "IP is configured in the route's allowlist", ip, 0, 0,
			fmt.Sprintf("Your ip (%s) is blocked due to: IP is configured in the route's allowlist!", ip))
	}

	if context.IsIpBypassed(instance) {
		return GetAction("whitelisted", "bypassed", "ip", "IP is configured in the firewall bypass list", ip, 0, 0,
			fmt.Sprintf("Your ip (%s) is blocked due to: IP is configured in the firewall bypass list!", ip))
	}

	if ipAllowed, ipAllowedMatches := utils.IsIpAllowed(instance, server, ip); ipAllowed && len(ipAllowedMatches) > 0 {
		return GetAction("whitelisted", "allowlist", "ip", "IP is part of allowlist: "+ipAllowedMatches[0].Description, ip, 0, 0,
			fmt.Sprintf("Your ip (%s) is blocked due to: IP is part of allowlist: %s!", ip, ipAllowedMatches[0].Description))
	}

	return ""
}
