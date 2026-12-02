package sub

import (
	"encoding/json"
	"net/url"
	"strconv"
	"time"

	"github.com/NodokaQwQ/EasyNetworkBuilder/head/nodemgt/inboundcfg"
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
		if n.TLSMinVersion != "" || n.TLSMaxVersion != "" {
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
		headers := map[string]any{}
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
	return d.Seconds()
}

// ApplyClashClientOptions maps only fields with a native Mihomo equivalent.
func (n Node) ApplyClashClientOptions(item map[string]any) {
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
				item["heartbeat-interval"] = d.Milliseconds()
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
		headers := map[string]any{}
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

func (n Node) HasClientOnlyUnsupportedOptions(client string) bool {
	return n.WSHeartbeatPeriod != nil || n.TLSSessionResumption != nil || (client != "sing-box" && (n.TLSMinVersion != "" || n.TLSMaxVersion != ""))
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
