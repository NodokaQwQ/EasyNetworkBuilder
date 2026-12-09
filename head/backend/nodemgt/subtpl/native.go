package subtpl

import (
	"fmt"
	"sort"
	"strings"

	"github.com/MMWOrg/mmwX-plugins/proxyparser/substore"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/nodemgt/sub"
)

func modernNative(client string, p substore.Proxy) bool {
	kind, network := substore.GetString(p, "type"), substore.GetString(p, "network")
	if client == "surge" || client == "surge-mac" {
		return kind == "vless" || ((kind == "vmess" || kind == "trojan") && network == "ws" && substore.GetBool(substore.GetMap(p, "ws-opts"), "v2ray-http-upgrade"))
	}
	return client == "loon" && (kind == "vless" || kind == "vmess" || kind == "trojan") && (network == "xhttp" || network == "grpc")
}

func nativeNode(p substore.Proxy, sources map[string]sub.Node) sub.Node {
	if n, ok := sources[substore.GetString(p, "name")]; ok {
		return n
	}
	return sub.Node{Name: substore.GetString(p, "name"), Protocol: substore.GetString(p, "type"), Host: substore.GetString(p, "server"), Port: substore.GetInt(p, "port"), Type: substore.GetString(p, "network")}
}

func modernNativeLine(prod substore.Producer, client string, p substore.Proxy, n sub.Node) (string, error) {
	if flow := substore.GetString(p, "flow"); flow != "" {
		network := substore.GetString(p, "network")
		if flow != "xtls-rprx-vision" && flow != "xtls-rprx-vision-udp443" {
			return "", fmt.Errorf("unsupported VLESS flow")
		}
		if network != "" && network != "tcp" && network != "raw" && (substore.GetString(p, "encryption") == "" || substore.GetString(p, "encryption") == "none" || network == "grpc") {
			return "", fmt.Errorf("Vision requires RAW or VLESS Encryption")
		}
	}
	var line string
	add := func(key string, v any) { line += "," + key + "=" + sub.NativeValue(v) }
	if client == "loon" {
		base := substore.Proxy{}
		for k, v := range p {
			base[k] = v
		}
		delete(base, "network")
		if substore.GetString(base, "flow") == "" {
			delete(base, "flow")
		}
		base["tls"] = substore.GetBool(p, "tls") || substore.GetMap(p, "reality-opts") != nil
		if substore.GetString(base, "encryption") == "" {
			delete(base, "encryption")
		}
		value, err := prod.Produce([]substore.Proxy{base}, "", &substore.ProduceOptions{ClientCompatibilityMode: true})
		if err != nil {
			return "", err
		}
		line = strings.TrimSpace(fmt.Sprint(value))
		if line == "" {
			return "", fmt.Errorf("unsupported native combination")
		}
		line = strings.Replace(line, ",transport=tcp", "", 1)
		if substore.GetString(p, "type") == "trojan" {
			if reality := substore.GetMap(p, "reality-opts"); reality != nil {
				add("public-key", reality["public-key"])
				if v, ok := reality["short-id"]; ok {
					add("short-id", v)
				}
			}
		}
	} else {
		kind := substore.GetString(p, "type")
		line = fmt.Sprintf("%s=%s,%s,%d", substore.GetString(p, "name"), kind, sub.NativeValue(p["server"]), substore.GetInt(p, "port"))
		if kind == "trojan" {
			add("password", p["password"])
		} else {
			add("username", p["uuid"])
		}
		if kind == "vmess" {
			add("vmess-aead", substore.GetInt(p, "alterId") == 0)
		}
		for _, k := range []string{"tls", "skip-cert-verify", "flow", "encryption", "tfo", "underlying-proxy"} {
			if v, ok := p[k]; ok {
				if (k == "flow" || k == "encryption") && substore.GetString(p, k) == "" {
					continue
				}
				add(k, v)
			}
		}
		if sni := substore.GetSNI(p); sni != "" {
			add("sni", sni)
		}
		if reality := substore.GetMap(p, "reality-opts"); reality != nil {
			add("reality-public-key", reality["public-key"])
			if v, ok := reality["short-id"]; ok {
				add("reality-short-id", v)
			}
		}
		if a := substore.GetStringSlice(p, "alpn"); len(a) > 0 {
			add("alpn", strings.Join(a, ","))
		}
		if fp := substore.GetString(p, "client-fingerprint"); fp != "" {
			// Surge uses native profile names, not uTLS's chrome/firefox labels.
			if fp == "chrome" {
				fp = "chromium-155"
			}
			if fp == "safari" || fp == "ios" {
				fp = "apple-26"
			}
			if fp == "auto" || fp == "none" || fp == "apple-26" || fp == "chromium-155" {
				add("client-fingerprint", fp)
			}
		}
	}
	network := substore.GetString(p, "network")
	switch network {
	case "xhttp":
		args, _ := n.NativeXHTTPOptions(client)
		line += "," + strings.Join(args, ",")
	case "grpc":
		if client == "loon" {
			add("transport", "grpc")
		} else {
			if !substore.GetBool(p, "tls") && substore.GetMap(p, "reality-opts") == nil {
				return "", fmt.Errorf("Surge gRPC requires TLS")
			}
			add("grpc", true)
		}
		svc := n.ServiceName
		if svc == "" {
			svc = substore.GetString(substore.GetMap(p, "grpc-opts"), "grpc-service-name")
		}
		add("grpc-service-name", svc)
		if n.Mode == "multi" {
			add("grpc-mode", "multi")
		}
		if n.HostHeader != "" {
			key := "grpc-authority"
			if client == "loon" {
				key = "host"
			}
			add(key, n.HostHeader)
		}
	case "ws":
		add("ws", true)
		ws := substore.GetMap(p, "ws-opts")
		if substore.GetBool(ws, "v2ray-http-upgrade") {
			add("ws-http-upgrade", true)
		}
		if path := substore.GetString(ws, "path"); path != "" {
			add("ws-path", path)
		}
		if headers := substore.GetMap(ws, "headers"); len(headers) > 0 {
			var parts []string
			for _, key := range sortedNativeKeys(headers) {
				parts = append(parts, key+":"+fmt.Sprint(headers[key]))
			}
			add("ws-headers", strings.Join(parts, "|"))
		}
	case "", "tcp", "raw":
	default:
		return "", fmt.Errorf("unsupported transport")
	}
	if dialer := substore.GetString(p, "dialer-proxy"); dialer != "" {
		key := "underlying-proxy"
		if client == "loon" {
			key = "via"
		}
		add(key, dialer)
	}
	return line + "\n", nil
}

func sortedNativeKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
