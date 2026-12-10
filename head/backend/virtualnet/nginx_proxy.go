package virtualnet

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

//go:embed nginx_proxy.py
var nginxProxyHelper string

var nginxDNSLabel = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)
var nginxProxyDigest = regexp.MustCompile(`^[0-9a-f]{64}$`)
var nginxCertID = regexp.MustCompile(`^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)

type NginxProxy struct {
	Domain   string `json:"domain"`
	Upstream string `json:"upstream"`
	Digest   string `json:"digest,omitempty"`
	TLS      string `json:"tls"`
	CertID   string `json:"cert_id,omitempty"`
}

type NginxProxyPEM struct {
	Chain string `json:"chain,omitempty"`
	Key   string `json:"key,omitempty"`
}

type NginxProxyResult struct {
	Sites   []NginxProxy `json:"sites,omitempty"`
	Warning string       `json:"warning,omitempty"`
	Error   string       `json:"error,omitempty"`
}

func validNginxDNS(name string) bool {
	if len(name) > 253 {
		return false
	}
	for _, label := range strings.Split(name, ".") {
		if !nginxDNSLabel.MatchString(label) {
			return false
		}
	}
	return true
}

func renderNginxProxy(site NginxProxy, bundle string) (NginxProxy, string, error) {
	site.Domain = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(site.Domain), "."))
	if len(site.Domain) > 240 || !strings.Contains(site.Domain, ".") || !validNginxDNS(site.Domain) {
		return site, "", errors.New("请输入完整域名，例如 app.example.com（不支持通配符）")
	}
	if _, err := netip.ParseAddr(site.Domain); err == nil {
		return site, "", errors.New("站点名称必须是域名")
	}
	u, err := url.Parse(strings.TrimSpace(site.Upstream))
	if err != nil || len(site.Upstream) > 320 || u.User != nil || u.Opaque != "" ||
		(u.Scheme != "http" && u.Scheme != "https") || u.ForceQuery || u.RawQuery != "" || u.Fragment != "" ||
		(u.EscapedPath() != "" && u.EscapedPath() != "/") {
		return site, "", errors.New("上游需要 HTTP(S) 地址，例如 http://127.0.0.1:8080，不能包含凭据、路径或参数")
	}
	host := strings.ToLower(u.Hostname())
	if addr, err := netip.ParseAddr(host); err == nil {
		addr = addr.Unmap()
		if addr.Zone() != "" || addr.IsUnspecified() || addr.IsMulticast() || addr.IsLinkLocalUnicast() {
			return site, "", errors.New("上游需要可用的单播地址")
		}
		host = addr.String()
		if addr.Is6() {
			host = "[" + host + "]"
		}
	} else if strings.Contains(u.Host, "[") || !validNginxDNS(host) {
		return site, "", errors.New("上游主机名无效")
	}
	if port := u.Port(); port != "" {
		n, err := strconv.Atoi(port)
		if err != nil || n < 1 || n > 65535 {
			return site, "", errors.New("上游端口必须在 1–65535 之间")
		}
		host += ":" + strconv.Itoa(n)
	}
	site.Upstream = u.Scheme + "://" + host
	if strings.EqualFold(site.Domain, u.Hostname()) {
		return site, "", errors.New("站点域名与上游主机不能相同")
	}
	key := fmt.Sprintf("%x", sha256.Sum256([]byte(site.Domain)))
	upstreamTLS := ""
	if u.Scheme == "https" {
		upstreamTLS = `        proxy_ssl_server_name on;
        proxy_ssl_verify on;
        proxy_ssl_trusted_certificate /etc/ssl/certs/ca-certificates.crt;
`
	}
	if site.TLS == "" {
		site.TLS = "off"
	}
	listens := "    listen 80;\n    listen [::]:80;"
	switch site.TLS {
	case "off":
		site.CertID = ""
	case "library", "upload":
		if site.TLS == "upload" {
			site.CertID = ""
		} else if !nginxCertID.MatchString(site.CertID) {
			return site, "", errors.New("请选择节点管理里的证书")
		}
		listens = fmt.Sprintf(`    listen 443 ssl;
    listen [::]:443 ssl;
    ssl_certificate /etc/nginx/conf.d/.enb-proxy-certs/%[1]s/fullchain.pem;
    ssl_certificate_key /etc/nginx/conf.d/.enb-proxy-certs/%[1]s/privkey.pem;
    ssl_protocols TLSv1.2 TLSv1.3;`, bundle)
	default:
		return site, "", errors.New("不支持的 TLS 模式")
	}
	body := fmt.Sprintf(`map $http_upgrade $enb_proxy_%[3]s {
    default upgrade;
    '' close;
}

server {
%[5]s
    server_name %[1]s;
    if ($host != %[1]s) { return 421; }

    location / {
        proxy_pass %[2]s;
        proxy_http_version 1.1;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $remote_addr;
        proxy_set_header X-Forwarded-Host $host;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_set_header Forwarded "";
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection $enb_proxy_%[3]s;
%[4]s    }
}
`, site.Domain, site.Upstream, key[:16], upstreamTLS, listens)
	return site, fmt.Sprintf("# Managed by ENB reverse proxy v1\n# Domain: %s\n# Upstream: %s\n# TLS: %s\n# Certificate ID: %s\n# Bundle: %s\n# SHA256: %x\n%s",
		site.Domain, site.Upstream, site.TLS, site.CertID, bundle, sha256.Sum256([]byte(body)), body), nil
}

func PreviewNginxProxy(site NginxProxy, protected []string) (NginxProxy, string, error) {
	site, config, err := renderNginxProxy(site, "certificate-preview")
	if err != nil {
		return site, "", err
	}
	if site.Digest != "" && !nginxProxyDigest.MatchString(site.Digest) {
		return site, "", errors.New("配置版本无效，请刷新后重试")
	}
	for _, domain := range protected {
		if strings.EqualFold(site.Domain, strings.TrimSuffix(domain, ".")) {
			return site, "", errors.New("此域名属于 ENB 控制入口，不能在服务管理中修改")
		}
	}
	return site, config, nil
}

func ValidateNginxProxyPEM(domain string, pem NginxProxyPEM) error {
	if len(pem.Chain) > 128<<10 || len(pem.Key) > 16<<10 {
		return errors.New("证书链或私钥文件过大")
	}
	pair, err := tls.X509KeyPair([]byte(pem.Chain), []byte(pem.Key))
	if err != nil {
		return errors.New("PEM 证书链与私钥无效、不匹配或私钥已加密")
	}
	leaf, err := x509.ParseCertificate(pair.Certificate[0])
	if err != nil || leaf.VerifyHostname(domain) != nil {
		return errors.New("证书未覆盖此站点域名")
	}
	now := time.Now()
	if now.Before(leaf.NotBefore) || !now.Before(leaf.NotAfter) || leaf.IsCA {
		return errors.New("需要在有效期内的站点证书")
	}
	if len(leaf.ExtKeyUsage) > 0 {
		for _, usage := range leaf.ExtKeyUsage {
			if usage == x509.ExtKeyUsageServerAuth || usage == x509.ExtKeyUsageAny {
				return nil
			}
		}
		return errors.New("证书不支持 TLS 服务器认证")
	}
	return nil
}

func NginxProxyOperation(ctx context.Context, p Profile, action string, site NginxProxy, protected []string, pem NginxProxyPEM) (NginxProxyResult, error) {
	var result NginxProxyResult
	var config string
	var bundle string
	switch action {
	case "proxy-list":
		p.Sudo, p.SudoPassword = false, ""
	case "proxy-save", "proxy-remove":
		if !p.Sudo && p.Username != "root" {
			return result, errors.New("修改反向代理需要 root SSH 或已配置的 sudo")
		}
		var err error
		if site, _, err = PreviewNginxProxy(site, protected); err != nil {
			return result, err
		}
		if action == "proxy-remove" && site.Digest == "" {
			return result, errors.New("请刷新站点后再删除")
		}
		if action == "proxy-save" {
			if site.TLS != "off" {
				if err := ValidateNginxProxyPEM(site.Domain, pem); err != nil {
					return result, err
				}
				bundle = strings.ToLower(rand.Text())
			}
			_, config, err = renderNginxProxy(site, bundle)
			if err != nil {
				return result, err
			}
		}
	default:
		return result, errors.New("unsupported Nginx proxy operation")
	}
	if action == "proxy-list" {
		// List requests never transport TLS material or request elevated privileges.
		site = NginxProxy{}
	}
	if bundle == "" {
		pem = NginxProxyPEM{}
	}
	if err := ctx.Err(); err != nil {
		return result, err
	}
	payload, err := json.Marshal(map[string]any{"action": action, "site": site, "config": config, "bundle": bundle, "pem": pem})
	if err != nil {
		return result, err
	}
	script := nginxProbe + "\nprobe\n[ \"$package\" = apt ] || exit 92\nexec /usr/bin/python3 -I -c " + quote(nginxProxyHelper+"\nserve()\n")
	output, err := serviceRemote(ctx, p, script, string(payload))
	if err != nil {
		var exit remoteExitError
		if errors.As(err, &exit) {
			if exit.code == 92 {
				return result, errors.New("请先在宿主机安装 APT 版 Nginx")
			}
			return result, errors.New("无法运行 Nginx 配置助手，请检查宿主机 Python 3 和 SSH/sudo 权限")
		}
		return result, err
	}
	if json.Unmarshal([]byte(output), &result) != nil {
		return result, errors.New("无法读取宿主机返回的反向代理状态")
	}
	if result.Error != "" {
		return result, errors.New(result.Error)
	}
	return result, nil
}
