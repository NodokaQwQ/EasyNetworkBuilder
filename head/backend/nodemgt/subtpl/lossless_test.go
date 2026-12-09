package subtpl

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/nodemgt/inboundcfg"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/nodemgt/sub"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

func advancedNode(name, protocol, raw string) sub.Node {
	return sub.Node{Name: name, Protocol: protocol, Type: "tcp", Security: "tls", Host: "edge.example.com", Port: 443, UUID: "00000000-0000-4000-8000-000000000001", Password: "test-only", ProtocolOptions: inboundcfg.Parse(raw).ProtocolOptions}
}

func singBoxNodes(t *testing.T, doc Document) map[string]map[string]any {
	t.Helper()
	var root struct {
		Outbounds []map[string]any `json:"outbounds"`
	}
	require.NoError(t, json.Unmarshal([]byte(doc.Body), &root))
	out := map[string]map[string]any{}
	for _, row := range root.Outbounds {
		out[row["tag"].(string)] = row
	}
	return out
}

func clashNodes(t *testing.T, doc Document) map[string]map[string]any {
	t.Helper()
	var root struct {
		Proxies []map[string]any `yaml:"proxies"`
	}
	require.NoError(t, yaml.Unmarshal([]byte(doc.Body), &root))
	out := map[string]map[string]any{}
	for _, row := range root.Proxies {
		out[row["name"].(string)] = row
	}
	return out
}

func TestRenamedAndDuplicateNodesKeepOptions(t *testing.T) {
	nodes := []sub.Node{
		advancedNode("DIRECT", "vless", `{"tls_min_version":"1.2","tls_max_version":"1.3"}`),
		advancedNode("edge,=one", "vless", `{"tls_min_version":"1.3"}`),
		advancedNode("same", "anytls", `{"idle_session_timeout":"1500ms","min_idle_session":0}`),
		advancedNode("same", "anytls", `{"idle_session_timeout":"2500ms","min_idle_session":0}`),
	}
	doc, err := Render("sing-box", DefaultTemplate("sing-box"), nodes, nil)
	require.NoError(t, err)
	outs := singBoxNodes(t, doc)
	for name, version := range map[string]string{"Node DIRECT": "1.2", "edge__one": "1.3"} {
		tls := outs[name]["tls"].(map[string]any)
		require.Equal(t, version, tls["min_version"])
		require.NotContains(t, tls, "utls")
	}
	require.Equal(t, "1500ms", outs["same"]["idle_session_timeout"])
	require.Equal(t, "2500ms", outs["same (2)"]["idle_session_timeout"])
	require.Equal(t, float64(0), outs["same (2)"]["min_idle_session"])
	require.Equal(t, "DIRECT", nodes[0].Name) // no input mutation
}

func TestExternalLinksKeepENBOptions(t *testing.T) {
	ws := advancedNode("same", "vless", `{"ws_headers":{"X-Test":"must-survive"},"ws_max_early_data":0,"tls_min_version":"1.2"}`)
	ws.Type, ws.Path = "ws", "/edge?foo=bar&ed=4096"
	tuic := advancedNode("same", "tuic", `{"heartbeat":"1234ms","congestion_control":"bbr","udp_over_stream":false,"udp_relay_mode":"native"}`)
	anytls := advancedNode("pool", "anytls", `{"idle_session_timeout":"1500ms","min_idle_session":0}`)
	links := sub.DecodeShareLinks(sub.RenderV2RayBase64([]sub.Node{ws, tuic, anytls}, nil))
	for _, client := range []string{"mihomo", "sing-box"} {
		kind := "clash"
		if client == "sing-box" {
			kind = client
		}
		doc, err := Render(client, DefaultTemplate(kind), nil, links)
		require.NoError(t, err)
		if client == "sing-box" {
			outs := singBoxNodes(t, doc)
			transport := outs["same"]["transport"].(map[string]any)
			require.Equal(t, "/edge?foo=bar", transport["path"])
			require.Equal(t, float64(0), transport["max_early_data"])
			require.Equal(t, "must-survive", transport["headers"].(map[string]any)["X-Test"])
			tls := outs["same"]["tls"].(map[string]any)
			require.Equal(t, "1.2", tls["min_version"])
			require.NotContains(t, tls, "utls")
			require.Equal(t, "1234ms", outs["same (2)"]["heartbeat"])
			require.Equal(t, false, outs["same (2)"]["udp_over_stream"])
			require.Equal(t, "1500ms", outs["pool"]["idle_session_timeout"])
		} else {
			outs := clashNodes(t, doc)
			require.Equal(t, 1234, outs["same (2)"]["heartbeat-interval"])
			require.Equal(t, false, outs["same (2)"]["udp-over-stream"])
			require.Contains(t, strings.Join(doc.Warnings, " "), "tls_min_version")
			require.Contains(t, doc.Body, "must-survive")
			require.Equal(t, 2, outs["pool"]["idle-session-timeout"])
			require.Contains(t, strings.Join(doc.Warnings, " "), "rounded up to whole seconds")
		}
	}
}

func TestExternalThirdPartyFieldsSurviveOverlay(t *testing.T) {
	// The ENB parser deliberately does not model allowInsecure. Do not replace
	// a complete third-party node with that narrower representation.
	links := []string{"trojan://test@edge.example.com:443?security=tls&allowInsecure=1&sni=edge.example.com#extra"}
	doc, err := Render("mihomo", DefaultTemplate("clash"), nil, links)
	require.NoError(t, err)
	require.Equal(t, true, clashNodes(t, doc)["extra"]["skip-cert-verify"])
}

