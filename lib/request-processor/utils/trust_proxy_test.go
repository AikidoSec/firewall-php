package utils

import (
	"strings"
	"sync"
	"testing"
)

func TestProxyTrustIPSelection(t *testing.T) {
	for _, testCase := range []struct {
		name, config, peer, header, ip string
		trusted                        bool
	}{
		{"default", "", "10.0.0.1", "1.1.1.1, 8.8.8.8, 10.0.0.2", "8.8.8.8", true},
		{"case insensitive", "TRUE", "10.0.0.1", "1.1.1.1, 8.8.8.8", "8.8.8.8", true},
		{"whitespace", " true ", "10.0.0.1", "1.1.1.1, 8.8.8.8", "8.8.8.8", true},
		{"disabled", "false", "10.0.0.1", "8.8.8.8", "10.0.0.1", false},
		{"zero", "0", "10.0.0.1", "8.8.8.8", "10.0.0.1", false},
		{"negative", "-1", "10.0.0.1", "8.8.8.8", "10.0.0.1", false},
		{"unknown", "yes", "10.0.0.1", "8.8.8.8", "10.0.0.1", false},
		{"overflow", strings.Repeat("9", 1000), "10.0.0.1", "8.8.8.8", "10.0.0.1", false},
		{"skip trusted proxies", "10.0.0.0/8,9.9.9.0/24", "10.0.0.1", "1.1.1.1,8.8.8.8,9.9.9.9", "8.8.8.8", true},
		{"trim CIDR entries", " 10.0.0.0/8 , 9.9.9.0/24 ", "10.0.0.1", "8.8.8.8,9.9.9.9", "8.8.8.8", true},
		{"reject direct client", "10.0.0.0/8", "7.7.7.7", "8.8.8.8", "7.7.7.7", false},
		{"missing peer", "10.0.0.0/8", "", "8.8.8.8", "", false},
		{"invalid peer", "10.0.0.0/8", "invalid", "8.8.8.8", "", false},
		{"invalid ranges", "invalid/24,999.999.999.999", "7.7.7.7", "8.8.8.8", "7.7.7.7", false},
		{"partial valid ranges", "invalid,9.9.9.9", "9.9.9.9", "8.8.8.8,9.9.9.9", "8.8.8.8", true},
		{"mapped peer matches IPv4", "9.9.9.0/24", "::ffff:9.9.9.9", "8.8.8.8,::ffff:9.9.9.9", "8.8.8.8", true},
		{"IPv4 outside mapped-only range", "::ffff:9.9.9.0/120", "9.9.9.9", "8.8.8.8,9.9.9.9", "9.9.9.9", false},
		{"mapped peer and range", "::ffff:9.9.9.0/120", "::ffff:9.9.9.9", "8.8.8.8,::ffff:9.9.9.9", "8.8.8.8", true},
		{"IPv6 proxies", "2606:4700::/32", "2606:4700::1", "2001:4860::1,2606:4700::2", "2001:4860::1", true},
		{"all entries trusted", "9.9.9.0/24", "9.9.9.1", "9.9.9.2,9.9.9.3", "9.9.9.1", true},
		{"skip private candidate", "9.9.9.0/24", "9.9.9.1", "8.8.8.8,10.0.0.2,9.9.9.2", "8.8.8.8", true},
		{"rightmost hop", "1", "10.0.0.1", "1.1.1.1,8.8.8.8,9.9.9.9", "9.9.9.9", true},
		{"second hop", "2", "10.0.0.1", "1.1.1.1,8.8.8.8,9.9.9.9", "8.8.8.8", true},
		{"private selected hop", "2", "10.0.0.1", "8.8.8.8,10.0.0.2,9.9.9.9", "10.0.0.2", true},
		{"loopback selected hop", "2", "10.0.0.1", "8.8.8.8,::1,9.9.9.9", "::1", true},
		{"mapped private selected hop", "2", "10.0.0.1", "8.8.8.8,::ffff:192.168.0.1,9.9.9.9", "::ffff:192.168.0.1", true},
		{"private hop with port", "2", "10.0.0.1", "8.8.8.8,10.0.0.2:1234,9.9.9.9", "10.0.0.2", true},
		{"invalid selected hop", "2", "10.0.0.1", "8.8.8.8,invalid,9.9.9.9", "10.0.0.1", true},
		{"empty selected hop", "2", "10.0.0.1", "8.8.8.8,,9.9.9.9", "10.0.0.1", true},
		{"empty entries count", "2", "10.0.0.1", "8.8.8.8,9.9.9.9,", "9.9.9.9", true},
		{"short chain", "4", "10.0.0.1", "8.8.8.8,9.9.9.9", "10.0.0.1", true},
		{"IPv4 nonnumeric port", "true", "10.0.0.1", "8.8.8.8:not-a-port", "8.8.8.8", true},
		{"bracketed IPv6", "true", "10.0.0.1", "[2001:4860::1]", "2001:4860::1", true},
		{"IPv6 port", "true", "10.0.0.1", "[2001:4860::1]:8080", "2001:4860::1", true},
		{"scoped IPv6 hop", "2", "10.0.0.1", "fe80::1%eth0,9.9.9.9", "fe80::1", true},
		{"scoped IPv6 with port", "2", "10.0.0.1", "[fe80::2%wlan0]:8080,9.9.9.9", "fe80::2", true},
		{"empty IPv6 zone", "2", "10.0.0.1", "fe80::1%,9.9.9.9", "10.0.0.1", true},
		{"IPv4 with zone", "2", "10.0.0.1", "8.8.8.8%eth0,9.9.9.9", "10.0.0.1", true},
		{"missing header", "1", "10.0.0.1", "", "10.0.0.1", true},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			ip, trusted := GetIpFromRequest(ParseTrustProxy(testCase.config), testCase.peer, testCase.header)
			if ip != testCase.ip || trusted != testCase.trusted {
				t.Fatalf("got (%q, %v), expected (%q, %v)", ip, trusted, testCase.ip, testCase.trusted)
			}
		})
	}
}

func TestProxyTrustConfigCanBeSharedAcrossConcurrentRequests(t *testing.T) {
	var workers sync.WaitGroup
	for i := 0; i < 32; i++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for j := 0; j < 100; j++ {
				config := ParseTrustProxy("10.0.0.0/8,9.9.9.0/24")
				if !config.IsTrusted("10.0.0.1") || config.IsTrusted("8.8.8.8") {
					t.Error("concurrent requests received the wrong proxy configuration")
					return
				}
				config.Enabled = false
			}
		}()
	}
	workers.Wait()
}
