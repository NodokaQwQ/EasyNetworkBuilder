package virtualnet

import (
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"sort"
	"strconv"
	"strings"
)

type plannedListener struct {
	Scheme, Transport string
	Port              int
}

func plannedListeners(h NetworkHost) ([]plannedListener, error) {
	list := []plannedListener{{"tcp", "tcp", h.ListenPort}, {"udp", "udp", h.ListenPort}}
	for _, l := range []plannedListener{{"ws", "tcp", h.WSPort}, {"wss", "tcp", h.WSSPort}, {"quic", "udp", h.QUICPort}, {"faketcp", "tcp", h.FakeTCPPort}} {
		if l.Port != 0 {
			list = append(list, l)
		}
	}
	seen := map[string]bool{}
	if h.RPCPort < 1 || h.RPCPort > 65535 {
		return nil, errors.New("invalid private RPC port")
	}
	for _, l := range list {
		key := fmt.Sprintf("%s/%d", l.Transport, l.Port)
		if l.Port < 1 || l.Port > 65535 || l.Port == h.RPCPort || seen[key] {
			return nil, errors.New("listener ports must be 1–65535, unique per transport and distinct from RPC")
		}
		seen[key] = true
	}
	return list, nil
}

// ManagedListeners is shared by deployment generation and confirmation UI.
func ManagedListeners(h NetworkHost) ([]string, error) {
	list, err := plannedListeners(h)
	if err != nil {
		return nil, err
	}
	listeners := []string{}
	for _, l := range list {
		uri := fmt.Sprintf("%s://0.0.0.0:%d", l.Scheme, l.Port)
		if l.Scheme == "ws" || l.Scheme == "wss" {
			uri += "/"
		}
		listeners = append(listeners, uri)
	}
	return listeners, nil
}

func plannedPortNumbers(h NetworkHost) string {
	list, err := plannedListeners(h)
	if err != nil {
		return "0"
	} // callers validate before connecting
	seen := map[int]bool{h.RPCPort: true}
	for _, l := range list {
		seen[l.Port] = true
	}
	ports := []int{}
	for port := range seen {
		ports = append(ports, port)
	}
	sort.Ints(ports)
	text := []string{}
	for _, port := range ports {
		text = append(text, strconv.Itoa(port))
	}
	return strings.Join(text, " ")
}

func validPlannedListener(s string, h NetworkHost) bool {
	list, err := plannedListeners(h)
	if err != nil {
		return false
	}
	for _, l := range list {
		if strings.TrimSuffix(s, "/") == fmt.Sprintf("%s://0.0.0.0:%d", l.Scheme, l.Port) {
			return true
		}
	}
	return false
}

// Extra services can intentionally expose ports, but must not collide with the
// private RPC or tunnel listeners. Firewall changes remain a separate action.
func validateServicePorts(doc map[string]any, h NetworkHost) error {
	list, err := plannedListeners(h)
	if err != nil {
		return err
	}
	seen := map[string]bool{fmt.Sprintf("tcp/%d", h.RPCPort): true, fmt.Sprintf("udp/%d", h.RPCPort): true}
	for _, l := range list {
		seen[fmt.Sprintf("%s/%d", l.Transport, l.Port)] = true
	}
	add := func(socket, proto string) error {
		a, err := netip.ParseAddrPort(socket)
		if err != nil {
			return errors.New("invalid service bind address")
		}
		key := fmt.Sprintf("%s/%d", proto, a.Port())
		if seen[key] {
			return errors.New("service bind port conflicts with RPC, a listener or another service")
		}
		seen[key] = true
		return nil
	}
	if vpn, ok := doc["vpn_portal_config"].(map[string]any); ok {
		if err := add(vpn["wireguard_listen"].(string), "udp"); err != nil {
			return err
		}
	}
	if socks, ok := doc["socks5_proxy"].(string); ok {
		u, _ := url.Parse(socks)
		if err := add(u.Host, "tcp"); err != nil {
			return err
		}
	}
	if forwards, ok := doc["port_forward"].([]any); ok {
		for _, entry := range forwards {
			f := entry.(map[string]any)
			if err := add(f["bind_addr"].(string), f["proto"].(string)); err != nil {
				return err
			}
		}
	}
	return nil
}

func rejectHiddenCredentials(doc map[string]any) error {
	if secure, ok := doc["secure_mode"].(map[string]any); ok && secure["local_private_key"] == HiddenPrivateKey {
		return errors.New("restore the masked private key from the current configuration first")
	}
	for _, group := range aclGroups(doc) {
		if group["group_secret"] == HiddenGroupSecret {
			return errors.New("restore masked ACL group secrets first")
		}
	}
	return nil
}

func prepareDeploymentTemplate(doc map[string]any) {
	// Per-instance identity must NEVER be cloned to new members. Upstream creates
	// a new keypair when enabled without keys; peer public keys are still retained.
	if secure, ok := doc["secure_mode"].(map[string]any); ok {
		delete(secure, "local_private_key")
		delete(secure, "local_public_key")
	}
}
