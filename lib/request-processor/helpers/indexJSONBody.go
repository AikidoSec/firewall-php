package helpers

import (
	"encoding/json/jsontext"
	"errors"
	"io"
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

func indexJSONValue(decoder *jsontext.Decoder, index map[string]string, path string, depth int) (string, error) {
	if depth > maxDepth {
		return "", errors.New("use the depth-limited input collector")
	}
	token, err := decoder.ReadToken()
	if err != nil {
		return "", err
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
				return "", err
			}
			name := key.String()
			index[name] = path
			if _, err := indexJSONValue(decoder, index, prefix+"."+name, depth+1); err != nil {
				return "", err
			}
		}
		_, err := decoder.ReadToken()
		return "", err
	case jsontext.KindBeginArray:
		return "", indexJSONArray(decoder, index, path, depth)
	case jsontext.KindString, jsontext.KindNumber:
		value := token.String()
		collectScalarString(value, path, depth, index)
		return value, nil
	case jsontext.KindTrue:
		return "1", nil
	default:
		return "", nil
	}
}

func indexJSONArray(decoder *jsontext.Decoder, index map[string]string, path string, depth int) error {
	var joined strings.Builder
	flat := true
	for i := 0; ; i++ {
		switch decoder.PeekKind() {
		case jsontext.KindEndArray:
			if flat && joined.Len() > 0 {
				index[joined.String()] = path
			}
			_, err := decoder.ReadToken()
			return err
		case jsontext.KindBeginObject, jsontext.KindBeginArray:
			flat = false
		}
		part, err := indexJSONValue(decoder, index, path+".["+strconv.Itoa(i)+"]", depth+1)
		if err != nil {
			return err
		}
		if !flat {
			continue
		}
		if i != 0 {
			joined.WriteByte(',')
		} else if decoder.PeekKind() == jsontext.KindEndArray {
			index[part] = path
			continue
		}
		joined.WriteString(part)
	}
}
