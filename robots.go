package sitemap

import (
	"bufio"
	"strings"
)

// robots holds the Allow and Disallow rules of the robots.txt group that
// applies to the crawler.
type robots struct {
	rules []robotsRule
}

type robotsRule struct {
	allow   bool
	pattern string
}

// parseRobots reads the rules for agent from a robots.txt body. It uses the
// group whose User-agent line appears in agent, or the * group when none
// does.
func parseRobots(body, agent string) *robots {
	agent = strings.ToLower(agent)
	type group struct {
		agents []string
		rules  []robotsRule
	}
	var groups []*group
	var current *group
	inAgents := false

	scanner := bufio.NewScanner(strings.NewReader(body))
	for scanner.Scan() {
		line, _, _ := strings.Cut(scanner.Text(), "#")
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		key, value = strings.ToLower(strings.TrimSpace(key)), strings.TrimSpace(value)
		switch key {
		case "user-agent":
			if !inAgents {
				current = &group{}
				groups = append(groups, current)
				inAgents = true
			}
			current.agents = append(current.agents, strings.ToLower(value))
		case "allow", "disallow":
			inAgents = false
			if current == nil || value == "" {
				continue
			}
			current.rules = append(current.rules, robotsRule{allow: key == "allow", pattern: value})
		default:
			inAgents = false
		}
	}

	var specific, wildcard []robotsRule
	foundSpecific := false
	for _, g := range groups {
		for _, name := range g.agents {
			switch {
			case name == "*":
				wildcard = append(wildcard, g.rules...)
			case name != "" && strings.Contains(agent, name):
				specific = append(specific, g.rules...)
				foundSpecific = true
			}
		}
	}
	if foundSpecific {
		return &robots{rules: specific}
	}

	return &robots{rules: wildcard}
}

// allowed reports whether the crawler may fetch path (with its query): the
// longest matching rule wins, and Allow wins a tie.
func (r *robots) allowed(path string) bool {
	if r == nil {
		return true
	}
	best, allow := -1, true
	for _, rule := range r.rules {
		if !robotsMatch(rule.pattern, path) {
			continue
		}
		length := len(rule.pattern)
		if length > best || (length == best && rule.allow) {
			best, allow = length, rule.allow
		}
	}

	return allow
}

// robotsMatch reports whether path matches a robots.txt pattern, where *
// matches any characters and a trailing $ anchors the end.
func robotsMatch(pattern, path string) bool {
	anchored := strings.HasSuffix(pattern, "$")
	pattern = strings.TrimSuffix(pattern, "$")
	pieces := strings.Split(pattern, "*")
	if !strings.HasPrefix(path, pieces[0]) {
		return false
	}
	rest := path[len(pieces[0]):]
	for i, piece := range pieces[1:] {
		last := i == len(pieces)-2
		if last && anchored {
			return strings.HasSuffix(rest, piece)
		}
		at := strings.Index(rest, piece)
		if at < 0 {
			return false
		}
		rest = rest[at+len(piece):]
	}
	if anchored && len(pieces) == 1 {
		return rest == ""
	}

	return true
}
