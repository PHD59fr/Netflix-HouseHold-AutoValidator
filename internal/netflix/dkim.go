package netflix

import (
	"regexp"
	"strings"
)

var headerComment = regexp.MustCompile(`\([^()]*\)`)

// passesDKIM reports whether the receiving server, identified by authServID,
// recorded a valid netflix.com signature. Only its topmost
// Authentication-Results header counts: those below may come from the sender.
func passesDKIM(results []string, authServID string) bool {
	for _, result := range results {
		parts := strings.Split(headerComment.ReplaceAllString(result, ""), ";")
		id := strings.Fields(parts[0])
		if len(id) == 0 || !strings.EqualFold(id[0], authServID) {
			continue
		}

		for _, part := range parts[1:] {
			fields := strings.Fields(strings.ToLower(part))
			if len(fields) == 0 || fields[0] != "dkim=pass" {
				continue
			}
			for _, field := range fields[1:] {
				key, value, _ := strings.Cut(field, "=")
				if key != "header.d" && key != "header.i" {
					continue
				}
				domain := strings.Trim(value[strings.LastIndex(value, "@")+1:], `"`)
				if domain == "netflix.com" || strings.HasSuffix(domain, ".netflix.com") {
					return true
				}
			}
		}
		return false
	}
	return false
}
