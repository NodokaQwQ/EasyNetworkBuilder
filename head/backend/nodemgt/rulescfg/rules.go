// Package rulescfg edits client routing configuration while retaining fields
// that are outside the basic form's supported surface.
package rulescfg

import (
	"encoding/json"
	"fmt"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"

	"gopkg.in/yaml.v3"
)

const MaxBytes = 1024 * 1024
const MaxEntries = 50000
const ReferenceKey = "x-enb-rule-set"
const ReferencePrefix = "enb:"

type Provider struct {
	Name      string `json:"name"`
	Type      string `json:"type"`
	Behavior  string `json:"behavior"`
	Format    string `json:"format"`
	URL       string `json:"url"`
	Interval  int    `json:"interval"`
	RuleSetID string `json:"rule_set_id"`
}

type Config struct {
	Settings  map[string]any `json:"settings"`
	Rules     []string       `json:"rules"`
	Providers []Provider     `json:"providers"`
	Policies  []string       `json:"policies"`
}

type Change struct {
	Settings       map[string]any `json:"settings"`
	Rules          *[]string      `json:"rules,omitempty"`
	Provider       *Provider      `json:"provider,omitempty"`
	DeleteProvider string         `json:"delete_provider,omitempty"`
}

var settings = map[string]string{
	"mode": "enum", "log-level": "enum", "mixed-port": "port", "allow-lan": "bool", "ipv6": "bool",
	"dns.enable": "bool", "dns.enhanced-mode": "enum", "dns.nameserver": "list", "dns.fallback": "list",
}
var shadowSettings = map[string]string{"dns-server": "text", "fallback-dns-server": "text", "ipv6": "bool", "skip-proxy": "text", "bypass-system": "bool"}

func checkText(content string) error {
	if len(content) == 0 || len(content) > MaxBytes || !utf8.ValidString(content) || strings.ContainsRune(content, 0) {
		return fmt.Errorf("rule configuration requires UTF-8 text between 1 byte and 1 MiB")
	}
	return nil
}

func mapping(content string) (*yaml.Node, *yaml.Node, error) {
	if err := checkText(content); err != nil {
		return nil, nil, err
	}
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(content), &doc); err != nil {
		return nil, nil, fmt.Errorf("invalid YAML: %w", err)
	}
	if len(doc.Content) != 1 || doc.Content[0].Kind != yaml.MappingNode {
		return nil, nil, fmt.Errorf("rule configuration must be a YAML object")
	}
	// Decode once to reject duplicate mapping keys and invalid aliases.
	var validated map[string]any
	if err := doc.Decode(&validated); err != nil {
		return nil, nil, err
	}
	return &doc, doc.Content[0], nil
}

func field(root *yaml.Node, name string) *yaml.Node {
	if root == nil || root.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i < len(root.Content); i += 2 {
		if root.Content[i].Value == name {
			return root.Content[i+1]
		}
	}
	return nil
}

func put(root *yaml.Node, name string, value *yaml.Node) {
	for i := 0; i < len(root.Content); i += 2 {
		if root.Content[i].Value == name {
			value.HeadComment, value.LineComment, value.FootComment = root.Content[i+1].HeadComment, root.Content[i+1].LineComment, root.Content[i+1].FootComment
			value.Anchor = root.Content[i+1].Anchor
			root.Content[i+1] = value
			return
		}
	}
	root.Content = append(root.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: name}, value)
}

func remove(root *yaml.Node, name string) {
	for i := 0; i < len(root.Content); i += 2 {
		if root.Content[i].Value == name {
			root.Content = append(root.Content[:i], root.Content[i+2:]...)
			return
		}
	}
}

func node(value any) *yaml.Node { n := &yaml.Node{}; _ = n.Encode(value); return n }
func text(n *yaml.Node) string {
	if n == nil {
		return ""
	}
	return n.Value
}

