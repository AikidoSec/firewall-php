package helpers

import (
	"reflect"
	"testing"
)

func TestExtractStringsFromUserInput(t *testing.T) {
	t.Run("empty object returns empty array", func(t *testing.T) {
		obj := map[string]interface{}{}
		expected := map[string]string{}
		actual := ExtractStringsFromUserInput(obj)
		if !reflect.DeepEqual(expected, actual) {
			t.Errorf("Expected %v, got %v", expected, actual)
		}
	})

	t.Run("it can extract query objects", func(t *testing.T) {
		obj := map[string]interface{}{
			"age": map[string]interface{}{
				"$gt": "21",
			},
		}

		expected := map[string]string{
			"age": ".",
			"$gt": ".age",
			"21":  ".age.$gt",
		}
		actual := ExtractStringsFromUserInput(obj)
		if !reflect.DeepEqual(expected, actual) {
			t.Errorf("Expected %v, got %v", expected, actual)
		}

		obj = map[string]interface{}{
			"title": map[string]interface{}{
				"$ne": "null",
			},
		}

		expected = map[string]string{
			"title": ".",
			"$ne":   ".title",
			"null":  ".title.$ne",
		}
		actual = ExtractStringsFromUserInput(obj)
		if !reflect.DeepEqual(expected, actual) {
			t.Errorf("Expected %v, got %v", expected, actual)
		}

		obj = map[string]interface{}{
			"age":        "whaat1",
			"user_input": []string{"whaat", "dangerous"},
		}

		expected = map[string]string{
			"user_input":      ".",
			"age":             ".",
			"whaat1":          ".age",
			"whaat":           ".user_input.[0]",
			"dangerous":       ".user_input.[1]",
			"whaat,dangerous": ".user_input",
		}
		actual = ExtractStringsFromUserInput(obj)
		if !reflect.DeepEqual(expected, actual) {
			t.Errorf("Expected %v, got %v", expected, actual)
		}

	})

	t.Run("it can extract cookie objects", func(t *testing.T) {
		obj := map[string]interface{}{
			"session":  "ABC",
			"session2": "DEF",
		}

		expected := map[string]string{
			"session2": ".",
			"session":  ".",
			"ABC":      ".session",
			"DEF":      ".session2",
		}
		actual := ExtractStringsFromUserInput(obj)
		if !reflect.DeepEqual(expected, actual) {
			t.Errorf("Expected %v, got %v", expected, actual)
		}

		obj = map[string]interface{}{
			"session":  "ABC",
			"session2": 1234,
		}

		expected = map[string]string{
			"session2": ".",
			"session":  ".",
			"ABC":      ".session",
		}
		actual = ExtractStringsFromUserInput(obj)
		if !reflect.DeepEqual(expected, actual) {
			t.Errorf("Expected %v, got %v", expected, actual)
		}
	})

	t.Run("it can extract header objects", func(t *testing.T) {
		obj := map[string]interface{}{
			"Content-Type": "application/json",
		}

		expected := map[string]string{
			"Content-Type":     ".",
			"application/json": ".Content-Type",
		}
		actual := ExtractStringsFromUserInput(obj)
		if !reflect.DeepEqual(expected, actual) {
			t.Errorf("Expected %v, got %v", expected, actual)
		}

		obj = map[string]interface{}{
			"Content-Type": 54321,
		}
		expected = map[string]string{
			"Content-Type": ".",
		}
		actual = ExtractStringsFromUserInput(obj)
		if !reflect.DeepEqual(expected, actual) {
			t.Errorf("Expected %v, got %v", expected, actual)
		}

		obj = map[string]interface{}{
			"Content-Type": "application/json",
			"ExtraHeader":  "value",
		}
		expected = map[string]string{
			"Content-Type":     ".",
			"application/json": ".Content-Type",
			"ExtraHeader":      ".",
			"value":            ".ExtraHeader",
		}
		actual = ExtractStringsFromUserInput(obj)
		if !reflect.DeepEqual(expected, actual) {
			t.Errorf("Expected %v, got %v", expected, actual)
		}
	})

	t.Run("it can extract body objects", func(t *testing.T) {
		obj := map[string]interface{}{
			"nested": map[string]interface{}{
				"nested": map[string]interface{}{
					"$ne": nil,
				},
			},
		}

		expected := map[string]string{
			"nested": ".nested",
			"$ne":    ".nested.nested",
		}
		actual := ExtractStringsFromUserInput(obj)
		if !reflect.DeepEqual(expected, actual) {
			t.Errorf("Expected %v, got %v", expected, actual)
		}

		obj = map[string]interface{}{
			"age": map[string]interface{}{
				"$gt": "21",
				"$lt": "100",
			},
		}

		expected = map[string]string{
			"age": ".",
			"$lt": ".age",
			"$gt": ".age",
			"21":  ".age.$gt",
			"100": ".age.$lt",
		}
		actual = ExtractStringsFromUserInput(obj)
		if !reflect.DeepEqual(expected, actual) {
			t.Errorf("Expected %v, got %v", expected, actual)
		}
	})

	t.Run("it decodes JWTs", func(t *testing.T) {
		obj := map[string]interface{}{
			"token": "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJzdWIiOiIxMjM0NTY3ODkwIiwidXNlcm5hbWUiOnsiJG5lIjpudWxsfSwiaWF0IjoxNTE2MjM5MDIyfQ._jhGJw9WzB6gHKPSozTFHDo9NOHs3CNOlvJ8rWy6VrQ",
		}

		expected := map[string]string{
			"token":      ".",
			"iat":        ".token<jwt>",
			"username":   ".token<jwt>",
			"sub":        ".token<jwt>",
			"1234567890": ".token<jwt>.sub",
			"1516239022": ".token<jwt>.iat",
			"$ne":        ".token<jwt>.username",
			"eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJzdWIiOiIxMjM0NTY3ODkwIiwidXNlcm5hbWUiOnsiJG5lIjpudWxsfSwiaWF0IjoxNTE2MjM5MDIyfQ._jhGJw9WzB6gHKPSozTFHDo9NOHs3CNOlvJ8rWy6VrQ": ".token",
		}

		actual := ExtractStringsFromUserInput(obj)
		if !reflect.DeepEqual(expected, actual) {
			t.Errorf("Expected %v, got %v", expected, actual)
		}
	})

	t.Run("it also adds the JWT itself as string", func(t *testing.T) {
		obj := map[string]interface{}{
			"header": "/;ping%20localhost;.e30=.",
		}

		expected := map[string]string{
			"header":                    ".",
			"/;ping%20localhost;.e30=.": ".header",
		}

		actual := ExtractStringsFromUserInput(obj)
		if !reflect.DeepEqual(expected, actual) {
			t.Errorf("Expected %v, got %v", expected, actual)
		}
	})

	t.Run("it joins flat arrays using PHP scalar conversions", func(t *testing.T) {
		obj := map[string]interface{}{
			"arr": []interface{}{"1", "2", "3"},
		}

		expected := map[string]string{
			"arr":   ".",
			"1,2,3": ".arr",
			"1":     ".arr.[0]",
			"2":     ".arr.[1]",
			"3":     ".arr.[2]",
		}
		actual := ExtractStringsFromUserInput(obj)
		if !reflect.DeepEqual(expected, actual) {
			t.Errorf("Expected %v, got %v", expected, actual)
		}

		obj = map[string]interface{}{
			"arr": []interface{}{"a", 2, true, false, nil, "b"},
		}

		expected = map[string]string{
			"arr":       ".",
			"a":         ".arr.[0]",
			"b":         ".arr.[5]",
			"a,2,1,,,b": ".arr",
		}
		actual = ExtractStringsFromUserInput(obj)
		if !reflect.DeepEqual(expected, actual) {
			t.Errorf("Expected %v, got %v", expected, actual)
		}
	})

	t.Run("it skips the parent join but still indexes objects and later elements", func(t *testing.T) {
		obj := map[string]interface{}{
			"arr": []interface{}{"before", map[string]interface{}{"test": []string{"test123", "test345"}}, "after"},
		}

		expected := map[string]string{
			"arr":             ".",
			"before":          ".arr.[0]",
			"test":            ".arr.[1]",
			"test123":         ".arr.[1].test.[0]",
			"test345":         ".arr.[1].test.[1]",
			"test123,test345": ".arr.[1].test",
			"after":           ".arr.[2]",
		}
		actual := ExtractStringsFromUserInput(obj)
		if !reflect.DeepEqual(expected, actual) {
			t.Errorf("Expected %v, got %v", expected, actual)
		}
	})

	t.Run("it stops recursion at maxDepth", func(t *testing.T) {
		obj := map[string]interface{}{"keyAtLimit": "valueBeyondLimit"}
		for i := 0; i < maxDepth; i++ {
			obj = map[string]interface{}{"nested": obj}
		}

		actual := ExtractStringsFromUserInput(obj)
		if _, ok := actual["keyAtLimit"]; !ok {
			t.Error("expected to index the key at maxDepth")
		}
		if _, ok := actual["valueBeyondLimit"]; ok {
			t.Error("indexed a value beyond maxDepth")
		}
	})

	t.Run("it tracks depth correctly through nested structures", func(t *testing.T) {
		// Test that depth increments correctly through nested maps
		obj := map[string]interface{}{
			"level1": map[string]interface{}{
				"level2": map[string]interface{}{
					"level3": "value",
				},
			},
		}

		expected := map[string]string{
			"level1": ".",
			"level2": ".level1",
			"level3": ".level1.level2",
			"value":  ".level1.level2.level3",
		}
		actual := ExtractStringsFromUserInput(obj)
		if !reflect.DeepEqual(expected, actual) {
			t.Errorf("Expected %v, got %v", expected, actual)
		}

		// Test that depth increments correctly through arrays
		obj = map[string]interface{}{
			"arr": []interface{}{
				[]interface{}{
					[]interface{}{"deep_value"},
				},
			},
		}

		expected = map[string]string{
			"arr":        ".",
			"deep_value": ".arr.[0].[0]",
		}
		actual = ExtractStringsFromUserInput(obj)
		if !reflect.DeepEqual(expected, actual) {
			t.Errorf("Expected %v, got %v", expected, actual)
		}
	})

}

