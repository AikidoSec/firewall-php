package utils

import (
	"fmt"
	. "main/aikido_types"
	"main/log"
	"net/netip"
	"strconv"
	"strings"
	"sync"

	"go4.org/netipx"
)

// CIDR sets are immutable and can be reused across requests.
var trustProxyConfigs sync.Map

func ParseTrustProxy(value string) TrustProxyConfig {
	value = strings.TrimSpace(value)
	if cached, ok := trustProxyConfigs.Load(value); ok {
		return cached.(TrustProxyConfig)
	}
	config, err := parseTrustProxy(value)
	cached, loaded := trustProxyConfigs.LoadOrStore(value, config)
	if err != nil && !loaded {
		log.Warnf(nil, "Invalid AIKIDO_TRUST_PROXY %q: %v", value, err)
	}
	return cached.(TrustProxyConfig)
}

func parseTrustProxy(value string) (TrustProxyConfig, error) {
	switch strings.ToLower(value) {
	case "", "true":
		return TrustProxyConfig{Enabled: true}, nil
	case "false", "0":
		return TrustProxyConfig{}, nil
	}
	if strings.IndexFunc(value, func(c rune) bool { return c < '0' || c > '9' }) == -1 {
		count, err := strconv.Atoi(value)
		return TrustProxyConfig{Enabled: err == nil && count > 0, Count: count}, err
	}

	var builder netipx.IPSetBuilder
	invalid := 0
	for _, entry := range strings.Split(value, ",") {
		entry = strings.TrimSpace(entry)
		if address, err := netip.ParseAddr(entry); err == nil {
			builder.Add(address)
		} else if prefix, err := netip.ParsePrefix(entry); err == nil {
			builder.AddPrefix(prefix)
		} else {
			invalid++
		}
	}
	ranges, err := builder.IPSet()
	if err != nil {
		return TrustProxyConfig{}, err
	}
	config := TrustProxyConfig{Enabled: len(ranges.Prefixes()) > 0, Ranges: ranges}
	if invalid > 0 {
		return config, fmt.Errorf("ignored %d invalid IP address or CIDR entries", invalid)
	}
	return config, nil
}
