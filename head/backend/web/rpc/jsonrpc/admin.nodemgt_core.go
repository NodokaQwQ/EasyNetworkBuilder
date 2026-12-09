package jsonrpc

import (
	"context"
	"encoding/json"
	"sort"
	"strings"
	"time"

	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/database/clients"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/nodemgt/control"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/nodemgt/models"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/pkg/rpc"
	agent_runtime "github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/web/agent"
)

// Summarize the last actual versions reported by Nodes, not saved upgrade
// targets or Head build constants. Different Nodes may use different versions.
func nodemgtReportedCoreVersions(profiles []models.CoreProfile, core string) string {
	versions := map[string]bool{}
	for _, profile := range profiles {
		if profile.Core != core || profile.ReportedAt == nil {
			continue
		}
		var report struct {
			Version string `json:"version"`
		}
		if json.Unmarshal([]byte(profile.StatusJSON), &report) != nil {
			continue
		}
		if version := strings.TrimSpace(report.Version); version != "" {
			versions[version] = true
		}
	}
	values := make([]string, 0, len(versions))
	for version := range versions {
		values = append(values, version)
	}
	sort.Strings(values)
	return strings.Join(values, " / ")
}

func init() {
	reg("nodemgt.core.list", nodemgtCoreList, "Read saved and reported proxy core modes")
	reg("nodemgt.core.releases", nodemgtCoreReleases, "Read official paginated core releases")
	reg("nodemgt.core.configure", nodemgtCoreConfigure, "Explicitly switch/upgrade/downgrade a proxy core")
	reg("nodemgt.core.check", nodemgtCoreCheck, "Request latest-version detection from Node")
}

func nodemgtCoreList(ctx context.Context, req *rpc.JsonRpcRequest) (any, *rpc.JsonRpcError) {
	if e := denyAPIKey(ctx); e != nil {
		return nil, e
	}
	var p struct {
		NodeUUID string `json:"node_uuid"`
	}
	if err := req.BindParams(&p); err != nil {
		return nil, nodemgtErr(err)
	}
	rows, err := nodemgtST().CoreProfiles(p.NodeUUID)
	if err != nil {
		return nil, nodemgtErr(err)
	}
	views := []map[string]any{}
	for _, r := range rows {
		var status any
		if r.StatusJSON != "" {
			_ = json.Unmarshal([]byte(r.StatusJSON), &status)
		}
		v := map[string]any{"node_uuid": r.NodeUUID, "core": r.Core, "mode": r.Mode, "version": r.Version, "auto_upgrade": r.AutoUpgrade, "reported": status, "reported_at": r.ReportedAt}
		if r.OperationID != "" {
			if cmd, e := nodemgtST().GetCommand(r.OperationID); e == nil {
				v["delivery"] = nodemgtCommandView(*cmd)
			}
		}
		views = append(views, v)
	}
	return views, nil
}

func nodemgtCoreReleases(ctx context.Context, req *rpc.JsonRpcRequest) (any, *rpc.JsonRpcError) {
	if e := denyAPIKey(ctx); e != nil {
		return nil, e
	}
	var p struct {
		Core  string `json:"core"`
		Page  int    `json:"page"`
		Force bool   `json:"force"`
	}
	if err := req.BindParams(&p); err != nil {
		return nil, nodemgtErr(err)
	}
	if p.Page == 0 {
		p.Page = 1
	}
	rows, at, err := control.OfficialCoreReleases(ctx, p.Core, p.Page, p.Force)
	if err != nil {
		return nil, nodemgtErr(err)
	}
	return map[string]any{"releases": rows, "checked_at": at, "page": p.Page, "has_more": len(rows) == 30}, nil
}

