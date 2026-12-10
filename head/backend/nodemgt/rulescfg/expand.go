package rulescfg

import (
	"fmt"
	"strings"

	"gopkg.in/yaml.v3"
)

type RuleSet struct {
	Behavior string
	Entries  []string
}

// Expand resolves ENB library references in a copy, immediately before delivery.
func Expand(kind, content string, lookup func(string) (RuleSet, error)) (string, error) {
	if kind == "clash" {
		doc, root, err := mapping(content)
		if err != nil {
			return "", err
		}
		providers := field(root, "rule-providers")
		changed := false
		if providers != nil && providers.Kind == yaml.MappingNode {
			for i := 1; i < len(providers.Content); i += 2 {
				p := providers.Content[i]
				for depth := 0; p != nil && p.Kind == yaml.AliasNode; depth++ {
					if depth >= 32 {
						return "", fmt.Errorf("rule provider alias nesting is too deep")
					}
					p = p.Alias
				}
				id := text(field(p, ReferenceKey))
				if id == "" {
					continue
				}
				set, err := lookup(id)
				if err != nil {
					return "", err
				}
				for _, entry := range set.Entries {
					if strings.HasPrefix(entry, "USER-AGENT,") || strings.HasPrefix(entry, "URL-REGEX,") {
						return "", fmt.Errorf("Mihomo cannot use Shadowrocket-only rule set conditions")
					}
				}
				put(p, "type", node("inline"))
				put(p, "behavior", node(set.Behavior))
				put(p, "payload", node(set.Entries))
				remove(p, ReferenceKey)
				for _, key := range []string{"url", "path", "interval", "format"} {
					remove(p, key)
				}
				changed = true
			}
		}
		if !changed {
			return content, nil
		}
		out, err := yaml.Marshal(doc)
		if err != nil {
			return "", err
		}
		if err := checkText(string(out)); err != nil {
			return "", err
		}
		return string(out), nil
	}
	if kind != "shadowrocket" {
		return content, nil
	}
	if err := checkText(content); err != nil {
		return "", err
	}
	newline := "\n"
	if strings.Contains(content, "\r\n") {
		newline = "\r\n"
	}
	section := ""
	out := []string{}
	for _, line := range strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n") {
		s := strings.TrimSpace(strings.TrimPrefix(line, "\ufeff"))
		if strings.HasPrefix(s, "[") && strings.HasSuffix(s, "]") {
			section = strings.ToLower(s[1 : len(s)-1])
		}
		parts := strings.Split(s, ",")
		if section != "rule" || len(parts) < 2 || parts[0] != "RULE-SET" || !strings.HasPrefix(parts[1], ReferencePrefix) {
			out = append(out, line)
			continue
		}
		if len(parts) < 3 || len(parts) > 4 || (len(parts) == 4 && parts[3] != "no-resolve") || strings.TrimSpace(parts[2]) == "" {
			return "", fmt.Errorf("invalid custom rule set reference")
		}
		set, err := lookup(strings.TrimPrefix(parts[1], ReferencePrefix))
		if err != nil {
			return "", err
		}
		for _, entry := range set.Entries {
			rule, err := ExpandShadowEntry(entry, set.Behavior, parts[2], len(parts) == 4)
			if err != nil {
				return "", err
			}
			out = append(out, rule)
		}
	}
	result := strings.Join(out, newline)
	if err := checkText(result); err != nil {
		return "", err
	}
	return result, nil
}
