package virtualnet

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

type managedListener struct {
	URI       string
	Port      int
	Transport string
}

// Keep the host plan scalar/comparable: deployment confirmation binds every
// port, and old database rows have optional protocols disabled (zero).
func managedListenerPlan(h NetworkHost) ([]managedListener, error) {
	if h.ListenPort < 1 || h.ListenPort > 65535 || h.RPCPort < 1 || h.RPCPort > 65535 {
		return nil, errors.New("valid listener and RPC ports required")
	}
	var plan []managedListener
	used := map[string]bool{}
	for _, spec := range []struct {
		scheme, transport string
		port              int
	}{
		{"tcp", "tcp", h.ListenPort}, {"udp", "udp", h.ListenPort},
		{"ws", "tcp", h.WSPort}, {"wss", "tcp", h.WSSPort},
		{"quic", "udp", h.QUICPort}, {"faketcp", "tcp", h.FakeTCPPort},
	} {
		if spec.port == 0 {
			continue
		}
		key := fmt.Sprintf("%d/%s", spec.port, spec.transport)
		if spec.port < 1 || spec.port > 65535 || spec.port == h.RPCPort || used[key] {
			return nil, errors.New("listener ports must be 1–65535 (optional ports: 0 disables), distinct from RPC and other listeners on the same transport")
		}
		used[key] = true
		uri := fmt.Sprintf("%s://0.0.0.0:%d", spec.scheme, spec.port)
		if spec.scheme == "ws" || spec.scheme == "wss" {
			uri += "/"
		}
		plan = append(plan, managedListener{uri, spec.port, spec.transport})
	}
	return plan, nil
}

// ManagedListeners is shared by deployment generation and confirmation UI.
func ManagedListeners(h NetworkHost) ([]string, error) {
	plan, err := managedListenerPlan(h)
	if err != nil {
		return nil, err
	}
	var uris []string
	for _, listener := range plan {
		uris = append(uris, listener.URI)
	}
	return uris, nil
}

func managedPortWords(h NetworkHost) string {
	// All callers validate the plan before executing scripts. Keep interpolation
	// integer-only, including on invalid input, and check both transports remotely.
	ports := []string{strconv.Itoa(h.ListenPort), strconv.Itoa(h.RPCPort)}
	for _, port := range []int{h.WSPort, h.WSSPort, h.QUICPort, h.FakeTCPPort} {
		if port != 0 {
			ports = append(ports, strconv.Itoa(port))
		}
	}
	return strings.Join(ports, " ")
}

func listenerFirewallScript(h NetworkHost) (string, error) {
	plan, err := managedListenerPlan(h)
	if err != nil {
		return "", err
	}
	ufw, firewalld := "", ""
	for _, listener := range plan {
		port := fmt.Sprintf("%d/%s", listener.Port, listener.Transport)
		ufw += "  ufw allow " + port + " comment 'ENB EasyTier'\n"
		firewalld += "  firewall-cmd --add-port=" + port + "\n  firewall-cmd --permanent --add-port=" + port + "\n"
	}
	// Never enable a disabled firewall or alter SSH/default policy.
	return "\nif command -v ufw >/dev/null && ufw status | grep -q '^Status: active'; then\n" + ufw +
		"elif command -v firewall-cmd >/dev/null && firewall-cmd --state >/dev/null 2>&1; then\n" + firewalld + "else\n  exit 1\nfi\n", nil
}
