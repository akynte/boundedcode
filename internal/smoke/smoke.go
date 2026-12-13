package smoke

import (
	"regexp"
	"strings"
)

// nonAlnum matches runs of non-alphanumeric characters.
var nonAlnum = regexp.MustCompile(`[^a-z0-9]+`)

// Slug returns s lowercased with spaces and runs of non-alphanumeric
// characters replaced by single hyphens, with no leading or trailing
// hyphens.
func Slug(s string) string {
	return strings.Trim(nonAlnum.ReplaceAllString(strings.ToLower(s), "-"), "-")
}