func Inspect(kind, content string) (Config, error) {
	cfg := Config{Settings: map[string]any{}, Rules: []string{}, Providers: []Provider{}, Policies: []string{"DIRECT", "REJECT", "PROXY"}}
	if kind == "shadowrocket" {
		return inspectShadow(content, cfg)
	}
	if kind != "clash" {
		return cfg, fmt.Errorf("unsupported rule configuration kind")
	}
	_, root, err := mapping(content)
	if err != nil {
		return cfg, err
	}
	for key := range settings {
		path := strings.Split(key, ".")
		n := field(root, path[0])
		if len(path) == 2 {
			n = field(n, path[1])
		}
		if n != nil && n.Kind != yaml.AliasNode {
			var value any
			if err := n.Decode(&value); err != nil {
				return cfg, err
			}
			cfg.Settings[key] = value
		}
	}
	if rules := field(root, "rules"); rules != nil {
		if rules.Kind != yaml.SequenceNode {
			return cfg, fmt.Errorf("rules must be an array")
		}
		for _, rule := range rules.Content {
			if rule.Kind != yaml.ScalarNode || rule.Tag != "!!str" {
				return cfg, fmt.Errorf("rule entries must be strings")
			}
			cfg.Rules = append(cfg.Rules, rule.Value)
		}
	}
	if providers := field(root, "rule-providers"); providers != nil {
		if providers.Kind != yaml.MappingNode {
			return cfg, fmt.Errorf("rule-providers must be an object")
		}
		for i := 0; i < len(providers.Content); i += 2 {
			p := providers.Content[i+1]
			v, _ := strconv.Atoi(text(field(p, "interval")))
			cfg.Providers = append(cfg.Providers, Provider{Name: providers.Content[i].Value, Type: text(field(p, "type")), Behavior: text(field(p, "behavior")), Format: text(field(p, "format")), URL: text(field(p, "url")), Interval: v, RuleSetID: text(field(p, ReferenceKey))})
		}
	}
	if groups := field(root, "proxy-groups"); groups != nil && groups.Kind == yaml.SequenceNode {
		for _, group := range groups.Content {
			if name := text(field(group, "name")); name != "" {
				cfg.Policies = append(cfg.Policies, name)
			}
		}
	}
	return cfg, nil
}

func Apply(kind, content string, change Change) (string, error) {
	if kind == "shadowrocket" {
		return applyShadow(content, change)
	}
	if kind != "clash" {
		return "", fmt.Errorf("unsupported rule configuration kind")
	}
	doc, root, err := mapping(content)
	if err != nil {
		return "", err
	}
	for key, value := range change.Settings {
		if err := validateSetting(key, value, settings); err != nil {
			return "", err
		}
		path := strings.Split(key, ".")
		parent := root
		name := path[0]
		if len(path) == 2 {
			parent = field(root, path[0])
			name = path[1]
			if parent == nil {
				if value == nil {
					continue
				}
				parent = &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
				put(root, path[0], parent)
			}
			if parent.Kind != yaml.MappingNode {
				return "", fmt.Errorf("cannot edit aliased or non-object DNS settings")
			}
		}
		if value == nil {
			remove(parent, name)
		} else {
			if key == "mixed-port" {
				value, _ = strconv.Atoi(fmt.Sprint(value))
			}
			put(parent, name, node(value))
		}
	}
	if change.Rules != nil {
		if len(*change.Rules) > MaxEntries {
			return "", fmt.Errorf("too many rule entries")
		}
		old := field(root, "rules")
		seq := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
		// Reuse untouched nodes, including comments, when rules move.
		available := map[string][]*yaml.Node{}
		if old != nil && old.Kind == yaml.SequenceNode {
			for _, candidate := range old.Content {
				available[candidate.Value] = append(available[candidate.Value], candidate)
			}
		}
		for _, raw := range *change.Rules {
			if err := validateLine(raw); err != nil {
				return "", err
			}
			item := node(raw)
			if candidates := available[raw]; len(candidates) > 0 {
				item = candidates[0]
				available[raw] = candidates[1:]
			}
			seq.Content = append(seq.Content, item)
		}
		put(root, "rules", seq)
	}
	if change.Provider != nil || change.DeleteProvider != "" {
		providers := field(root, "rule-providers")
		if providers == nil {
			providers = &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
			put(root, "rule-providers", providers)
		}
		if providers.Kind != yaml.MappingNode {
			return "", fmt.Errorf("cannot edit aliased or non-object rule providers")
		}
		if change.DeleteProvider != "" {
			remove(providers, change.DeleteProvider)
		}
		if p := change.Provider; p != nil {
			if err := validateProvider(*p); err != nil {
				return "", err
			}
			v := field(providers, p.Name)
			if v == nil {
				v = &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
				put(providers, p.Name, v)
			}
			if v.Kind != yaml.MappingNode {
				return "", fmt.Errorf("cannot edit aliased rule provider")
			}
			for key, value := range map[string]any{"type": p.Type, "behavior": p.Behavior} {
				put(v, key, node(value))
			}
			if p.RuleSetID != "" {
				put(v, ReferenceKey, node(p.RuleSetID))
				put(v, "payload", node([]string{}))
				for _, key := range []string{"url", "path", "interval", "format"} {
					remove(v, key)
				}
			} else {
				remove(v, ReferenceKey)
				remove(v, "payload")
				put(v, "url", node(p.URL))
				put(v, "format", node(p.Format))
				put(v, "interval", node(p.Interval))
				if field(v, "path") == nil {
					put(v, "path", node("./rulesets/"+p.Name+"."+p.Format))
				}
			}
		}
	}
	encoded, err := yaml.Marshal(doc)
	if err != nil {
		return "", err
	}
	if err := checkText(string(encoded)); err != nil {
		return "", err
	}
	if _, _, err := mapping(string(encoded)); err != nil {
		return "", fmt.Errorf("form change would invalidate YAML aliases: %w", err)
	}
	return string(encoded), nil
}

