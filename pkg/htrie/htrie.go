// Copyright (c) 2012-2023 Eli Janssen
// Use of this source code is governed by an MIT-style
// license that can be found in the LICENSE file.

package htrie

import (
	"fmt"
	"net/url"
	"strings"

	"golang.org/x/net/idna"
)

// PathChecker is an interface that specifes a CheckPath method, which returns
// true when a path component is a "hit" and false for a "miss".
type PathChecker interface {
	CheckPath(string) bool
	AddRule(string) error
}

// URLMatcher is a
type URLMatcher struct {
	subtrees     map[string]*URLMatcher
	pathChecker  PathChecker
	pathPart     string // mostly for debugging
	isWild       bool
	hasWildChild bool
	canMatch     bool
	hasRules     bool
}

func (dt *URLMatcher) getOrNewSubTree(s string) *URLMatcher {
	subdt, ok := dt.subtrees[s]
	if !ok {
		subdt = &URLMatcher{
			subtrees: make(map[string]*URLMatcher),
			pathPart: s,
		}
		dt.subtrees[s] = subdt

	}
	return subdt
}

// addRulePath adds a url path rule to the matcher node
func (dt *URLMatcher) addPathRule(urlparts string) error {
	if dt.pathChecker == nil {
		dt.pathChecker = NewGlobPathChecker()
	}
	return dt.pathChecker.AddRule(urlparts)
}

// AddRule adds a match rule to the URLMatcher node.
func (dt *URLMatcher) AddRule(rule string) error {
	// expected format: |s|example.com|i|/some/subdir/*
	if dt == nil {
		return fmt.Errorf("node is nil")
	}

	if dt.subtrees == nil {
		dt.subtrees = make(map[string]*URLMatcher)
	}

	ruleParts, err := parseRule(rule)
	if err != nil {
		return err
	}

	var (
		hostRuleFlags = ruleParts[0]
		hostRuleMatch = ruleParts[1]
		urlRuleFlags  = ruleParts[2]
		urlRuleMatch  = ruleParts[3]
		pathRule      string
		hasRules      bool
	)

	// check for a bare domain match rule. if the rule is a bare domain match rule,
	// then we can avoid any path processing.
	// as an optimization, a rulePart with only a `*` is effectively the same thing,
	// so avoid the path match overhead and compare as if it was a bare domain match.
	if urlRuleMatch == "" || urlRuleMatch == "*" {
		hasRules = false
	} else {
		hasRules = true
		pathRule = "|" + urlRuleFlags + "|" + urlRuleMatch
	}

	prefix := ""
	if strings.HasPrefix(hostRuleMatch, "*.") {
		prefix = "*."
		hostRuleMatch = hostRuleMatch[2:]
	}

	hostRuleMatch, err = idna.ToASCII(uniformLower(hostRuleMatch, "."))
	if err != nil {
		return err
	}

	if !isValidHostname(hostRuleMatch) {
		return fmt.Errorf("rule contains invalid characters in hostname: %q", rule)
	}

	hostRuleMatch = prefix + hostRuleMatch

	diswild := false
	if strings.Contains(hostRuleFlags, "s") {
		diswild = true
	}

	domainLabels := strings.Split(hostRuleMatch, ".")
	if len(domainLabels) == 1 && len(domainLabels[0]) == 0 {
		return fmt.Errorf("bad domain format: no domain specified")
	}

	maxLen := len(domainLabels)
	curdt := dt
	// walk components in reverse order
	for i := maxLen - 1; i >= 0; i-- {
		label := uniformLower(domainLabels[i], "")
		if len(label) == 0 {
			return fmt.Errorf("bad domain format: empty component")
		}

		if strings.Contains(label, "*") && len(label) > 1 {
			return fmt.Errorf("bad domain format: * cannot be mix matched in domain")
		}

		if label == "*" {
			if i != 0 {
				return fmt.Errorf("bad domain format: wildcard only allowed at end")
			}

			// small optimization so we know curnode has a wildcard child
			curdt.hasWildChild = true
		}

		curdt = curdt.getOrNewSubTree(label)

		if i == 0 { // hit the end of label
			// check if we already have a bare "always match" leaf (hasRules==false).
			// if we do, no sense adding rules to it, since it should always match.
			// this also ensures rule order in filter file does not matter.
			//
			// | curdt.   | curdt.   |
			// | canMatch | hasRules |
			// |----------|----------|
			// | F        | F        | ok to set canMatch and insert rules
			// | T        | F        | skip inserting rules, already bare rule-less "always match"
			// | F        | T        | should not be possible, but correctively set canMatch and insert rules
			// | T        | T        | ok to insert rules
			//
			bareExists := curdt.canMatch && !curdt.hasRules
			if !bareExists {
				curdt.canMatch = true
				if hasRules {
					curdt.hasRules = true
					err := curdt.addPathRule(pathRule)
					if err != nil {
						return err
					}
				} else {
					curdt.hasRules = false
					// if we happened to have path rules from a previous rule, but this
					// rule is a rule-less host only match, it will take precedence, so
					// delete any existing rules.
					curdt.pathChecker = nil
				}
			}

			if diswild || label == "*" {
				curdt.isWild = true
			}
			return nil
		}
	}
	return nil
}

