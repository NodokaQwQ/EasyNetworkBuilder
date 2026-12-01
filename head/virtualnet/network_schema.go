package virtualnet

// Schema pinned to EasyTier v2.6.4 common/config.rs, common.proto and acl.proto.
// Upstream ignores unknown keys (and --check-config does not check their effect),
// so validate names AND types here. Errors contain schema paths, never values.
import (
	"crypto/ecdh"
	"encoding/base64"
	"errors"
	"fmt"
	"math"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
)

type configRule func(any) bool

func configString(v any) bool { s, ok := v.(string); return ok && !strings.ContainsRune(s, 0) }
func configBool(v any) bool   { _, ok := v.(bool); return ok }
func configInt(min, max int64) configRule {
	return func(v any) bool { n, ok := v.(int64); return ok && n >= min && n <= max }
}
func configText(check func(string) bool) configRule {
	return func(v any) bool { s, ok := v.(string); return ok && check(s) }
}
func configEnum(values ...string) configRule {
	return configText(func(s string) bool {
		for _, value := range values {
			if s == value {
				return true
			}
		}
		return false
	})
}
func configList(rule configRule) configRule {
	return func(v any) bool {
		list, ok := v.([]any)
		if !ok || len(list) > 1024 {
			return false
		}
		for _, item := range list {
			if !rule(item) {
				return false
			}
		}
		return true
	}
}
func configObject(fields map[string]configRule, required ...string) configRule {
	return func(v any) bool {
		m, ok := v.(map[string]any)
		if !ok {
			return false
		}
		for _, key := range required {
			if _, ok := m[key]; !ok {
				return false
			}
		}
		for key, value := range m {
			rule, ok := fields[key]
			if !ok || !rule(value) {
				return false
			}
		}
		return true
	}
}
func configPrefix(bits int, canonical bool) configRule {
	return configText(func(s string) bool {
		p, err := netip.ParsePrefix(s)
		return err == nil && p.Addr().BitLen() == bits && (!canonical || p == p.Masked())
	})
}
func configIP(v any) bool {
	s, ok := v.(string)
	if !ok {
		return false
	}
	a, err := netip.ParseAddr(s)
	return err == nil && a.Zone() == ""
}
func configSocket(v any) bool {
	s, ok := v.(string)
	if !ok {
		return false
	}
	a, err := netip.ParseAddrPort(s)
	return err == nil && a.Port() != 0 && a.Addr().Zone() == ""
}
func configKey(v any) bool {
	s, ok := v.(string)
	if !ok {
		return false
	}
	b, err := base64.StdEncoding.DecodeString(s)
	return err == nil && len(b) == 32
}

var networkFlagSchema = func() map[string]configRule {
	m := map[string]configRule{}
	for _, key := range strings.Fields(`enable_encryption enable_ipv6 latency_first enable_exit_node no_tun use_smoltcp disable_p2p relay_all_peer_rpc disable_udp_hole_punching multi_thread bind_device enable_kcp_proxy disable_kcp_input disable_relay_kcp proxy_forward_by_system accept_dns private_mode enable_quic_proxy disable_quic_input disable_relay_quic enable_relay_foreign_network_kcp enable_relay_foreign_network_quic disable_sym_hole_punching p2p_only disable_tcp_hole_punching lazy_p2p need_p2p disable_upnp disable_relay_data enable_udp_broadcast_relay`) {
		m[key] = configBool
	}
	for _, key := range strings.Fields(`dev_name relay_network_whitelist tld_dns_zone`) {
		m[key] = configString
	}
	m["default_protocol"] = configEnum("tcp", "udp", "ws", "wss", "quic", "faketcp")
	m["encryption_algorithm"] = configEnum("", "xor", "aes-gcm", "aes-256-gcm", "chacha20")
	for _, key := range strings.Fields(`mtu multi_thread_count quic_listen_port`) {
		m[key] = configInt(0, math.MaxUint32)
	}
	for _, key := range strings.Fields(`foreign_relay_bps_limit instance_recv_bps_limit`) {
		m[key] = configInt(0, math.MaxInt64)
	}
	m["data_compress_algo"] = configInt(0, 2)
	return m
}()

var networkACLSchema = func() configRule {
	strs := configList(configString)
	rule := configObject(map[string]configRule{
		"name": configString, "description": configString, "priority": configInt(0, 65535), "enabled": configBool,
		"protocol": configInt(0, 5), "ports": configList(configPortRange), "source_ports": configList(configPortRange),
		"source_ips": configList(configCIDROrIP), "destination_ips": configList(configCIDROrIP),
		"action": configInt(0, 2), "rate_limit": configInt(0, math.MaxUint32), "burst_limit": configInt(0, math.MaxUint32),
		"stateful": configBool, "source_groups": strs, "destination_groups": strs,
	})
	chain := configObject(map[string]configRule{"name": configString, "chain_type": configInt(0, 3), "description": configString, "enabled": configBool, "default_action": configInt(0, 2), "rules": configList(rule)})
	group := configObject(map[string]configRule{"members": strs, "declares": configList(configObject(map[string]configRule{"group_name": configString, "group_secret": configString}, "group_name", "group_secret"))})
	return configObject(map[string]configRule{"acl_v1": configObject(map[string]configRule{"chains": configList(chain), "group": group})})
}()

