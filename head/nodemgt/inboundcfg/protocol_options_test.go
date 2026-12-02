package inboundcfg

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestProtocolOptionDefaultsAndExplicitZero(t *testing.T) {
	if len((ProtocolOptions{}).Map()) != 0 {
		t.Fatal("defaults must be absent")
	}
	o := Parse(`{"transport":"ws","ws_max_early_data":0,"ws_heartbeat_period":0,"ws_headers":{"X-Test":"a"},"ws_host":"cdn.example","ws_path":"/edge?foo=bar&ed=2048","security":"tls","tls_min_version":"1.2","tls_max_version":"1.3","tls_session_resumption":false,"tls_reject_unknown_sni":false}`)
	if err := o.Validate("vless", "ws", "xray", false); err != nil {
		t.Fatal(err)
	}
	var stream map[string]any
	if err := json.Unmarshal([]byte(StreamJSON(o, "vless")), &stream); err != nil {
		t.Fatal(err)
	}
	ws := stream["wsSettings"].(map[string]any)
	if ws["path"] != "/edge?ed=0&foo=bar" || ws["heartbeatPeriod"] != float64(0) {
		t.Fatalf("ws: %+v", ws)
	}
	headers := ws["headers"].(map[string]any)
	if headers["Host"] != "cdn.example" || headers["X-Test"] != "a" {
		t.Fatal(headers)
	}
	tls := stream["tlsSettings"].(map[string]any)
	if tls["enableSessionResumption"] != false || tls["minVersion"] != "1.2" {
		t.Fatal(tls)
	}
	if Parse(o.Marshal()).WSMaxEarlyData == nil {
		t.Fatal("zero disappeared on storage round trip")
	}
}

func TestProtocolOptionsValidation(t *testing.T) {
	for _, tc := range []struct {
		raw, proto, transport, core string
		outbound                    bool
		valid                       bool
	}{
		{`{"padding_scheme":"stop=8\n0=30-30\n1=100-400,c,500-1000"}`, "anytls", "tcp", "sing-box", false, true},
		{`{"padding_scheme":"0=30-30"}`, "anytls", "tcp", "sing-box", false, false},
		{`{"padding_scheme":"stop=8\n0=oops"}`, "anytls", "tcp", "sing-box", false, false},
		{`{"idle_session_timeout":"2m","min_idle_session":0}`, "anytls", "tcp", "sing-box", true, true},
		{`{"idle_session_timeout":"no"}`, "anytls", "tcp", "sing-box", true, false},
		{`{"min_idle_session":-1}`, "anytls", "tcp", "sing-box", true, false},
		{`{"congestion_control":"bbr","heartbeat":"10s","auth_timeout":"3s"}`, "tuic", "quic", "sing-box", false, true},
		{`{"congestion_control":"unknown"}`, "tuic", "quic", "sing-box", false, false},
		{`{"udp_relay_mode":"quic","udp_over_stream":true}`, "tuic", "quic", "sing-box", true, false},
		{`{"udp_relay_mode":"native","udp_over_stream":false}`, "tuic", "quic", "sing-box", true, true},
		{`{"ws_headers":{"Host":"bad"}}`, "vless", "ws", "xray", false, false},
		{`{"ws_headers":{"X-Test":"a\r\nb"}}`, "vless", "ws", "xray", false, false},
		{`{"ws_headers":{"X-Test":"a","x-test":"b"}}`, "vless", "ws", "xray", false, false},
		{`{"ws_heartbeat_period":10}`, "vless", "ws", "sing-box", false, false},
		{`{"ws_early_data_header_name":"X-Early"}`, "vless", "ws", "xray", false, false},
		{`{"ws_early_data_header_name":"X-Early","ws_max_early_data":2048}`, "vless", "ws", "sing-box", false, true},
		{`{"heartbeat":"10s"}`, "vless", "tcp", "xray", false, false},
	} {
		t.Run(tc.raw, func(t *testing.T) {
			s := Parse(tc.raw)
			err := s.Validate(tc.proto, tc.transport, tc.core, tc.outbound)
			if (err == nil) != tc.valid {
				t.Fatalf("valid=%v, error=%v", tc.valid, err)
			}
		})
	}
}

func TestSecurityOptionsValidation(t *testing.T) {
	for _, tc := range []struct {
		raw, security, core, proto, fp string
		outbound, valid                bool
	}{
		{`{"tls_min_version":"1.2","tls_max_version":"1.3","tls_reject_unknown_sni":true}`, "tls", "xray", "vless", "", false, true},
		{`{"tls_min_version":"1.3","tls_max_version":"1.2"}`, "tls", "xray", "vless", "", false, false},
		{`{"tls_session_resumption":false}`, "tls", "sing-box", "vless", "", true, false},
		{`{"tls_min_version":"1.2"}`, "tls", "sing-box", "vless", "edge", true, false},
		{`{"tls_min_version":"1.2"}`, "tls", "sing-box", "vless", "", true, true},
		{`{"tls_max_version":"1.2"}`, "tls", "sing-box", "tuic", "", false, false},
		{`{"reality_max_time_diff":30000}`, "reality", "sing-box", "vless", "", false, true},
		{`{"reality_max_time_diff":-1}`, "reality", "xray", "vless", "", false, false},
		{`{"reality_limit_fallback_upload":{"afterBytes":0,"bytesPerSec":1024,"burstBytesPerSec":2048}}`, "reality", "xray", "vless", "", false, true},
		{`{"reality_limit_fallback_upload":{"bytesPerSec":1024}}`, "reality", "sing-box", "vless", "", false, false},
	} {
		t.Run(tc.raw, func(t *testing.T) {
			s := Parse(tc.raw)
			err := s.ValidateSecurity(tc.security, tc.core, tc.proto, tc.fp, tc.outbound)
			if (err == nil) != tc.valid {
				t.Fatalf("valid=%v error=%v", tc.valid, err)
			}
		})
	}
	o := Parse(`{"security":"reality","reality_max_time_diff":0,"reality_limit_fallback_download":{"afterBytes":0,"bytesPerSec":2048},"padding_scheme":"stop=8","auth_timeout":"3s"}`)
	raw := StreamJSON(o, "vless")
	if !strings.Contains(raw, `"maxTimeDiff":0`) || !strings.Contains(raw, `"bytesPerSec":2048`) {
		t.Fatal(raw)
	}
	if len(o.ClientOptions().Map()) != 0 {
		t.Fatalf("server options leaked: %+v", o.ClientOptions().Map())
	}
}
