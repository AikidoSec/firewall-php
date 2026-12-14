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
	query := sqlQuery{trimmed: helpers.TrimInvisible(sql)}
	dialectId := utils.GetSqlDialectFromString(dialect)

	for _, source := range context.SOURCES {
		for str, path := range source.CacheGet(instance) {
			input := helpers.TrimInvisible(str)
			if !query.shouldCheckSQL(input) {
				continue
			}

			if zen_internals.DetectSQLInjection(query.trimmed, input, dialectId) == 1 {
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

type sqlQuery struct {
	trimmed string
	lower   string
}

func (q *sqlQuery) shouldCheckSQL(input string) bool {
	if len(input) <= 1 || len(input) > len(q.trimmed) {
		return false
	}

	if q.lower == "" {
		q.lower = strings.ToLower(q.trimmed)
	}

	lowerInput := strings.ToLower(input)
	if !strings.Contains(q.lower, lowerInput) || isAlphanumeric(lowerInput) {
		return false
	}

	withoutSeparators := strings.ReplaceAll(strings.ReplaceAll(lowerInput, " ", ""), ",", "")
	return !isAllDigits(withoutSeparators)
}
