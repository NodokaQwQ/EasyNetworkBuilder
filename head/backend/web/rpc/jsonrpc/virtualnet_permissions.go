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
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/pkg/rpc"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/virtualnet"
	agent_runtime "github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/web/agent"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/web/api/remote"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/web/hostctl"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/web/remotectl"
)

func init() {
	reg("virtualnet.permissions", virtualnetPermissions, "Read explicit Node/host feature permissions and reported Agent state")
	reg("virtualnet.permissions.save", virtualnetPermissionsSave, "Apply explicit feature permissions through pinned SSH")
	reg("virtualnet.host", virtualnetHost, "Run a policy-authorized host operation through pinned SSH")
	reg("virtualnet.host.terminal", virtualnetHostTerminal, "Issue a single-use, login-bound SSH terminal ticket")
	reg("virtualnet.workspace.host", virtualnetWorkspaceHost, "Run a host operation through the Node's associated EasyTier SSH identity")
	reg("virtualnet.workspace.terminal", virtualnetWorkspaceTerminal, "Issue an EasyTier-only SSH workbench ticket for an associated Node")
}

type virtualnetHostAuth struct {
	Grant  string `json:"grant"`
	PageID string `json:"page_id"`
}

func authorizeVirtualnetHost(ctx context.Context, a virtualnetHostAuth) (map[string]any, error) {
	return authorizeHostOperation(ctx, a, false)
}

func authorizeHostOperation(ctx context.Context, a virtualnetHostAuth, allowNodeGrant bool) (map[string]any, error) {
	if allowNodeGrant {
		return authorizeHostGrant(ctx, a, remotectl.ScopeVirtualnetNode)
	}
	return authorizeHostGrant(ctx, a, "")
}

func authorizeHostGrant(ctx context.Context, a virtualnetHostAuth, additionalScope string) (map[string]any, error) {
	if e := denyAPIKey(ctx); e != nil {
		return nil, errors.New(e.Message)
	}
	if !remote.RemoteManagementEnabled() {
		return nil, errors.New("站点未启用远程管理")
	}
	m := rpc.MetaFromContext(ctx)
	grant, expires, err := remotectl.ConsumeAndRotateGrant(a.Grant, m.Principal.UserUUID, m.SessionToken, remotectl.ScopeRemote, a.PageID)
	if additionalScope != "" && errors.Is(err, remotectl.ErrGrantScope) {
		grant, expires, err = remotectl.ConsumeAndRotateGrant(a.Grant, m.Principal.UserUUID, m.SessionToken, additionalScope, a.PageID)
	}
	if err != nil {
		return nil, err
	}
	return map[string]any{"next_grant": grant, "grant_expires": expires}, nil
}

func virtualnetPermissions(ctx context.Context, req *rpc.JsonRpcRequest) (any, *rpc.JsonRpcError) {
	if e := denyAPIKey(ctx); e != nil {
		return nil, e
	}
	p, err := loadVirtualnetProfile(ctx, req)
	if err != nil {
		return nil, virtualnetError(err)
	}
	policy, err := virtualnet.LoadPolicy(dbcore.GetDBInstance(), p.PeerID)
	if err != nil {
		return nil, virtualnetError(errors.New("could not read permissions"))
	}
	result := map[string]any{"policy": policy, "node_associated": p.NodeUUID != ""}
	if p.NodeUUID != "" {
		if node, err := clients.GetClientByUUID(p.NodeUUID); err == nil {
			result["agent"] = map[string]any{"remote_control_enabled": node.RemoteControlEnabled, "remote_permissions": node.RemotePermissions, "updated_at": node.UpdatedAt}
		}
	}
	return result, nil
}

