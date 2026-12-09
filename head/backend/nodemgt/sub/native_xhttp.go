package sub

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// NativeValue quotes delimiters in Loon/Surge values, including repeated headers.
func NativeValue(value any) string {
	s := xhttpRangeString(value)
	if s == "" || strings.ContainsAny(s, ",\"\\\r\n") || strings.TrimSpace(s) != s {
		return strconv.Quote(s)
	}
	return s
}

var loonXHTTPFields = map[string]string{
	"xPaddingBytes": "padding-bytes", "xPaddingObfsMode": "padding-obfs-mode",
	"xPaddingKey": "padding-key", "xPaddingHeader": "padding-header",
	"xPaddingPlacement": "padding-placement", "xPaddingMethod": "padding-method",
	"noGRPCHeader": "no-grpc-header", "uplinkHTTPMethod": "uplink-method",
	"sessionIDPlacement": "session-id-placement", "sessionIDKey": "session-id-key",
	"sessionIDTable": "session-id-table", "sessionIDLength": "session-id-length",
	"seqPlacement": "seq-placement", "seqKey": "seq-key",
	"uplinkDataPlacement": "uplink-data-placement", "uplinkDataKey": "uplink-data-key",
	"uplinkChunkSize": "uplink-chunk-size", "scMaxEachPostBytes": "max-post-bytes",
	"scMinPostsIntervalMs": "min-post-interval-ms",
}

