package helpers

import (
	"fmt"
	"reflect"
	"strings"
)

type PathPart struct {
	Type  string
	Key   string
	Index int
}

func (part PathPart) appendTo(prefix string) string {
	switch part.Type {
	case "object":
		return prefix + "." + part.Key
	case "array":
		return prefix + fmt.Sprintf(".[%d]", part.Index)
	case "jwt":
		return prefix + "<jwt>"
	}
	return prefix
}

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
			part := PathPart{Type: "object", Key: keyStr}
			collectInputStrings(val.MapIndex(key).Interface(), part.appendTo(prefix), depth+1, results)
		}
	case reflect.Slice, reflect.Array:
		for i := 0; i < val.Len(); i++ {
			part := PathPart{Type: "array", Index: i}
			collectInputStrings(val.Index(i).Interface(), part.appendTo(prefix), depth+1, results)
		}

		// Add array as string to results
		// This prevents bypassing the firewall by HTTP Parameter Pollution
		// Example: ?param=value1&param=value2 will be treated as array by express
		// If its used inside a string, it will be converted to a comma separated string
		if val.Len() > 0 {
			var values []string
			for i := 0; i < val.Len(); i++ {
				values = append(values, reflect.ValueOf(val.Index(i).Interface()).String())
			}
			results[strings.Join(values, ",")] = path
		}

	case reflect.String:
		str := val.String()
		results[str] = path
		jwt := tryDecodeAsJWT(str)
		if jwt.JWT {
			part := PathPart{Type: "jwt"}
			collectInputStrings(jwt.Object, part.appendTo(prefix), depth+1, results)
		}
	}
}

func ExtractResourceOrOriginal(filePath string) string {
	if len(filePath) >= len("php://filter/") && strings.ToLower(filePath[:len("php://filter/")]) == "php://filter/" {
		// https://github.com/php/php-src/blob/8b61c49987750b74bee19838c7f7c9fbbf53aace/ext/standard/php_fopen_wrapper.c#L348
		index := strings.LastIndex(filePath, "/resource=")
		if index != -1 {
			return filePath[index+len("/resource="):]
		}
	}
	return filePath
}
