package providers

import (
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"math"
	"strconv"
)

const maxSafeInteger = 1<<53 - 1

var tokenCounts = jsonv2.WithUnmarshalers(jsonv2.UnmarshalFunc(unmarshalTokenCount))

func unmarshalResponse(body []byte, response any) error {
	return jsonv2.Unmarshal(body, response, json.DefaultOptionsV1(), tokenCounts)
}

func unmarshalTokenCount(data []byte, count *int64) error {
	n, err := strconv.ParseFloat(string(data), 64)
	if err != nil || n < 0 || n > maxSafeInteger || n != math.Trunc(n) {
		n = 0
	}
	*count = int64(n)
	return nil
}
