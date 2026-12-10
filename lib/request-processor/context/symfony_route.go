package context

import (
	"cmp"
	"main/instance"
	"net/url"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

var routePlaceholder = regexp.MustCompile(`\{!?([\pL\pN\pM_]+)\}`)
var encodedByte = regexp.MustCompile(`%[[:xdigit:]]{2}`)

func SetSymfonyRoute(inst *instance.RequestProcessorInstance, path, baseURL, route string) bool {
	ctx := GetContext(inst)
	if ctx == nil || path == "" {
		return false
	}
	// Dispatchers can also match subrequests and unrelated URLs.
	prefix, ok := strings.CutSuffix(decodeRoutePath(GetRoute(inst)), path)
	if !ok || (prefix != "" && prefix != decodeRoutePath(baseURL)) {
		return false
	}
	if !strings.HasPrefix(route, "/") {
		return false
	}
	route = prefix + route
	if strings.HasPrefix(route, "//") || strings.ContainsAny(route, "?#") || strings.ContainsFunc(route, unicode.IsControl) || !utf8.ValidString(route) {
		return false
	}
	route = cmp.Or(strings.TrimRight(route, "/"), "/")
	// PHP owns the matcher strings until the observer returns.
	ctx.RouteTemplate = routePlaceholder.ReplaceAllString(strings.Clone(route), ":$1")
	return true
}

func decodeRoutePath(path string) string {
	if decoded, err := url.PathUnescape(path); err == nil {
		return decoded
	}
	// Symfony's rawurldecode retains malformed escapes and decodes the valid ones.
	return encodedByte.ReplaceAllStringFunc(path, func(escape string) string {
		decoded, _ := url.PathUnescape(escape)
		return decoded
	})
}
