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

type RouteCapture struct {
	Name   string
	Offset int
	Length int
}

func SetSymfonyRoute(inst *instance.RequestProcessorInstance, path, baseURL, route, subject string, captures []RouteCapture) bool {
	ctx := GetContext(inst)
	if ctx == nil || path == "" {
		return false
	}
	// Dispatchers can also match subrequests and unrelated URLs.
	prefix, ok := strings.CutSuffix(decodeRoutePath(GetRoute(inst)), path)
	if !ok || (prefix != "" && prefix != decodeRoutePath(baseURL)) {
		return false
	}
	if route == "" {
		route = compiledRoute(path, subject, captures)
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

func compiledRoute(path, subject string, captures []RouteCapture) string {
	if !strings.HasSuffix(subject, path) {
		return ""
	}
	start := len(subject) - len(path)
	// With a dynamic host, Symfony's first lookahead captures the whole path.
	// The next capture supplies the actual value for the same host variable.
	if start > 0 && len(captures) > 1 && captures[0].Offset == start && captures[0].Length == len(path) && captures[0].Name == captures[1].Name {
		captures = captures[1:]
	}
	cursor := start
	var route strings.Builder
	for _, capture := range captures {
		offset, length := capture.Offset, capture.Length
		if offset < 0 {
			continue
		}
		if offset > len(subject) || length < 0 || length > len(subject)-offset {
			return ""
		}
		end := offset + length
		if offset < start && end <= start {
			continue
		}
		if offset < cursor {
			return ""
		}
		route.WriteString(subject[cursor:offset])
		route.WriteString("{" + capture.Name + "}")
		cursor = end
	}
	route.WriteString(subject[cursor:])
	return route.String()
}
