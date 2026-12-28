package jsonrpc

import (
	"context"
	"errors"
	"time"

	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/database/accounts"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/database/dbcore"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/pkg/rpc"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/virtualnet"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/web/api/remote"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/web/remotectl"
)

func init() {
	reg("services.nginx_config", servicesNginxConfig, "Synchronize and edit host Nginx sources")
}

func servicesNginxConfig(ctx context.Context, req *rpc.JsonRpcRequest) (any, *rpc.JsonRpcError) {
	if e := denyAPIKey(ctx); e != nil {
		return nil, e
	}
	if !remote.RemoteManagementEnabled() {
		return nil, virtualnetError(errors.New("站点未启用远程管理"))
	}
	var in struct {
		virtualnetHostAuth
		virtualnet.NginxConfigRequest
		ProfileID string `json:"profile_id"`
		Minutes   int    `json:"minutes"`
		Confirmed bool   `json:"confirmed"`
	}
	if req.BindParams(&in) != nil {
		return nil, virtualnetError(errors.New("无效的 Nginx 配置请求"))
	}
	switch in.Action {
	case "list", "sync":
	case "read", "save", "schedule":
		if !in.Confirmed {
			return nil, virtualnetError(errors.New("请确认操作"))
		}
	default:
		return nil, virtualnetError(errors.New("不支持的 Nginx 配置操作"))
	}
	meta := rpc.MetaFromContext(ctx)
	if !accounts.SessionStillValid(meta.Principal.UserUUID, meta.SessionToken) {
		return nil, virtualnetError(errors.New("session expired"))
	}
	epoch := accounts.UserSecurityEpoch(meta.Principal.UserUUID)
	db := dbcore.GetDBInstance()
	p, err := virtualnet.CanonicalServiceProfile(db, in.ProfileID)
	if err != nil || p.PeerID != in.ProfileID {
		return nil, virtualnetError(errors.New("请选择已配置的服务器"))
	}
	result := map[string]any{}
	fail := func(err error) (any, *rpc.JsonRpcError) {
		result["error"] = err.Error()
		return result, nil
	}
	if in.Action == "list" {
		state, err := virtualnet.LoadNginxSync(db, p)
		if err != nil {
			return fail(err)
		}
		result["sync"] = state
		return result, nil
	}
	result, err = authorizeHostGrant(ctx, in.virtualnetHostAuth, remotectl.ScopeNginx)
	if err != nil {
		return nil, virtualnetError(err)
	}
	unlock, err := virtualnet.LockServiceHost(p.PeerID)
	if err != nil {
		return fail(err)
	}
	defer unlock()
	state, err := virtualnet.LoadNginxSync(db, p)
	if err != nil {
		return fail(err)
	}
	result["sync"] = state
	previousHost := state.PanelHost
	if state.PanelHost == "" {
		state.PanelHost = meta.RequestHost
	}
	if in.Action == "schedule" {
		if in.Minutes < 0 || in.Minutes > 1440 {
			return fail(errors.New("同步间隔须为 1–1440 分钟，0 表示关闭"))
		}
		if in.Minutes > 0 && (state.SyncedAt == nil || !p.CredentialsPresent() || (!p.Sudo && p.Username != "root")) {
			return fail(errors.New("请先成功同步一次，再开启定期同步"))
		}
		state.Minutes = in.Minutes
		if err := virtualnet.SaveNginxSync(db, state); err != nil {
			return fail(err)
		}
		virtualnetAudit(ctx, "save host Nginx sync schedule", p.PeerID)
		result["sync"] = state
		return result, nil
	}
	if in.Action == "read" && !meta.RequestHTTPS {
		return fail(errors.New("请通过 HTTPS 打开控制台后再读取 Nginx 源码"))
	}
	if in.Action == "save" && in.Content != nil && !meta.RequestHTTPS {
		return fail(errors.New("请通过 HTTPS 打开控制台后再保存 Nginx 源码"))
	}
	if in.Action != "sync" {
		found := false
		for _, file := range state.Files {
			if file.Path == in.Path && file.Digest == in.Digest {
				found = true
				break
			}
		}
		if !found {
			return fail(errors.New("配置已变化，请重新同步后编辑"))
		}
		virtualnetAudit(ctx, "host Nginx config "+in.Action, p.PeerID)
	}
	in.Protected, err = virtualnet.NginxProtectedDomains(db, p.PeerID, meta.RequestHost)
	if err != nil {
		return fail(err)
	}
	if previousHost != "" && previousHost != meta.RequestHost {
		extra, err := virtualnet.NginxProtectedDomains(db, p.PeerID, previousHost)
		if err != nil {
			return fail(err)
		}
		in.Protected = append(in.Protected, extra...)
	}
	allowed := func() bool {
		current, err := virtualnet.CanonicalServiceProfile(db, p.PeerID)
		return err == nil && current == p && remote.RemoteManagementEnabled() &&
			accounts.UserSecurityEpoch(meta.Principal.UserUUID) == epoch &&
			accounts.SessionStillValid(meta.Principal.UserUUID, meta.SessionToken)
	}
	var out virtualnet.NginxConfigResult
	err = withHostNginx(ctx, p, 95*time.Second, allowed, func(ctx context.Context, dial virtualnet.Profile) error {
		var err error
		out, err = virtualnet.NginxConfigOperation(ctx, dial, in.NginxConfigRequest)
		return err
	})
	if in.Action == "sync" || in.Action == "save" {
		state.Record(out.Files, err)
		if dbErr := virtualnet.SaveNginxSync(db, state); dbErr != nil {
			return fail(errors.New("无法保存同步状态，请重新同步确认宿主机配置"))
		}
		result["sync"] = state
	}
	if err != nil {
		return fail(err)
	}
	if in.Action == "read" {
		result["content"] = out.Content
	}
	return result, nil
}
