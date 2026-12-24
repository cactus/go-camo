// Copyright (c) 2012-2023 Eli Janssen
// Use of this source code is governed by an MIT-style
// license that can be found in the LICENSE file.

package htrie

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"codeberg.org/dropwhile/go-droplibs/assert"
)

func TestHTrieCheckURL(t *testing.T) {
	t.Parallel()

	rules := []string{
		"|s|example.org|i|*/test.png",
		"||*.example.com||*/test.png",
		"||example.net||*",
		"||foo.example.net||/",
		"||bar.example.net|i|*/test.png",
		"||bar.example.net|i|*/test.png.extra",
		"||baz.example.net|i|/images/private/secret.png",
		"||bücher.example.net||",
	}

	dt := NewURLMatcher()
	for _, rule := range rules {
		err := dt.AddRule(rule)
		assert.Nil(t, err)
	}

	f := func(s string, expected bool) {
		t.Helper()
		u, _ := url.Parse(s)
		msg := "should NOT match"
		if expected {
			msg = "should match"
		}
		chk, err := dt.CheckURL(u)
		assert.Nil(t, err)
		assert.Equal(t, chk, expected, fmt.Sprintf("%s: %s", msg, s))
	}

	// fmt.Println(dt.RenderTree())

	// test match
	f("http://example.org/foo/test.png", true)
	f("http://example.org/foo/TEST.png", true)
	f("http://bar.example.com/foo/test.png", true)
	f("http://example.net/test.png", true)
	f("http://foo.example.net/", true)
	f("http://bar.example.net/foo/test.png", true)
	f("http://bar.example.net/foo/test.png.extra", true)
	f("http://bücher.example.net/", true)
	f("http://xn--bcher-kva.example.net/", true)
	f("http://baz.example.net/images/private/secret.png", true)
	f("http://baz.example.net/images/private//secret.png", true)
	f("http://baz.example.net/images/private%2Fsecret.png", true)
	f("http://baz.example.net/images/private/./secret.png", true)
	f("http://baz.example.net/images/private/secret.png?", true)

	// test no match
	f("http://example.com/foo/test.png", false)
	f("http://example.org/foo/testx.png", false)
	f("http://foo.example.net/nope", false)
	f("http://bar.example.org/foo/testx.png", false)
	f("http://bar.example.net/foo/test.png.ex", false)
	f("http://bücher.example.com/", false)
	f("http://baz.example.net/images/private/../public/public.png", false)
}

func TestHTrieBareDomainRuleOrder(t *testing.T) {
	t.Parallel()

	f := func(rules []string, s string, expected bool) {
		t.Helper()

		dt := NewURLMatcher()
		for _, rule := range rules {
			err := dt.AddRule(rule)
			if err != nil {
				t.Errorf("failed to add domain rule: %s", err)
			}
		}

		fmt.Println(dt.RenderTree())

		u, _ := url.Parse(s)
		msg := "should NOT match"
		if expected {
			msg = "should match"
		}
		chk, err := dt.CheckURL(u)
		assert.Nil(t, err)
		assert.Equal(t, chk, expected, fmt.Sprintf("%s: %s", msg, s))
	}

	rulesC := []string{
		"||*.example.com||/foo/*",
		"|s|example.com||",
	}

	f(rulesC, "http://foo.example.com/foo/a.png", true)
	f(rulesC, "http://foo.example.com/other/a.png", true)
	f(rulesC, "http://example.com/foo/a.png", true)
	f(rulesC, "http://example.com/other/a.png", true)

	// A bare domain rule and a path rule for the same host must not depend on
	// the order they were added in: the bare domain rule matches every path.
	rulesA := []string{
		"||example.com||",
		"||example.com||/foo/*",
	}

	f(rulesA, "http://example.com/foo/a.png", true)
	f(rulesA, "http://example.com/other/a.png", true)

	rulesB := []string{
		"||example.com||/foo/*",
		"||example.com||",
	}

	f(rulesB, "http://example.com/foo/a.png", true)
	f(rulesB, "http://example.com/other/a.png", true)
}

