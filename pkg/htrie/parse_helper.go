// Copyright (c) 2012-2023 Eli Janssen
// Use of this source code is governed by an MIT-style
// license that can be found in the LICENSE file.

package htrie

import (
	"unicode"
)

// stringContainsInvalidBytes reports whether s contains any unprintable unicode bytes.
func stringContainsInvalidBytes(s string) bool {
	for _, r := range s {
		if !unicode.IsPrint(r) {
			return true
		}
	}
	return false
}

// isValidHostname reports whether string contains valid hostname characters.
func isValidHostname(s string) bool {
	for i := 0; i < len(s); i++ {
		b := s[i]
		if !(b >= 'a' && b <= 'z' || b >= '0' && b <= '9' || b == '-' || b == '.' || b >= 'A' && b <= 'Z') {
			return false
		}
	}
	return true
}
