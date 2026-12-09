package sub

import (
	"encoding/json"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/nodemgt/inboundcfg"
)

// ENB's extension is for lossless round trips, not a promise that third-party
// URI importers understand every advanced field. Native client configs do.
func parseProtocolOptions(raw string, target *inboundcfg.ProtocolOptions) bool {
	if raw == "" {
		return true
	}
	if err := json.Unmarshal([]byte(raw), target); err != nil {
		return false
	}
	*target = target.ClientOptions()
	return true
}

func shareWSOptions(n Node) (string, *int, string) {
	path := n.Path
	if path == "" {
		path = "/"
	}
	size := n.WSMaxEarlyData
	if u, e := url.Parse(path); e == nil {
		q := u.Query()
		if ed := q.Get("ed"); ed != "" {
			if size == nil {
				if v, e := strconv.Atoi(ed); e == nil && v >= 0 {
					size = &v
				}
			}
			q.Del("ed")
			u.RawQuery = q.Encode()
			path = u.String()
		}
	}
	header := n.WSEarlyDataHeaderName
	if size != nil && header == "" {
		header = "Sec-WebSocket-Protocol"
	}
	return path, size, header
}

func (n Node) ApplySingBoxClientOptions(item map[string]any) {
	options := n.ProtocolOptions.ClientOptions().Map()
	if n.Protocol == "anytls" {
		for _, k := range []string{"idle_session_check_interval", "idle_session_timeout", "min_idle_session"} {
			if v, ok := options[k]; ok {
				item[k] = v
			}
		}
	}
	if n.Protocol == "tuic" {
		for _, k := range []string{"congestion_control", "heartbeat", "udp_relay_mode", "udp_over_stream"} {
			if v, ok := options[k]; ok {
				item[k] = v
			}
		}
	}
	if tls, ok := item["tls"].(map[string]any); ok {
		if (n.Fingerprint == "" && n.Security != "reality") || n.TLSMinVersion != "" || n.TLSMaxVersion != "" || n.TLSSessionResumption != nil {
			delete(tls, "utls")
		}
		if n.TLSMinVersion != "" {
			tls["min_version"] = n.TLSMinVersion
		}
		if n.TLSMaxVersion != "" {
			tls["max_version"] = n.TLSMaxVersion
		}
	}
	if n.Type == "ws" {
		ws, ok := item["transport"].(map[string]any)
		if !ok {
			ws = map[string]any{"type": "ws"}
			item["transport"] = ws
		}
		path, size, header := shareWSOptions(n)
		ws["path"] = path
		headers := copyHeaders(ws["headers"])
		for k, v := range n.WSHeaders {
			headers[k] = v
		}
		if n.HostHeader != "" {
			headers["Host"] = n.HostHeader
		}
		if len(headers) > 0 {
			ws["headers"] = headers
		}
		if size != nil {
			ws["max_early_data"] = *size
		}
		if header != "" {
			ws["early_data_header_name"] = header
		}
	}
}

func durationSeconds(v string) any {
	d, err := time.ParseDuration(v)
	if err != nil {
		return v
	}
	// Mihomo's schema accepts whole seconds only. Round up, never silently
	// truncate a positive duration to zero (which would select its default).
	return int64(d/time.Second) + boolInt(d%time.Second != 0)
}

func boolInt(value bool) int64 {
	if value {
		return 1
	}
	return 0
}