func TestHTrieCheckHostname(t *testing.T) {
	t.Parallel()

	rules := []string{
		"|s|localhost||",
		"|s|localdomain||",
		"||bücher.example.net||",
		"||bar.example.com||",
	}

	dt := NewURLMatcher()
	for _, rule := range rules {
		err := dt.AddRule(rule)
		if err != nil {
			t.Errorf("failed to add domain rule: %s", err)
		}
	}

	f := func(s string, expected bool) {
		t.Helper()
		u, _ := url.Parse(s)
		msg := "should NOT match"
		if expected {
			msg = "should match"
		}
		chk, err := dt.CheckHostname(u.Hostname())
		assert.Nil(t, err)
		assert.Equal(t, chk, expected, fmt.Sprintf("%s: %s", msg, s))
	}

	// fmt.Println(dt.RenderTree())

	// test match
	f("http://localhost/foo/test.png", true)
	f("http://foo.localhost/foo/test.png", true)
	f("http://bar.foo.localhost/foo/test.png", true)
	f("http://localdomain/foo/TEST.png", true)
	f("http://foo.localdomain/foo/test.png", true)
	f("http://bar.foo.localdomain/foo/test.png", true)
	f("http://bücher.example.net/", true)
	f("http://bar.example.com./", true)
	f("http://xn--bcher-kva.example.net/", true)

	// test no match
	f("http://example.com/foo/test.png", false)
	f("http://example.org/foo/testx.png", false)
	f("http://foo.example.net/nope", false)
	f("http://bar.example.org/foo/testx.png", false)
	f("http://bar.example.net/foo/test.png.ex", false)
	f("http://bücher.example.com/", false)
}

func TestHTrieCheckBadRules(t *testing.T) {
	t.Parallel()

	f := func(rule string, expectedErr any) {
		t.Helper()

		dt := NewURLMatcher()
		err := dt.AddRule(rule)
		assert.Error(t, err, expectedErr)
	}

	f("|s|||", "no domain specified")
	f("|s|*.||", "empty component")
	f("|s|.||", "no domain specified")

	f("\xEF\xBB\xBF|s|localhost||", "rule contains invalid bytes")
	f("|s|\xEF\xBB\xBFlocalhost||/path", "rule contains invalid bytes")
	f("|s|localhost||\xEF\xBB\xBF/path", "rule contains invalid bytes")

	f("\u200b|s|localhost||/path", "rule contains invalid bytes")
	f("|s|\u200blocalhost||/path", "rule contains invalid bytes")
	f("|s|localhost||\u200b/path", "rule contains invalid bytes")

	f("\ufeff|s|localhost||/path", "rule contains invalid bytes")
	f("|s|\ufefflocalhost||/path", "rule contains invalid bytes")
	f("|s|localhost||\ufeff/path", "rule contains invalid bytes")

	f("\u200d|s|localhost||/path", "rule contains invalid bytes")
	f("|s|\u200dlocalhost||/path", "rule contains invalid bytes")
	f("|s|localhost||\u200d/path", "rule contains invalid bytes")

	f("\u200c|s|localhost||/path", "rule contains invalid bytes")
	f("|s|\u200clocalhost||/path", "rule contains invalid bytes")
	f("|s|localhost||\u200c/path", "rule contains invalid bytes")
}

func BenchmarkHTrieCreate(b *testing.B) {
	dt := NewURLMatcher()
	urls := []string{
		"||*.example.com||*/test.png",
		"|s|example.org|i|*/test.png",
		"||foo.example.net||/test.png",
		"||bar.example.net||/test.png",
		"||*.bar.example.net||/test.png",
		"||*.hodor.example.net||/*/test.png",
	}
	var err error

	for b.Loop() {
		for _, u := range urls {
			err = dt.AddRule(u)
			if err != nil {
				b.Errorf("%s", err)
			}
		}
	}
	_ = err
}