func validateSetting(key string, value any, allowed map[string]string) error {
	typ, ok := allowed[key]
	if !ok {
		return fmt.Errorf("unsupported basic setting: %s", key)
	}
	if value == nil {
		return nil
	}
	valid := false
	switch typ {
	case "bool":
		_, valid = value.(bool)
	case "port":
		n, err := strconv.Atoi(fmt.Sprint(value))
		valid = err == nil && n >= 1 && n <= 65535
	case "list":
		_, valid = value.([]any)
		if _, ok := value.([]string); ok {
			valid = true
		}
		if valid {
			b, _ := json.Marshal(value)
			var entries []string
			if json.Unmarshal(b, &entries) != nil {
				valid = false
			}
			for _, s := range entries {
				if strings.ContainsAny(s, "\r\n\x00") {
					valid = false
				}
			}
		}
	case "text":
		s, ok := value.(string)
		valid = ok && !strings.ContainsAny(s, "\r\n\x00")
	case "enum":
		options := map[string]string{"mode": "|rule|global|direct|", "log-level": "|silent|error|warning|info|debug|", "dns.enhanced-mode": "|fake-ip|redir-host|"}
		s, ok := value.(string)
		valid = ok && s != "" && strings.Contains(options[key], "|"+s+"|")
	}
	if !valid {
		return fmt.Errorf("invalid basic setting: %s", key)
	}
	return nil
}

func validateLine(s string) error {
	if strings.TrimSpace(s) == "" || strings.ContainsAny(s, "\r\n\x00") {
		return fmt.Errorf("invalid rule entry")
	}
	return nil
}
func PublicURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil || u.Fragment != "" {
		return fmt.Errorf("rule set URL must be HTTP(S) without credentials or fragment")
	}
	return nil
}
func validateProvider(p Provider) error {
	if p.Name == "" || len(p.Name) > 100 || strings.ContainsAny(p.Name, "/\\\r\n,\x00") || p.Name == "." || p.Name == ".." {
		return fmt.Errorf("invalid rule provider name")
	}
	if p.Behavior != "domain" && p.Behavior != "ipcidr" && p.Behavior != "classical" {
		return fmt.Errorf("unsupported rule set behavior")
	}
	if p.RuleSetID != "" {
		if p.Type != "inline" {
			return fmt.Errorf("custom rule set must use inline provider")
		}
		return nil
	}
	if p.Type != "http" || (p.Format != "yaml" && p.Format != "text" && p.Format != "mrs") || (p.Behavior == "classical" && p.Format == "mrs") || p.Interval < 60 || p.Interval > 31536000 {
		return fmt.Errorf("invalid online rule provider")
	}
	return PublicURL(p.URL)
}

