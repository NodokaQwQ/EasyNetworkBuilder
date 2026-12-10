package sub

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestPublicRuleImportBlocksPrivateURLs(t *testing.T) {
	for _, url := range []string{"file:///etc/passwd", "http://localhost/rules", "http://127.0.0.1/rules", "http://10.0.0.1/rules", "http://169.254.169.254/latest", "http://[::1]/rules", "http://user:pass@public.example/rules"} {
		_, err := FetchPublicRuleText(context.Background(), url)
		require.Error(t, err, url)
	}
}

func TestPublicRuleImportFetchLimitsAndRedirects(t *testing.T) {
	old := allowLoopbackForTest
	allowLoopbackForTest = true
	t.Cleanup(func() { allowLoopbackForTest = old })
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/valid":
			_, _ = w.Write([]byte("payload:\n - '+.example.test'\n"))
		case "/large":
			_, _ = w.Write([]byte(strings.Repeat("x", (1<<20)+1)))
		case "/redirect":
			http.Redirect(w, r, "file:///etc/passwd", http.StatusFound)
		case "/credentials":
			http.Redirect(w, r, "http://user:pass@"+r.Host+"/valid", http.StatusFound)
		default:
			w.WriteHeader(http.StatusBadGateway)
		}
	}))
	t.Cleanup(server.Close)
	content, err := FetchPublicRuleText(context.Background(), server.URL+"/valid")
	require.NoError(t, err)
	require.Contains(t, content, "+.example.test")
	for _, path := range []string{"/large", "/redirect", "/credentials", "/failure"} {
		_, err := FetchPublicRuleText(context.Background(), server.URL+path)
		require.Error(t, err)
	}
}
