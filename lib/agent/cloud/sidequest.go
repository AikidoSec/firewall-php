package cloud

import (
	"context"
	"encoding/json"
	"io"
	. "main/aikido_types"
	"main/config"
	"main/constants"
	"main/log"
	"maps"
	"net/http"
	"net/netip"
)

var sidequestClient = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error {
	return http.ErrUseLastResponse
}}

func PostSidequest(ctx context.Context, server *ServerData, route string, payload any) ([]byte, error) {
	req, err := newCloudRequest(ctx, server, server.AikidoConfig.Endpoint, "/api/runtime/sidequest/"+route, http.MethodPost, payload)
	if err != nil {
		return nil, err
	}
	response, err := sidequestClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, nil
	}
	return io.ReadAll(response.Body)
}

func FetchSidequestConfig(server *ServerData) {
	if config.GetToken(server) == "" {
		return
	}
	body, err := SendCloudRequest(server, server.AikidoConfig.Endpoint, "/api/runtime/sidequest/config", http.MethodGet, nil, constants.SidequestConfigTimeoutInMs)
	if err != nil {
		LogCloudRequestError(server, "Error fetching Sidequest config: ", err)
		return
	}

	var response struct {
		SidequestConfig
		Addresses []netip.Addr `json:"sidequestIPs"`
	}
	if err := json.Unmarshal(body, &response); err != nil || response.UpdatedAt <= 0 || response.Enabled == nil ||
		response.ResponseTimeoutMs <= 0 || response.MaxBodySizeBytes <= 0 || response.MaxInflightRequests <= 0 {
		log.Warn(server.Logger, "Ignoring invalid Sidequest config")
		return
	}
	response.IPs = sidequestIPSet(response.Addresses)
	if response.IPs == nil {
		log.Warn(server.Logger, "Ignoring invalid Sidequest IP list")
		return
	}

	policy := server.CloudPolicy
	policy.ConfigCacheMutex.Lock()
	defer policy.ConfigCacheMutex.Unlock()
	if response.UpdatedAt > policy.Sidequest.UpdatedAt {
		policy.Sidequest = response.SidequestConfig
		policy.NotifyConfigChangedLocked()
	}
}

func applySidequestIPChanges(server *ServerData, data string) {
	var change struct {
		UpdatedAt int64        `json:"updatedAt"`
		Added     []netip.Addr `json:"added"`
		Removed   []netip.Addr `json:"removed"`
	}
	if err := json.Unmarshal([]byte(data), &change); err != nil {
		return
	}
	added, removed := sidequestIPSet(change.Added), sidequestIPSet(change.Removed)
	if added == nil || removed == nil {
		return
	}
	for ip := range added {
		if removed[ip] {
			return
		}
	}

	policy := server.CloudPolicy
	policy.ConfigCacheMutex.Lock()
	defer policy.ConfigCacheMutex.Unlock()
	config := &policy.Sidequest
	if config.UpdatedAt == 0 || change.UpdatedAt <= config.UpdatedAt {
		return
	}
	for ip := range removed {
		delete(config.IPs, ip)
	}
	maps.Copy(config.IPs, added)
	config.UpdatedAt = change.UpdatedAt
	policy.NotifyConfigChangedLocked()
}

func sidequestIPSet(addresses []netip.Addr) map[netip.Addr]bool {
	if addresses == nil {
		return nil
	}
	ips := make(map[netip.Addr]bool, len(addresses))
	for _, ip := range addresses {
		if !ip.IsValid() || ip.Zone() != "" {
			return nil
		}
		ips[ip.Unmap()] = true
	}
	return ips
}
