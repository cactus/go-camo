// Copyright (c) 2012-2023 Eli Janssen
// Use of this source code is governed by an MIT-style
// license that can be found in the LICENSE file.

package htrie

import (
	"fmt"
	"net/url"
	"testing"

	"codeberg.org/dropwhile/go-droplibs/assert"
)

// A bare domain rule and a path rule for the same host must not depend on
// the order they were added in: the bare domain rule matches every path.
func TestHTrieBareDomainRuleOrder(t *testing.T) {
	t.Parallel()

	bare := "||example.com||"
	path := "||example.com||/foo/*"

	for _, rules := range [][]string{{bare, path}, {path, bare}} {
		dt := NewURLMatcher()
		for _, rule := range rules {
			assert.Nil(t, dt.AddRule(rule))
		}

		for _, s := range []string{"http://example.com/foo/a.png", "http://example.com/other/a.png"} {
			u, _ := url.Parse(s)
			chk, err := dt.CheckURL(u)
			assert.Nil(t, err)
			assert.Equal(t, chk, true, fmt.Sprintf("rules %q: should match %s", rules, s))
		}
	}
}