func virtualnetPermissionsSave(ctx context.Context, req *rpc.JsonRpcRequest) (any, *rpc.JsonRpcError) {
	if e := denyAPIKey(ctx); e != nil {
		return nil, e
	}
	var in struct {
		virtualnet.PolicyInput
		virtualnetHostAuth
		ApplyNode bool `json:"apply_node"`
		Confirmed bool `json:"confirmed"`
	}
	if err := req.BindParams(&in); err != nil {
		return nil, virtualnetError(errors.New("invalid permission request"))
	}
	if !in.Confirmed {
		return nil, virtualnetError(errors.New("explicit permission change confirmation required"))
	}
	if err := in.PolicyInput.Validate(); err != nil {
		return nil, virtualnetError(err)
	}
	if !virtualnetDeployment.TryLock() {
		return nil, virtualnetError(errors.New("a deployment is in progress"))
	}
	defer virtualnetDeployment.Unlock()
	p, err := loadVirtualnetProfile(ctx, req)
	if err != nil {
		return nil, virtualnetError(err)
	}
	db := dbcore.GetDBInstance()
	old, err := virtualnet.LoadPolicy(db, p.PeerID)
	if err != nil {
		return nil, virtualnetError(err)
	}
	if old.Revision != in.Revision {
		return nil, virtualnetError(errors.New("permissions changed; reload before saving"))
	}
	changed := old.NodeAllowlist() != in.NodeAllowlist() || old.NodeImage != in.NodeImage
	if changed && !in.ApplyNode {
		return nil, virtualnetError(errors.New("Node permission changes require SSH apply"))
	}
	if in.ApplyNode && (p.NodeUUID == "" || p.Paused) {
		return nil, virtualnetError(errors.New("an associated running managed Node is required"))
	}
	meta := rpc.MetaFromContext(ctx)
	epoch := accounts.UserSecurityEpoch(meta.Principal.UserUUID)
	result, err := authorizeHostOperation(ctx, in.virtualnetHostAuth, true)
	if err != nil {
		return nil, virtualnetError(err)
	}
	// Revoke old host access before SSH; failures must not grant new permissions.
	virtualnetAudit(ctx, "confirm explicit Node and host permission change", p.PeerID)
	closed := old
	closed.HostTerminal = false
	closed.HostFiles = false
	closed.HostExec = false
	closed.NodeDocker = false
	closed.NodeContainers = false
	closed.Projects = nil
	if err = virtualnet.SavePolicy(db, closed); err != nil {
		result["error"] = "could not suspend previous permissions"
		return result, nil
	}
	hostctl.ClosePeer(p.PeerID)
	// Host grants also require a successful pinned SSH connection, even when no
	// Node container is installed. No host account settings are changed.
	verifyCtx, verifyCancel := context.WithTimeout(ctx, 20*time.Second)
	connection, verifyErr := virtualnet.ConnectHost(verifyCtx, p)
	verifyCancel()
	if verifyErr != nil {
		result["error"] = verifyErr.Error()
		return result, nil
	}
	connection.Close()
	if in.ApplyNode {
		operationCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
		defer cancel()
		appliedAfter := time.Now().UTC()
		err = virtualnet.ApplyNodePermissions(operationCtx, p, in.Policy)
		if err == nil {
			// Container-running is not proof: require the Agent's exact allowlist.
			ticker := time.NewTicker(time.Second)
			defer ticker.Stop()
			for {
				node, e := clients.GetClientByUUID(p.NodeUUID)
				_, online := agent_runtime.ActiveConnectionID(p.NodeUUID)
				if e == nil && nodeReportedAfter(node, online, appliedAfter) && nodePermissionsConfirmed(node, in.NodeAllowlist(), in.NodeAllowlist() != "none") {
					break
				}
				select {
				case <-operationCtx.Done():
					err = errors.New("Node permissions not confirmed by Agent; inspect remote installation before retrying")
				case <-ticker.C:
				}
				if err != nil {
					break
				}
			}
		}
		if err != nil {
			result["error"] = err.Error()
			return result, nil
		}
	}
	if !remote.RemoteManagementEnabled() || accounts.UserSecurityEpoch(meta.Principal.UserUUID) != epoch || !accounts.SessionStillValid(meta.Principal.UserUUID, meta.SessionToken) {
		result["error"] = "authorization revoked during permission apply; host access remains disabled"
		return result, nil
	}
	in.Revision = closed.Revision + 1
	if err = virtualnet.SavePolicy(db, in.PolicyInput); err != nil {
		result["error"] = "remote configuration may have changed but permission state could not be saved"
		return result, nil
	}
	virtualnetAudit(ctx, "save explicit Node and host permissions", p.PeerID)
	result["saved"] = true
	return result, nil
}

func virtualnetHost(ctx context.Context, req *rpc.JsonRpcRequest) (any, *rpc.JsonRpcError) {
	return virtualnetHostOperation(ctx, req, false)
}

func virtualnetWorkspaceHost(ctx context.Context, req *rpc.JsonRpcRequest) (any, *rpc.JsonRpcError) {
	return virtualnetHostOperation(ctx, req, true)
}

func loadHostProfile(ctx context.Context, req *rpc.JsonRpcRequest, workspace bool) (virtualnet.Profile, error) {
	if !workspace {
		return loadVirtualnetProfile(ctx, req)
	}
	var in struct {
		UUID string `json:"uuid"`
	}
	if err := req.BindParams(&in); err != nil {
		return virtualnet.Profile{}, errors.New("invalid workspace request")
	}
	return virtualnet.WorkspaceProfileForNode(dbcore.GetDBInstance(), in.UUID)
}

