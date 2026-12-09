package sub

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/nodemgt/inboundcfg"
	"gopkg.in/yaml.v3"
)

func TestAdvancedClientShareRoundTrip(t *testing.T) {
	for _, tc := range []struct{ proto, transport, raw string }{
		{"vless", "ws", `{"ws_headers":{"X-Test":"a&b"},"ws_max_early_data":0,"ws_heartbeat_period":0,"tls_min_version":"1.2","tls_session_resumption":false}`},
		{"vmess", "ws", `{"ws_headers":{"X-Test":"a"},"ws_max_early_data":2048}`},
		{"anytls", "tcp", `{"idle_session_timeout":"2m","idle_session_check_interval":"30s","min_idle_session":0}`},
		{"tuic", "quic", `{"congestion_control":"bbr","heartbeat":"10s","udp_relay_mode":"native","udp_over_stream":false}`},
	} {
		t.Run(tc.proto, func(t *testing.T) {
			n := Node{Protocol: tc.proto, Type: tc.transport, Name: "test", Host: "edge.example", Port: 443, UUID: "test-id", Password: "test-pass", Security: "tls", Path: "/edge?foo=bar", ProtocolOptions: inboundcfg.Parse(tc.raw).ProtocolOptions}
			links := DecodeShareLinks(RenderV2RayBase64([]Node{n}, nil))
			got, ok := NodeFromShareLink(links[0])
			if !ok || !reflect.DeepEqual(got.ProtocolOptions.Map(), n.ProtocolOptions.Map()) {
				t.Fatalf("roundtrip: %+v -> %+v (%s)", n, got, links[0])
			}
			body, err := RenderSingBox([]Node{n}, nil)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(body, "padding_scheme") || strings.Contains(body, "auth_timeout") {
				t.Fatal(body)
			}
			var root struct {
				Outbounds []map[string]any `json:"outbounds"`
			}
			if err := json.Unmarshal([]byte(body), &root); err != nil {
				t.Fatal(err)
			}
			if tc.proto == "anytls" && root.Outbounds[0]["min_idle_session"] != float64(0) {
				t.Fatal(body)
			}
			if tc.proto == "tuic" && root.Outbounds[0]["udp_over_stream"] != false {
				t.Fatal(body)
			}
			clash := RenderClash([]Node{n}, nil)
			var out map[string]any
			if err := yaml.Unmarshal([]byte(clash), &out); err != nil {
				t.Fatal(err, clash)
			}
			if tc.proto == "anytls" && !strings.Contains(clash, "idle-session-timeout: 120") {
				t.Fatal(clash)
			}
			if tc.transport == "ws" && !strings.Contains(clash, "X-Test") {
				t.Fatal(clash)
			}
		})
	}
}

func TestClashMixedAdvancedAndDefaultNodes(t *testing.T) {
	nodes := []Node{
		{Name: "default", Protocol: "trojan", Host: "edge.example", Port: 443, Password: "test"},
		{Name: "advanced", Protocol: "anytls", Host: "edge.example", Port: 443, Password: "test", ProtocolOptions: inboundcfg.Parse(`{"min_idle_session":0}`).ProtocolOptions},
	}
	var root struct {
		Proxies []map[string]any `yaml:"proxies"`
	}
	body := RenderClash(nodes, nil)
	if err := yaml.Unmarshal([]byte(body), &root); err != nil || len(root.Proxies) != 2 {
		t.Fatalf("%v: %s", err, body)
	}
}
