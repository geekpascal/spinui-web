package tools

import (
	"fmt"
	"regexp"
	"strings"
)

func compileGrepMatcher(pattern string, useRegex, ignoreCase bool) (func(string) bool, error) {
	if useRegex {
		expr := pattern
		if ignoreCase && !strings.HasPrefix(expr, "(?i)") {
			expr = "(?i)" + expr
		}
		re, err := regexp.Compile(expr)
		if err != nil {
			return nil, fmt.Errorf("invalid regex: %v", err)
		}
		return re.MatchString, nil
	}

	if ignoreCase {
		needle := strings.ToLower(pattern)
		return func(line string) bool {
			return strings.Contains(strings.ToLower(line), needle)
		}, nil
	}

	return func(line string) bool {
		return strings.Contains(line, pattern)
	}, nil
}
