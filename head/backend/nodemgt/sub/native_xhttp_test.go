package sub

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestNativeXHTTPMapsEveryFieldAndExplicitZero(t *testing.T) {
	for key, target := range loonXHTTPFields {
		n := Node{XHTTPExtra: map[string]any{key: float64(0)}}
		args, missing := n.NativeXHTTPOptions("loon")
		require.Empty(t, missing)
		require.Contains(t, args, "xhttp-"+target+"=0")
	}
	for key, target := range loonXMUXFields {
		n := Node{XHTTPExtra: map[string]any{"xmux": map[string]any{key: float64(0)}}}
		args, missing := n.NativeXHTTPOptions("loon")
		require.Empty(t, missing)
		require.Contains(t, args, "xhttp-xmux-"+target+"=0")
	}
}

func TestMihomoDownloadIsDeterministicAndSecuritySelected(t *testing.T) {
	n := Node{XHTTPExtra: map[string]any{"downloadSettings": map[string]any{
		"security": "tls", "tlsSettings": map[string]any{"serverName": "tls.example"},
		"realitySettings": map[string]any{"serverName": "unused.example", "publicKey": "unused"},
		"xhttpSettings":   map[string]any{"headers": map[string]any{"X-Test": "outer"}, "xmux": map[string]any{"maxConnections": 1}, "extra": map[string]any{"headers": map[string]any{"X-Test": "extra"}, "xmux": map[string]any{"maxConnections": 2}}},
	}}}
	for i := 0; i < 30; i++ {
		out, missing := n.MihomoXHTTPOptions()
		require.Empty(t, missing)
		ds := out["download-settings"].(map[string]any)
		require.Equal(t, "tls.example", ds["servername"])
		require.NotContains(t, ds, "reality-opts")
		require.Equal(t, "extra", ds["headers"].(map[string]any)["X-Test"])
		require.Equal(t, "2", ds["reuse-settings"].(map[string]any)["max-connections"])
		args, missing := n.NativeXHTTPOptions("loon")
		require.Empty(t, missing)
		require.Contains(t, strings.Join(args, ","), "xhttp-download-sni=tls.example")
		require.NotContains(t, strings.Join(args, ","), "unused.example")
	}
}
