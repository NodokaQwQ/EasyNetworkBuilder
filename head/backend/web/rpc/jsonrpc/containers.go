package jsonrpc

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/database/accounts"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/database/clients"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/database/dbcore"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/pkg/community"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/pkg/releasefeed"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/pkg/rpc"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/virtualnet"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/web/api/remote"
)

func init() {
	reg("containers.operation", containersOperation, "Session-authorized container cards and guarded Docker operations through Node")
	reg("containers.catalog", containersCatalog, "ENB community Compose applications")
}

func containersCatalog(ctx context.Context, req *rpc.JsonRpcRequest) (any, *rpc.JsonRpcError) {
	if e := denyAPIKey(ctx); e != nil {
		return nil, e
	}
	var in struct {
		Refresh bool `json:"refresh"`
	}
	if err := req.BindParams(&in); err != nil {
		return nil, virtualnetError(err)
	}
	catalog, err := community.Fetch(ctx, in.Refresh)
	if err != nil {
		return nil, virtualnetError(err)
	}
	return catalog, nil
}

func containerNeedsReauth(action string, payload map[string]any) bool {
	switch action {
	case "inventory", "resources", "container-stats", "container-logs", "container-start", "container-stop", "container-restart", "container-pause", "container-unpause", "container-remove", "container-configure", "container-compose-read", "container-compose-fields", "container-compose-validate", "container-compose-apply":
		return false
	case "metadata":
		protected, changing := payload["protected"].(bool)
		return changing && !protected
	default:
		return true
	}
}