func virtualnetHostOperation(ctx context.Context, req *rpc.JsonRpcRequest, workspace bool) (any, *rpc.JsonRpcError) {
	if e := denyAPIKey(ctx); e != nil {
		return nil, e
	}
	var in struct {
		virtualnet.HostRequest
		virtualnetHostAuth
	}
	if err := req.BindParams(&in); err != nil {
		return nil, virtualnetError(errors.New("invalid host request"))
	}
	if !virtualnetDeployment.TryLock() {
		return nil, virtualnetError(errors.New("a deployment is in progress"))
	}
	defer virtualnetDeployment.Unlock()
	p, err := loadHostProfile(ctx, req, workspace)
	if err != nil {
		return nil, virtualnetError(err)
	}
	policy, err := virtualnet.LoadPolicy(dbcore.GetDBInstance(), p.PeerID)
	if err != nil {
		return nil, virtualnetError(err)
	}
	meta := rpc.MetaFromContext(ctx)
	epoch := accounts.UserSecurityEpoch(meta.Principal.UserUUID)
	result, err := authorizeHostOperation(ctx, in.virtualnetHostAuth, !workspace)
	if err != nil {
		return nil, virtualnetError(err)
	}
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	dialProfile := p
	if workspace {
		// No Docker/sudo operations through the generic workbench file channel.
		if in.Operation != "list" && in.Operation != "download" && in.Operation != "upload" && in.Operation != "exec" {
			result["error"] = "unsupported workspace operation"
			return result, nil
		}
		dialProfile, err = virtualnet.WorkspaceSSHProfile(ctx, p)
		if err != nil {
			result["error"] = err.Error()
			return result, nil
		}
	}
	watchDone := make(chan struct{})
	defer close(watchDone)
	go func() {
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-watchDone:
				return
			case <-ctx.Done():
				return
			case <-ticker.C:
				var current virtualnet.Profile
				currentPolicy, policyErr := virtualnet.LoadPolicy(dbcore.GetDBInstance(), p.PeerID)
				identityErr := dbcore.GetDBInstance().First(&current, "peer_id = ?", p.PeerID).Error
				if !remote.RemoteManagementEnabled() || accounts.UserSecurityEpoch(meta.Principal.UserUUID) != epoch || !accounts.SessionStillValid(meta.Principal.UserUUID, meta.SessionToken) || policyErr != nil || identityErr != nil || current != p || currentPolicy.Revision != policy.Revision {
					cancel()
					return
				}
			}
		}
	}()
	// Discovery may have taken time; do not start an operation with an identity
	// or policy that was revoked while resolving the virtual endpoint.
	var current virtualnet.Profile
	currentPolicy, policyErr := virtualnet.LoadPolicy(dbcore.GetDBInstance(), p.PeerID)
	identityErr := dbcore.GetDBInstance().First(&current, "peer_id = ?", p.PeerID).Error
	if !remote.RemoteManagementEnabled() || accounts.UserSecurityEpoch(meta.Principal.UserUUID) != epoch || !accounts.SessionStillValid(meta.Principal.UserUUID, meta.SessionToken) || policyErr != nil || identityErr != nil || current != p || currentPolicy.Revision != policy.Revision {
		result["error"] = "host authorization changed; reconnect before retrying"
		return result, nil
	}
	virtualnetAudit(ctx, "authorized host operation", p.PeerID) // Never log user-supplied commands/file contents.
	if in.Operation == "docker" {
		if in.Action != "status" && in.Action != "logs" && in.Action != "start" && in.Action != "stop" && in.Action != "restart" {
			result["error"] = "unsupported Compose operation"
			return result, nil
		}
		nodeProfile, _, e := virtualnet.ContainerNodeProfile(dbcore.GetDBInstance(), p.PeerID)
		if e != nil {
			result["error"] = e.Error()
			return result, nil
		}
		if in.Project == "enb-managed-node" {
			result["error"] = "Node cannot stop/restart its own management container; use the dedicated deployment/recovery actions"
			return result, nil
		}
		var project *virtualnet.Project
		for i := range policy.Projects {
			if policy.Projects[i].Name == in.Project {
				project = &policy.Projects[i]
				break
			}
		}
		if project == nil {
			result["error"] = "Compose project is not authorized"
			return result, nil
		}
		canonical, e := virtualnet.CanonicalServiceProfile(dbcore.GetDBInstance(), p.PeerID)
		if e != nil {
			result["error"] = e.Error()
			return result, nil
		}
		unlock, e := virtualnet.LockServiceHost(canonical.PeerID)
		if e != nil {
			result["error"] = e.Error()
			return result, nil
		}
		defer unlock()
		servicePolicy, e := virtualnet.LoadServicePolicy(dbcore.GetDBInstance(), canonical.PeerID)
		if e != nil {
			result["error"] = e.Error()
			return result, nil
		}
		servicePolicy = virtualnet.ServiceRuntimePolicy(dbcore.GetDBInstance(), servicePolicy)
		if in.Action == "status" {
			data, e := virtualnet.ScanServices(ctx, nodeProfile, servicePolicy)
			if e != nil {
				result["error"] = e.Error()
			} else {
				selected := []virtualnet.ServiceContainer{}
				for _, row := range data {
					if row.Project == project.Name && row.Directory == project.Directory {
						selected = append(selected, row)
					}
				}
				encoded, _ := json.Marshal(selected)
				result["result"] = map[string]any{"output": string(encoded), "exit_code": 0}
			}
			return result, nil
		}
		target := virtualnet.ServiceTarget{Kind: "compose", Name: project.Name, Directory: project.Directory, Files: []string{project.Directory + "/compose.yaml"}}
		preview, e := virtualnet.ServiceFileOperation(ctx, nodeProfile, servicePolicy, target, "read", "", nil, "")
		if e == nil {
			preview, e = virtualnet.ServiceFileOperation(ctx, nodeProfile, servicePolicy, target, in.Action, preview.Digest, nil, "")
		}
		if e != nil {
			result["error"] = e.Error()
		} else {
			result["result"] = map[string]any{"output": strings.Join(preview.Warnings, "\n"), "exit_code": 0}
		}
		return result, nil
	}
	value, err := virtualnet.HostOperation(ctx, dialProfile, policy, in.HostRequest)
	if err != nil {
		result["error"] = err.Error()
	} else {
		result["result"] = value
	}
	return result, nil
}

