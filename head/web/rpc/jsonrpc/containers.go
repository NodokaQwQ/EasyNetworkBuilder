package jsonrpc

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/NodokaQwQ/EasyNetworkBuilder/head/database/accounts"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/database/dbcore"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/pkg/rpc"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/virtualnet"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/web/api/remote"
)

func init() {
	reg("containers.operation", containersOperation, "Reauthenticated host Docker operations through Node only")
}

func containersOperation(ctx context.Context, req *rpc.JsonRpcRequest) (any, *rpc.JsonRpcError) {
	if e := denyAPIKey(ctx); e != nil {
		return nil, e
	}
	var in struct {
		virtualnetHostAuth
		ProfileID string          `json:"profile_id"`
		Action    string          `json:"action"`
		Payload   json.RawMessage `json:"payload"`
		Confirmed bool            `json:"confirmed"`
	}
	if req.BindParams(&in) != nil {
		return nil, virtualnetError(errors.New("invalid container request"))
	}
	allowed := false
	for _, action := range []string{"inventory", "resources", "image-pull", "image-remove", "network-create", "network-remove", "volume-create", "volume-remove", "container-stats", "container-logs", "container-start", "container-stop", "container-restart", "container-pause", "container-unpause", "container-remove", "container-exec", "compose-create"} {
		if action == in.Action {
			allowed = true
		}
	}
	if !allowed {
		return nil, virtualnetError(errors.New("unsupported container operation"))
	}
	readonly := in.Action == "inventory" || in.Action == "resources" || in.Action == "container-stats" || in.Action == "container-logs"
	if !readonly && !in.Confirmed {
		return nil, virtualnetError(errors.New("explicit operation confirmation required"))
	}
	result, err := authorizeVirtualnetHost(ctx, in.virtualnetHostAuth)
	if err != nil {
		return nil, virtualnetError(err)
	}
	fail := func(e error) (any, *rpc.JsonRpcError) { result["error"] = e.Error(); return result, nil }
	db := dbcore.GetDBInstance()
	p, policy, err := virtualnet.ContainerNodeProfile(db, in.ProfileID)
	if err != nil {
		return fail(err)
	}
	canonical, err := virtualnet.CanonicalServiceProfile(db, in.ProfileID)
	if err != nil {
		return fail(err)
	}
	unlock, err := virtualnet.LockServiceHost(canonical.PeerID)
	if err != nil {
		return fail(err)
	}
	defer unlock()
	var payload map[string]any
	if len(in.Payload) == 0 {
		payload = map[string]any{}
	} else if json.Unmarshal(in.Payload, &payload) != nil || payload == nil {
		return fail(errors.New("invalid container payload"))
	}
	if in.Action == "compose-create" && payload["action"] != "create" {
		return fail(errors.New("new Compose project requires create action"))
	}
	servicePolicy, err := virtualnet.LoadServicePolicy(db, canonical.PeerID)
	if err != nil {
		return fail(err)
	}
	payload["policy"] = virtualnet.ServiceRuntimePolicy(db, servicePolicy)
	meta := rpc.MetaFromContext(ctx)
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
		return fail(err)
	}
	result["data"] = data
	result["transport"] = "node"
	if strings.HasSuffix(in.Action, "-remove") {
		result["warning"] = "Deletion is not reversible; application data was not backed up"
	}
	return result, nil
}
