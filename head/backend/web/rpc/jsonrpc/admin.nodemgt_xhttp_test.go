package jsonrpc

import (
	"testing"

	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/nodemgt/models"
)

func TestXHTTPViewsExposeAdvancedSettings(t *testing.T) {
	settings := `{"transport":"xhttp","http_path":"/edge","http_host":"cdn.example","http_mode":"packet-up","xhttp_extra":{"xPaddingBytes":"200-800","noSSEHeader":false,"xmux":{"maxConnections":3}}}`
	views := []map[string]any{
		inboundViewWithLinked(models.Inbound{Protocol: "vless", SettingsJSON: settings}, false),
		outboundView(models.Outbound{Protocol: "vless", SettingsJSON: settings}),
	}
	for _, view := range views {
		if view["http_path"] != "/edge" || view["http_host"] != "cdn.example" || view["http_mode"] != "packet-up" {
			t.Fatalf("transport fields: %+v", view)
		}
		extra, ok := view["xhttp_extra"].(map[string]any)
		if !ok || extra["xPaddingBytes"] != "200-800" || extra["noSSEHeader"] != false {
			t.Fatalf("extra: %+v", view)
		}
	}
}
