package jsonrpc

import (
	"encoding/json"
	"testing"

	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/nodemgt/models"
)

func TestProtocolOptionsViewsAndBinding(t *testing.T) {
	raw := `{"min_idle_session":0,"ws_headers":{"X-Test":"a"},"ws_max_early_data":0,"tls_session_resumption":false,"reality_limit_fallback_upload":{"bytesPerSec":1024}}`
	var p inboundUpsertParams
	if err := json.Unmarshal([]byte(raw), &p); err != nil || p.MinIdleSession == nil || p.TLSSessionResumption == nil {
		t.Fatalf("binding: %+v %v", p, err)
	}
	for _, view := range []map[string]any{inboundViewWithLinked(models.Inbound{SettingsJSON: raw}, false), outboundView(models.Outbound{SettingsJSON: raw})} {
		if view["min_idle_session"] != float64(0) || view["ws_max_early_data"] != float64(0) || view["tls_session_resumption"] != false {
			t.Fatal(view)
		}
		if view["ws_headers"].(map[string]any)["X-Test"] != "a" {
			t.Fatal(view)
		}
	}
}
