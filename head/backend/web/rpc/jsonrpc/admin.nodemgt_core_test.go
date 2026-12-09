package jsonrpc

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/nodemgt/models"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/pkg/rpc"
	"github.com/google/uuid"
)

func TestNodemgtReportedCoreVersions(t *testing.T) {
	at := time.Now().UTC()
	profiles := []models.CoreProfile{
		{Core: models.CoreXray, Version: "desired-upgrade", StatusJSON: `{"mode":"embedded","version":"v26.11.9"}`, ReportedAt: &at},
		{Core: models.CoreXray, StatusJSON: `{"mode":"upstream","version":"v26.11.9"}`, ReportedAt: &at},
		{Core: models.CoreSingBox, StatusJSON: `{"version":"v1.14.4"}`, ReportedAt: &at},
		{Core: models.CoreXray, Version: "not-reported", StatusJSON: `{"version":"not-reported"}`},
		{Core: models.CoreXray, StatusJSON: `broken`, ReportedAt: &at},
		{Core: models.CoreXray, StatusJSON: `{"version":" "}`, ReportedAt: &at},
	}
	if got := nodemgtReportedCoreVersions(profiles, models.CoreXray); got != "v26.11.9" {
		t.Fatalf("actual Xray version = %q", got)
	}
	if got := nodemgtReportedCoreVersions(profiles, models.CoreSingBox); got != "v1.14.4" {
		t.Fatalf("actual sing-box version = %q", got)
	}
	profiles = append(profiles, models.CoreProfile{Core: models.CoreXray, StatusJSON: `{"mode":"upstream","version":"v26.12.1"}`, ReportedAt: &at})
	if got := nodemgtReportedCoreVersions(profiles, models.CoreXray); got != "v26.11.9 / v26.12.1" {
		t.Fatalf("mixed versions = %q", got)
	}
	if got := nodemgtReportedCoreVersions(nil, models.CoreXray); got != "" {
		t.Fatalf("no reports must not invent a version: %q", got)
	}
}

func TestNodemgtDiagStatusUsesNodeReports(t *testing.T) {
	st := nodemgtST()
	node := "diag-" + uuid.NewString()
	other := "diag-" + uuid.NewString()
	t.Cleanup(func() {
		_ = st.DB().Where("node_uuid IN ?", []string{node, other}).Delete(&models.CoreProfile{}).Error
	})
	if err := st.SaveCoreStatus(node, json.RawMessage(`[{"core":"xray","mode":"embedded","version":"v26.11.9"},{"core":"sing-box","mode":"embedded","version":"v1.14.4"}]`)); err != nil {
		t.Fatal(err)
	}
	if err := st.SaveCoreStatus(other, json.RawMessage(`[{"core":"xray","mode":"upstream","version":"v26.12.1"}]`)); err != nil {
		t.Fatal(err)
	}
	read := func(target string) map[string]any {
		t.Helper()
		result, rpcErr := nodemgtDiagStatus(context.Background(), &rpc.JsonRpcRequest{Params: map[string]any{"node_uuid": target}})
		if rpcErr != nil {
			t.Fatalf("diag status failed: %+v", rpcErr)
		}
		return result.(map[string]any)
	}
	if got := read(node); got["xray_version"] != "v26.11.9" || got["singbox_version"] != "v1.14.4" {
		t.Fatalf("node versions = %#v", got)
	}
	if got := read(""); got["xray_version"] != "v26.11.9 / v26.12.1" {
		t.Fatalf("overview versions = %#v", got)
	}
	if got := read("unreported-" + uuid.NewString()); got["xray_version"] != "" || got["singbox_version"] != "" {
		t.Fatalf("unreported node must not have fixed versions: %#v", got)
	}
}
