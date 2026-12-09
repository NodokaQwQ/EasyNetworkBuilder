package sub

import (
	"testing"

	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/nodemgt/inboundcfg"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/nodemgt/models"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

func TestShareServiceNameAndALPNRoundTrip(t *testing.T) {
	for _, protocol := range []string{"vless", "trojan", "vmess", "http"} {
		n := Node{Name: "test", Protocol: protocol, Host: "edge.example.com", Port: 443, UUID: "test-id", Username: "test-user", Password: "test-pass", Type: "grpc", ServiceName: "enb-service", ALPN: "h2,http/1.1", Security: "tls", SNI: "tls.example.com", ProtocolOptions: inboundcfg.Parse(`{"tls_min_version":"1.2","tls_session_resumption":false}`).ProtocolOptions}
		links := DecodeShareLinks(RenderV2RayBase64([]Node{n}, nil))
		got, ok := NodeFromShareLink(links[0])
		require.True(t, ok)
		if protocol != "http" {
			require.Equal(t, n.ServiceName, got.ServiceName)
		}
		require.Equal(t, n.ALPN, got.ALPN)
		require.Equal(t, n.SNI, got.SNI)
		require.Equal(t, n.ProtocolOptions.Map(), got.ProtocolOptions.Map())
	}
	for _, key := range []string{"serviceName", "servicename", "service"} {
		n, ok := NodeFromShareLink("vless://id@edge.example.com:443?type=grpc&" + key + "=svc")
		require.True(t, ok)
		require.Equal(t, "svc", n.ServiceName)
	}
}

func TestGRPCMultiAndDefaultServiceSurviveAssemblyAndSharing(t *testing.T) {
	for _, protocol := range []string{"vless", "vmess", "trojan"} {
		nodes := UserNodes(models.NodeUser{Username: "test"}, []models.Inbound{{Name: "grpc", Protocol: protocol, Port: 443, Enabled: true, SettingsJSON: `{"share_strategy":"other","public_host":"grpc.example.com","transport":"grpc","grpc_multi":true}`}}, []models.Credential{{UUID: "00000000-0000-4000-8000-000000000001", Enabled: true}})
		require.Len(t, nodes, 1)
		require.Equal(t, "gun", nodes[0].ServiceName)
		links := DecodeShareLinks(RenderV2RayBase64(nodes, nil))
		n, ok := NodeFromShareLink(links[0])
		require.True(t, ok)
		require.Equal(t, "multi", n.Mode)
		require.Equal(t, "gun", n.ServiceName)
	}
}

func TestLegacyClashNormalizesEarlyDataAndXHTTP(t *testing.T) {
	n := Node{Name: "ws", Protocol: "vless", Host: "edge.example.com", Port: 443, UUID: "test-id", Type: "ws", Path: "/edge?foo=bar&ed=2048"}
	var root struct {
		Proxies []map[string]any `yaml:"proxies"`
	}
	require.NoError(t, yaml.Unmarshal([]byte(RenderClash([]Node{n}, nil)), &root))
	ws := root.Proxies[0]["ws-opts"].(map[string]any)
	require.Equal(t, "/edge?foo=bar", ws["path"])
	require.Equal(t, 2048, ws["max-early-data"])
	n.Type, n.Mode, n.XHTTPExtra = "xhttp", "stream-up", map[string]any{"xPaddingHeader": "X-Test", "xPaddingObfsMode": true}
	require.NoError(t, yaml.Unmarshal([]byte(RenderClash([]Node{n}, nil)), &root))
	require.NotContains(t, root.Proxies[0], "ws-opts")
	require.Equal(t, "X-Test", root.Proxies[0]["xhttp-opts"].(map[string]any)["x-padding-header"])
	body, err := RenderSingBox([]Node{n}, nil)
	require.NoError(t, err)
	require.NotContains(t, body, "edge.example.com")
}
