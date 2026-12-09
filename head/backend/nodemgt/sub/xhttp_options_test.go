package sub

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestEveryMihomoXHTTPMapping(t *testing.T) {
	n := Node{Path: "/edge", HostHeader: "cdn.example.com", Mode: "packet-up", XHTTPExtra: map[string]any{}}
	for key, target := range mihomoXHTTPFields {
		var value any = "test"
		if xhttpStringField(key) {
			value = float64(1000000)
		}
		if key == "noGRPCHeader" || key == "xPaddingObfsMode" {
			value = false
		}
		if key == "headers" {
			value = map[string]any{"X-Test": "value"}
		}
		n.XHTTPExtra[key] = value
		out, missing := n.MihomoXHTTPOptions()
		require.Empty(t, missing)
		if xhttpStringField(key) {
			require.Equal(t, "1000000", out[target], key)
		} else {
			require.Equal(t, value, out[target], key)
		}
	}
	for key, target := range mihomoReuseFields {
		n.XHTTPExtra["xmux"] = map[string]any{key: float64(0)}
		out, missing := n.MihomoXHTTPOptions()
		require.Empty(t, missing)
		if key == "hKeepAlivePeriod" {
			require.Equal(t, float64(0), out["reuse-settings"].(map[string]any)[target])
		} else {
			require.Equal(t, "0", out["reuse-settings"].(map[string]any)[target])
		}
	}
	for _, key := range []string{"scStreamUpServerSecs", "scMaxBufferedPosts", "noSSEHeader", "serverMaxHeaderBytes"} {
		n.XHTTPExtra = map[string]any{key: 0}
		out, missing := n.MihomoXHTTPOptions()
		require.Empty(t, missing)
		require.Len(t, out, 3)
	}
}

func TestMihomoXHTTPReportsNestedUnknownFields(t *testing.T) {
	n := Node{}
	require.NoError(t, json.Unmarshal([]byte(`{"xmux":{"future":0},"downloadSettings":{"security":"tls","future":false,"tlsSettings":{"future":false},"xhttpSettings":{"mode":"auto","extra":{"future":false}}}}`), &n.XHTTPExtra))
	_, missing := n.MihomoXHTTPOptions()
	require.ElementsMatch(t, []string{"xmux.future", "downloadSettings.future", "downloadSettings.tlsSettings.future", "downloadSettings.xhttpSettings.mode", "downloadSettings.xhttpSettings.extra.future"}, missing)
}
