package helpers

import (
	"encoding/json/jsontext"
	"errors"
	"io"
	"reflect"
	"strconv"
	"strings"
)

func IndexJSONBody(raw string) (map[string]string, bool) {
	body := strings.TrimSpace(raw)
	if len(body) == 0 || (body[0] != '{' && body[0] != '[') {
		return nil, false
	}
	decoder := jsontext.NewDecoder(strings.NewReader(body))
	index := make(map[string]string)
	path, depth := ".", 0
	if body[0] == '[' {
		index["array"] = "."
		path, depth = ".array", 1
	}
	if _, err := indexJSONValue(decoder, index, path, depth); err != nil {
		return nil, false
	}
	if _, err := decoder.ReadToken(); err != io.EOF {
		return nil, false
	}
	return index, true
}

func indexJSONValue(decoder *jsontext.Decoder, index map[string]string, path string, depth int) (any, error) {
	if depth > maxDepth {
		return nil, errors.New("use the depth-limited input collector")
	}
	token, err := decoder.ReadToken()
	if err != nil {
		return nil, err
	}
	prefix := path
	if depth == 0 {
		prefix = ""
	}
	switch token.Kind() {
	case jsontext.KindBeginObject:
		for decoder.PeekKind() != jsontext.KindEndObject {
			key, err := decoder.ReadToken()
			if err != nil {
				return nil, err
			}
			name := key.String()
			index[name] = path
			if _, err := indexJSONValue(decoder, index, prefix+"."+name, depth+1); err != nil {
				return nil, err
			}
		}
		_, err := decoder.ReadToken()
		return map[string]any(nil), err
	case jsontext.KindBeginArray:
		var joined strings.Builder
		count := 0
		for decoder.PeekKind() != jsontext.KindEndArray {
			value, err := indexJSONValue(decoder, index, prefix+".["+strconv.Itoa(count)+"]", depth+1)
			if err != nil {
				return nil, err
			}
			part := reflect.ValueOf(value).String()
			if count != 0 {
				joined.WriteByte(',')
			} else if decoder.PeekKind() == jsontext.KindEndArray {
				index[part] = path
				break
			}
			joined.WriteString(part)
			count++
		}
		if joined.Len() > 0 {
			index[joined.String()] = path
		}
		_, err := decoder.ReadToken()
		return []any(nil), err
	case jsontext.KindString, jsontext.KindNumber:
		value := token.String()
		collectInputStrings(value, path, depth, index)
		return value, nil
	case jsontext.KindFalse, jsontext.KindTrue:
		return token.Kind() == jsontext.KindTrue, nil
	default:
		return nil, nil
	}
}