func BenchmarkRegexCreate(b *testing.B) {
	urls := []string{
		`^.*\.example.com/.*/test.png`,
		`^(.*\.)?example.org/(?:i.*)/test.png`,
	}

	var r *regexp.Regexp
	var err error

	for b.Loop() {
		for _, u := range urls {
			r, err = regexp.Compile(u)
			if err != nil {
				b.Errorf("%s", err)
			}
		}
	}
	_ = r
	_ = err
}

var urlMatchTestURLs = []string{
	"http://example.com/foo/test.png",
	"http://bar.example.com/foo/test.png",
	"http://bar.example.com/foo/testx.png",
	"http://bar.example.com/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/test.png",
	"http://bar.example.com/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/testx.png",
	// this one kills the regex pretty bad. :(
	"http://bar.example.com/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/foo/testx.png",
}

func BenchmarkHTrieMatch(b *testing.B) {
	rules := []string{
		"||foo.example.net||/test.png",
		"||bar.example.net||/test.png",
		"||*.bar.example.net||/test.png",
		"||*.hodor.example.net||/*/test.png",
		"||*.example.com||*/test.png",
		"|s|example.org|i|*/test.png",
	}

	testIters := 10000

	dt := NewURLMatcher()
	for _, rule := range rules {
		err := dt.AddRule(rule)
		assert.Nil(b, err)
	}

	parsed := make([]*url.URL, 0)
	for _, u := range urlMatchTestURLs {
		u, _ := url.Parse(u)
		parsed = append(parsed, u)
	}

	// avoid inlining optimization
	var x bool
	b.ResetTimer()

	for _, u := range parsed {
		for range testIters {
			x, _ = dt.CheckURL(u)
		}
	}
	_ = x
}

func BenchmarkRegexMatch(b *testing.B) {
	rules := []string{
		// giving regex lots of help here, putting this rule first
		`^.*\.example.com/.*/test.png`,
		`^bar.example.net/test.png`,
		`^foo.example.net/test.png`,
		`^.*\.bar.example.net/test.png`,
		`^.*\.hodor.example.net/.*/test.png`,
		`^(.*\.)?example.org/(?:i.*/test.png)`,
	}

	testIters := 10000

	rexes := make([]*regexp.Regexp, 0)
	for _, r := range rules {
		rx, _ := regexp.Compile(r)
		rexes = append(rexes, rx)
	}

	// strip protocol prefix to make regex matches easier
	testUrls := make([]string, len(urlMatchTestURLs))
	for _, u := range urlMatchTestURLs {
		testUrls = append(testUrls, strings.TrimPrefix(u, "http://"))
	}

	// avoid inlining optimization
	var x bool
	b.ResetTimer()

	for _, u := range testUrls {
		for range testIters {
			// walk regexes in order. first match wins
			for _, rx := range rexes {
				if rx.MatchString(u) {
					x = true
					break
				}
			}
		}
	}
	_ = x
}

func BenchmarkHTrieMatchHostname(b *testing.B) {
	rules := []string{
		"||foo.example.net||/test.png",
		"||bar.example.net||/test.png",
		"||*.bar.example.net||/test.png",
		"||*.hodor.example.net||/*/test.png",
		"||*.example.com||*/test.png",
		"|s|example.org|i|*/test.png",
	}

	testIters := 10000

	dt := NewURLMatcher()
	for _, rule := range rules {
		err := dt.AddRule(rule)
		assert.Nil(b, err)
	}

	parsed := make([]string, 0)
	for _, u := range urlMatchTestURLs {
		u, _ := url.Parse(u)
		parsed = append(parsed, u.Hostname())
	}

	// avoid inlining optimization
	var x bool
	b.ResetTimer()

	b.Run("CheckHostname", func(b *testing.B) {
		for _, u := range parsed {
			for range testIters {
				x, _ = dt.CheckHostname(u)
			}
		}
	})

	b.Run("CheckCleanHostname", func(b *testing.B) {
		for _, u := range parsed {
			for range testIters {
				x = dt.CheckCleanHostname(u)
			}
		}
	})

	_ = x
}
