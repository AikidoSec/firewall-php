package grpc

import (
	"context"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"

	. "main/aikido_types"
	"main/helpers"
	"main/ipc/protos"
	"main/log"
	"main/utils"

	"google.golang.org/grpc"
)

type configClient struct {
	agent  protos.AikidoClient
	env    EnvironmentConfigData
	ctx    context.Context
	cancel context.CancelFunc
	conn   *grpc.ClientConn
	sites  sync.Map
}

const configReconnectDelay = time.Second

func SyncCloudConfig(server *ServerData) {
	if c := activeConfig.Load(); c != nil {
		c.syncSite(server)
	}
}

func (c *configClient) syncSite(server *ServerData) {
	// Bound startup once per site so an unavailable daemon cannot stall subsequent token switches.
	startup, cancelStartupWait := context.WithTimeout(c.ctx, 5*time.Second)
	done, exists := c.sites.LoadOrStore(server, startup.Done())
	if exists {
		cancelStartupWait()
	} else {
		go c.watch(server, cancelStartupWait)
	}
	<-done.(<-chan struct{})
}

func (c *configClient) watch(server *ServerData, markCloudConfigReady context.CancelFunc) {
	req := c.subscriptionRequest(server)
	for c.ctx.Err() == nil {
		err := c.receiveConfigs(server, req, markCloudConfigReady)
		if c.ctx.Err() != nil {
			return
		}
		log.Warnf(nil, "Config subscription for token ending in %q disconnected: %v", utils.AnonymizeToken(req.Token), err)
		select {
		case <-c.ctx.Done():
			return
		case <-time.After(configReconnectDelay):
		}
	}
}

func (c *configClient) receiveConfigs(server *ServerData, req *protos.Config, markCloudConfigReady func()) error {
	stream, err := c.agent.SubscribeWorkerConfig(c.ctx, req, grpc.WaitForReady(true))
	if err != nil {
		return err
	}
	for {
		update, err := stream.Recv()
		if err != nil {
			return err
		}
		switch config := update.Config.(type) {
		case *protos.WorkerConfigUpdate_CloudConfig:
			setCloudConfig(server, config.CloudConfig)
			markCloudConfigReady()
		case *protos.WorkerConfigUpdate_Sidequest:
			setSidequestConfig(server, config.Sidequest)
		}
	}
}

func buildIpList(cloudIpList map[string]*protos.IpList) map[string]IpList {
	ipList := map[string]IpList{}
	for ipListKey, protoIpList := range cloudIpList {
		ipSet, err := utils.BuildIpList(protoIpList.Description, protoIpList.Ips)
		if err != nil {
			log.Errorf(nil, "Error building IP list: %s\n", err)
			continue
		}
		ipList[ipListKey] = *ipSet
	}
	return ipList
}

func getEndpointData(ep *protos.Endpoint) EndpointData {
	allowedIPSet, err := utils.BuildIpSet(ep.AllowedIPAddresses)
	if err != nil {
		log.Errorf(nil, "Error building allowed IP set: %s\n", err)
	}
	endpointData := EndpointData{
		ForceProtectionOff: ep.ForceProtectionOff,
		RateLimiting: RateLimiting{
			Enabled: ep.RateLimiting.Enabled,
		},
		AllowedIPAddresses: allowedIPSet,
	}
	return endpointData
}

func storeEndpointConfig(server *ServerData, ep *protos.Endpoint) {
	key := EndpointKey{Method: ep.Method, Route: ep.Route}
	server.CloudConfig.Endpoints[key] = append(server.CloudConfig.Endpoints[key], getEndpointData(ep))
}

func storeWildcardEndpointConfig(server *ServerData, ep *protos.Endpoint) {
	wildcardRouteCompiled, err := regexp.Compile(strings.ReplaceAll(ep.Route, "*", ".*"))
	if err != nil {
		return
	}

	wildcardRoutes, exists := server.CloudConfig.WildcardEndpoints[ep.Method]
	if !exists {
		server.CloudConfig.WildcardEndpoints[ep.Method] = []WildcardEndpointData{}
	}

	server.CloudConfig.WildcardEndpoints[ep.Method] = append(wildcardRoutes, WildcardEndpointData{RouteRegex: wildcardRouteCompiled, Data: getEndpointData(ep)})
}