func nodemgtCoreConfigure(ctx context.Context, req *rpc.JsonRpcRequest) (any, *rpc.JsonRpcError) {
	if e := denyAPIKey(ctx); e != nil {
		return nil, e
	}
	var p struct {
		NodeUUID    string `json:"node_uuid"`
		Core        string `json:"core"`
		Mode        string `json:"mode"`
		Version     string `json:"version"`
		AutoUpgrade bool   `json:"auto_upgrade"`
		Confirmed   bool   `json:"confirmed"`
		Grant       string `json:"grant"`
		PageID      string `json:"page_id"`
	}
	if err := req.BindParams(&p); err != nil {
		return nil, nodemgtErr(err)
	}
	if !p.Confirmed || p.NodeUUID == "" || (p.Core != "xray" && p.Core != "sing-box") || (p.Mode != "embedded" && p.Mode != "upstream") || p.Mode == "upstream" && (!control.CoreVersionPattern.MatchString(p.Version) || len(p.Version) >= 80) {
		return nil, rpc.MakeError(rpc.InvalidParams, "explicit mode, version and degradation/downtime confirmation required", nil)
	}
	if _, err := clients.GetClientByUUID(p.NodeUUID); err != nil {
		return nil, nodemgtErr(err)
	}
	if !agent_runtime.IsAgentOnline(p.NodeUUID) {
		return nil, rpc.MakeError(rpc.InvalidParams, "Node must be online", nil)
	}
	rows, err := nodemgtST().CoreProfiles(p.NodeUUID)
	if err != nil {
		return nil, nodemgtErr(err)
	}
	var reported struct {
		Version string `json:"version"`
		Mode    string `json:"mode"`
	}
	supported := false
	for _, r := range rows {
		if r.Core == p.Core && r.ReportedAt != nil && time.Since(*r.ReportedAt) < 3*time.Minute {
			supported = true
			_ = json.Unmarshal([]byte(r.StatusJSON), &reported)
		}
	}
	if !supported {
		return nil, rpc.MakeError(rpc.InvalidParams, "Node does not report switchable core support; update Node first", nil)
	}
	// Any manual version change pauses automatic upgrades. Users can explicitly
	// re-enable it in a separate save after pinning the target version.
	if p.Mode == "embedded" {
		p.Version = ""
		p.AutoUpgrade = false
	} else if reported.Mode == "upstream" && p.Version != reported.Version {
		p.AutoUpgrade = false
	}
	meta := rpc.MetaFromContext(ctx)
	expires, epoch, e := consumeScheduledExecGrant(meta, p.Grant, p.PageID)
	if e != nil {
		return nil, e
	}
	result := map[string]any{}
	body, _ := json.Marshal(map[string]any{"core": p.Core, "mode": p.Mode, "version": p.Version, "auto_upgrade": p.AutoUpgrade})
	cmd := &models.ControlCommand{NodeUUID: p.NodeUUID, Kind: "coreConfigure", PayloadJSON: string(body)}
	err = nodemgtST().SaveCoreCommand(models.CoreProfile{NodeUUID: p.NodeUUID, Core: p.Core, Mode: p.Mode, Version: p.Version, AutoUpgrade: p.AutoUpgrade}, cmd)
	if err != nil {
		result["error"] = err.Error()
	} else {
		_ = control.PushPending(nodemgtST(), p.NodeUUID)
		result["operation_id"] = cmd.OperationID
		result["status"] = "saved"
		_ = nodemgtAudit(ctx, nodemgtST(), "nodemgt.core.configure", p.NodeUUID, strings.Join([]string{p.Core, p.Mode, p.Version}, " "))
	}
	return grantPayload(meta.Principal.UserUUID, meta.SessionToken, p.PageID, expires, epoch, result), nil
}

func nodemgtCoreCheck(ctx context.Context, req *rpc.JsonRpcRequest) (any, *rpc.JsonRpcError) {
	if e := denyAPIKey(ctx); e != nil {
		return nil, e
	}
	var p struct {
		NodeUUID string `json:"node_uuid"`
	}
	if err := req.BindParams(&p); err != nil {
		return nil, nodemgtErr(err)
	}
	if _, err := clients.GetClientByUUID(p.NodeUUID); err != nil {
		return nil, nodemgtErr(err)
	}
	if !agent_runtime.IsAgentOnline(p.NodeUUID) {
		return nil, rpc.MakeError(rpc.InvalidParams, "Node must be online", nil)
	}
	cmd := &models.ControlCommand{NodeUUID: p.NodeUUID, Kind: "coreCheck", PayloadJSON: "{}"}
	if err := nodemgtST().EnqueueCommand(cmd); err != nil {
		return nil, nodemgtErr(err)
	}
	_ = control.PushPending(nodemgtST(), p.NodeUUID)
	return map[string]any{"operation_id": cmd.OperationID, "status": "saved"}, nil
}
