package subtpl

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/nodemgt/sub"
	"github.com/stretchr/testify/require"
)

func TestModernNativeXHTTPAndGRPC(t *testing.T) {
	for _, client := range []string{"loon", "surge", "surge-mac"} {
		for _, protocol := range []string{"vless", "vmess", "trojan"} {
			if client != "loon" && protocol != "vless" {
				continue
			}
			for _, transport := range []string{"xhttp", "grpc"} {
				for _, external := range []bool{false, true} {
					n := advancedNode("DIRECT", protocol, "{}")
					n.Type, n.Mode, n.Path, n.HostHeader, n.ServiceName = transport, "multi", "/edge?a=b,c=d", "cdn.example.com", "svc"
					if transport == "xhttp" {
						n.Mode = "packet-up"
						require.NoError(t, json.Unmarshal([]byte(`{"headers":{"X-A":"one,two","X-B":"three"},"xPaddingBytes":1000000,"xPaddingObfsMode":false,"sessionIDLength":32,"xmux":{"maxConcurrency":0},"downloadSettings":{"address":"down.example.com","port":8443,"security":"tls","tlsSettings":{"serverName":"down.example.com"},"xhttpSettings":{"path":"/down","extra":{"xPaddingMethod":"tokenish","sessionIDKey":"session","xmux":{"maxConnections":2}}}}}`), &n.XHTTPExtra))
					}
					nodes, links := []sub.Node{n}, []string(nil)
					if external {
						nodes = nil
						links = sub.DecodeShareLinks(sub.RenderV2RayBase64([]sub.Node{n}, nil))
					}
					kind := client
					if client == "surge-mac" {
						kind = "surge"
					}
					doc, err := Render(client, DefaultTemplate(kind), nodes, links)
					require.NoError(t, err)
					require.Contains(t, doc.Body, "edge.example.com", "%s/%s/%s/external=%v warnings=%v", client, protocol, transport, external, doc.Warnings)
					require.Contains(t, doc.Body, "PROXY = select, Node DIRECT")
					if transport == "grpc" {
						require.Contains(t, doc.Body, "grpc-service-name=svc")
						require.Contains(t, doc.Body, "grpc-mode=multi")
						require.Empty(t, doc.Warnings)
					} else {
						require.Contains(t, doc.Body, "xhttp-padding-bytes=1000000")
						require.Contains(t, doc.Body, `"/edge?a=b,c=d"`)
						if client == "loon" {
							require.Empty(t, doc.Warnings)
							require.Contains(t, doc.Body, `xhttp-header="X-A: one,two"`)
							require.Contains(t, doc.Body, "xhttp-download-padding-method=tokenish")
							require.Contains(t, doc.Body, "xhttp-download-xmux-max-connections=2")
						} else {
							require.Contains(t, strings.Join(doc.Warnings, " "), "downloadSettings")
							require.Contains(t, doc.Body, "xhttp-padding-obfs=false")
							require.Contains(t, doc.Body, "xhttp-session-length=32")
						}
					}
				}
			}
		}
	}
}

func TestSurgeHTTPUpgradeNoLongerFiltered(t *testing.T) {
	for _, protocol := range []string{"vless", "vmess", "trojan"} {
		n := advancedNode("upgrade", protocol, "{}")
		n.Type, n.Path, n.HostHeader = "httpupgrade", "/up", "cdn.example.com"
		doc, err := Render("surge", DefaultTemplate("surge"), []sub.Node{n}, nil)
		require.NoError(t, err)
		require.Empty(t, doc.Warnings)
		require.Contains(t, doc.Body, "ws-http-upgrade=true")
		require.Contains(t, doc.Body, "ws-headers=Host:cdn.example.com")
	}
}

func TestSurgeIgnoredXMUXAndUnsupportedCombinationsAreReported(t *testing.T) {
	n := advancedNode("xhttp", "vless", "{}")
	n.Type = "xhttp"
	n.XHTTPExtra = map[string]any{"xmux": map[string]any{"maxConnections": 0, "hKeepAlivePeriod": 0}, "future": false}
	doc, err := Render("surge", DefaultTemplate("surge"), []sub.Node{n}, nil)
	require.NoError(t, err)
	warnings := strings.Join(doc.Warnings, " ")
	for _, field := range []string{"xmux.maxConnections", "xmux.hKeepAlivePeriod", "future"} {
		require.Contains(t, warnings, field)
	}
	n.Type = "kcp"
	doc, err = Render("surge", DefaultTemplate("surge"), []sub.Node{n}, nil)
	require.NoError(t, err)
	require.NotContains(t, doc.Body, "edge.example.com")
	require.NotEmpty(t, doc.Warnings)
}
