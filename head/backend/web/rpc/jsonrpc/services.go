package jsonrpc

import (
	"context"
	"crypto/sha256"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/database/accounts"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/database/dbcore"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/pkg/rpc"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/virtualnet"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/web/api/remote"
	"github.com/google/uuid"
)

func init() {
	reg("services.list", servicesList, "Read service inventory and explicit management permissions")
	reg("services.operation", servicesOperation, "Execute one reauthenticated, non-replayed service-console operation")
}

func servicesList(ctx context.Context, req *rpc.JsonRpcRequest) (any, *rpc.JsonRpcError) {
	if e := denyAPIKey(ctx); e != nil {
		return nil, e
	}
	if !remote.RemoteManagementEnabled() {
		return nil, virtualnetError(errors.New("站点未启用远程管理"))
	}
	var in struct {
		ProfileID string `json:"profile_id"`
	}
	if req.BindParams(&in) != nil {
		return nil, virtualnetError(errors.New("invalid request"))
	}
	db := dbcore.GetDBInstance()
	if in.ProfileID == "" {
		var profiles []virtualnet.Profile
		if err := db.Find(&profiles).Error; err != nil {
			return nil, virtualnetError(err)
		}
		type host struct {
			ID      string `json:"id"`
			Name    string `json:"name"`
			Address string `json:"address"`
			Sudo    bool   `json:"sudo"`
		}
		hosts := []host{}
		for _, p := range profiles {
			if p.HostID != "" && !strings.HasPrefix(p.PeerID, "host:") {
				continue
			}
			name := p.Address
			if p.PeerID == virtualnet.HeadHostPeerID {
				name = "Head 宿主机"
			}
			var h virtualnet.NetworkHost
			if p.HostID != "" && db.First(&h, "id = ?", p.HostID).Error == nil {
				name = h.Hostname
			}
			hosts = append(hosts, host{p.PeerID, name, p.Address, p.Sudo})
		}
		return map[string]any{"hosts": hosts}, nil
	}
	p, err := virtualnet.CanonicalServiceProfile(db, in.ProfileID)
	if err != nil {
		return nil, virtualnetError(err)
	}
	policy, err := virtualnet.LoadServicePolicy(db, p.PeerID)
	if err != nil {
		return nil, virtualnetError(err)
	}
	var targets []virtualnet.ServiceTarget
	var tasks []virtualnet.ServiceTask
	if db.Where("profile_id = ?", p.PeerID).Order("created_at DESC").Find(&targets).Error != nil || db.Where("profile_id = ?", p.PeerID).Order("created_at DESC").Limit(50).Find(&tasks).Error != nil {
		return nil, virtualnetError(errors.New("could not load service targets/tasks"))
	}
	return map[string]any{"policy": policy, "targets": targets, "tasks": tasks}, nil
}

type serviceRequest struct {
	virtualnetHostAuth
	ProfileID   string                   `json:"profile_id"`
	Action      string                   `json:"action"`
	Confirmed   bool                     `json:"confirmed"`
	Policy      virtualnet.ServicePolicy `json:"policy"`
	Target      virtualnet.ServiceTarget `json:"target"`
	TargetID    string                   `json:"target_id"`
	Files       []virtualnet.ServiceFile `json:"files"`
	Digest      string                   `json:"digest"`
	Token       string                   `json:"token"`
	BackupID    string                   `json:"backup_id"`
	FormFile    string                   `json:"form_file"`
	FormService string                   `json:"form_service"`
	FormFields  map[string]string        `json:"form_fields"`
}

type serviceConfirmation struct {
	Session        [32]byte
	Profile        virtualnet.Profile
	PolicyRevision uint64
	Target         virtualnet.ServiceTarget
	Files          []virtualnet.ServiceFile
	Digest         string
	Expires        time.Time
}

var serviceConfirmations = struct {
	sync.Mutex
	items map[string]serviceConfirmation
}{items: map[string]serviceConfirmation{}}