func (dt *URLMatcher) getMatches(s string) *[]*URLMatcher {
	matches := getMatchesPoolElem()
	// hostname should already be lowercase. avoid work by not doing it.
	curnode := dt
	slen := len(s)
	// kind of weird ordering, because the root node isn't part of the search
	// space, but walk backwards slicing as we go because we want hostname
	// components in reverse order. eg. foo.example.com -> [com example foo]
	// note: doing this manually because it saves allocations vs strings.Split
	// (and is a bit faster as well)
	for i := slen - 1; i >= 0; i-- {
		label := ""
		atLabel := false
		if s[i] == '.' {
			label = s[i+1 : slen]
			slen = i
			atLabel = true
		}
		if i == 0 {
			label = s[i:slen]
			slen = i
			atLabel = true
		}
		if !atLabel {
			continue
		}

		// len(nil) == 0, so no need to check twice
		if len(curnode.subtrees) == 0 {
			break
		}

		// now check children for continuation
		v, ok := curnode.subtrees[label]
		if !ok {
			// no match, we are done
			break
		}

		curnode = v

		// got a match, and it is a wild type, so add to match list
		if curnode.isWild {
			*matches = append(*matches, curnode)
			continue
		}

		// not at a domain terminus, and there is a wildcard label,
		// so add child to match (if exists)
		if i > 0 && curnode.hasWildChild {
			if x, ok := curnode.subtrees["*"]; ok {
				*matches = append(*matches, x)
			}
			continue
		}

		// hit the end, and we can match at this level
		if i == 0 && curnode.canMatch {
			*matches = append(*matches, curnode)
		}
	}
	return matches
}

// CheckURL checks a *url.URL against the URLMatcher.
// If the url matches (a "hit"), it returns true.
// If the url does not match (a "miss"), it return false.
func (dt *URLMatcher) CheckURL(u *url.URL) (bool, error) {
	// alas, (*url.URL).Hostname() does not ToLower
	// so lower and idna map
	hostname, err := CleanHostname(u.Hostname())
	if err != nil {
		// invalid idna is a fail/false
		return false, fmt.Errorf("bad hostname: %w", err)
	}

	matches := dt.getMatches(hostname)
	defer putMatchesPoolElem(matches)

	// check for base domain matches first, to avoid path checking if possible
	for _, match := range *matches {
		// we can shortcut lookups only if the match has no associated url rules
		if !match.hasRules {
			return true, nil
		}
	}

	// no luck, so try path rules next
	for _, match := range *matches {
		// anything match.hasRules _shouldn't_ be nil, so this check is
		// likely superfluous... but retained for extra safety in case
		// the api changes at some point
		if match.pathChecker == nil {
			continue
		}
		if match.pathChecker.CheckPath(CleanPath(u)) {
			return true, nil
		}
	}
	return false, nil
}

// CheckHostname checks the supplied hostname (as a string).
// Returns an error if the hostname is not idna lookup compliant.
func (dt *URLMatcher) CheckHostname(hostname string) (bool, error) {
	// do idna lookup mapping. if mapping fails, return false
	hostname, err := CleanHostname(hostname)
	if err != nil {
		// invalid idna is a fail/false
		return false, fmt.Errorf("bad hostname: %w", err)
	}

	return dt.CheckCleanHostname(hostname), nil
}

// CheckCleanHostname checks the supplied hostname (as a string).
// The supplied hostname must already be safe/cleaned, in a way
// similar to IdnaLookupMap.
func (dt *URLMatcher) CheckCleanHostname(hostname string) bool {
	matches := dt.getMatches(hostname)
	hasMatches := len(*matches) > 0
	putMatchesPoolElem(matches)
	return hasMatches
}

// NewURLMatcher returns a new URLMatcher
func NewURLMatcher() *URLMatcher {
	return &URLMatcher{
		subtrees: make(map[string]*URLMatcher),
	}
}

// NewURLMatcherWithRules returns a new URLMatcher initialized with rules.
func NewURLMatcherWithRules(rules []string) (*URLMatcher, error) {
	dt := NewURLMatcher()
	for _, rule := range rules {
		err := dt.AddRule(rule)
		if err != nil {
			return nil, fmt.Errorf("error adding rule ('%s'): %s", rule, err)
		}
	}
	return dt, nil
}

// MustNewURLMatcherWithRules is like NewURLMatcherWithRules but panics if one
// of the rules is invalid or cannot be parsed.
// It simplifies safe initialization of global variables.
func MustNewURLMatcherWithRules(rules []string) *URLMatcher {
	dt, err := NewURLMatcherWithRules(rules)
	if err != nil {
		panic(err.Error())
	}
	return dt
}

func CleanHostname(s string) (string, error) {
	s = strings.TrimSpace(s)
	s = strings.ToLower(s)
	s = strings.TrimRight(s, ".")
	return idna.Lookup.ToASCII(s)
}

func parseRule(rule string) ([]string, error) {
	if strings.Count(rule, "|") > 4 {
		rule = strings.TrimRight(rule, "|")
	}
	if strings.Count(rule, "|") != 4 {
		return nil, fmt.Errorf("bad rule format: %s", rule)
	}

	if stringContainsInvalidBytes(rule) {
		return nil, fmt.Errorf("rule contains invalid bytes: %q", rule)
	}

	ruleset := make([]strings.Builder, 4)
	index := 0
	// start after first `|`
	for _, r := range rule[1:] {
		if r == '|' {
			index++
			continue
		}
		_, err := ruleset[index].WriteRune(r) // #nosec G602 - false positive
		if err != nil {
			return nil, err
		}
	}
	parts := make([]string, 4)
	for i, sb := range ruleset {
		parts[i] = strings.TrimSpace(sb.String())
	}
	return parts, nil
}

func uniformLower(s, cutset string) string {
	s = strings.TrimSpace(s)
	if len(cutset) > 0 {
		s = strings.Trim(s, cutset)
	}
	s = strings.ToLower(s)
	return s
}
