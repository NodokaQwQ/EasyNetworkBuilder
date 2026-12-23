package main

import (
	"bufio"
	"encoding/json"
	"net"
	"testing"

	pkg_flags "github.com/NodokaQwQ/EasyNetworkBuilder/node/cmd/flags"
	v2 "github.com/NodokaQwQ/EasyNetworkBuilder/node/protocol/v2"
)

func TestAdaptAgentRequestPermissionResult(t *testing.T) {
	previous := pkg_flags.GlobalConfig
	t.Cleanup(func() { pkg_flags.GlobalConfig = previous })
	pkg_flags.GlobalConfig = &pkg_flags.Config{}

	tests := []struct {
		method string
		kind   string
		want   string
	}{
		{v2.MethodAgentFirewallSnapshot, v2.FirewallKindSnapshot, v2.MethodAgentFirewallResult},
		{v2.MethodAgentFirewallApply, v2.FirewallKindApply, v2.MethodAgentFirewallResult},
		{v2.MethodAgentFirewallAdopt, v2.FirewallKindAdopt, v2.MethodAgentFirewallResult},
		{v2.MethodAgentFirewallInstall, v2.FirewallKindInstall, v2.MethodAgentFirewallResult},
		{v2.MethodAgentProtectionPrecheck, v2.ProtectionKindPrecheck, v2.MethodAgentProtectionResult},
		{v2.MethodAgentProtectionUpgrade, v2.ProtectionKindUpgrade, v2.MethodAgentProtectionResult},
		{v2.MethodAgentProtectionApplyConfig, v2.ProtectionKindApplyConfig, v2.MethodAgentProtectionResult},
		{v2.MethodAgentProtectionBan, v2.ProtectionKindBan, v2.MethodAgentProtectionResult},
		{v2.MethodAgentProtectionUnban, v2.ProtectionKindUnban, v2.MethodAgentProtectionResult},
		{v2.MethodAgentProtectionGroupSnapshot, v2.ProtectionKindGroupSnapshot, v2.MethodAgentProtectionResult},
		{v2.MethodAgentProtectionPreview, v2.ProtectionKindPreview, v2.MethodAgentProtectionResult},
	}
	for _, test := range tests {
		method, raw := adaptAgentRequest(test.method, json.RawMessage(`{"request_id":"request-1"}`))
		if method != test.want {
			t.Fatalf("%s result method = %q, want %q", test.method, method, test.want)
		}
		var got struct {
			RequestID string `json:"request_id"`
			Kind      string `json:"kind"`
			Status    string `json:"status"`
			Error     string `json:"error"`
		}
		encoded, err := json.Marshal(raw)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(encoded, &got); err != nil {
			t.Fatal(err)
		}
		if got.RequestID != "request-1" || got.Kind != test.kind || got.Status != v2.FirewallStatusError || got.Error == "" {
			t.Fatalf("%s error result = %+v", test.method, got)
		}
	}
}

func TestAdaptAgentRequestBindsParams(t *testing.T) {
	previous := pkg_flags.GlobalConfig
	t.Cleanup(func() { pkg_flags.GlobalConfig = previous })
	pkg_flags.GlobalConfig = &pkg_flags.Config{RemoteControlEnabled: true, RemotePermissions: "firewall"}

	method, raw := adaptAgentRequest(v2.MethodAgentFirewallApply, json.RawMessage(`{"request_id":"fw-1","intent":"invalid"}`))
	if method != v2.MethodAgentFirewallResult {
		t.Fatalf("result method = %q", method)
	}
	got := raw.(v2.FirewallResultParams)
	if got.RequestID != "fw-1" || got.Kind != v2.FirewallKindApply || got.Status != v2.FirewallStatusError || got.Error == "" {
		t.Fatalf("firewall bind error = %+v", got)
	}

	pkg_flags.GlobalConfig.RemotePermissions = "protection"
	method, raw = adaptAgentRequest(v2.MethodAgentProtectionUnban, json.RawMessage(`{"request_id":"prot-1","ip":"not-an-ip"}`))
	if method != v2.MethodAgentProtectionResult {
		t.Fatalf("result method = %q", method)
	}
	protection := raw.(v2.ProtectionResultParams)
	if protection.RequestID != "prot-1" || protection.Kind != v2.ProtectionKindUnban || protection.Status != v2.ProtectionStatusError || protection.Error != "invalid ip" {
		t.Fatalf("protection result = %+v", protection)
	}
}

func TestHandleAgentRequestWritesV2Result(t *testing.T) {
	previous := pkg_flags.GlobalConfig
	t.Cleanup(func() { pkg_flags.GlobalConfig = previous })
	pkg_flags.GlobalConfig = &pkg_flags.Config{}

	server, client := net.Pipe()
	t.Cleanup(func() {
		_ = server.Close()
		_ = client.Close()
	})
	bridge := &bridge{pending: map[string]string{}}
	if !handleAgentRequest(bridge, server, request{
		ID:     "rpc-1",
		Method: v2.MethodAgentFirewallSnapshot,
		Params: json.RawMessage(`{"request_id":"fw-1"}`),
	}) {
		t.Fatal("firewall request was not handled")
	}

	line, err := bufio.NewReader(client).ReadBytes('\n')
	if err != nil {
		t.Fatal(err)
	}
	var got response
	if err := json.Unmarshal(line, &got); err != nil {
		t.Fatal(err)
	}
	if got.ID != "rpc-1" || got.Method != v2.MethodAgentFirewallResult {
		t.Fatalf("response envelope = %+v", got)
	}
	var params v2.FirewallResultParams
	if err := json.Unmarshal(got.Params, &params); err != nil {
		t.Fatal(err)
	}
	if params.RequestID != "fw-1" || params.Kind != v2.FirewallKindSnapshot || params.Status != v2.FirewallStatusError || params.Error == "" {
		t.Fatalf("response params = %+v", params)
	}
}