// ApplyClashClientOptions maps only fields with a native Mihomo equivalent.
func (n Node) ApplyClashClientOptions(item map[string]any) {
	if n.Fingerprint == "" {
		delete(item, "client-fingerprint")
	}
	if n.Type == "xhttp" {
		opts, _ := n.MihomoXHTTPOptions()
		item["network"], item["xhttp-opts"] = "xhttp", opts
		delete(item, "ws-opts")
	}
	if n.Protocol == "anytls" {
		if n.IdleSessionCheckInterval != "" {
			item["idle-session-check-interval"] = durationSeconds(n.IdleSessionCheckInterval)
		}
		if n.IdleSessionTimeout != "" {
			item["idle-session-timeout"] = durationSeconds(n.IdleSessionTimeout)
		}
		if n.MinIdleSession != nil {
			item["min-idle-session"] = *n.MinIdleSession
		}
	}
	if n.Protocol == "tuic" {
		if n.CongestionControl != "" {
			item["congestion-controller"] = n.CongestionControl
		}
		if n.Heartbeat != "" {
			d, e := time.ParseDuration(n.Heartbeat)
			if e == nil {
				item["heartbeat-interval"] = d.Milliseconds() + boolInt(d%time.Millisecond != 0)
			}
		}
		if n.UDPRelayMode != "" {
			item["udp-relay-mode"] = n.UDPRelayMode
		}
		if n.UDPOverStream != nil {
			item["udp-over-stream"] = *n.UDPOverStream
		}
	}
	if n.Type == "ws" {
		ws, ok := item["ws-opts"].(map[string]any)
		if !ok {
			ws = map[string]any{}
			item["ws-opts"] = ws
		}
		path, size, header := shareWSOptions(n)
		ws["path"] = path
		headers := copyHeaders(ws["headers"])
		for k, v := range n.WSHeaders {
			headers[k] = v
		}
		if n.HostHeader != "" {
			headers["Host"] = n.HostHeader
		}
		if len(headers) > 0 {
			ws["headers"] = headers
		}
		if size != nil {
			ws["max-early-data"] = *size
		}
		if header != "" {
			ws["early-data-header-name"] = header
		}
	}
}

func copyHeaders(raw any) map[string]any {
	headers := map[string]any{}
	if existing, ok := raw.(map[string]any); ok {
		for key, value := range existing {
			headers[key] = value
		}
	}
	return headers
}

func (n Node) HasClientOnlyUnsupportedOptions(client string) bool {
	return len(n.UnsupportedClientOptions(client)) > 0
}

// UnsupportedClientOptions reports field names only, never option values or credentials.
func (n Node) UnsupportedClientOptions(client string) []string {
	var fields []string
	if client == "v2ray" {
		// Native Xray TLS/WS overrides have no universal URI representation.
		if len(n.WSHeaders) > 0 || n.WSHeartbeatPeriod != nil || n.TLSMinVersion != "" || n.TLSMaxVersion != "" || n.TLSSessionResumption != nil {
			fields = append(fields, "enb_options (requires an ENB-aware URI importer)")
		}
		return fields
	}
	if n.Type == "grpc" && n.Mode == "multi" && client != "loon" && client != "surge" && client != "surge-mac" {
		fields = append(fields, "grpc_multi")
	}
	if (client == "surge" || client == "surge-mac") && n.Fingerprint != "" {
		switch n.Fingerprint {
		case "auto", "none", "apple-26", "chromium-155":
		default:
			fields = append(fields, "fingerprint (native Surge profile differs)")
		}
	}
	if client == "mihomo" || client == "clash" || client == "stash" {
		for key, value := range map[string]string{"idle_session_check_interval": n.IdleSessionCheckInterval, "idle_session_timeout": n.IdleSessionTimeout} {
			if d, err := time.ParseDuration(value); err == nil && d%time.Second != 0 {
				fields = append(fields, key+" (rounded up to whole seconds)")
			}
		}
		if d, err := time.ParseDuration(n.Heartbeat); err == nil && d%time.Millisecond != 0 {
			fields = append(fields, "heartbeat (rounded up to whole milliseconds)")
		}
	}
	if n.WSHeartbeatPeriod != nil {
		fields = append(fields, "ws_heartbeat_period")
	}
	if n.TLSSessionResumption != nil {
		fields = append(fields, "tls_session_resumption")
	}
	if client != "sing-box" {
		if n.TLSMinVersion != "" {
			fields = append(fields, "tls_min_version")
		}
		if n.TLSMaxVersion != "" {
			fields = append(fields, "tls_max_version")
		}
	}
	if client == "loon" || client == "surge" || client == "surge-mac" {
		if client == "loon" && len(n.WSHeaders) > 0 {
			fields = append(fields, "ws_headers")
		}
		if n.Type == "ws" {
			_, size, header := shareWSOptions(n)
			if size != nil {
				fields = append(fields, "ws_max_early_data")
			}
			if header != "" {
				fields = append(fields, "ws_early_data_header_name")
			}
		}
		for key := range n.ProtocolOptions.ClientOptions().Map() {
			if strings.HasPrefix(key, "idle_session_") || key == "min_idle_session" || key == "heartbeat" || key == "congestion_control" || strings.HasPrefix(key, "udp_") {
				fields = append(fields, key)
			}
		}
	}
	return fields
}