func inspectShadow(content string, cfg Config) (Config, error) {
	if err := checkText(content); err != nil {
		return cfg, err
	}
	section := ""
	sections := map[string]int{}
	for _, line := range strings.Split(strings.TrimPrefix(content, "\ufeff"), "\n") {
		s := strings.TrimSpace(line)
		if strings.HasPrefix(s, "[") && strings.HasSuffix(s, "]") {
			section = strings.ToLower(s[1 : len(s)-1])
			sections[section]++
			continue
		}
		if s == "" || strings.HasPrefix(s, "#") || strings.HasPrefix(s, ";") {
			continue
		}
		if section == "general" {
			key, value, ok := strings.Cut(s, "=")
			key = strings.TrimSpace(key)
			if !ok {
				continue
			}
			if typ, ok := shadowSettings[key]; ok {
				v := strings.TrimSpace(value)
				if typ == "bool" {
					if v == "true" || v == "false" {
						cfg.Settings[key] = v == "true"
					}
				} else {
					cfg.Settings[key] = v
				}
			}
		}
		if section == "rule" {
			cfg.Rules = append(cfg.Rules, s)
		}
		if section == "proxy group" {
			name, _, ok := strings.Cut(s, "=")
			if ok {
				cfg.Policies = append(cfg.Policies, strings.TrimSpace(name))
			}
		}
	}
	if sections["general"] != 1 || sections["rule"] != 1 {
		return cfg, fmt.Errorf("form requires exactly one [General] and [Rule] section")
	}
	return cfg, nil
}

func applyShadow(content string, change Change) (string, error) {
	if err := checkText(content); err != nil {
		return "", err
	}
	if _, err := inspectShadow(content, Config{Settings: map[string]any{}}); err != nil {
		return "", err
	}
	if change.Provider != nil || change.DeleteProvider != "" {
		return "", fmt.Errorf("Shadowrocket online sets use RULE-SET rules")
	}
	for key, value := range change.Settings {
		if err := validateSetting(key, value, shadowSettings); err != nil {
			return "", err
		}
	}
	if change.Rules != nil {
		if len(*change.Rules) > MaxEntries {
			return "", fmt.Errorf("too many rule entries")
		}
		for _, s := range *change.Rules {
			if err := validateLine(s); err != nil {
				return "", err
			}
		}
	}
	newline := "\n"
	if strings.Contains(content, "\r\n") {
		newline = "\r\n"
	}
	lines := strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n")
	out := []string{}
	section := ""
	seen := map[string]bool{}
	rulesWritten := false
	flush := func() {
		if section == "general" {
			for key, value := range change.Settings {
				if !seen[key] && value != nil {
					out = append(out, key+" = "+fmt.Sprint(value))
					seen[key] = true
				}
			}
		}
		if section == "rule" && change.Rules != nil && !rulesWritten {
			out = append(out, (*change.Rules)...)
			rulesWritten = true
		}
	}
	for _, line := range lines {
		s := strings.TrimSpace(strings.TrimPrefix(line, "\ufeff"))
		if strings.HasPrefix(s, "[") && strings.HasSuffix(s, "]") {
			flush()
			section = strings.ToLower(s[1 : len(s)-1])
			out = append(out, line)
			continue
		}
		if section == "general" {
			key, _, ok := strings.Cut(s, "=")
			key = strings.TrimSpace(key)
			if value, touched := change.Settings[key]; ok && touched {
				if !seen[key] && value != nil {
					out = append(out, key+" = "+fmt.Sprint(value))
				}
				seen[key] = true
				continue
			}
		}
		if section == "rule" && change.Rules != nil && s != "" && !strings.HasPrefix(s, "#") && !strings.HasPrefix(s, ";") {
			continue
		}
		out = append(out, line)
	}
	flush()
	result := strings.Join(out, newline)
	if err := checkText(result); err != nil {
		return "", err
	}
	return result, nil
}