func servicesOperation(ctx context.Context, req *rpc.JsonRpcRequest) (any, *rpc.JsonRpcError) {
	if e := denyAPIKey(ctx); e != nil {
		return nil, e
	}
	var in serviceRequest
	if req.BindParams(&in) != nil {
		return nil, virtualnetError(errors.New("invalid service request"))
	}
	result, err := authorizeVirtualnetHost(ctx, in.virtualnetHostAuth)
	if err != nil {
		return nil, virtualnetError(err)
	}
	fail := func(e error) (any, *rpc.JsonRpcError) { result["error"] = e.Error(); return result, nil }
	db := dbcore.GetDBInstance()
	p, err := virtualnet.CanonicalServiceProfile(db, in.ProfileID)
	if err != nil {
		return fail(err)
	}
	if p.PeerID != in.ProfileID {
		return fail(errors.New("use canonical host identity"))
	}
	unlock, err := virtualnet.LockServiceHost(p.PeerID)
	if err != nil {
		return fail(err)
	}
	defer unlock()
	ctx, cancel := context.WithTimeout(ctx, 4*time.Minute)
	defer cancel()
	meta := rpc.MetaFromContext(ctx)
	epoch := accounts.UserSecurityEpoch(meta.Principal.UserUUID)
	policy, err := virtualnet.LoadServicePolicy(db, p.PeerID)
	if err != nil {
		return fail(err)
	}
	var selected virtualnet.ServiceTarget
	if in.Action == "adopt" {
		selected = in.Target
	} else if in.TargetID != "" {
		_ = db.First(&selected, "id = ? AND profile_id = ?", in.TargetID, p.PeerID).Error
	}
	var nodeIdentity virtualnet.Profile
	var nodePermission virtualnet.PolicyInput
	if in.Action != "policy" && selected.Kind != "nginx" {
		nodeIdentity, nodePermission, err = virtualnet.ContainerNodeProfile(db, p.PeerID)
		if err != nil {
			return fail(err)
		}
	}
	// Cancellation on login/permission/identity revocation. No remote task is
	// retried automatically after cancellation; inspect state before retrying.
	go func() {
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				current, e := virtualnet.CanonicalServiceProfile(db, p.PeerID)
				pol, pe := virtualnet.LoadServicePolicy(db, p.PeerID)
				if !remote.RemoteManagementEnabled() || !accounts.SessionStillValid(meta.Principal.UserUUID, meta.SessionToken) || accounts.UserSecurityEpoch(meta.Principal.UserUUID) != epoch || e != nil || pe != nil || current != p || pol.Revision != policy.Revision {
					cancel()
					return
				}
				if in.Action != "policy" && selected.Kind != "nginx" {
					currentNode, permission, e := virtualnet.ContainerNodeProfile(db, p.PeerID)
					if e != nil || currentNode != nodeIdentity || permission.Revision != nodePermission.Revision {
						cancel()
						return
					}
				}
			}
		}
	}()
	if in.Action == "policy" {
		if !in.Confirmed {
			return fail(errors.New("confirm persistent scan/management authorization"))
		}
		in.Policy.ProfileID = p.PeerID
		if err = virtualnet.SaveServicePolicy(db, in.Policy); err != nil {
			return fail(err)
		}
		virtualnetAudit(ctx, "save service management policy", p.PeerID)
		result["saved"] = true
		return result, nil
	}
	var dial virtualnet.Profile
	if selected.Kind == "nginx" {
		dial, err = virtualnet.ServiceSSHProfile(ctx, db, policy)
	} else {
		dial, err = virtualnet.ServiceDialProfile(ctx, db, policy)
	}
	if err != nil {
		return fail(err)
	}
	runtimePolicy := virtualnet.ServiceRuntimePolicy(db, policy)
	if in.Action == "scan" {
		scanned, e := virtualnet.ScanServiceHost(ctx, db, p.PeerID)
		result["policy"] = scanned
		if e != nil {
			return fail(e)
		}
		return result, nil
	}
	var target virtualnet.ServiceTarget
	if in.Action == "adopt" {
		if !in.Confirmed {
			return fail(errors.New("confirm explicit service adoption"))
		}
		target = in.Target
		target.ID = uuid.NewString()
		target.ProfileID = p.PeerID
		target.Revision = 1
		var existing int64
		if db.Model(&virtualnet.ServiceTarget{}).Where("profile_id = ? AND kind = ? AND name = ?", p.PeerID, target.Kind, target.Name).Count(&existing).Error != nil {
			return fail(errors.New("could not check service identity"))
		}
		if existing != 0 {
			return fail(errors.New("this service is already adopted"))
		}
		if err = virtualnet.ValidateServiceTarget(target); err != nil {
			return fail(err)
		}
		if target.Kind == "container" {
			rows, e := virtualnet.ScanServices(ctx, dial, runtimePolicy)
			if e != nil {
				return fail(e)
			}
			found := false
			for _, c := range rows {
				if c.ID == target.ContainerID && c.Project == "" && c.Protected == "" {
					found = true
				}
			}
			if !found {
				return fail(errors.New("only unprotected standalone containers may be adopted"))
			}
		} else {
			if target.Kind == "nginx" {
				dial, err = virtualnet.ServiceSSHProfile(ctx, db, policy)
				if err != nil {
					return fail(err)
				}
			}
			if _, err = virtualnet.ServiceFileOperation(ctx, dial, runtimePolicy, target, "read", "", nil, ""); err != nil {
				return fail(err)
			}
		}
		if err = db.Create(&target).Error; err != nil {
			return fail(err)
		}
		virtualnetAudit(ctx, "adopt service project", target.ID)
		result["target"] = target
		return result, nil
	}
	if db.First(&target, "id = ? AND profile_id = ?", in.TargetID, p.PeerID).Error != nil {
		return fail(errors.New("adopt the service before operating"))
	}
	if target.Kind == "nginx" {
		dial, err = virtualnet.ServiceSSHProfile(ctx, db, policy)
		if err != nil {
			return fail(err)
		}
	}
	if in.Action == "release" {
		if !in.Confirmed {
			return fail(errors.New("confirm removing panel management only"))
		}
		if err = db.Delete(&target).Error; err != nil {
			return fail(err)
		}
		result["released"] = true
		virtualnetAudit(ctx, "release service management (no remote uninstall)", target.ID)
		return result, nil
	}
	if in.Action == "fields" {
		if target.Kind != "compose" {
			return fail(errors.New("form editor supports Compose only"))
		}
		patched, e := virtualnet.PatchComposeForm(in.Files, in.FormFile, in.FormService, in.FormFields)
		if e != nil {
			return fail(e)
		}
		result["files"] = patched
		return result, nil
	}
	if in.Action == "read" || in.Action == "backup-read" || in.Action == "validate" {
		preview, e := virtualnet.ServiceFileOperation(ctx, dial, runtimePolicy, target, in.Action, in.Digest, in.Files, in.BackupID)
		if e != nil {
			return fail(e)
		}
		result["preview"] = preview
		if in.Action == "validate" {
			token := uuid.NewString()
			serviceConfirmations.Lock()
			for k, v := range serviceConfirmations.items {
				if time.Now().After(v.Expires) {
					delete(serviceConfirmations.items, k)
				}
			}
			if len(serviceConfirmations.items) >= 64 {
				serviceConfirmations.Unlock()
				return fail(errors.New("too many pending previews"))
			}
			serviceConfirmations.items[token] = serviceConfirmation{sha256.Sum256([]byte(meta.SessionToken)), p, policy.Revision, target, preview.Files, preview.Digest, time.Now().Add(5 * time.Minute)}
			serviceConfirmations.Unlock()
			result["token"] = token
		}
		return result, nil
	}
	if !in.Confirmed {
		return fail(errors.New("explicit operation confirmation required"))
	}
	if in.Action != "apply" && in.Action != "start" && in.Action != "stop" && in.Action != "restart" && in.Action != "logs" {
		return fail(errors.New("unsupported service operation"))
	}
	var confirmation serviceConfirmation
	if in.Action == "apply" {
		serviceConfirmations.Lock()
		confirmation, _ = serviceConfirmations.items[in.Token]
		delete(serviceConfirmations.items, in.Token)
		serviceConfirmations.Unlock()
		if confirmation.Session != sha256.Sum256([]byte(meta.SessionToken)) || confirmation.Profile != p || confirmation.PolicyRevision != policy.Revision || confirmation.Target.ID != target.ID || confirmation.Target.Revision != target.Revision || time.Now().After(confirmation.Expires) {
			return fail(errors.New("preview expired or identity/configuration changed; validate again"))
		}
	}
	task := virtualnet.ServiceTask{ID: uuid.NewString(), ProfileID: p.PeerID, TargetID: target.ID, Action: in.Action, Status: "running"}
	if err = db.Create(&task).Error; err != nil {
		return fail(err)
	}
	virtualnetAudit(ctx, "service console "+in.Action, target.ID)
	if target.Kind == "container" {
		var output string
		output, err = virtualnet.ServiceContainerAction(ctx, dial, runtimePolicy, target, in.Action)
		result["output"] = output
	} else {
		var preview virtualnet.ServicePreview
		digest := in.Digest
		files := []virtualnet.ServiceFile(nil)
		if in.Action == "apply" {
			digest = confirmation.Digest
			files = confirmation.Files
		}
		preview, err = virtualnet.ServiceFileOperation(ctx, dial, runtimePolicy, target, in.Action, digest, files, "")
		result["preview"] = preview
		task.BackupID = preview.BackupID
		if preview.Failed {
			err = errors.New("apply failed; inspect configuration restoration status, retained backup and running containers manually")
		}
	}
	finished := time.Now().UTC()
	task.FinishedAt = &finished
	task.Status = "succeeded"
	task.Message = "Completed; verify application health"
	if err != nil {
		task.Status = "failed"
		task.Message = "Operation failed or interrupted; inspect service state and retained host backups before retrying"
	}
	if e := db.Save(&task).Error; e != nil {
		return fail(errors.New("operation finished but task status could not be saved; do not replay"))
	}
	result["task"] = task
	if err != nil {
		return fail(err)
	}
	return result, nil
}