func buildUserAgentsRegexpFromProto(userAgents string) *regexp.Regexp {
	if userAgents == "" {
		return nil
	}
	userAgentsRegexp, err := regexp.Compile("(?i)" + userAgents)
	if err != nil {
		log.Errorf(nil, "Error compiling user agents regex: %s\n", err)
		return nil
	}
	return userAgentsRegexp
}

func buildUserAgentDetailsFromProto(userAgentDetails map[string]string) map[string]*regexp.Regexp {
	m := map[string]*regexp.Regexp{}
	for key, value := range userAgentDetails {
		m[key] = buildUserAgentsRegexpFromProto(value)
	}
	return m
}

func setSidequestConfig(server *ServerData, sidequest *protos.SidequestConfig) {
	server.CloudConfigMutex.Lock()
	defer server.CloudConfigMutex.Unlock()
	if sidequest.UpdatedAt > server.Sidequest.GetUpdatedAt() {
		server.Sidequest = sidequest
		log.Debugf(nil, "Applied Sidequest revision %d with %d IPs for cloud config revision %d", sidequest.UpdatedAt, len(sidequest.Ips), server.CloudConfig.ConfigUpdatedAt)
	}
}

func setCloudConfig(server *ServerData, cloudConfigFromAgent *protos.CloudConfig) {
	server.CloudConfigMutex.Lock()
	defer server.CloudConfigMutex.Unlock()

	if cloudConfigFromAgent.ConfigUpdatedAt <= server.CloudConfig.ConfigUpdatedAt {
		return
	}

	server.CloudConfig.ConfigUpdatedAt = cloudConfigFromAgent.ConfigUpdatedAt

	server.CloudConfig.Endpoints = map[EndpointKey][]EndpointData{}
	server.CloudConfig.WildcardEndpoints = map[string][]WildcardEndpointData{}

	for _, ep := range cloudConfigFromAgent.Endpoints {
		if strings.Contains(ep.Route, "*") {
			storeWildcardEndpointConfig(server, ep)
		} else {
			storeEndpointConfig(server, ep)
		}
	}

	server.CloudConfig.BlockedUserIds = map[string]bool{}
	for _, userId := range cloudConfigFromAgent.BlockedUserIds {
		server.CloudConfig.BlockedUserIds[userId] = true
	}

	bypassedIPSet, bypassedIPSetErr := utils.BuildIpSet(cloudConfigFromAgent.BypassedIps)
	server.CloudConfig.BypassedIps = bypassedIPSet
	if bypassedIPSet == nil {
		log.Errorf(nil, "Error building bypassed IP set: %s\n", bypassedIPSetErr)
	}

	if cloudConfigFromAgent.Block {
		server.CloudConfig.Block = 1
	} else {
		server.CloudConfig.Block = 0
	}

	server.CloudConfig.BlockedIps = buildIpList(cloudConfigFromAgent.BlockedIps)
	server.CloudConfig.MonitoredIps = buildIpList(cloudConfigFromAgent.MonitoredIps)

	server.CloudConfig.BlockedUserAgents = buildUserAgentsRegexpFromProto(cloudConfigFromAgent.BlockedUserAgents)
	server.CloudConfig.MonitoredUserAgents = buildUserAgentsRegexpFromProto(cloudConfigFromAgent.MonitoredUserAgents)

	server.CloudConfig.AllowedIps = buildIpList(cloudConfigFromAgent.AllowedIps)

	server.CloudConfig.UserAgentDetails = buildUserAgentDetailsFromProto(cloudConfigFromAgent.UserAgentDetails)

	server.CloudConfig.BlockNewOutgoingRequests = cloudConfigFromAgent.BlockNewOutgoingRequests

	server.CloudConfig.OutboundDomains = map[string]bool{}
	for _, domain := range cloudConfigFromAgent.OutboundDomains {
		// Normalize hostname to prevent Punycode bypass attacks
		server.CloudConfig.OutboundDomains[helpers.NormalizeHostname(domain.Hostname)] = domain.Block
	}

	log.Debugf(nil, "Applied cloud config revision %d for token ending in %q", server.CloudConfig.ConfigUpdatedAt, utils.AnonymizeToken(server.AikidoConfig.Token))

	// Force garbage collection to ensure that the IP blocklists temporary memory is released ASAP
	runtime.GC()
}
