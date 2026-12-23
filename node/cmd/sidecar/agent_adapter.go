package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net"
	"sync"

	pkg_flags "github.com/NodokaQwQ/EasyNetworkBuilder/node/cmd/flags"
	"github.com/NodokaQwQ/EasyNetworkBuilder/node/firewall"
	v2 "github.com/NodokaQwQ/EasyNetworkBuilder/node/protocol/v2"
)

var sidecarProtectionMu sync.Mutex

func firewallMethodKind(method string) (string, bool) {
	switch method {
	case v2.MethodAgentFirewallSnapshot:
		return v2.FirewallKindSnapshot, true
	case v2.MethodAgentFirewallApply:
		return v2.FirewallKindApply, true
	case v2.MethodAgentFirewallAdopt:
		return v2.FirewallKindAdopt, true
	case v2.MethodAgentFirewallInstall:
		return v2.FirewallKindInstall, true
	default:
		return "", false
	}
}

func protectionMethodKind(method string) (string, bool) {
	switch method {
	case v2.MethodAgentProtectionPrecheck:
		return v2.ProtectionKindPrecheck, true
	case v2.MethodAgentProtectionUpgrade:
		return v2.ProtectionKindUpgrade, true
	case v2.MethodAgentProtectionApplyConfig:
		return v2.ProtectionKindApplyConfig, true
	case v2.MethodAgentProtectionBan:
		return v2.ProtectionKindBan, true
	case v2.MethodAgentProtectionUnban:
		return v2.ProtectionKindUnban, true
	case v2.MethodAgentProtectionGroupSnapshot:
		return v2.ProtectionKindGroupSnapshot, true
	case v2.MethodAgentProtectionPreview:
		return v2.ProtectionKindPreview, true
	default:
		return "", false
	}
}

func handleAgentRequest(bridge *bridge, conn net.Conn, req request) bool {
	if _, ok := firewallMethodKind(req.Method); !ok {
		if _, ok := protectionMethodKind(req.Method); !ok {
			return false
		}
	}
	go func() {
		method, params := adaptAgentRequest(req.Method, req.Params)
		if method == "" {
			return
		}
		if err := bridge.writeResult(conn, req.ID, method, params); err != nil {
			log.Printf("sidecar write agent result %s: %v", method, err)
		}
	}()
	return true
}

func adaptAgentRequest(method string, raw json.RawMessage) (string, any) {
	if kind, ok := firewallMethodKind(method); ok {
		if !pkg_flags.PermissionAllowed("firewall") {
			return v2.MethodAgentFirewallResult, v2.FirewallResultParams{
				RequestID: requestID(raw),
				Kind:      kind,
				Status:    v2.FirewallStatusError,
				Error:     "remote control is disabled.",
			}
		}
		return v2.MethodAgentFirewallResult, adaptFirewallRequest(method, raw, kind)
	}
	if kind, ok := protectionMethodKind(method); ok {
		if !pkg_flags.PermissionAllowed("protection") {
			return v2.MethodAgentProtectionResult, v2.ProtectionResultParams{
				RequestID: requestID(raw),
				Kind:      kind,
				Status:    v2.ProtectionStatusError,
				Error:     "remote control is disabled.",
			}
		}
		return v2.MethodAgentProtectionResult, adaptProtectionRequest(method, raw, kind)
	}
	return "", nil
}

func adaptFirewallRequest(method string, raw json.RawMessage, kind string) v2.FirewallResultParams {
	bad := func(err error) v2.FirewallResultParams {
		return v2.FirewallResultParams{
			RequestID: requestID(raw),
			Kind:      kind,
			Status:    v2.FirewallStatusError,
			Error:     fmt.Sprintf("invalid params: %v", err),
		}
	}
	switch method {
	case v2.MethodAgentFirewallSnapshot:
		var p v2.FirewallSnapshotParams
		if err := v2.BindParams(raw, &p); err != nil {
			return bad(err)
		}
		return withFirewallRequest(firewall.Snapshot(), p.RequestID, kind)
	case v2.MethodAgentFirewallApply:
		var p v2.FirewallApplyParams
		if err := v2.BindParams(raw, &p); err != nil {
			return bad(err)
		}
		return withFirewallRequest(firewall.Apply(p.Intent, p.ListenHoles), p.RequestID, kind)
	case v2.MethodAgentFirewallAdopt:
		var p v2.FirewallAdoptParams
		if err := v2.BindParams(raw, &p); err != nil {
			return bad(err)
		}
		return withFirewallRequest(firewall.Adopt(p.Keys), p.RequestID, kind)
	case v2.MethodAgentFirewallInstall:
		var p v2.FirewallInstallParams
		if err := v2.BindParams(raw, &p); err != nil {
			return bad(err)
		}
		return withFirewallRequest(firewall.InstallNftables(), p.RequestID, kind)
	default:
		return bad(fmt.Errorf("unsupported firewall method %q", method))
	}
}