func configCIDROrIP(v any) bool {
	if configIP(v) {
		return true
	}
	s, ok := v.(string)
	if !ok {
		return false
	}
	_, err := netip.ParsePrefix(s)
	return err == nil
}
func configPortRange(v any) bool {
	s, ok := v.(string)
	if !ok {
		return false
	}
	parts := strings.Split(s, "-")
	if len(parts) > 2 {
		return false
	}
	last := 0
	for _, part := range parts {
		n, err := strconv.Atoi(part)
		if err != nil || n < 1 || n > 65535 || n < last {
			return false
		}
		last = n
	}
	return true
}

func networkSchema(doc map[string]any) error {
	strs := configList(configString)
	peer := configObject(map[string]configRule{"uri": configText(validatePeerURI), "peer_public_key": configKey}, "uri")
	fields := map[string]configRule{
		"instance_id": configString, "instance_name": configString, "hostname": configString,
		"ipv4": configText(func(s string) bool {
			a, e := netip.ParseAddr(s)
			return e == nil && a.Is4() || configPrefix(32, false)(s)
		}),
		"ipv6": configPrefix(128, false), "dhcp": configBool,
		"ipv6_public_addr_provider": configBool, "ipv6_public_addr_auto": configBool, "ipv6_public_addr_prefix": configPrefix(128, true),
		"listeners": configList(configText(validateListenerURI)), "mapped_listeners": configList(configText(validatePeerURI)),
		"network_identity": configObject(map[string]configRule{"network_name": configString, "network_secret": configString}),
		"peer":             configList(peer), "flags": configObject(networkFlagSchema), "acl": networkACLSchema,
		"routes": configList(configPrefix(32, true)), "exit_nodes": configList(configIP),
		"tcp_whitelist": configList(configPortRange), "udp_whitelist": configList(configPortRange), "stun_servers": strs, "stun_servers_v6": strs,
		"proxy_network":     configList(configObject(map[string]configRule{"cidr": configPrefix(32, true), "mapped_cidr": configPrefix(32, true), "allow": configList(configEnum("tcp", "udp", "icmp"))}, "cidr")),
		"vpn_portal_config": configObject(map[string]configRule{"client_cidr": configPrefix(32, true), "wireguard_listen": configSocket}, "client_cidr", "wireguard_listen"),
		"socks5_proxy": configText(func(s string) bool {
			u, err := url.Parse(s)
			return err == nil && u.Scheme == "socks5" && configSocket(u.Host) && u.User == nil && u.Path == "" && u.RawQuery == "" && u.Fragment == ""
		}),
		"port_forward": configList(configObject(map[string]configRule{"bind_addr": configSocket, "dst_addr": configSocket, "proto": configEnum("tcp", "udp")}, "bind_addr", "dst_addr", "proto")),
		"secure_mode":  configObject(map[string]configRule{"enabled": configBool, "local_private_key": configText(func(s string) bool { return s == HiddenPrivateKey || configKey(s) }), "local_public_key": configKey}),
		"source":       configObject(map[string]configRule{"source": configEnum("user", "webhook")}, "source"),
	}
	for key, value := range doc {
		rule, ok := fields[key]
		if !ok {
			return errors.New("unsupported EasyTier field (manual_routes must be routes); netns, credential_file and logging/RPC paths require a different container layout")
		}
		if !rule(value) {
			return fmt.Errorf("invalid EasyTier %s: unknown nested field, wrong type or invalid value (details hidden)", key)
		}
	}
	if proxies, ok := doc["proxy_network"].([]any); ok {
		for _, entry := range proxies {
			p := entry.(map[string]any)
			if mapped, ok := p["mapped_cidr"].(string); ok {
				a, _ := netip.ParsePrefix(p["cidr"].(string))
				b, _ := netip.ParsePrefix(mapped)
				if a.Bits() != b.Bits() {
					return errors.New("proxy_network mapped_cidr must have the same prefix length")
				}
			}
		}
	}
	if secure, ok := doc["secure_mode"].(map[string]any); ok {
		private, _ := secure["local_private_key"].(string)
		if _, public := secure["local_public_key"]; public && private == "" && secure["enabled"] == true {
			return errors.New("secure_mode public key requires its matching private key")
		}
		if private != "" && private != HiddenPrivateKey {
			b, _ := base64.StdEncoding.DecodeString(private)
			key, err := ecdh.X25519().NewPrivateKey(b)
			if err != nil || secure["local_public_key"] != base64.StdEncoding.EncodeToString(key.PublicKey().Bytes()) {
				return errors.New("secure_mode requires a matching X25519 public/private key pair")
			}
		}
	}
	return nil
}

// Listening on unspecified addresses is normal; peer destinations may not do so.
func validateListenerURI(s string) bool {
	u, err := url.Parse(s)
	if err != nil {
		return false
	}
	if u.Hostname() == "0.0.0.0" || u.Hostname() == "::" {
		u.Host = strings.Replace(u.Host, u.Hostname(), "127.0.0.1", 1)
		if strings.HasPrefix(u.Host, "[") {
			u.Host = "127.0.0.1:" + u.Port()
		}
		return validatePeerURI(u.String())
	}
	return validatePeerURI(s)
}
