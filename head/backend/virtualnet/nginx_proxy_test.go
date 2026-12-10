package virtualnet

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"math/big"
	"strings"
	"testing"
	"time"
)

func TestPreviewNginxProxy(t *testing.T) {
	site, config, err := PreviewNginxProxy(NginxProxy{
		Domain: " App.Example.test. ", Upstream: "https://[2001:db8::1]:8443/", TLS: "upload",
	}, nil)
	if err != nil || site.Domain != "app.example.test" || site.Upstream != "https://[2001:db8::1]:8443" {
		t.Fatalf("site=%+v err=%v", site, err)
	}
	for _, line := range []string{"listen 443 ssl;", "proxy_pass https://[2001:db8::1]:8443;", "proxy_ssl_verify on;", "proxy_set_header Upgrade $http_upgrade;", "ssl_certificate_key /etc/nginx/conf.d/"} {
		if !strings.Contains(config, line) {
			t.Errorf("missing %q", line)
		}
	}
	for _, upstream := range []string{"http://a.test/x", "http://u:p@a.test", "http://a.test?", "http://a.test:$port", "http://a.test;include", "http://169.254.169.254", "http://0.0.0.0:8000", "http://app.example.test:80"} {
		site.Upstream = upstream
		if _, _, err := PreviewNginxProxy(site, nil); err == nil {
			t.Errorf("accepted upstream %q", upstream)
		}
	}
	site.Upstream = "http://127.0.0.1:8080"
	if _, _, err := PreviewNginxProxy(site, []string{"APP.EXAMPLE.TEST."}); err == nil {
		t.Error("accepted protected control domain")
	}
	site.TLS = "library"
	if _, _, err := PreviewNginxProxy(site, nil); err == nil {
		t.Error("accepted library TLS without a certificate ID")
	}
}

func TestValidateNginxProxyPEM(t *testing.T) {
	now := time.Now()
	makePair := func(until time.Time, usage x509.ExtKeyUsage) NginxProxyPEM {
		t.Helper()
		key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		leaf := &x509.Certificate{SerialNumber: big.NewInt(1), DNSNames: []string{"*.example.test"}, NotBefore: now.Add(-time.Hour), NotAfter: until, ExtKeyUsage: []x509.ExtKeyUsage{usage}}
		der, err := x509.CreateCertificate(rand.Reader, leaf, leaf, &key.PublicKey, key)
		if err != nil {
			t.Fatal(err)
		}
		pk, err := x509.MarshalECPrivateKey(key)
		if err != nil {
			t.Fatal(err)
		}
		return NginxProxyPEM{Chain: string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})), Key: string(pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: pk}))}
	}
	valid := makePair(now.Add(time.Hour), x509.ExtKeyUsageServerAuth)
	if err := ValidateNginxProxyPEM("app.example.test", valid); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, domain string
		pair         NginxProxyPEM
	}{
		{"domain", "nested.app.example.test", valid},
		{"expiry", "app.example.test", makePair(now.Add(-time.Minute), x509.ExtKeyUsageServerAuth)},
		{"usage", "app.example.test", makePair(now.Add(time.Hour), x509.ExtKeyUsageClientAuth)},
		{"different key", "app.example.test", NginxProxyPEM{valid.Chain, makePair(now.Add(time.Hour), x509.ExtKeyUsageServerAuth).Key}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := ValidateNginxProxyPEM(tc.domain, tc.pair); err == nil {
				t.Fatal("invalid pair accepted")
			}
		})
	}
}