func TestExtractResourceOrOriginal(t *testing.T) {
	t.Run("php://filter/convert.base64-encode/resource=/etc/passwd", func(t *testing.T) {
		if ExtractResourceOrOriginal("php://filter/convert.base64-encode/resource=/etc/passwd") != "/etc/passwd" {
			t.Error("expected /etc/passwd")
		}
	})
	t.Run("php://filter/convert.base64-encode/resource=../../../../file", func(t *testing.T) {
		if ExtractResourceOrOriginal("php://filter/convert.base64-encode/resource=../../../../file") != "../../../../file" {
			t.Error("expected ../../../../file")
		}
	})
	t.Run("php://filter/resource=php://filter/resource=../../../../file", func(t *testing.T) {
		if ExtractResourceOrOriginal("php://filter/resource=php://filter/resource=../../../../file") != "../../../../file" {
			t.Error("expected ../../../../file")
		}
	})
	t.Run("file.txt", func(t *testing.T) {
		if ExtractResourceOrOriginal("file.txt") != "file.txt" {
			t.Error("expected file.txt")
		}
	})
	t.Run("test.txt/resource=../../../../file", func(t *testing.T) {
		if ExtractResourceOrOriginal("test.txt/resource=../../../../file") != "test.txt/resource=../../../../file" {
			t.Error("expected test.txt/resource=../../../../file")
		}
	})
	t.Run("php://filter/", func(t *testing.T) {
		if ExtractResourceOrOriginal("php://filter/") != "php://filter/" {
			t.Error("expected php://filter/")
		}
	})
	t.Run("php://filter/resource=", func(t *testing.T) {
		if ExtractResourceOrOriginal("php://filter/resource=") != "" {
			t.Error("expected empty")
		}
	})

	t.Run("Case insensitive", func(t *testing.T) {
		if ExtractResourceOrOriginal("php://FiltEr/convert.base64-encode/resource=/etc/passwd") != "/etc/passwd" {
			t.Error("expected /etc/passwd")
		}
	})

}

func TestExtractResourceOrOriginalPreservesResourcePath(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"php://filter/resource=http://127.0.0.1/resource=https://example.com", "http://127.0.0.1/resource=https://example.com"},
		{"php://filter/resource=php://filter/resource=http://127.0.0.1/resource=https://example.com", "http://127.0.0.1/resource=https://example.com"},
		{"pHp://FiLtEr/resource=PHP://FILTER/resource=../files/resource=test.txt", "../files/resource=test.txt"},
		{"php://filter/resource=php://filter/", "php://filter/"},
		{"php://filter/resource=php://filter/RESOURCE=file.txt", "php://filter/RESOURCE=file.txt"},
		{"http://127.0.0.1/resource=https://example.com", "http://127.0.0.1/resource=https://example.com"},
	}

	for _, test := range tests {
		t.Run(test.input, func(t *testing.T) {
			if actual := ExtractResourceOrOriginal(test.input); actual != test.expected {
				t.Errorf("expected %q, got %q", test.expected, actual)
			}
		})
	}
}