func containersOperation(ctx context.Context, req *rpc.JsonRpcRequest) (any, *rpc.JsonRpcError) {
	if e := denyAPIKey(ctx); e != nil {
		return nil, e
	}
	var in struct {
		virtualnetHostAuth
		ProfileID string          `json:"profile_id"`
		NodeUUID  string          `json:"node_uuid"`
		Action    string          `json:"action"`
		Payload   json.RawMessage `json:"payload"`
		Confirmed bool            `json:"confirmed"`
	}
	if req.BindParams(&in) != nil {
		return nil, virtualnetError(errors.New("invalid container request"))
	}
	allowed := false
	for _, action := range []string{"inventory", "resources", "image-pull", "image-remove", "network-create", "network-remove", "volume-create", "volume-remove", "container-stats", "container-logs", "container-start", "container-stop", "container-restart", "container-pause", "container-unpause", "container-remove", "container-exec", "compose-create", "community-deploy", "metadata", "container-configure", "container-compose-read", "container-compose-fields", "container-compose-validate", "container-compose-apply"} {
		if action == in.Action {
			allowed = true
		}
	}
	if !allowed {
		return nil, virtualnetError(errors.New("unsupported container operation"))
	}
	readonly := in.Action == "inventory" || in.Action == "resources" || in.Action == "container-stats" || in.Action == "container-logs" || in.Action == "container-compose-read" || in.Action == "container-compose-fields" || in.Action == "container-compose-validate"
	if !readonly && !in.Confirmed {
		return nil, virtualnetError(errors.New("explicit operation confirmation required"))
	}
	var payload map[string]any
	if len(in.Payload) == 0 {
		payload = map[string]any{}
	} else if json.Unmarshal(in.Payload, &payload) != nil || payload == nil {
		return nil, virtualnetError(errors.New("invalid container payload"))
	}
	if !remote.RemoteManagementEnabled() {
		return nil, virtualnetError(errors.New("站点未启用远程管理"))
	}
	meta := rpc.MetaFromContext(ctx)
	if !accounts.SessionStillValid(meta.Principal.UserUUID, meta.SessionToken) {
		return nil, virtualnetError(errors.New("session expired"))
	}
	result := map[string]any{}
	if containerNeedsReauth(in.Action, payload) {
		var err error
		result, err = authorizeVirtualnetHost(ctx, in.virtualnetHostAuth)
		if err != nil {
			return nil, virtualnetError(err)
		}
	}
	fail := func(e error) (any, *rpc.JsonRpcError) { result["error"] = e.Error(); return result, nil }
	if in.Action == "community-deploy" {
		var deployment community.Deployment
		if err := json.Unmarshal(in.Payload, &deployment); err != nil {
			return fail(errors.New("invalid community application parameters"))
		}
		catalog, err := community.Fetch(ctx, false)
		if err != nil {
			return fail(err)
		}
		payload, err = catalog.Render(deployment)
		if err != nil {
			return fail(err)
		}
	}
	db := dbcore.GetDBInstance()
	canonical, err := virtualnet.CanonicalServiceProfile(db, in.ProfileID)
	if err != nil {
		return fail(err)
	}
	unlock, err := virtualnet.LockServiceHost(canonical.PeerID)
	if err != nil {
		return fail(err)
	}
	defer unlock()
	p, policy, err := virtualnet.ContainerNodeProfile(db, in.ProfileID)
	if err != nil {
		return fail(err)
	}
	if in.NodeUUID != "" && p.NodeUUID != in.NodeUUID {
		return fail(errors.New("所选服务器的 Node 关联已变更，请刷新后重试"))
	}
	if in.Action == "compose-create" && payload["action"] != "create" {
		return fail(errors.New("new Compose project requires create action"))
	}
	servicePolicy, err := virtualnet.LoadServicePolicy(db, canonical.PeerID)
	if err != nil {
		return fail(err)
	}
	payload["policy"] = virtualnet.ServiceRuntimePolicy(db, servicePolicy)
	if in.Action == "container-compose-fields" {
		var q struct {
			Files   []virtualnet.ServiceFile `json:"files"`
			File    string                   `json:"file"`
			Service string                   `json:"service"`
			Fields  map[string]string        `json:"fields"`
		}
		if json.Unmarshal(in.Payload, &q) != nil {
			return fail(errors.New("invalid Compose draft"))
		}
		files, e := virtualnet.PatchComposeForm(q.Files, q.File, q.Service, q.Fields)
		if e != nil {
			return fail(e)
		}
		result["data"] = map[string]any{"files": files}
		return result, nil
	}
	if in.Action == "metadata" {
		id, _ := payload["id"].(string)
		data, e := virtualnet.NodeContainerCall(ctx, p, "inventory", map[string]any{"policy": payload["policy"]})
		if e != nil {
			return fail(e)
		}
		var rows []struct {
			ID     string `json:"id"`
			Forced bool   `json:"forced_protected"`
			Name   string `json:"name"`
		}
		if json.Unmarshal(data, &rows) != nil {
			return fail(errors.New("invalid container inventory"))
		}
		found, forced, name := false, false, ""
		for _, c := range rows {
			if c.ID == id {
				found, forced = true, c.Forced
				name = c.Name
			}
		}
		if !found {
			return fail(errors.New("container disappeared"))
		}
		if v, ok := payload["protected"]; ok {
			value, valid := v.(bool)
			if !valid {
				return fail(errors.New("invalid protection setting"))
			}
			if forced && !value {
				return fail(errors.New("forced control protection cannot be removed"))
			}
			next := []string{}
			for _, old := range servicePolicy.ProtectedIDs {
				if old != id {
					next = append(next, old)
				}
			}
			if value {
				next = append(next, id)
			}
			servicePolicy.ProtectedIDs = next
			names := []string{}
			for _, old := range servicePolicy.ProtectedNames {
				if old != name {
					names = append(names, old)
				}
			}
			if value {
				names = append(names, name)
			}
			servicePolicy.ProtectedNames = names
		}
		if v, ok := payload["note"]; ok {
			note, valid := v.(string)
			if !valid || len(note) > 200 || strings.ContainsAny(note, "\x00\r\n") {
				return fail(errors.New("remark must be at most 200 bytes on one line"))
			}
			if servicePolicy.ContainerNotes == nil {
				servicePolicy.ContainerNotes = map[string]string{}
			}
			if note == "" {
				delete(servicePolicy.ContainerNotes, id)
				delete(servicePolicy.ContainerNotes, "name:"+name)
			} else {
				servicePolicy.ContainerNotes["name:"+name] = note
				delete(servicePolicy.ContainerNotes, id)
			}
		}
		if v, ok := payload["backup_retention"]; ok {
			count, e := containerRetentionSetting(v, payload["disable_backup_confirmed"] == true)
			if e != nil {
				return fail(e)
			}
			if servicePolicy.ContainerRetention == nil {
				servicePolicy.ContainerRetention = map[string]int{}
			}
			servicePolicy.ContainerRetention["name:"+name] = count
		}
		current, permission, e := virtualnet.ContainerNodeProfile(db, in.ProfileID)
		if e != nil || current != p || permission.Revision != policy.Revision || !remote.RemoteManagementEnabled() || !accounts.SessionStillValid(meta.Principal.UserUUID, meta.SessionToken) {
			return fail(errors.New("session or container permission changed; reload"))
		}
		err = virtualnet.SaveContainerMetadata(db, servicePolicy)
		if err != nil {
			return fail(err)
		}
		virtualnetAudit(ctx, "update container metadata", id)
		result["data"] = map[string]any{"saved": true}
		return result, nil
	}
	epoch := accounts.UserSecurityEpoch(meta.Principal.UserUUID)
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	go func() {
		tick := time.NewTicker(time.Second)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				current, pol, e := virtualnet.ContainerNodeProfile(db, in.ProfileID)
				latest, serviceErr := virtualnet.LoadServicePolicy(db, canonical.PeerID)
				if e != nil || current != p || pol.Revision != policy.Revision || serviceErr != nil || latest.Revision != servicePolicy.Revision || !remote.RemoteManagementEnabled() || !accounts.SessionStillValid(meta.Principal.UserUUID, meta.SessionToken) || accounts.UserSecurityEpoch(meta.Principal.UserUUID) != epoch {
					cancel()
					return
				}
			}
		}
	}()
	// Audit metadata only: no command, source, environment or Docker output.
	if !readonly {
		virtualnetAudit(ctx, "Node container "+in.Action, p.NodeUUID)
	}
	data, err := virtualnet.NodeContainerCall(ctx, p, in.Action, payload)
	if err != nil {
		if in.Action == "community-deploy" && strings.Contains(err.Error(), "unsupported container operation") {
			return fail(errors.New("该 Node 尚不支持社区部署，请先升级 Node"))
		}
		return fail(err)
	}
	result["data"] = data
	if in.Action == "container-configure" {
		var changed struct {
			ID string `json:"id"`
		}
		if json.Unmarshal(data, &changed) == nil && changed.ID != "" {
			oldID, _ := payload["id"].(string)
			if note := servicePolicy.ContainerNotes[oldID]; note != "" {
				servicePolicy.ContainerNotes[changed.ID] = note
				if e := virtualnet.SaveContainerMetadata(db, servicePolicy); e != nil {
					result["warning"] = "Container changed but remark migration failed; refresh and inspect before retrying"
				}
			}
		}
	}
	result["transport"] = "node"
	if in.Action == "inventory" {
		if node, err := clients.GetClientByUUID(p.NodeUUID); err == nil {
			if cmp, ok := releasefeed.Compare(node.Version, "0.2.2"); ok && cmp <= 0 {
				result["community_unsupported_version"] = node.Version
			}
		}
		var rows []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		}
		notes := map[string]string{}
		retention := map[string]int{}
		if json.Unmarshal(data, &rows) == nil {
			for _, c := range rows {
				count, ok := servicePolicy.ContainerRetention["name:"+c.Name]
				if !ok {
					count = 1
				}
				retention[c.ID] = count
				note := servicePolicy.ContainerNotes["name:"+c.Name]
				if note == "" {
					note = servicePolicy.ContainerNotes[c.ID]
				}
				if note != "" {
					notes[c.ID] = note
				}
			}
		}
		result["notes"] = notes
		result["retention"] = retention
		result["protected_ids"] = servicePolicy.ProtectedIDs
	}
	if strings.HasSuffix(in.Action, "-remove") {
		result["warning"] = "Deletion is not reversible; application data was not backed up"
	}
	return result, nil
}

func containerRetentionSetting(value any, disableConfirmed bool) (int, error) {
	n, ok := value.(float64)
	if !ok || n < 0 || n > 100 || n != float64(int(n)) {
		return 0, errors.New("version retention must be an integer from 0 to 100")
	}
	if n == 0 && !disableConfirmed {
		return 0, errors.New("confirm that disabling version saving removes recovery coverage for future operations")
	}
	return int(n), nil
}
