package sql_injection

import (
	"main/context"
	"main/helpers"
	"main/instance"
	"main/utils"
	zen_internals "main/vulnerabilities/zen-internals"
	"regexp"
	"strings"
)

const maxSQLCandidateScanLength = 1024

var isAllDigits = regexp.MustCompile(`^\d+$`).MatchString

/**
 * This function goes over all the different input types in the context and checks
 * if it's a possible SQL Injection, if so the function returns an InterceptorResult
 */
func CheckContextForSqlInjection(instance *instance.RequestProcessorInstance, sql string, operation string, dialect string) *utils.InterceptorResult {
	trimmedSql := helpers.TrimInvisible(sql)
	lowerQuery := strings.ToLower(trimmedSql)
	dialectId := utils.GetSqlDialectFromString(dialect)

	for _, source := range context.SOURCES {
		for _, str := range source.InputCandidates(instance, utils.Sql_injection, isSQLCandidate) {
			input := helpers.TrimInvisible(str)
			if skipSQLCheck(lowerQuery, input, len(trimmedSql)) {
				continue
			}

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
	return nil
}

func isSQLCandidate(input string) bool {
	// Let the per-query length check reject large inputs without scanning their contents.
	return len(input) > maxSQLCandidateScanLength || !isAlphanumeric(input)
}

// isAlphanumeric also accepts underscores so the filter skips names like user_id.
func isAlphanumeric(input string) bool {
	for i := 0; i < len(input); i++ {
		c := input[i]
		if (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') && (c < '0' || c > '9') && c != '_' {
			return false
		}
	}
	return len(input) > 0
}

func skipSQLCheck(lowerQuery, input string, queryLength int) bool {
	if len(input) <= 1 || len(input) > queryLength {
		return true
	}

	lowerInput := strings.ToLower(input)
	if !strings.Contains(lowerQuery, lowerInput) {
		return true
	}

	if isAlphanumeric(lowerInput) {
		return true
	}

	// Check if user input is a valid comma-separated list of numbers
	cleanedInputForList := strings.ReplaceAll(strings.ReplaceAll(lowerInput, " ", ""), ",", "")
	return isAllDigits(cleanedInputForList)
}
