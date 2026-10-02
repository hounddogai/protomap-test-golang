// Package ids holds identifiers and references.
package ids

import (
	"fmt"
	"hash/crc32"
	"strconv"
	"strings"
)

func NewID(prefix string, seq int) string {
	return fmt.Sprintf("%v-%v", strings.ToUpper(prefix), strings.Repeat("0", max(0, 6-len(strconv.Itoa(seq))))+strconv.Itoa(seq))
}

func ShortHash(s string) string {
	return strings.Repeat("0", max(0, 5-len(strconv.Itoa(int(crc32.ChecksumIEEE([]byte(s)))%100000)))) + strconv.Itoa(int(crc32.ChecksumIEEE([]byte(s)))%100000)
}

// IsReference reports whether s looks like an identifier NewID made with prefix.
func IsReference(s string, prefix string) bool {
	if !strings.HasPrefix(s, strings.ToUpper(prefix)+"-") {
		return false
	}
	return len(s) == len(prefix)+7
}

func WithCheckDigit(s string) string {
	return fmt.Sprintf("%v%v", s, int(crc32.ChecksumIEEE([]byte(s)))%10)
}
