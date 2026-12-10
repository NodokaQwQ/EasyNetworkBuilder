package rulescfg

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

func TestMihomoFormPreservesAdvancedSettingsCommentsAndRuleOrder(t *testing.T) {
	source := `# original configuration
mode: rule
ipv6: true
dns:
  enable: true
  nameserver: [system]
  nameserver-policy: {"+.example.test": "https://dns.example/dns-query"}
tun: {enable: true, stack: mixed}
script: {code: "untouched"}
proxy-groups:
  - {name: Streaming, type: select, include-all: true}
rules:
  # keep this comment
  - DOMAIN-SUFFIX,existing.test,DIRECT
  - AND,((NETWORK,TCP),(DST-PORT,443)),Streaming
  - MATCH,PROXY
`
	cfg, err := Inspect("clash", source)
	require.NoError(t, err)
	require.Contains(t, cfg.Policies, "Streaming")
	require.Equal(t, true, cfg.Settings["ipv6"])
	rules := []string{"GEOIP,CN,DIRECT,no-resolve", cfg.Rules[0], cfg.Rules[1], cfg.Rules[2]}
	updated, err := Apply("clash", source, Change{Settings: map[string]any{"ipv6": false, "mixed-port": float64(7891), "dns.nameserver": []any{"https://new.example/dns-query"}}, Rules: &rules})
	require.NoError(t, err)
	require.Contains(t, updated, "# keep this comment")
	require.Contains(t, updated, "# original configuration")
	var root map[string]any
	require.NoError(t, yaml.Unmarshal([]byte(updated), &root))
	require.Equal(t, false, root["ipv6"])
	require.Equal(t, 7891, root["mixed-port"])
	require.NotNil(t, root["tun"])
	require.NotNil(t, root["script"])
	dns := root["dns"].(map[string]any)
	require.NotNil(t, dns["nameserver-policy"])
	got, err := Inspect("clash", updated)
	require.NoError(t, err)
	require.Equal(t, rules, got.Rules)
	_, err = Apply("clash", source, Change{Settings: map[string]any{"custom-unsupported": true}})
	require.Error(t, err)
	_, err = Apply("clash", source, Change{Settings: map[string]any{"mixed-port": 70000}})
	require.Error(t, err)
	_, err = Apply("clash", "dns: &dns {enable: true}\ncopy: *dns\n", Change{Settings: map[string]any{"dns.enable": false}})
	require.NoError(t, err)
	_, err = Apply("clash", "base: &dns {enable: true}\ndns: *dns\n", Change{Settings: map[string]any{"dns.enable": false}})
	require.Error(t, err)
	anchored, err := Apply("clash", "ipv6: &enabled true\ncustom: *enabled\n", Change{Settings: map[string]any{"ipv6": false}})
	require.NoError(t, err)
	var shared map[string]any
	require.NoError(t, yaml.Unmarshal([]byte(anchored), &shared))
	require.Equal(t, false, shared["custom"])
	_, err = Apply("clash", "ipv6: &enabled true\ncustom: *enabled\n", Change{Settings: map[string]any{"ipv6": nil}})
	require.Error(t, err)
}

func TestRuleProvidersRetainUntouchedOptionsAndExpandLibrary(t *testing.T) {
	source := `rules: [MATCH,PROXY]
rule-providers:
  online:
    type: http
    behavior: domain
    url: https://old.example/list
    path: ./custom/path.yaml
    proxy: DIRECT
    headers: {X-Source: demo}
  custom: {type: inline, behavior: domain, x-enb-rule-set: set-1, payload: []}
`
	p := Provider{Name: "online", Type: "http", Behavior: "domain", Format: "yaml", URL: "https://new.example/list", Interval: 86400}
	updated, err := Apply("clash", source, Change{Provider: &p})
	require.NoError(t, err)
	require.Contains(t, updated, "X-Source")
	require.Contains(t, updated, "./custom/path.yaml")
	require.Contains(t, updated, "proxy: DIRECT")
	expanded, err := Expand("clash", updated, func(id string) (RuleSet, error) {
		require.Equal(t, "set-1", id)
		return RuleSet{Behavior: "domain", Entries: []string{"+.example.test"}}, nil
	})
	require.NoError(t, err)
	require.NotContains(t, expanded, ReferenceKey)
	require.Contains(t, expanded, "+.example.test")
	p.Name = "../../escape"
	_, err = Apply("clash", source, Change{Provider: &p})
	require.Error(t, err)
	_, err = Expand("clash", source, func(string) (RuleSet, error) { return RuleSet{}, fmt.Errorf("missing set") })
	require.Error(t, err)
}

