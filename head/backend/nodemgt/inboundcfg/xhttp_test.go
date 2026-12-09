package inboundcfg

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestXHTTPExtraRoundTripAndStream(t *testing.T) {
	raw := `{"transport":"xhttp","http_path":"/edge","http_host":"cdn.example","http_mode":"packet-up","xhttp_extra":{"xPaddingBytes":"200-800","xPaddingObfsMode":true,"xPaddingPlacement":"cookie","xPaddingMethod":"tokenish","noGRPCHeader":false,"scMaxEachPostBytes":1000000,"headers":{"User-Agent":"custom"},"xmux":{"maxConnections":"3-5"},"downloadSettings":{"address":"download.example","network":"xhttp"}}}`
	s := Parse(raw)
	if err := ValidateXHTTPExtra(s.XHTTPExtra, s.HTTPMode); err != nil {
		t.Fatal(err)
	}
	if got := Parse(s.Marshal()); !reflect.DeepEqual(s, got) {
		t.Fatalf("settings lost: %+v", got)
	}
	var stream map[string]any
	if err := json.Unmarshal([]byte(StreamJSON(s, "vless")), &stream); err != nil {
		t.Fatal(err)
	}
	xhttp := stream["xhttpSettings"].(map[string]any)
	if xhttp["path"] != "/edge" || xhttp["host"] != "cdn.example" || xhttp["mode"] != "packet-up" || !reflect.DeepEqual(xhttp["extra"], s.XHTTPExtra) {
		t.Fatalf("stream lost: %+v", stream)
	}
	var defaults map[string]any
	_ = json.Unmarshal([]byte(StreamJSON(Settings{Transport: "xhttp"}, "vless")), &defaults)
	if got := defaults["xhttpSettings"].(map[string]any); got["mode"] != "auto" || got["path"] != "/" || got["extra"] != nil {
		t.Fatalf("defaults: %+v", got)
	}
}

func TestValidateXHTTPExtra(t *testing.T) {
	for _, raw := range []string{
		`{"xPaddingBytes":0}`, `{"xPaddingBytes":"0-10"}`, `{"xPaddingBytes":"bad"}`,
		`{"xPaddingBytes":2147483648}`, `{"xPaddingBytes":1.5}`, `{"xPaddingObfsMode":"true"}`,
		`{"headers":{"Host":"example.com"}}`, `{"headers":{"x-test":1}}`,
		`{"xmux":{"maxConnections":3,"maxConcurrency":8}}`, `{"xmux":[]}`,
		`{"xPaddingPlacement":"invalid"}`, `{"xPaddingMethod":"invalid"}`,
		`{"serverMaxHeaderBytes":-1}`, `{"downloadSettings":[]}`, `{"host":"override"}`,
		`{"extra":{}}`, `{"scMinPostsIntervalMs":false}`, `{"uplinkDataPlacement":"header"}`,
		`{"uplinkHTTPMethod":"GET"}`,
	} {
		t.Run(raw, func(t *testing.T) {
			var extra map[string]any
			_ = json.Unmarshal([]byte(raw), &extra)
			if err := ValidateXHTTPExtra(extra, "auto"); err == nil {
				t.Fatal("expected validation error")
			}
		})
	}
	for _, raw := range []string{`{}`, `{"xPaddingBytes":"100-1000"}`, `{"xPaddingBytes":"800-200"}`, `{"xPaddingBytes":100,"noSSEHeader":false}`, `{"xmux":{"hKeepAlivePeriod":-1,"hMaxRequestTimes":"-1","cMaxReuseTimes":-1}}`, `{"futureOption":{"enabled":true}}`, `{"uplinkHTTPMethod":"GET","uplinkDataPlacement":"header"}`} {
		var extra map[string]any
		_ = json.Unmarshal([]byte(raw), &extra)
		if err := ValidateXHTTPExtra(extra, "packet-up"); err != nil {
			t.Fatalf("%s: %v", raw, err)
		}
	}
}
