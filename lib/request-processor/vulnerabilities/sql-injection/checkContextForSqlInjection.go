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

var (
	isAlphanumeric = regexp.MustCompile(`^[a-zA-Z0-9_]+$`).MatchString
	isAllDigits    = regexp.MustCompile(`^\d+$`).MatchString
)

/**
 * This function goes over all the different input types in the context and checks
 * if it's a possible SQL Injection, if so the function returns an InterceptorResult
 */
func CheckContextForSqlInjection(instance *instance.RequestProcessorInstance, sql string, operation string, dialect string) *utils.InterceptorResult {
	trimmedSql := helpers.TrimInvisible(sql)
	lowerQuery := strings.ToLower(trimmedSql)
	dialectId := utils.GetSqlDialectFromString(dialect)

	for _, source := range context.SOURCES {
		for str, path := range source.CacheGet(instance) {
			input := helpers.TrimInvisible(str)
			if skipSQLCheck(lowerQuery, input, len(trimmedSql)) {
				continue
			}

			if zen_internals.DetectSQLInjection(trimmedSql, input, dialectId) == 1 {
				return &utils.InterceptorResult{
					Operation:     operation,
					Kind:          utils.Sql_injection,
					Source:        source.Name,
					PathToPayload: path,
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

func skipSQLCheck(lowerQuery, input string, queryLength int) bool {
	if len(input) <= 1 || len(input) > queryLength {
		return true
	}

	lowerInput := strings.ToLower(input)
	if !strings.Contains(lowerQuery, lowerInput) {
		return true
	}

	// User input is alphanumerical (with underscores allowed)
	if isAlphanumeric(lowerInput) {
		return true
	}

	// Check if user input is a valid comma-separated list of numbers
	cleanedInputForList := strings.ReplaceAll(strings.ReplaceAll(lowerInput, " ", ""), ",", "")
	return isAllDigits(cleanedInputForList)
}
