package sub

import (
	"fmt"
	"sort"
	"strconv"
)

// Verified against Mihomo's VLESS XHTTPOptions. Do not blindly pass Xray's
// camelCase extra object to clients with a different schema.
var mihomoXHTTPFields = map[string]string{
	"headers": "headers", "noGRPCHeader": "no-grpc-header",
	"xPaddingBytes": "x-padding-bytes", "xPaddingObfsMode": "x-padding-obfs-mode",
	"xPaddingKey": "x-padding-key", "xPaddingHeader": "x-padding-header",
	"xPaddingPlacement": "x-padding-placement", "xPaddingMethod": "x-padding-method",
	"uplinkHTTPMethod": "uplink-http-method", "sessionIDPlacement": "session-placement",
	"sessionIDKey": "session-key", "sessionIDTable": "session-table", "sessionIDLength": "session-length",
	"seqPlacement": "seq-placement", "seqKey": "seq-key", "uplinkDataPlacement": "uplink-data-placement",
	"uplinkDataKey": "uplink-data-key", "uplinkChunkSize": "uplink-chunk-size",
	"scMaxEachPostBytes": "sc-max-each-post-bytes", "scMinPostsIntervalMs": "sc-min-posts-interval-ms",
}

var mihomoReuseFields = map[string]string{
	"maxConcurrency": "max-concurrency", "maxConnections": "max-connections",
	"cMaxReuseTimes": "c-max-reuse-times", "hMaxRequestTimes": "h-max-request-times",
	"hMaxReusableSecs": "h-max-reusable-secs", "hKeepAlivePeriod": "h-keep-alive-period",
}

func xhttpStringField(key string) bool {
	switch key {
	case "xPaddingBytes", "sessionIDLength", "uplinkChunkSize", "scMaxEachPostBytes", "scMinPostsIntervalMs":
		return true
	}
	return false
}

func xhttpRangeString(value any) string {
	if n, ok := value.(float64); ok {
		return strconv.FormatFloat(n, 'f', -1, 64)
	}
	return fmt.Sprint(value)
}

func mapMihomoReuse(raw any, prefix string) (map[string]any, []string) {
	result := map[string]any{}
	var unsupported []string
	m, ok := raw.(map[string]any)
	if !ok {
		return result, []string{prefix}
	}
	for key, value := range m {
		if target, ok := mihomoReuseFields[key]; ok {
			if key != "hKeepAlivePeriod" {
				value = xhttpRangeString(value)
			}
			result[target] = value
		} else {
			unsupported = append(unsupported, prefix+"."+key)
		}
	}
	return result, unsupported
}

// MihomoXHTTPOptions returns native options and explicit unmapped field paths.
// Server-only limits deliberately do not become client configuration.
func (n Node) MihomoXHTTPOptions() (map[string]any, []string) {
	opts := map[string]any{"path": orDefault(n.Path, "/")}
	if n.HostHeader != "" {
		opts["host"] = n.HostHeader
	}
	if n.Mode != "" {
		opts["mode"] = n.Mode
	}
	var unsupported []string
	for key, value := range n.XHTTPExtra {
		if target, ok := mihomoXHTTPFields[key]; ok {
			if xhttpStringField(key) {
				value = xhttpRangeString(value)
			}
			opts[target] = value
			continue
		}
		switch key {
		case "xmux":
			mapped, missing := mapMihomoReuse(value, "xmux")
			opts["reuse-settings"] = mapped
			unsupported = append(unsupported, missing...)
		case "downloadSettings":
			mapped, missing := mapMihomoDownload(value)
			opts["download-settings"] = mapped
			unsupported = append(unsupported, missing...)
		case "scStreamUpServerSecs", "scMaxBufferedPosts", "serverMaxHeaderBytes", "noSSEHeader":
			// Xray inbound response/queue limits, not outbound overrides.
		default:
			unsupported = append(unsupported, key)
		}
	}
	sort.Strings(unsupported)
	return opts, unsupported
}

func mapMihomoDownload(raw any) (map[string]any, []string) {
	out := map[string]any{}
	ds, ok := raw.(map[string]any)
	if !ok {
		return out, []string{"downloadSettings"}
	}
	var missing []string
	for _, key := range sortedKeys(ds) {
		value := ds[key]
		switch key {
		case "address":
			out["server"] = value
		case "port":
			out["port"] = value
		case "network":
			if value != "xhttp" {
				missing = append(missing, "downloadSettings.network")
			}
		case "security":
			if value == "tls" || value == "reality" {
				out["tls"] = true
			} else if value == "none" || value == "" {
				out["tls"] = false
			} else {
				missing = append(missing, "downloadSettings.security")
			}
		case "tlsSettings", "realitySettings":
			// Xray only activates the settings selected by security. Processing
			// both would make SNI/fingerprint depend on randomized map order.
			security, _ := ds["security"].(string)
			if (key == "tlsSettings" && security != "tls") || (key == "realitySettings" && security != "reality") {
				continue
			}
			settings, ok := value.(map[string]any)
			if !ok {
				missing = append(missing, "downloadSettings."+key)
				continue
			}
			reality := map[string]any{}
			for _, k := range sortedKeys(settings) {
				v := settings[k]
				switch k {
				case "serverName":
					out["servername"] = v
				case "fingerprint":
					out["client-fingerprint"] = v
				case "alpn":
					out["alpn"] = v
				case "allowInsecure":
					out["skip-cert-verify"] = v
				case "publicKey":
					if key == "realitySettings" {
						reality["public-key"] = v
					} else {
						missing = append(missing, "downloadSettings."+key+"."+k)
					}
				case "shortId":
					if key == "realitySettings" {
						reality["short-id"] = v
					} else {
						missing = append(missing, "downloadSettings."+key+"."+k)
					}
				default:
					missing = append(missing, "downloadSettings."+key+"."+k)
				}
			}
			if len(reality) > 0 {
				reality["support-x25519mlkem768"] = true
				out["reality-opts"] = reality
			}
		case "xhttpSettings":
			settings, ok := value.(map[string]any)
			if !ok {
				missing = append(missing, "downloadSettings.xhttpSettings")
				continue
			}
			for k, v := range settings {
				switch k {
				case "path", "host", "headers":
					out[k] = v
				case "xmux":
					mapped, fields := mapMihomoReuse(v, "downloadSettings.xhttpSettings.xmux")
					out["reuse-settings"] = mapped
					missing = append(missing, fields...)
				case "extra":
					extra, ok := v.(map[string]any)
					if !ok {
						missing = append(missing, "downloadSettings.xhttpSettings.extra")
						continue
					}
					for ek, ev := range extra {
						if ek == "headers" {
							out["headers"] = ev
						} else if ek == "xmux" {
							mapped, fields := mapMihomoReuse(ev, "downloadSettings.xhttpSettings.extra.xmux")
							out["reuse-settings"] = mapped
							missing = append(missing, fields...)
						} else {
							missing = append(missing, "downloadSettings.xhttpSettings.extra."+ek)
						}
					}
				default:
					missing = append(missing, "downloadSettings.xhttpSettings."+k)
				}
			}
			// Xray's extra object takes precedence over outer XHTTP options.
			if extra, ok := settings["extra"].(map[string]any); ok {
				if value, exists := extra["headers"]; exists {
					out["headers"] = value
				}
				if value, exists := extra["xmux"]; exists {
					mapped, _ := mapMihomoReuse(value, "")
					out["reuse-settings"] = mapped
				}
			}
		default:
			missing = append(missing, "downloadSettings."+key)
		}
	}
	return out, missing
}
