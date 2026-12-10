package sidequest

import (
	"encoding/json"
	"math"
	"net/http"
	"net/url"
	"slices"
	"unicode/utf16"

	"golang.org/x/net/http/httpguts"
)

type Action struct {
	Kind           string
	Status         int
	Headers        map[string]*string
	BodyBase64     string
	ContinuationId string
	BodyFields     []*string
}

func (action *Action) Decoy(method string) string {
	if action.Status < 200 || action.Status > 599 {
		return ""
	}
	if action.BodyBase64 != "" && (action.Status == 204 || action.Status == 205 || action.Status == 304) {
		return ""
	}
	headers := map[string]string{}
	for name, value := range action.Headers {
		if value == nil || !httpguts.ValidHeaderFieldName(name) || !httpguts.ValidHeaderFieldValue(*value) {
			return ""
		}
		switch http.CanonicalHeaderKey(name) {
		case "Content-Length", "Transfer-Encoding", "Trailer", "Cache-Control":
		default:
			headers[http.CanonicalHeaderKey(name)] = *value
		}
	}
	headers["Cache-Control"] = "no-store"
	body := action.BodyBase64
	if method == http.MethodHead {
		body = ""
	}
	data, err := json.Marshal(map[string]any{"action": "sidequest", "status": action.Status, "headers": headers, "bodyBase64": body})
	if err != nil {
		return ""
	}
	return string(data)
}

func FormFields(mediaType, body string, names []*string) []byte {
	if slices.Contains(names, nil) {
		return nil
	}
	fields := map[string]any{}
	switch mediaType {
	case "application/json":
		var all map[string]json.RawMessage
		if json.Unmarshal([]byte(body), &all) != nil || all == nil {
			return nil
		}
		for _, name := range names {
			var value any
			if json.Unmarshal(all[*name], &value) != nil {
				continue
			}
			switch v := value.(type) {
			case string:
				if len(utf16.Encode([]rune(v))) > 1024 {
					return nil
				}
				fields[*name] = v
			case bool:
				fields[*name] = v
			case float64:
				if math.Trunc(v) != v || math.Abs(v) <= (1<<53)-1 {
					fields[*name] = v
				}
			}
		}
	case "application/x-www-form-urlencoded":
		all, err := url.ParseQuery(body)
		if err != nil {
			return nil
		}
		for _, values := range all {
			if len(values) != 1 {
				return nil
			}
		}
		for _, name := range names {
			if values, ok := all[*name]; ok {
				fields[*name] = values[0]
			}
		}
	default:
		return nil
	}
	data, err := json.Marshal(fields)
	if err != nil {
		return nil
	}
	return data
}
