package path_traversal

import (
	"main/context"
	"main/helpers"
	"main/instance"
	"main/utils"
	"path/filepath"
	"strings"
)

var pathCache = context.NewDetectorCache[string](pathCandidate)

func CheckContextForPathTraversal(instance *instance.RequestProcessorInstance, filename string, operation string, checkPathStart bool) *utils.InterceptorResult {
	if _, ok := pathCandidate(filename); !ok {
		return nil
	}

	trimmedFilename := helpers.TrimInvisible(filename)
	sanitizedPath := SanitizePath(trimmedFilename)

	cache := pathCache.For(instance)
	for _, source := range context.SOURCES {
		for _, str := range cache.Inputs(source) {
			trimmedInputString := helpers.TrimInvisible(str)
			inputString := SanitizePath(trimmedInputString)
			if detectPathTraversal(sanitizedPath, inputString, checkPathStart) {
				return &utils.InterceptorResult{
					Operation:     operation,
					Kind:          utils.Path_traversal,
					Source:        source.Name,
					PathToPayload: source.CacheGet(instance)[str],
					Metadata: map[string]string{
						"filename": filename,
					},
					Payload: str,
				}
			}
		}
	}
	return nil
}

func pathCandidate(input string) (string, bool) {
	sanitizedInput := SanitizePath(helpers.TrimInvisible(input))
	if len(sanitizedInput) <= 1 {
		return input, false
	}

	userInput := helpers.ExtractResourceOrOriginal(sanitizedInput)
	return input, containsUnsafePathParts(userInput) || filepath.IsAbs(userInput)
}

func SanitizePath(path string) string {
	if len(path) > 7 && strings.ToLower(path[:7]) == "file://" {
		path = path[7:]
	}
	return path
}
