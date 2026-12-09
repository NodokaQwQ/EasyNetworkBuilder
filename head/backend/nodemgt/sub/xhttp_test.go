package sub

import (
	"reflect"
	"testing"

	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/nodemgt/models"
)

func TestXHTTPShareRoundTrip(t *testing.T) {
	for _, protocol := range []string{"vless", "trojan", "vmess"} {
		t.Run(protocol, func(t *testing.T) {
			nodes := UserNodes(models.NodeUser{Username: "alice"}, []models.Inbound{{
				Name: "edge", Protocol: protocol, Listen: "127.0.0.1", Port: 443, Enabled: true,
				SettingsJSON: `{"transport":"xhttp","security":"tls","share_strategy":"other","public_host":"edge.example","http_path":"/a?b=c","http_host":"cdn.example","http_mode":"packet-up","xhttp_extra":{"xPaddingBytes":"200-800","xPaddingObfsMode":true,"headers":{"X-Test":"a&b=中"},"xmux":{"maxConnections":3}}}`,
			}}, []models.Credential{{UUID: "test-id", Enabled: true}})
			if len(nodes) != 1 || len(nodes[0].XHTTPExtra) == 0 {
				t.Fatalf("assemble: %+v", nodes)
			}
			links := DecodeShareLinks(RenderV2RayBase64(nodes, nil))
			if len(links) != 1 {
				t.Fatalf("links: %+v", links)
			}
			got, ok := NodeFromShareLink(links[0])
			if !ok || got.Path != nodes[0].Path || got.HostHeader != nodes[0].HostHeader || got.Mode != "packet-up" || !reflect.DeepEqual(got.XHTTPExtra, nodes[0].XHTTPExtra) {
				t.Fatalf("round trip lost settings: %+v", got)
			}
		})
	}
}