func TestInvalidENBExtensionDoesNotSilentlyFallBack(t *testing.T) {
	doc, err := Render("mihomo", DefaultTemplate("clash"), nil, []string{"vless://test@edge.example.com:443?enb_options=%7Bbad-json#extra"})
	require.NoError(t, err)
	require.NotContains(t, doc.Body, "edge.example.com")
	require.Contains(t, strings.Join(doc.Warnings, " "), "invalid ENB options")
}

func TestMihomoXHTTPNativeOptionsAndFiltering(t *testing.T) {
	n := advancedNode("CDN,=Backup", "vless", "{}")
	n.Type, n.Path, n.HostHeader, n.Mode = "xhttp", "/api/edge/", "cdn.example.com", "stream-up"
	n.ALPN = "h2"
	require.NoError(t, json.Unmarshal([]byte(`{"xPaddingBytes":"192-768","xPaddingObfsMode":true,"xPaddingMethod":"tokenish","xPaddingPlacement":"header","xPaddingHeader":"X-Transfer-Meta","noGRPCHeader":false,"sessionIDLength":32,"scMaxEachPostBytes":1000000,"scStreamUpServerSecs":"25-55","headers":{"X-Test":"test"},"xmux":{"maxConcurrency":"4-8","maxConnections":0,"hKeepAlivePeriod":0},"downloadSettings":{"address":"download.example.com","port":8443,"network":"xhttp","security":"tls","tlsSettings":{"serverName":"download.example.com","alpn":["h2"]},"xhttpSettings":{"path":"/down","extra":{"xmux":{"maxConnections":2}}}}}`), &n.XHTTPExtra))
	for _, external := range []bool{false, true} {
		nodes, extra := []sub.Node{n}, []string(nil)
		if external {
			nodes = nil
			extra = sub.DecodeShareLinks(sub.RenderV2RayBase64([]sub.Node{n}, nil))
		}
		doc, err := Render("mihomo", DefaultTemplate("clash"), nodes, extra)
		require.NoError(t, err)
		require.Empty(t, doc.Warnings)
		out := clashNodes(t, doc)["CDN__Backup"]
		require.Equal(t, "xhttp", out["network"])
		require.NotContains(t, out, "ws-opts")
		opts := out["xhttp-opts"].(map[string]any)
		require.Equal(t, "stream-up", opts["mode"])
		require.Equal(t, "192-768", opts["x-padding-bytes"])
		require.Equal(t, "X-Transfer-Meta", opts["x-padding-header"])
		require.Equal(t, true, opts["x-padding-obfs-mode"])
		require.Equal(t, false, opts["no-grpc-header"])
		require.Equal(t, "32", opts["session-length"])
		require.Equal(t, "1000000", opts["sc-max-each-post-bytes"])
		require.NotContains(t, opts, "extra")
		reuse := opts["reuse-settings"].(map[string]any)
		require.Equal(t, "0", reuse["max-connections"])
		require.Equal(t, 0, reuse["h-keep-alive-period"])
		download := opts["download-settings"].(map[string]any)
		require.Equal(t, "download.example.com", download["server"])
		require.Equal(t, "/down", download["path"])
		require.Equal(t, "2", download["reuse-settings"].(map[string]any)["max-connections"])
		for _, client := range []string{"clash", "stash", "sing-box"} {
			kind := client
			if client == "stash" {
				kind = "clash"
			}
			doc, err := Render(client, DefaultTemplate(kind), nodes, extra)
			require.NoError(t, err)
			require.NotContains(t, doc.Body, "cdn.example.com")
			require.NotEmpty(t, doc.Warnings)
		}
	}
	// Modern Mihomo only supports VLESS XHTTP, not VMess/Trojan XHTTP.
	for _, protocol := range []string{"vmess", "trojan"} {
		n.Protocol = protocol
		doc, err := Render("mihomo", DefaultTemplate("clash"), []sub.Node{n}, nil)
		require.NoError(t, err)
		require.NotContains(t, doc.Body, "cdn.example.com")
		require.NotEmpty(t, doc.Warnings)
	}
}

func TestUnsupportedFieldsAreReportedWithoutValues(t *testing.T) {
	n := advancedNode("ws", "trojan", `{"ws_headers":{"X-Test":"do-not-log"},"ws_max_early_data":0}`)
	n.Type, n.Path = "ws", "/ws"
	for _, client := range []string{"loon", "surge", "surge-mac"} {
		kind := client
		if client == "surge-mac" {
			kind = "surge"
		}
		doc, err := Render(client, DefaultTemplate(kind), []sub.Node{n}, nil)
		require.NoError(t, err)
		warnings := strings.Join(doc.Warnings, " ")
		require.Contains(t, warnings, "ws_max_early_data")
		require.NotContains(t, warnings, "do-not-log")
		if client == "loon" {
			require.Contains(t, warnings, "ws_headers")
		}
	}
	n.Type, n.Protocol = "xhttp", "vless"
	n.ProtocolOptions = inboundcfg.ProtocolOptions{}
	n.XHTTPExtra = map[string]any{"unknownFutureOption": "do-not-log", "h2Params": map[string]any{"x": true}}
	doc, err := Render("mihomo", DefaultTemplate("clash"), []sub.Node{n}, nil)
	require.NoError(t, err)
	require.Contains(t, strings.Join(doc.Warnings, " "), "xhttp_extra.unknownFutureOption")
	require.NotContains(t, strings.Join(doc.Warnings, " "), "do-not-log")
	require.NotContains(t, doc.Body, "unknownFutureOption")
}
