package providers

import (
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"math"
	"strconv"
)

const maxSafeInteger = 1<<53 - 1

var tokenCounts = jsonv2.WithUnmarshalers(jsonv2.UnmarshalFunc(func(data []byte, count *int64) error {
	*count = tokenCount(data)
	return nil
}))

func unmarshalResponse(body []byte, response any) error {
	return jsonv2.Unmarshal(body, response, json.DefaultOptionsV1(), tokenCounts)
}

func tokenCount(data []byte) int64 {
	n, err := strconv.ParseFloat(string(data), 64)
	if err != nil || n < 0 || n > maxSafeInteger || n != math.Trunc(n) {
		return 0
	}
	return int64(n)
}
