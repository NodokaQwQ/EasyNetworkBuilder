package public

import (
	"strings"
	"testing"
)

func TestInjectSiteDescriptionEscapesHTMLAndPreservesTitleScript(t *testing.T) {
	payload := `"><script>alert(1)</script><meta x="`
	cases := []struct {
		name string
		html string
	}{
		{
			name: "enb-theme placeholder",
			html: `<!doctype html><html><head><title>Lite-Plus</title><meta name="description" content="A simple server monitor tool." /></head><body></body></html>`,
		},
		{
			name: "lite-theme after renderApplicationIdentity",
			html: renderApplicationIdentity(
				`<!doctype html><html><head><title>Lite</title><meta name="description" content="Lite server monitor." /></head><body></body></html>`,
				"Lite-Plus",
			),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out := injectSiteDescription(tc.html, payload)
			if strings.Contains(out, "<script>alert(1)</script>") {
				t.Fatalf("unescaped script payload injected into HTML: %s", out)
			}
			if !strings.Contains(out, `<meta name="description" content="&#34;&gt;&lt;script&gt;alert(1)&lt;/script&gt;&lt;meta x=&#34;" />`) {
				t.Fatalf("expected escaped description meta tag, got: %s", out)
			}
			if !strings.Contains(out, "<title>Lite-Plus</title>") {
				t.Fatalf("injectSiteDescription must not clobber <title>Lite-Plus</title>: %s", out)
			}
		})
	}
}
