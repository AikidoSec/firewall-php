package helpers

import (
	"fmt"
	"reflect"
	"strings"
)

const maxDepth = 1024

// extractStringsFromUserInput recursively extracts strings from user input and stops at maxDepth to prevent stack overflow
func ExtractStringsFromUserInput(obj interface{}) map[string]string {
	results := make(map[string]string)
	collectInputStrings(obj, ".", 0, results)
	return results
}

func collectInputStrings(obj interface{}, path string, depth int, results map[string]string) {
	if depth > maxDepth {
		return
	}

	prefix := path
	if depth == 0 {
		prefix = ""
	}
	val := reflect.ValueOf(obj)
	switch val.Kind() {
	case reflect.Map:
		for _, key := range val.MapKeys() {
			keyStr := fmt.Sprintf("%v", key.Interface())
			results[keyStr] = path
			collectInputStrings(val.MapIndex(key).Interface(), prefix+"."+keyStr, depth+1, results)
		}
	case reflect.Slice, reflect.Array:
		for i := 0; i < val.Len(); i++ {
			collectInputStrings(val.Index(i).Interface(), prefix+fmt.Sprintf(".[%d]", i), depth+1, results)
		}

		if joined, ok := joinFlatArray(val); ok {
			results[joined] = path
		}
	case reflect.String:
		collectScalarString(val.String(), path, depth, results)
	}
}

// PHP applications may pass implode(',', $values) to a sink.
// Nested arrays and objects trigger conversion warnings or errors.
func joinFlatArray(array reflect.Value) (string, bool) {
	var parts []string
	for i := 0; i < array.Len(); i++ {
		value := array.Index(i).Interface()
		v := reflect.ValueOf(value)
		var part string
		switch {
		case v.Kind() == reflect.String:
			part = v.String()
		case v.Kind() == reflect.Bool:
			if v.Bool() {
				part = "1"
			}
		case !v.IsValid():
			part = ""
		case v.CanInt() || v.CanUint() || v.CanFloat():
			part = fmt.Sprint(value)
		default:
			return "", false
		}
		parts = append(parts, part)
	}
	return strings.Join(parts, ","), len(parts) > 0
}

func collectScalarString(str, path string, depth int, results map[string]string) {
	results[str] = path
	jwt := tryDecodeAsJWT(str)
	if jwt.JWT {
		if depth == 0 {
			path = ""
		}
		collectInputStrings(jwt.Object, path+"<jwt>", depth+1, results)
	}
}

func ExtractResourceOrOriginal(filePath string) string {
	const prefix = "php://filter/"
	const marker = "/resource="

	for len(filePath) >= len(prefix) && strings.EqualFold(filePath[:len(prefix)], prefix) {
		// https://github.com/php/php-src/blob/8b61c49987750b74bee19838c7f7c9fbbf53aace/ext/standard/php_fopen_wrapper.c#L348
		index := strings.Index(filePath, marker)
		if index == -1 {
			break
		}
		filePath = filePath[index+len(marker):]
	}
	return filePath
}
