package sub

import (
	"fmt"
	"sort"
	"strings"
)

// LegacyWarnings gives administrator previews the same loss diagnostics as
// templated delivery, without changing the legacy body format.
func LegacyWarnings(format string, nodes []Node, extra []string) []string {
	client := "v2ray"
	switch strings.ToLower(strings.TrimSpace(format)) {
	case "clash":
		client = "mihomo"
	case "sing-box", "singbox":
		client = "sing-box"
	}
	all := append([]Node(nil), nodes...)
	var warnings []string
	for _, raw := range extra {
		if n, ok := NodeFromShareLink(raw); ok {
			all = append(all, n)
		} else if client != "v2ray" {
			warnings = append(warnings, "An external node could not be converted to "+client)
		}
	}
	for _, n := range all {
		if n.Type == "xhttp" && (client == "sing-box" || (client == "mihomo" && n.Protocol != "vless")) {
			warnings = append(warnings, fmt.Sprintf("%s: unsupported by %s (%s/xhttp)", n.Name, client, n.Protocol))
			continue
		}
		fields := n.UnsupportedClientOptions(client)
		if n.Type == "xhttp" && client == "mihomo" {
			_, missing := n.MihomoXHTTPOptions()
			for _, field := range missing {
				fields = append(fields, "xhttp_extra."+field)
			}
		}
		if len(fields) > 0 {
			sort.Strings(fields)
			warnings = append(warnings, fmt.Sprintf("%s: %s cannot apply configured options: %s", n.Name, client, strings.Join(fields, ", ")))
		}
	}
	return warnings
}