func TestShadowFormPreservesOtherSectionsAndSupportsFalseAndClear(t *testing.T) {
	source := "\ufeff[General]\r\n# custom DNS\r\ndns-server = system\r\nipv6 = true\r\nunsupported = keep\r\n[Rule]\r\n# before rules\r\nFINAL,PROXY\r\n[Script]\r\nscript = untouched\r\n[MITM]\r\nhostname = example.test\r\n"
	rules := []string{"DOMAIN-KEYWORD,video,DIRECT", "GEOIP,CN,DIRECT,no-resolve", "FINAL,PROXY"}
	updated, err := Apply("shadowrocket", source, Change{Settings: map[string]any{"ipv6": false, "dns-server": nil}, Rules: &rules})
	require.NoError(t, err)
	require.Contains(t, updated, "ipv6 = false\r\n")
	require.NotContains(t, updated, "dns-server =")
	require.Contains(t, updated, "unsupported = keep\r\n")
	require.Contains(t, updated, "[MITM]\r\nhostname = example.test")
	require.Contains(t, updated, "[Script]\r\nscript = untouched")
	require.True(t, strings.HasPrefix(updated, "\ufeff"))
	cfg, err := Inspect("shadowrocket", updated)
	require.NoError(t, err)
	require.Equal(t, rules, cfg.Rules)
	_, err = Apply("shadowrocket", "[General]\n[Rule]\n[Rule]\n", Change{Rules: &rules})
	require.Error(t, err)
	_, err = Apply("shadowrocket", source, Change{Settings: map[string]any{"dns-server": "system\n[MITM]"}})
	require.Error(t, err)
}

func TestRuleSetImportsAreDeduplicatedAndConditionsHaveNoPolicy(t *testing.T) {
	for _, tc := range []struct {
		content, behavior string
		want              []string
	}{
		{"payload:\n  - '+.example.test'\n  - 'api.example.test'\n  - '+.example.test'\n", "domain", []string{"+.example.test", "api.example.test"}},
		{"# public conditions\nIP-CIDR,192.0.2.0/24,no-resolve\nDOMAIN-SUFFIX,example.test\n", "classical", []string{"IP-CIDR,192.0.2.0/24,no-resolve", "DOMAIN-SUFFIX,example.test"}},
		{"192.0.2.0/24\n2001:db8::/32\n", "ipcidr", []string{"192.0.2.0/24", "2001:db8::/32"}},
	} {
		got, err := ParseEntries(tc.content, tc.behavior)
		require.NoError(t, err)
		require.Equal(t, tc.want, got)
	}
	for _, tc := range []struct{ content, behavior string }{{"<html>error</html>", "domain"}, {"DOMAIN,example.test,DIRECT", "classical"}, {"IP-CIDR,garbage", "classical"}, {"*.example.test", "domain"}, {"192.0.2.1/99", "ipcidr"}, {"MATCH,PROXY", "classical"}, {strings.Repeat("x", MaxBytes+1), "domain"}} {
		_, err := ParseEntries(tc.content, tc.behavior)
		require.Error(t, err)
	}
}

func TestShadowLibraryExpansionUsesExactConditionsAndFailsUnsupportedMappings(t *testing.T) {
	source := "[General]\n[Rule]\nRULE-SET,enb:sites,DIRECT\nRULE-SET,enb:networks,PROXY,no-resolve\nFINAL,PROXY\n[Host]\nexample.test = 127.0.0.1\n"
	lookup := func(id string) (RuleSet, error) {
		if id == "sites" {
			return RuleSet{Behavior: "domain", Entries: []string{"api.example.test", "+.example.test"}}, nil
		}
		return RuleSet{Behavior: "ipcidr", Entries: []string{"2001:db8::/32", "192.0.2.0/24"}}, nil
	}
	out, err := Expand("shadowrocket", source, lookup)
	require.NoError(t, err)
	require.Contains(t, out, "DOMAIN,api.example.test,DIRECT")
	require.Contains(t, out, "DOMAIN-SUFFIX,example.test,DIRECT")
	require.Contains(t, out, "IP-CIDR6,2001:db8::/32,PROXY,no-resolve")
	require.Contains(t, out, "[Host]\nexample.test = 127.0.0.1")
	require.NotContains(t, out, "enb:")
	_, err = ExpandShadowEntry("GEOSITE,cn", "classical", "DIRECT", false)
	require.Error(t, err)
	_, err = Expand("clash", "rule-providers:\n  a: {x-enb-rule-set: ua}\n", func(string) (RuleSet, error) {
		return RuleSet{Behavior: "classical", Entries: []string{"USER-AGENT,Apple*"}}, nil
	})
	require.Error(t, err)
}
