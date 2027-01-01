package sql_injection

import (
	"main/context"
	"main/helpers"
	"main/instance"
	"main/utils"
	zen_internals "main/vulnerabilities/zen-internals"
	"strings"
)

const (
	maxSQLCandidateScanLength = 1024
	maxCachedSQLQueryLength   = 4096
)

var sqlCache = context.NewDetectorCache[string](sqlCandidate)

/**
 * This function goes over all the different input types in the context and checks
 * if it's a possible SQL Injection, if so the function returns an InterceptorResult
 */
func CheckContextForSqlInjection(instance *instance.RequestProcessorInstance, sql string, operation string, dialect string) *utils.InterceptorResult {
	cache := sqlCache.For(instance)
	cacheable := len(sql) <= maxCachedSQLQueryLength
	if cacheable && cache.Missed(sql) {
		return nil
	}

	trimmedSql := helpers.TrimInvisible(sql)
	lowerQuery := strings.ToLower(trimmedSql)
	dialectId := utils.GetSqlDialectFromString(dialect)

	for _, source := range context.SOURCES {
		for _, str := range cache.Inputs(source) {
			input := helpers.TrimInvisible(str)
			if skipSQLCheck(lowerQuery, input, len(trimmedSql)) {
				continue
			}

			// A matching input needs a fresh check if the SQL dialect changes.
			cacheable = false
			if zen_internals.DetectSQLInjection(trimmedSql, input, dialectId) == 1 {
				return &utils.InterceptorResult{
					Operation:     operation,
					Kind:          utils.Sql_injection,
					Source:        source.Name,
					PathToPayload: source.CacheGet(instance)[str],
					Metadata: map[string]string{
						"sql":     sql,
						"dialect": dialect,
					},
					Payload: str,
				}
			}
		}
	}
	if cacheable {
		cache.RememberMiss(sql)
	}
	return nil
}

func sqlCandidate(input string) (string, bool) {
	// Let the per-query length check reject large inputs without scanning their contents.
	return input, len(input) > maxSQLCandidateScanLength || !isAlphanumeric(input)
}

// isAlphanumeric also accepts underscores and numeric lists separated by spaces or commas.
func isAlphanumeric(input string) bool {
	var hasDigit, hasLetter, hasSeparator bool
	for i := 0; i < len(input); i++ {
		c := input[i]
		switch {
		case c >= '0' && c <= '9':
			hasDigit = true
			continue
		case c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '_':
			hasLetter = true
		case c == ' ' || c == ',':
			hasSeparator = true
		default:
			return false
		}
		if hasLetter && hasSeparator {
			return false
		}
	}
	return hasDigit || hasLetter
}

func skipSQLCheck(lowerQuery, input string, queryLength int) bool {
	if len(input) <= 1 || len(input) > queryLength {
		return true
	}

	lowerInput := strings.ToLower(input)
	if !strings.Contains(lowerQuery, lowerInput) {
		return true
	}

	return isAlphanumeric(lowerInput)
}
