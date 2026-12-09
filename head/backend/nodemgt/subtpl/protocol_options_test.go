package subtpl

import (
	"strings"
	"testing"

	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/nodemgt/inboundcfg"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/nodemgt/sub"
)

func TestAdvancedOptionsReachTemplateOutput(t *testing.T) {
	nodes := []sub.Node{
		{Name: "any", Protocol: "anytls", Host: "edge.example", Port: 443, Password: "test", Security: "tls", ProtocolOptions: inboundcfg.Parse(`{"min_idle_session":0,"idle_session_timeout":"2m"}`).ProtocolOptions},
		{Name: "tuic", Protocol: "tuic", Host: "edge.example", Port: 443, UUID: "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa", Password: "test", Security: "tls", ProtocolOptions: inboundcfg.Parse(`{"congestion_control":"bbr","heartbeat":"10s","udp_over_stream":false}`).ProtocolOptions},
		{Name: "ws", Protocol: "vless", Type: "ws", Host: "edge.example", Port: 443, UUID: "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa", Path: "/edge", ProtocolOptions: inboundcfg.Parse(`{"ws_headers":{"X-Test":"test"},"ws_max_early_data":2048}`).ProtocolOptions},
	}
	for _, tc := range []struct {
		client, kind string
		keys         []string
	}{
		{"mihomo", "clash", []string{"min-idle-session: 0", "idle-session-timeout: 120", "congestion-controller: bbr", "heartbeat-interval: 10000", "max-early-data: 2048", "X-Test"}},
		{"sing-box", "sing-box", []string{`"min_idle_session": 0`, `"idle_session_timeout": "2m"`, `"congestion_control": "bbr"`, `"heartbeat": "10s"`, `"max_early_data": 2048`, "X-Test"}},
	} {
		t.Run(tc.client, func(t *testing.T) {
			doc, err := Render(tc.client, DefaultTemplate(tc.kind), nodes, nil)
			if err != nil {
				t.Fatal(err)
			}
			for _, key := range tc.keys {
				if !strings.Contains(doc.Body, key) {
					t.Fatalf("missing %s in %s", key, doc.Body)
				}
			}
		})
	}
}