func adaptProtectionRequest(method string, raw json.RawMessage, kind string) v2.ProtectionResultParams {
	sidecarProtectionMu.Lock()
	defer sidecarProtectionMu.Unlock()

	bad := func(err error) v2.ProtectionResultParams {
		return v2.ProtectionResultParams{
			RequestID: requestID(raw),
			Kind:      kind,
			Status:    v2.ProtectionStatusError,
			Error:     fmt.Sprintf("invalid params: %v", err),
		}
	}
	switch method {
	case v2.MethodAgentProtectionPrecheck:
		var p v2.ProtectionRequest
		if err := v2.BindParams(raw, &p); err != nil {
			return bad(err)
		}
		return withProtectionRequest(firewall.ProtectionPrecheck(), p.RequestID, kind)
	case v2.MethodAgentProtectionUpgrade:
		var p v2.ProtectionUpgradeParams
		if err := v2.BindParams(raw, &p); err != nil {
			return bad(err)
		}
		return withProtectionRequest(firewall.ProtectionUpgrade(p.OpID), p.RequestID, kind)
	case v2.MethodAgentProtectionApplyConfig:
		var p v2.ProtectionApplyConfigParams
		if err := v2.BindParams(raw, &p); err != nil {
			return bad(err)
		}
		return withProtectionRequest(firewall.ApplyProtectionConfig(p.Config), p.RequestID, kind)
	case v2.MethodAgentProtectionBan:
		var p v2.ProtectionBanParams
		if err := v2.BindParams(raw, &p); err != nil {
			return bad(err)
		}
		return withProtectionRequest(firewall.ProtectionBan(p.Reason, p.ObservedRevision), p.RequestID, kind)
	case v2.MethodAgentProtectionUnban:
		var p v2.ProtectionUnbanParams
		if err := v2.BindParams(raw, &p); err != nil {
			return bad(err)
		}
		return withProtectionRequest(firewall.ProtectionUnban(p), p.RequestID, kind)
	case v2.MethodAgentProtectionGroupSnapshot:
		var p v2.ProtectionGroupSnapshotParams
		if err := v2.BindParams(raw, &p); err != nil {
			return bad(err)
		}
		return withProtectionRequest(firewall.ApplyProtectionGroupSnapshot(p.Snapshot), p.RequestID, kind)
	case v2.MethodAgentProtectionPreview:
		var p v2.ProtectionPreviewParams
		if err := v2.BindParams(raw, &p); err != nil {
			return bad(err)
		}
		return withProtectionRequest(firewall.ProtectionPreview(p), p.RequestID, kind)
	default:
		return bad(fmt.Errorf("unsupported protection method %q", method))
	}
}

func requestID(raw json.RawMessage) string {
	var p struct {
		RequestID string `json:"request_id"`
	}
	if json.Unmarshal(raw, &p) == nil {
		return p.RequestID
	}
	return ""
}

func withFirewallRequest(result v2.FirewallResultParams, requestID, kind string) v2.FirewallResultParams {
	result.RequestID = requestID
	if result.Kind == "" {
		result.Kind = kind
	}
	return result
}

func withProtectionRequest(result v2.ProtectionResultParams, requestID, kind string) v2.ProtectionResultParams {
	result.RequestID = requestID
	if result.Kind == "" {
		result.Kind = kind
	}
	return result
}

func (b *bridge) writeResult(conn net.Conn, id, method string, params any) error {
	raw, err := json.Marshal(params)
	if err != nil {
		return err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if conn == nil {
		conn = b.conn
	}
	if conn == nil {
		return nil
	}
	line, err := json.Marshal(response{ID: id, Method: method, Params: raw})
	if err != nil {
		return err
	}
	_, err = conn.Write(append(line, '\n'))
	return err
}
