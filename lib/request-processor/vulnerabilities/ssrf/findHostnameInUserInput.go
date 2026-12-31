package ssrf

import (
	"main/context"
	"main/helpers"
	"strings"
)

var ssrfInputs = context.NewInputCandidates(ssrfCandidate)

type hostnameCandidate struct {
	input        string
	direct, bare hostPort
}

type hostPort struct {
	host                string
	port                uint32
	valid, defaultPorts bool
}

func ssrfCandidate(raw string) (hostnameCandidate, bool) {
	input := helpers.TrimInvisible(raw)
	if len(input) <= 1 {
		return hostnameCandidate{}, false
	}

	input = helpers.ExtractResourceOrOriginal(input)
	candidate := hostnameCandidate{input: raw}
	if isSimpleHostPath(input) {
		host, _, _ := strings.Cut(input, "/")
		candidate.bare = hostPort{host: host, valid: true, defaultPorts: true}
		return candidate, true
	}
	if u := helpers.TryParseURL(input); u != nil {
		candidate.direct = hostPort{host: u.Hostname(), port: helpers.GetPortFromURL(u), valid: true}
	}

	// The added scheme lets us parse a bare host. Without an explicit port, it can match HTTP or HTTPS.
	if u := helpers.TryParseURL("http://" + input); u != nil {
		candidate.bare = hostPort{
			// Cloning the host avoids retaining the whole prefixed URL for the request.
			host:         strings.Clone(u.Hostname()),
			port:         helpers.GetPortFromURL(u),
			defaultPorts: u.Port() == "",
			valid:        true,
		}
	}
	return candidate, candidate.direct.valid || candidate.bare.valid
}

func isSimpleHostPath(input string) bool {
	for i := 0; i < len(input); i++ {
		c := input[i]
		if !((c >= 'a' && c <= 'z') ||
			(c >= 'A' && c <= 'Z') ||
			(c >= '0' && c <= '9') ||
			c == '_' || c == '.' || c == '/') {
			return false
		}
	}
	return input != "" && input[0] != '/'
}

func (c *hostnameCandidate) matches(host string, port uint32) bool {
	return c.direct.matches(host, port) || c.bare.matches(host, port)
}

func (h *hostPort) matches(host string, port uint32) bool {
	// The host component is case-insensitive (RFC 3986, section 3.2.2).
	if !h.valid || !strings.EqualFold(h.host, host) {
		return false
	}
	// Some outgoing request functions supply only the hostname.
	if port == 0 {
		return true
	}
	if h.defaultPorts {
		return port == 80 || port == 443
	}
	return port == h.port
}
