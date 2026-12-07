package grpc

import (
	"context"
	"fmt"
	"main/globals"
	"main/instance"
	"main/log"
	"main/utils"
	"sync/atomic"
	"time"

	. "main/aikido_types"

	"main/ipc/protos"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

const maxMessageSize = 100 * 1024 * 1024

var client protos.AikidoClient
var activeConfig atomic.Pointer[configClient]

func dialAgent(target string) (*grpc.ClientConn, error) {
	return grpc.Dial(
		target,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithDefaultCallOptions(
			grpc.MaxCallRecvMsgSize(maxMessageSize),
			grpc.MaxCallSendMsgSize(maxMessageSize)),
	)
}

func Init() {
	if activeConfig.Load() != nil {
		return
	}
	conn, err := dialAgent("unix://" + globals.SocketPath)
	if err != nil {
		panic(fmt.Sprintf("did not connect: %v", err))
	}
	client = protos.NewAikidoClient(conn)
	ctx, cancel := context.WithCancel(context.Background())
	c := &configClient{agent: client, env: globals.EnvironmentConfig, ctx: ctx, cancel: cancel, conn: conn}
	activeConfig.Store(c)
	for _, server := range globals.GetServers() {
		go c.syncSite(server)
	}
	log.Debugf(nil, "Current connection state: %s\n", conn.GetState().String())
}

func Uninit() {
	if c := activeConfig.Swap(nil); c != nil {
		c.cancel()
		c.conn.Close()
	}
}

func (c *configClient) subscriptionRequest(server *ServerData) *protos.Config {
	return &protos.Config{
		Token:                     server.AikidoConfig.Token,
		ServerPid:                 c.env.ServerPID,
		PlatformName:              server.AikidoConfig.PlatformName,
		PlatformVersion:           server.AikidoConfig.PlatformVersion,
		Endpoint:                  server.AikidoConfig.Endpoint,
		ConfigEndpoint:            server.AikidoConfig.ConfigEndpoint,
		LogLevel:                  server.AikidoConfig.LogLevel,
		DiskLogs:                  server.AikidoConfig.DiskLogs,
		Blocking:                  server.AikidoConfig.Blocking,
		LocalhostAllowedByDefault: server.AikidoConfig.LocalhostAllowedByDefault,
		CollectApiSchema:          server.AikidoConfig.CollectApiSchema,
		Sse:                       server.AikidoConfig.Sse,
		RequestProcessorPid:       c.env.RequestProcessorPID,
		Packages:                  server.AikidoConfig.Packages,
	}
}

/* Send outgoing domain to Aikido Agent via gRPC */
func OnDomain(server *ServerData, token string, domain string, port uint32) {
	if client == nil {
		return
	}

	if server == nil {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Second*5)
	defer cancel()

	_, err := client.OnDomain(ctx, &protos.Domain{Token: token, ServerPid: globals.EnvironmentConfig.ServerPID, Domain: domain, Port: port})
	if err != nil {
		log.Warnf(nil, "Could not send domain %v: %v", domain, err)
		return
	}

	log.Debugf(nil, "Domain sent via socket: %v:%v", domain, port)
}

/* Send request metadata (route & method) to Aikido Agent via gRPC */
func GetRateLimitingStatus(instance *instance.RequestProcessorInstance, server *ServerData, method string, route string, routeParsed string, user string, ip string, rateLimitGroup string, timeout time.Duration) *protos.RateLimitingStatus {
	if client == nil || server == nil {
		return nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	RateLimitingStatus, err := client.GetRateLimitingStatus(ctx, &protos.RateLimitingInfo{Token: server.AikidoConfig.Token, ServerPid: globals.EnvironmentConfig.ServerPID, Method: method, Route: route, RouteParsed: routeParsed, User: user, Ip: ip, RateLimitGroup: rateLimitGroup})
	if err != nil {
		log.Warnf(instance, "Cannot get rate limiting status %v %v: %v", method, route, err)
		return nil
	}

	log.Debugf(instance, "Rate limiting status for (%v %v) sent via socket and got reply (%v)", method, route, RateLimitingStatus)
	return RateLimitingStatus
}

/* Send request metadata (route, method & status code) to Aikido Agent via gRPC */
func OnRequestShutdown(params RequestShutdownParams) {
	if client == nil {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	_, err := client.OnRequestShutdown(ctx, &protos.RequestMetadataShutdown{
		Token:               params.Token,
		ServerPid:           globals.EnvironmentConfig.ServerPID,
		Method:              params.Method,
		Route:               params.Route,
		RouteParsed:         params.RouteParsed,
		StatusCode:          int32(params.StatusCode),
		User:                params.User,
		UserAgent:           params.UserAgent,
		Ip:                  params.IP,
		Url:                 params.Url,
		RateLimitGroup:      params.RateLimitGroup,
		ApiSpec:             params.APISpec,
		RateLimited:         params.RateLimited,
		IsWebScanner:        params.IsWebScanner,
		ShouldDiscoverRoute: params.ShouldDiscoverRoute,
	})
	if err != nil {
		log.Warnf(nil, "Could not send request metadata %v %v %v: %v", params.Method, params.Route, params.StatusCode, err)
		return
	}

	log.Debugf(nil, "Request metadata sent via socket (%v %v %v)", params.Method, params.Route, params.StatusCode)
}

func OnUserEvent(server *ServerData, token string, id string, username string, ip string) {
	if client == nil {
		return
	}

	if server == nil {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	_, err := client.OnUser(ctx, &protos.User{Token: token, ServerPid: globals.EnvironmentConfig.ServerPID, Id: id, Username: username, Ip: ip})
	if err != nil {
		log.Warnf(nil, "Could not send user event %v %v %v: %v", id, username, ip, err)
		return
	}

	log.Debugf(nil, "User event sent via socket (%v %v %v)", id, username, ip)
}

func OnCustomEvent(event *protos.CustomEvent) {
	if client == nil {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	_, err := client.OnCustomEvent(ctx, event)
	if err != nil {
		log.Debugf(nil, "Could not send custom event: %v", err)
	}
}

func OnAIUsage(usage *protos.AIUsage) {
	if client == nil || usage == nil {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	_, err := client.OnAIUsage(ctx, usage)
	if err != nil {
		log.Debugf(nil, "Could not send AI usage: %v", err)
	}
}

func OnAttackDetected(instance *instance.RequestProcessorInstance, attackDetected *protos.AttackDetected) {
	if client == nil {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	_, err := client.OnAttackDetected(ctx, attackDetected)
	if err != nil {
		log.Warnf(instance, "Could not send attack detected event")
		return
	}
	log.Debugf(instance, "Attack detected event sent via socket")
}

func OnMonitoredSinkStats(server *ServerData, token string, sink, kind string, attacksDetected, attacksBlocked, interceptorThrewError, withoutContext, total int32, timings []int64) {
	if client == nil {
		return
	}

	if server == nil {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	_, err := client.OnMonitoredSinkStats(ctx, &protos.MonitoredSinkStats{
		Token:                 token,
		ServerPid:             globals.EnvironmentConfig.ServerPID,
		Sink:                  sink,
		Kind:                  kind,
		AttacksDetected:       attacksDetected,
		AttacksBlocked:        attacksBlocked,
		InterceptorThrewError: interceptorThrewError,
		WithoutContext:        withoutContext,
		Total:                 total,
		Timings:               timings,
	})
	if err != nil {
		log.Debugf(nil, "Could not send monitored sink stats event: %v", err)
		return
	}
	log.Debugf(nil, "Monitored sink stats for sink \"%s\" sent via socket", sink)
}

func OnMiddlewareInstalled(server *ServerData, token string) {
	if client == nil {
		return
	}

	if server == nil {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	_, err := client.OnMiddlewareInstalled(ctx, &protos.MiddlewareInstalledInfo{Token: token, ServerPid: globals.EnvironmentConfig.ServerPID})
	if err != nil {
		log.Warnf(nil, "Could not call OnMiddlewareInstalled")
		return
	}
	log.Debugf(nil, "OnMiddlewareInstalled sent via socket")
}

func OnMonitoredIpMatch(server *ServerData, token string, lists []utils.IpListMatch) {
	if client == nil || len(lists) == 0 {
		return
	}

	if server == nil {
		return
	}

	protosLists := []string{}
	for _, list := range lists {
		protosLists = append(protosLists, list.Key)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	_, err := client.OnMonitoredIpMatch(ctx, &protos.MonitoredIpMatch{Token: token, ServerPid: globals.EnvironmentConfig.ServerPID, Lists: protosLists})
	if err != nil {
		log.Warnf(nil, "Could not call OnMonitoredIpMatch")
		return
	}
	log.Debugf(nil, "OnMonitoredIpMatch sent via socket")
}

func OnMonitoredUserAgentMatch(server *ServerData, token string, lists []string) {
	if client == nil || len(lists) == 0 {
		return
	}

	if server == nil {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	_, err := client.OnMonitoredUserAgentMatch(ctx, &protos.MonitoredUserAgentMatch{Token: token, ServerPid: globals.EnvironmentConfig.ServerPID, Lists: lists})
	if err != nil {
		log.Warnf(nil, "Could not call OnMonitoredUserAgentMatch")
		return
	}
	log.Debugf(nil, "OnMonitoredUserAgentMatch sent via socket")
}