func optionsQuery(q url.Values, n Node) {
	if n.Type == "ws" {
		q.Set("path", inboundcfg.WSPathWithEarlyData(n.Path, n.WSMaxEarlyData))
	}
	if m := n.ProtocolOptions.ClientOptions().Map(); len(m) > 0 {
		raw, _ := json.Marshal(m)
		q.Set("enb_options", string(raw))
	}
	if n.Type == "ws" {
		if n.WSMaxEarlyData != nil {
			q.Set("ed", strconv.Itoa(*n.WSMaxEarlyData))
		}
		if n.WSEarlyDataHeaderName != "" {
			q.Set("eh", n.WSEarlyDataHeaderName)
		}
	}
	if n.Protocol == "tuic" {
		if n.CongestionControl != "" {
			q.Set("congestion_control", n.CongestionControl)
		}
		if n.Heartbeat != "" {
			q.Set("heartbeat", n.Heartbeat)
		}
		if n.UDPRelayMode != "" {
			q.Set("udp_relay_mode", n.UDPRelayMode)
		}
		if n.UDPOverStream != nil {
			q.Set("udp_over_stream", strconv.FormatBool(*n.UDPOverStream))
		}
	}
	if n.Protocol == "anytls" {
		if n.IdleSessionCheckInterval != "" {
			q.Set("idle_session_check_interval", n.IdleSessionCheckInterval)
		}
		if n.IdleSessionTimeout != "" {
			q.Set("idle_session_timeout", n.IdleSessionTimeout)
		}
		if n.MinIdleSession != nil {
			q.Set("min_idle_session", strconv.Itoa(*n.MinIdleSession))
		}
	}
}

func readOptionsQuery(q url.Values, n *Node) bool {
	if !parseProtocolOptions(q.Get("enb_options"), &n.ProtocolOptions) {
		return false
	}
	if n.Type == "ws" {
		if v := q.Get("ed"); v != "" {
			x, e := strconv.Atoi(v)
			if e != nil || x < 0 {
				return false
			}
			n.WSMaxEarlyData = &x
		}
		if v := q.Get("eh"); v != "" {
			n.WSEarlyDataHeaderName = v
		}
	}
	for key, value := range map[string]*string{"congestion_control": &n.CongestionControl, "heartbeat": &n.Heartbeat, "udp_relay_mode": &n.UDPRelayMode, "idle_session_check_interval": &n.IdleSessionCheckInterval, "idle_session_timeout": &n.IdleSessionTimeout} {
		if v := q.Get(key); v != "" {
			*value = v
		}
	}
	if v := q.Get("min_idle_session"); v != "" {
		x, e := strconv.Atoi(v)
		if e != nil || x < 0 {
			return false
		}
		n.MinIdleSession = &x
	}
	if v := q.Get("udp_over_stream"); v != "" {
		x, e := strconv.ParseBool(v)
		if e != nil {
			return false
		}
		n.UDPOverStream = &x
	}
	return true
}
