package helpers

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"encoding/json/jsontext"
	"strings"
)

type JWTDecodeResult struct {
	JWT    bool
	Object interface{}
}

func removePadding(s string) string {
	return strings.TrimRight(strings.TrimLeft(s, "="), "=")
}

func tryDecodeAsJWT(jwt string) JWTDecodeResult {
	_, rest, found := strings.Cut(jwt, ".")
	if !found {
		return JWTDecodeResult{JWT: false}
	}
	encoded, signature, found := strings.Cut(rest, ".")
	if !found || strings.Contains(signature, ".") {
		return JWTDecodeResult{JWT: false}
	}

	payload, err := base64.RawURLEncoding.DecodeString(removePadding(encoded))
	// Kind quickly rejects payloads that cannot be JSON.
	// json.Valid avoids expensive decoding of malformed JSON.
	if err != nil || jsontext.Value(payload).Kind() == jsontext.KindInvalid || !json.Valid(payload) {
		return JWTDecodeResult{JWT: false}
	}

	var object interface{}
	err = ParseJSON(bytes.NewReader(payload), &object)

	if err != nil {
		return JWTDecodeResult{JWT: false}
	}

	return JWTDecodeResult{JWT: true, Object: object}
}
