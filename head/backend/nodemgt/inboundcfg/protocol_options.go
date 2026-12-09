package inboundcfg

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// ProtocolOptions keeps optional overrides absent rather than inventing defaults.
type ProtocolOptions struct {
	SecurityOptions
	PaddingScheme            string            `json:"padding_scheme,omitempty"`
	IdleSessionCheckInterval string            `json:"idle_session_check_interval,omitempty"`
	IdleSessionTimeout       string            `json:"idle_session_timeout,omitempty"`
	MinIdleSession           *int              `json:"min_idle_session,omitempty"`
	CongestionControl        string            `json:"congestion_control,omitempty"`
	Heartbeat                string            `json:"heartbeat,omitempty"`
	AuthTimeout              string            `json:"auth_timeout,omitempty"`
	UDPRelayMode             string            `json:"udp_relay_mode,omitempty"`
	UDPOverStream            *bool             `json:"udp_over_stream,omitempty"`
	WSHeaders                map[string]string `json:"ws_headers,omitempty"`
	WSMaxEarlyData           *int              `json:"ws_max_early_data,omitempty"`
	WSEarlyDataHeaderName    string            `json:"ws_early_data_header_name,omitempty"`
	WSHeartbeatPeriod        *int              `json:"ws_heartbeat_period,omitempty"`
}

func (o ProtocolOptions) Map() map[string]any {
	raw, _ := json.Marshal(o)
	var m map[string]any
	_ = json.Unmarshal(raw, &m)
	return m
}

func (o ProtocolOptions) ClientOptions() ProtocolOptions {
	o.PaddingScheme = ""
	o.AuthTimeout = ""
	o.TLSRejectUnknownSNI = nil
	o.RealityMaxTimeDiff = nil
	o.RealityLimitFallbackUpload = nil
	o.RealityLimitFallbackDownload = nil
	return o
}

func (o ProtocolOptions) Validate(protocol, transport, core string, outbound bool) error {
	bad := func(k string) error { return fmt.Errorf("invalid %s", k) }
	for k, v := range map[string]*int{"min_idle_session": o.MinIdleSession, "ws_max_early_data": o.WSMaxEarlyData, "ws_heartbeat_period": o.WSHeartbeatPeriod} {
		if v != nil && (*v < 0 || int64(*v) > 2147483647) {
			return bad(k)
		}
	}
	for k, v := range map[string]string{"idle_session_check_interval": o.IdleSessionCheckInterval, "idle_session_timeout": o.IdleSessionTimeout, "heartbeat": o.Heartbeat, "auth_timeout": o.AuthTimeout} {
		if v != "" {
			d, err := time.ParseDuration(v)
			if err != nil || d <= 0 {
				return bad(k)
			}
		}
	}
	if o.CongestionControl != "" && o.CongestionControl != "cubic" && o.CongestionControl != "new_reno" && o.CongestionControl != "bbr" {
		return bad("congestion_control")
	}
	if o.UDPRelayMode != "" && o.UDPRelayMode != "native" && o.UDPRelayMode != "quic" {
		return bad("udp_relay_mode")
	}
	if o.UDPOverStream != nil && *o.UDPOverStream && o.UDPRelayMode == "quic" {
		return fmt.Errorf("udp_over_stream requires native UDP relay mode")
	}
	if protocol != "anytls" && (o.PaddingScheme != "" || o.IdleSessionCheckInterval != "" || o.IdleSessionTimeout != "" || o.MinIdleSession != nil) {
		return bad("AnyTLS options for this protocol")
	}
	if protocol != "tuic" && (o.CongestionControl != "" || o.Heartbeat != "" || o.AuthTimeout != "" || o.UDPRelayMode != "" || o.UDPOverStream != nil) {
		return bad("TUIC options for this protocol")
	}
	if (outbound && o.PaddingScheme != "") || (!outbound && (o.IdleSessionCheckInterval != "" || o.IdleSessionTimeout != "" || o.MinIdleSession != nil || o.UDPRelayMode != "" || o.UDPOverStream != nil)) || (outbound && o.AuthTimeout != "") {
		return bad("inbound/outbound option direction")
	}
	if transport != "ws" && (len(o.WSHeaders) > 0 || o.WSMaxEarlyData != nil || o.WSEarlyDataHeaderName != "" || o.WSHeartbeatPeriod != nil) {
		return bad("WebSocket options for this transport")
	}
	seenHeaders := map[string]bool{}
	for k, v := range o.WSHeaders {
		if !validHeaderName(k) || strings.EqualFold(k, "Host") || seenHeaders[strings.ToLower(k)] || strings.ContainsAny(v, "\r\n\x00") {
			return bad("ws_headers")
		}
		seenHeaders[strings.ToLower(k)] = true
	}
	if o.WSEarlyDataHeaderName != "" && !validHeaderName(o.WSEarlyDataHeaderName) {
		return bad("ws_early_data_header_name")
	}
	if h := strings.ToLower(o.WSEarlyDataHeaderName); h == "host" || h == "connection" || h == "upgrade" || h == "sec-websocket-key" || h == "sec-websocket-version" || h == "sec-websocket-extensions" {
		return bad("ws_early_data_header_name")
	}
	if core == "sing-box" && o.WSHeartbeatPeriod != nil {
		return fmt.Errorf("WebSocket heartbeat requires Xray")
	}
	if core == "xray" && o.WSEarlyDataHeaderName != "" && !strings.EqualFold(o.WSEarlyDataHeaderName, "Sec-WebSocket-Protocol") {
		return fmt.Errorf("Xray Early Data requires Sec-WebSocket-Protocol")
	}
	if strings.TrimSpace(o.PaddingScheme) != "" {
		seen := map[string]bool{}
		for _, line := range strings.Split(strings.ReplaceAll(o.PaddingScheme, "\r\n", "\n"), "\n") {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			k, v, ok := strings.Cut(line, "=")
			if !ok || seen[k] {
				return bad("padding_scheme")
			}
			seen[k] = true
			if k == "stop" {
				n, e := strconv.Atoi(v)
				if e != nil || n < 0 || n > 65535 {
					return bad("padding_scheme.stop")
				}
				continue
			}
			n, e := strconv.Atoi(k)
			if e != nil || n < 0 || n > 65535 {
				return bad("padding_scheme record")
			}
			for _, part := range strings.Split(v, ",") {
				if part == "c" {
					continue
				}
				a, b, ok := strings.Cut(part, "-")
				x, e1 := strconv.Atoi(a)
				y, e2 := strconv.Atoi(b)
				if !ok || e1 != nil || e2 != nil || x <= 0 || y <= 0 || x > 65535 || y > 65535 {
					return bad("padding_scheme range")
				}
			}
		}
		if !seen["stop"] {
			return bad("padding_scheme.stop")
		}
	}
	return nil
}

func validHeaderName(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.ContainsRune("!#$%&'*+-.^_`|~", c)) {
			return false
		}
	}
	return http.CanonicalHeaderKey(s) != ""
}

// WSPathWithEarlyData replaces only ed, retaining all unrelated path/query data.
func WSPathWithEarlyData(path string, size *int) string {
	if path == "" {
		path = "/"
	}
	if size == nil {
		return path
	}
	u, err := url.Parse(path)
	if err != nil {
		return path
	}
	q := u.Query()
	q.Set("ed", strconv.Itoa(*size))
	u.RawQuery = q.Encode()
	return u.String()
}