var loonXMUXFields = map[string]string{
	"maxConcurrency": "max-concurrency", "maxConnections": "max-connections",
	"cMaxReuseTimes": "max-reuse-times", "hMaxRequestTimes": "http-max-requests",
	"hMaxReusableSecs": "http-max-reusable-secs", "hKeepAlivePeriod": "http-keepalive-secs",
}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// NativeXHTTPOptions follows the current official Loon/Surge grammars. Unknown
// fields are diagnosed, never silently treated as supported or emitted as JSON.
func (n Node) NativeXHTTPOptions(client string) ([]string, []string) {
	loon := client == "loon"
	var args, missing []string
	add := func(key string, value any) { args = append(args, key+"="+NativeValue(value)) }
	if loon {
		add("transport", "xhttp")
		add("path", orDefault(n.Path, "/"))
		if n.HostHeader != "" {
			add("host", n.HostHeader)
		}
	} else {
		add("xhttp", true)
		add("xhttp-path", orDefault(n.Path, "/"))
		if n.HostHeader != "" {
			add("xhttp-host", n.HostHeader)
		}
	}
	if n.Mode != "" {
		add("xhttp-mode", n.Mode)
	}
	var mapExtra func(map[string]any, string, string)
	mapExtra = func(extra map[string]any, prefix, source string) {
		for _, key := range sortedKeys(extra) {
			value := extra[key]
			if suffix, ok := loonXHTTPFields[key]; ok {
				if !loon {
					switch key {
					case "xPaddingObfsMode":
						suffix = "padding-obfs"
					case "sessionIDPlacement":
						suffix = "session-placement"
					case "sessionIDKey":
						suffix = "session-key"
					case "sessionIDTable":
						suffix = "session-table"
					case "sessionIDLength":
						suffix = "session-length"
					case "scMaxEachPostBytes":
						suffix = "max-each-post-bytes"
					case "scMinPostsIntervalMs":
						suffix = "min-posts-interval"
					}
				}
				// Loon's separate downlink documents padding and placement only.
				if prefix != "xhttp-" && !strings.HasPrefix(suffix, "padding-") && suffix != "session-id-placement" && suffix != "session-id-key" {
					missing = append(missing, source+key)
					continue
				}
				add(prefix+suffix, value)
				continue
			}
			switch key {
			case "headers":
				headers, ok := value.(map[string]any)
				if !ok {
					missing = append(missing, source+key)
					continue
				}
				var joined []string
				for _, name := range sortedKeys(headers) {
					if strings.EqualFold(name, "Host") {
						missing = append(missing, source+"headers.Host")
						continue
					}
					if loon {
						args = append(args, prefix+"header="+strconv.Quote(name+": "+fmt.Sprint(headers[name])))
					} else {
						if strings.ContainsAny(name+fmt.Sprint(headers[name]), "|\r\n") {
							missing = append(missing, source+"headers."+name)
							continue
						}
						joined = append(joined, name+":"+fmt.Sprint(headers[name]))
					}
				}
				if len(joined) > 0 {
					add(prefix+"headers", strings.Join(joined, "|"))
				}
			case "xmux":
				xmux, ok := value.(map[string]any)
				if !ok {
					missing = append(missing, source+key)
					continue
				}
				for _, k := range sortedKeys(xmux) {
					suffix, ok := loonXMUXFields[k]
					if !ok {
						missing = append(missing, source+"xmux."+k)
						continue
					}
					if !loon {
						switch k {
						case "maxConnections", "hKeepAlivePeriod":
							// Surge accepts these syntactically but explicitly ignores them.
							missing = append(missing, source+"xmux."+k)
							continue
						case "hMaxRequestTimes":
							suffix = "max-request-times"
						case "hMaxReusableSecs":
							suffix = "max-reusable-secs"
						}
					}
					add(prefix+"xmux-"+suffix, xmux[k])
				}
			case "scStreamUpServerSecs", "scMaxBufferedPosts", "serverMaxHeaderBytes", "noSSEHeader":
				// Inbound-only response/queue limits.
			default:
				missing = append(missing, source+key)
			}
		}
	}
	extra := make(map[string]any, len(n.XHTTPExtra))
	for key, value := range n.XHTTPExtra {
		if key != "downloadSettings" {
			extra[key] = value
		}
	}
	mapExtra(extra, "xhttp-", "")
	if raw, exists := n.XHTTPExtra["downloadSettings"]; exists && raw != nil {
		if !loon {
			missing = append(missing, "downloadSettings")
		} else {
			ds, ok := raw.(map[string]any)
			if !ok {
				missing = append(missing, "downloadSettings")
			} else if len(ds) > 0 {
				// Loon requires explicit endpoint fields for a separate download.
				add("xhttp-download-server", orDefault(stringValue(ds["address"]), n.Host))
				port := ds["port"]
				if port == nil || xhttpRangeString(port) == "0" {
					port = n.Port
				}
				add("xhttp-download-port", port)
				for _, key := range sortedKeys(ds) {
					value := ds[key]
					switch key {
					case "address", "port":
					case "network":
						if value != "xhttp" && value != "splithttp" {
							missing = append(missing, "downloadSettings.network")
						}
					case "security":
						if value == "tls" || value == "reality" {
							add("xhttp-download-over-tls", true)
						} else if value == "none" || value == "" {
							add("xhttp-download-over-tls", false)
						} else {
							missing = append(missing, "downloadSettings.security")
						}
					case "tlsSettings", "realitySettings":
						security, _ := ds["security"].(string)
						if (key == "tlsSettings" && security != "tls") || (key == "realitySettings" && security != "reality") {
							continue
						}
						settings, ok := value.(map[string]any)
						if !ok {
							missing = append(missing, "downloadSettings."+key)
							continue
						}
						for _, k := range sortedKeys(settings) {
							suffix := map[string]string{"serverName": "sni", "fingerprint": "tls-profile", "alpn": "alpn", "allowInsecure": "skip-cert-verify"}[k]
							if key == "realitySettings" {
								if k == "publicKey" || k == "password" {
									suffix = "public-key"
								}
								if k == "shortId" {
									suffix = "short-id"
								}
							}
							if suffix == "" {
								missing = append(missing, "downloadSettings."+key+"."+k)
								continue
							}
							v := settings[k]
							if k == "alpn" {
								if a, ok := v.([]any); ok {
									values := []string{}
									for _, x := range a {
										values = append(values, fmt.Sprint(x))
									}
									v = strings.Join(values, ",")
								}
							}
							add("xhttp-download-"+suffix, v)
						}
					case "xhttpSettings":
						settings, ok := value.(map[string]any)
						if !ok {
							missing = append(missing, "downloadSettings.xhttpSettings")
							continue
						}
						merged := map[string]any{}
						for _, k := range sortedKeys(settings) {
							v := settings[k]
							if k == "path" || k == "host" {
								add("xhttp-download-"+k, v)
							} else if k == "extra" {
								if e, ok := v.(map[string]any); ok {
									for ek, ev := range e {
										merged[ek] = ev
									}
								} else {
									missing = append(missing, "downloadSettings.xhttpSettings.extra")
								}
							} else {
								merged[k] = v
							}
						}
						if e, ok := settings["extra"].(map[string]any); ok {
							for k, v := range e {
								merged[k] = v
							}
						}
						mapExtra(merged, "xhttp-download-", "downloadSettings.xhttpSettings.")
					default:
						missing = append(missing, "downloadSettings."+key)
					}
				}
			}
		}
	}
	sort.Strings(missing)
	return args, missing
}

func stringValue(v any) string {
	if v == nil {
		return ""
	}
	return fmt.Sprint(v)
}
