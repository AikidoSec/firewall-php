package ssrf

import (
	. "main/aikido_types"
	"main/helpers"
	"main/instance"
	"net"
	"strings"
)

// IsBlockedOutboundDomain checks if an outbound request to a hostname should be blocked
// based on the cloud configuration for blocked/allowed domains
func IsBlockedOutboundDomain(instance *instance.RequestProcessorInstance, hostname string) bool {
	var server *ServerData
	if instance != nil {
		server = instance.GetCurrentServer()
	}
	if server == nil {
		return false
	}

	server.CloudConfigMutex.Lock()
	domains := server.CloudConfig.OutboundDomains
	blockNew := server.CloudConfig.BlockNewOutgoingRequests
	server.CloudConfigMutex.Unlock()

	if len(domains) == 0 {
		return blockNew
	}
	host := helpers.NormalizeHostname(hostname)
	if block, found := domains[host]; found {
		return block
	}
	if net.ParseIP(host) != nil || strings.Contains(host, "..") {
		return blockNew
	}

	// Try the most specific wildcard first. DNS names have at most 127 labels.
	for range 126 {
		label, suffix, ok := strings.Cut(host, ".")
		if !ok || label == "" || !strings.Contains(suffix, ".") {
			break
		}
		if block, found := domains["*."+suffix]; found {
			return block
		}
		host = suffix
	}
	return blockNew
}
