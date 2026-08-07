// Package util provides shared helpers used across internal packages.
package util

import "strings"

// FirstNonEmpty returns the first value that is not empty (after trimming
// whitespace), or "" if every value is empty. It is useful for selecting the
// first set environment variable, non-default user input, or fallback.
func FirstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}