func virtualnetHostTerminal(ctx context.Context, req *rpc.JsonRpcRequest) (any, *rpc.JsonRpcError) {
	return virtualnetTerminalTicket(ctx, req, false)
}

func virtualnetWorkspaceTerminal(ctx context.Context, req *rpc.JsonRpcRequest) (any, *rpc.JsonRpcError) {
	return virtualnetTerminalTicket(ctx, req, true)
}

func virtualnetTerminalTicket(ctx context.Context, req *rpc.JsonRpcRequest, workspace bool) (any, *rpc.JsonRpcError) {
	if e := denyAPIKey(ctx); e != nil {
		return nil, e
	}
	var in virtualnetHostAuth
	if err := req.BindParams(&in); err != nil {
		return nil, virtualnetError(errors.New("invalid request"))
	}
	if !virtualnetDeployment.TryLock() {
		return nil, virtualnetError(errors.New("a deployment is in progress"))
	}
	defer virtualnetDeployment.Unlock()
	p, err := loadHostProfile(ctx, req, workspace)
	if err != nil {
		return nil, virtualnetError(err)
	}
	policy, err := virtualnet.LoadPolicy(dbcore.GetDBInstance(), p.PeerID)
	if err != nil {
		return nil, virtualnetError(err)
	}
	if !policy.HostTerminal {
		return nil, virtualnetError(errors.New("host terminal permission is disabled"))
	}
	m := rpc.MetaFromContext(ctx)
	epoch := accounts.UserSecurityEpoch(m.Principal.UserUUID)
	result, err := authorizeHostOperation(ctx, in, !workspace)
	if err != nil {
		return nil, virtualnetError(err)
	}
	var ticket string
	if workspace {
		dialProfile, dialErr := virtualnet.WorkspaceSSHProfile(ctx, p)
		if dialErr != nil {
			result["error"] = dialErr.Error()
			return result, nil
		}
		result["address"] = dialProfile.Address
		result["port"] = dialProfile.Port
		result["username"] = dialProfile.Username
		result["files_enabled"] = policy.HostFiles
		ticket, err = hostctl.IssueWorkspaceAtEpoch(p, policy.Revision, m.Principal.UserUUID, m.SessionToken, epoch)
	} else {
		ticket, err = hostctl.IssueAtEpoch(p, policy.Revision, m.Principal.UserUUID, m.SessionToken, epoch)
	}
	if err != nil {
		result["error"] = err.Error()
	} else {
		result["ticket"] = ticket
	}
	virtualnetAudit(ctx, "request host SSH terminal", p.PeerID)
	return result, nil
}
