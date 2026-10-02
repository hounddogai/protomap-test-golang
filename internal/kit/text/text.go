// Package text holds small string helpers shared by every area.
package text

import (
	"strings"
)

// Normalize trims a value and lowers its case, so lookups ignore how people typed it.
func Normalize(s string) string {
	trimmed := strings.TrimSpace(s)
	if len(trimmed) == 0 {
		return ""
	}
	return strings.ToLower(trimmed)
}

// Slugify turns a display name into a lowercase, dash-separated key.
func Slugify(s string) string {
	parts := strings.Split(strings.ToLower(strings.TrimSpace(s)), " ")
	kept := []string{}
	for _, part := range parts {
		if len(part) > 0 {
			kept = append(kept, part)
		}
	}
	return strings.Join(kept, "-")
}

// Truncate shortens a value to at most limit characters, marking the cut with an ellipsis.
func Truncate(s string, limit int) string {
	if len(s) <= limit {
		return s
	}
	if limit <= 3 {
		return s[:limit]
	}
	return s[:limit-3] + "..."
}

// MaskTail masks all but the last keep characters, as receipts and logs show references.
func MaskTail(s string, keep int) string {
	if len(s) <= keep {
		return s
	}
	hidden := len(s) - keep
	return strings.Repeat("*", hidden) + s[len(s)-keep:]
}

func WordCount(s string) int {
	count := 0
	for _, word := range strings.Split(strings.TrimSpace(s), " ") {
		if len(word) > 0 {
			count += 1
		}
	}
	return count
}

// ContainsAny reports whether any of the words occurs in s, ignoring case.
func ContainsAny(s string, words []string) bool {
	lowered := strings.ToLower(s)
	for _, word := range words {
		if strings.Contains(lowered, strings.ToLower(word)) {
			return true
		}
	}
	return false
}

func JoinNonEmpty(parts []string, sep string) string {
	kept := []string{}
	for _, part := range parts {
		clean := strings.TrimSpace(part)
		if clean != "" {
			kept = append(kept, clean)
		}
	}
	return strings.Join(kept, sep)
}

func FirstNonEmpty(parts []string) string {
	for _, part := range parts {
		if strings.TrimSpace(part) != "" {
			return part
		}
	}
	return ""
}

// Fit pads or cuts a value to exactly width characters, for fixed-width output.
func Fit(s string, width int) string {
	if len(s) > width {
		return s[:width]
	}
	return s + strings.Repeat(" ", max(0, width-len(s)))
}