// ParseEntries accepts a public YAML payload list or a plain text rule list.
// The result contains conditions only: policies belong to the template rule.
func ParseEntries(content, behavior string) ([]string, error) {
	if err := checkText(content); err != nil {
		return nil, err
	}
	var root struct {
		Payload []string `yaml:"payload"`
	}
	var entries []string
	trimmed := strings.TrimSpace(strings.TrimPrefix(content, "\ufeff"))
	if yaml.Unmarshal([]byte(trimmed), &root) == nil && root.Payload != nil {
		entries = root.Payload
	}
	if entries == nil {
		entries = strings.Split(trimmed, "\n")
	}
	result := []string{}
	seen := map[string]bool{}
	for _, raw := range entries {
		s := strings.TrimSpace(raw)
		if s == "" || strings.HasPrefix(s, "#") || strings.HasPrefix(s, ";") || strings.HasPrefix(s, "//") {
			continue
		}
		if err := ValidateEntry(s, behavior); err != nil {
			return nil, fmt.Errorf("rule set entry %d: %w", len(result)+1, err)
		}
		if !seen[s] {
			result = append(result, s)
			seen[s] = true
		}
		if len(result) > MaxEntries {
			return nil, fmt.Errorf("too many rule set entries")
		}
	}
	if len(result) == 0 {
		return nil, fmt.Errorf("rule set is empty")
	}
	return result, nil
}

func ValidateEntry(s, behavior string) error {
	if err := validateLine(s); err != nil {
		return err
	}
	switch behavior {
	case "domain":
		d := strings.TrimPrefix(s, "+.")
		d = strings.TrimPrefix(d, ".")
		if d == "" || strings.ContainsAny(d, " ,/*:[]=\t") || strings.HasPrefix(d, "-") {
			return fmt.Errorf("unsupported domain condition; use a domain or +.domain suffix")
		}
	case "ipcidr":
		if _, err := netip.ParsePrefix(s); err != nil {
			return fmt.Errorf("invalid IP/CIDR condition")
		}
	case "classical":
		parts := strings.Split(s, ",")
		if len(parts) < 2 || len(parts) > 3 || (len(parts) == 3 && parts[2] != "no-resolve") {
			return fmt.Errorf("rule set conditions must not contain a policy")
		}
		allowed := map[string]bool{"DOMAIN": true, "DOMAIN-SUFFIX": true, "DOMAIN-KEYWORD": true, "IP-CIDR": true, "IP-CIDR6": true, "GEOIP": true, "GEOSITE": true, "IP-ASN": true, "DST-PORT": true, "SRC-IP-CIDR": true, "USER-AGENT": true, "URL-REGEX": true}
		if !allowed[parts[0]] || strings.TrimSpace(parts[1]) == "" {
			return fmt.Errorf("unsupported classical condition")
		}
		if strings.Contains(parts[0], "CIDR") {
			if _, err := netip.ParsePrefix(parts[1]); err != nil {
				return fmt.Errorf("invalid IP/CIDR condition")
			}
		}
	default:
		return fmt.Errorf("unsupported rule set behavior")
	}
	return nil
}

func ExpandShadowEntry(entry, behavior, policy string, noResolve bool) (string, error) {
	if err := ValidateEntry(entry, behavior); err != nil {
		return "", err
	}
	condition := entry
	if behavior == "domain" {
		if strings.HasPrefix(entry, "+.") || strings.HasPrefix(entry, ".") {
			condition = "DOMAIN-SUFFIX," + strings.TrimPrefix(strings.TrimPrefix(entry, "+."), ".")
		} else {
			condition = "DOMAIN," + entry
		}
	}
	if behavior == "ipcidr" {
		typ := "IP-CIDR"
		if p, _ := netip.ParsePrefix(entry); p.Addr().Is6() {
			typ = "IP-CIDR6"
		}
		condition = typ + "," + entry
	}
	if strings.HasPrefix(condition, "GEOSITE,") {
		return "", fmt.Errorf("Shadowrocket requires a domain rule set instead of GEOSITE")
	}
	condition = strings.TrimSuffix(condition, ",no-resolve")
	rule := condition + "," + policy
	if (noResolve || strings.HasSuffix(entry, ",no-resolve")) && (strings.HasPrefix(condition, "IP-") || strings.HasPrefix(condition, "GEOIP,")) {
		rule += ",no-resolve"
	}
	return rule, nil
}
