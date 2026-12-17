package main

import (
	"main/api_discovery"
	"main/context"
	"main/grpc"
	"main/instance"
	"main/ipc/protos"
	"main/utils"
	webscanner "main/vulnerabilities/web-scanner"
)

func OnPreRequest(instance *instance.RequestProcessorInstance) string {
	context.Clear(instance)
	return ""
}

func OnPostRequest(instance *instance.RequestProcessorInstance) string {
	server := instance.GetCurrentServer()
	if server == nil || context.IsIpBypassed(instance) {
		return ""
	}
	defer context.Clear(instance)

	method := context.GetMethod(instance)
	route := context.GetRoute(instance)
	status := context.GetStatusCode(instance)
	if method == "" || route == "" || status == 0 {
		return ""
	}

	scanner := webscanner.IsWebScanner(method, route, context.GetQueryParsed(instance))
	discover := utils.ShouldDiscoverRoute(status, route, method)
	limited := context.IsEndpointRateLimited(instance)
	if !scanner && !discover && !limited {
		return ""
	}

	req := &protos.RequestMetadataShutdown{
		Token:               instance.GetCurrentToken(),
		ServerPid:           context.GetServerPID(),
		Method:              method,
		Route:               route,
		RouteParsed:         context.GetParsedRoute(instance),
		StatusCode:          int32(status),
		RateLimited:         limited,
		IsWebScanner:        scanner,
		ShouldDiscoverRoute: discover,
	}
	if discover || limited {
		req.ApiSpec = api_discovery.GetApiInfo(instance, server)
	}
	if scanner {
		req.User = context.GetUserId(instance)
		req.Ip = context.GetIp(instance)
		req.UserAgent = context.GetUserAgent(instance)
		req.Url = context.GetUrl(instance)
		go grpc.OnRequestShutdown(req)
	} else {
		grpc.RecordRoute(req)
	}
	return ""
}
