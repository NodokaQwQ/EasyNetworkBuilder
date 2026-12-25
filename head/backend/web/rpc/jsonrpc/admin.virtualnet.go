package jsonrpc

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/database/auditlog"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/database/clients"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/database/dbcore"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/pkg/releasefeed"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/pkg/rpc"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/utils"
	logger "github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/utils/log"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/virtualnet"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/web/api/remote"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/web/hostctl"
	"github.com/google/uuid"
)

var virtualnetDeployment sync.Mutex

func init() {
	reg("virtualnet.discover", virtualnetDiscover, "Read EasyTier virtual peers (configuration is read only)")
	reg("virtualnet.fingerprint", virtualnetFingerprint, "Probe a peer SSH key without credentials; independently verify before trusting")
	reg("virtualnet.profiles", virtualnetProfiles, "List SSH profiles without secrets")
	reg("virtualnet.save", virtualnetSave, "Encrypt and save peer SSH credentials")
	reg("virtualnet.delete", virtualnetDelete, "Delete saved SSH credentials (does not remove remote Node)")
	reg("virtualnet.device.remove", virtualnetRemoveDevice, "Remove local device, SSH access and service data; keep remote installation and server")
	reg("virtualnet.test", virtualnetTest, "Verify pinned SSH identity and Docker Compose privileges")
	reg("virtualnet.deploy", virtualnetDeploy, "Explicitly provision a new Node via SSH and Docker Compose")
	reg("virtualnet.inspect", virtualnetInspection, "Inspect managed installation before explicit deployment confirmation")
	reg("virtualnet.pause", virtualnetPause, "Withdraw managed Compose while retaining installation data and panel association")
	reg("virtualnet.resume", virtualnetResume, "Pull and start retained Node Compose without replacing its data")
	reg("virtualnet.jobs", virtualnetJobs, "List sanitized provisioning status")
	reg("virtualnet.settings", virtualnetSettings, "Read Node deployment control endpoint settings")
	reg("virtualnet.settings.save", virtualnetSettingsSave, "Save Node deployment settings; does not modify EasyTier or existing Nodes")
}

func virtualnetSettings(ctx context.Context, _ *rpc.JsonRpcRequest) (any, *rpc.JsonRpcError) {
	if e := denyAPIKey(ctx); e != nil {
		return nil, e
	}
	s, err := virtualnet.LoadSettings(dbcore.GetDBInstance())
	if err != nil {
		return nil, virtualnetError(err)
	}
	return s, nil
}

func virtualnetSettingsSave(ctx context.Context, req *rpc.JsonRpcRequest) (any, *rpc.JsonRpcError) {
	if e := denyAPIKey(ctx); e != nil {
		return nil, e
	}
	if !virtualnetDeployment.TryLock() {
		return nil, virtualnetError(errors.New("a deployment is in progress"))
	}
	defer virtualnetDeployment.Unlock()
	var s virtualnet.Settings
	if err := req.BindParams(&s); err != nil {
		return nil, virtualnetError(errors.New("invalid request"))
	}
	if err := virtualnet.SaveSettings(dbcore.GetDBInstance(), s); err != nil {
		return nil, virtualnetError(err)
	}
	virtualnetAudit(ctx, "save Node deployment settings", "control endpoint")
	return map[string]bool{"saved": true}, nil
}

func virtualnetError(err error) *rpc.JsonRpcError {
	return rpc.MakeError(rpc.InvalidParams, err.Error(), nil)
}
func virtualnetAudit(ctx context.Context, action, target string) {
	actor, ip := auditActor(ctx)
	auditlog.Event(ip, actor, "info", "audit.virtualnet", map[string]string{"action": action, "target": target})
}

func virtualnetDiscover(ctx context.Context, _ *rpc.JsonRpcRequest) (any, *rpc.JsonRpcError) {
	if e := denyAPIKey(ctx); e != nil {
		return nil, e
	}
	d, e := virtualnet.Discover(ctx)
	if e != nil {
		return nil, virtualnetError(e)
	}
	if e = virtualnet.ReconcileDiscoveredProfiles(dbcore.GetDBInstance(), d.Peers); e != nil {
		return nil, virtualnetError(errors.New("could not reconcile discovered Node associations"))
	}
	return d, nil
}
func virtualnetProfiles(ctx context.Context, _ *rpc.JsonRpcRequest) (any, *rpc.JsonRpcError) {
	if e := denyAPIKey(ctx); e != nil {
		return nil, e
	}
	var rows []virtualnet.Profile
	if err := virtualnet.ReconcileNodeAssociations(dbcore.GetDBInstance()); err != nil {
		return nil, virtualnetError(errors.New("could not refresh Node associations"))
	}
	if e := dbcore.GetDBInstance().Where("peer_id NOT LIKE ?", "host:%").Find(&rows).Error; e != nil {
		return nil, virtualnetError(errors.New("profile query failed"))
	}
	for i := range rows {
		rows[i].HasCredentials = rows[i].CredentialsPresent()
	}
	clientList, err := listAdminClients()
	if err != nil {
		return nil, virtualnetError(errors.New("could not load server order"))
	}
	return annotateAndSortProfiles(rows, clientList), nil
}
func virtualnetFingerprint(ctx context.Context, req *rpc.JsonRpcRequest) (any, *rpc.JsonRpcError) {
	if e := denyAPIKey(ctx); e != nil {
		return nil, e
	}
	var p virtualnet.ProfileInput
	if e := req.BindParams(&p); e != nil {
		return nil, virtualnetError(errors.New("invalid request"))
	}
	if p.PeerID == virtualnet.HeadHostPeerID {
		result, endpoint, err := authorizeHeadHostEndpoint(ctx, req, p)
		if err != nil {
			return nil, virtualnetError(err)
		}
		if result["error"] != nil {
			return result, nil
		}
		fp, err := virtualnet.Fingerprint(ctx, endpoint.Address, p.Port)
		if err != nil {
			result["error"] = err.Error()
		} else {
			result["fingerprint"] = fp
			result["address"] = endpoint.Address
		}
		return result, nil
	}
	if _, e := virtualnet.FindPeer(ctx, p.PeerID, p.Address); e != nil {
		return nil, virtualnetError(e)
	}
	fp, e := virtualnet.Fingerprint(ctx, p.Address, p.Port)
	if e != nil {
		return nil, virtualnetError(e)
	}
	return map[string]string{"fingerprint": fp, "warning": "Independently verify this fingerprint before saving credentials."}, nil
}
func virtualnetSave(ctx context.Context, req *rpc.JsonRpcRequest) (any, *rpc.JsonRpcError) {
	if e := denyAPIKey(ctx); e != nil {
		return nil, e
	}
	if !virtualnetDeployment.TryLock() {
		return nil, virtualnetError(errors.New("a deployment is in progress"))
	}
	defer virtualnetDeployment.Unlock()
	var p virtualnet.ProfileInput
	if e := req.BindParams(&p); e != nil {
		return nil, virtualnetError(errors.New("invalid request"))
	}
	if p.PeerID == virtualnet.HeadHostPeerID {
		result, endpoint, err := authorizeHeadHostEndpoint(ctx, req, p)
		if err != nil {
			return nil, virtualnetError(err)
		}
		if result["error"] != nil {
			return result, nil
		}
		p.Address = endpoint.Address
		if err = virtualnet.SaveProfile(dbcore.GetDBInstance(), p); err != nil {
			result["error"] = err.Error()
			return result, nil
		}
		hostctl.ClosePeer(p.PeerID)
		virtualnetAudit(ctx, "authorize Head host SSH identity", p.PeerID)
		result["saved"] = true
		return result, nil
	}
	var existing virtualnet.Profile
	if dbcore.GetDBInstance().First(&existing, "peer_id = ?", p.PeerID).Error == nil && existing.HostID != "" {
		return nil, virtualnetError(errors.New("SSH identity of an onboarded host is managed separately; existing management endpoint is retained"))
	}
	old, e := virtualnet.SaveDiscoveredProfile(ctx, dbcore.GetDBInstance(), p)
	if e != nil {
		return nil, virtualnetError(e)
	}
	if old != "" {
		hostctl.ClosePeer(old)
		virtualnetAudit(ctx, "replace restarted peer", old+" -> "+p.PeerID)
	}
	virtualnetAudit(ctx, "save SSH credentials", p.PeerID)
	hostctl.ClosePeer(p.PeerID)
	return map[string]bool{"saved": true}, nil
}
func loadVirtualnetProfile(ctx context.Context, req *rpc.JsonRpcRequest) (virtualnet.Profile, error) {
	var q struct {
		PeerID string `json:"peer_id"`
	}
	if e := req.BindParams(&q); e != nil {
		return virtualnet.Profile{}, errors.New("invalid request")
	}
	var p virtualnet.Profile
	if e := dbcore.GetDBInstance().First(&p, "peer_id = ?", q.PeerID).Error; e != nil {
		return p, errors.New("SSH profile not found")
	}
	if !p.CredentialsPresent() {
		return p, errors.New("configure SSH credentials first")
	}
	if p.PeerID == virtualnet.HeadHostPeerID && !remote.RemoteManagementEnabled() {
		return p, errors.New("站点未启用远程管理")
	}
	_, e := virtualnet.FindProfilePeer(ctx, p)
	return p, e
}

// Never infer the host from discovered peer.Local. Registering this powerful
// exception requires a human session, explicit acknowledgement and reauth.
func authorizeHeadHostEndpoint(ctx context.Context, req *rpc.JsonRpcRequest, in virtualnet.ProfileInput) (map[string]any, virtualnet.Profile, error) {
	var auth struct {
		virtualnetHostAuth
		Confirmed bool `json:"head_host_confirmed"`
	}
	if req.BindParams(&auth) != nil || !auth.Confirmed {
		return nil, virtualnet.Profile{}, errors.New("explicit Head host SSH authorization required")
	}
	result, err := authorizeVirtualnetHost(ctx, auth.virtualnetHostAuth)
	if err != nil {
		return nil, virtualnet.Profile{}, err
	}
	p, err := virtualnet.ResolveHeadHost(ctx, virtualnet.Profile{PeerID: in.PeerID, Address: in.Address, Port: in.Port})
	if err != nil {
		// Preserve grant rotation even when resolution fails.
		result["error"] = err.Error()
		return result, p, nil
	}
	return result, p, nil
}
func virtualnetRemoveDevice(ctx context.Context, req *rpc.JsonRpcRequest) (any, *rpc.JsonRpcError) {
	if e := denyAPIKey(ctx); e != nil {
		return nil, e
	}
	var q struct {
		PeerID    string    `json:"peer_id"`
		UpdatedAt time.Time `json:"updated_at"`
		Confirmed bool      `json:"confirmed"`
	}
	if req.BindParams(&q) != nil || !q.Confirmed {
		return nil, virtualnetError(errors.New("explicit device removal confirmation required"))
	}
	if e := networkLock(); e != nil {
		return nil, e
	}
	defer virtualnetDeployment.Unlock()
	ids, err := virtualnet.RemoveDevice(dbcore.GetDBInstance(), q.PeerID, q.UpdatedAt)
	if err != nil {
		return nil, virtualnetError(err)
	}
	for _, id := range ids {
		hostctl.ClosePeer(id)
	}
	virtualnetAudit(ctx, "remove local device and service data", q.PeerID)
	return map[string]bool{"deleted": true}, nil
}

func virtualnetDelete(ctx context.Context, req *rpc.JsonRpcRequest) (any, *rpc.JsonRpcError) {
	if e := denyAPIKey(ctx); e != nil {
		return nil, e
	}
	var q struct {
		PeerID    string    `json:"peer_id"`
		UpdatedAt time.Time `json:"updated_at"`
		Confirmed bool      `json:"confirmed"`
	}
	if e := req.BindParams(&q); e != nil || q.PeerID == "" || q.UpdatedAt.IsZero() || !q.Confirmed || strings.HasPrefix(q.PeerID, "host:") {
		return nil, virtualnetError(errors.New("explicit credential removal confirmation and revision required"))
	}
	if !virtualnetDeployment.TryLock() {
		return nil, virtualnetError(errors.New("a deployment is in progress"))
	}
	defer virtualnetDeployment.Unlock()
	db := dbcore.GetDBInstance()
	var linked virtualnet.Profile
	forget := func() error { return virtualnet.ForgetCredentials(db, q.PeerID) }
	if db.First(&linked, "peer_id = ?", q.PeerID).Error != nil {
		return nil, virtualnetError(errors.New("SSH profile not found"))
	}
	if !linked.UpdatedAt.Equal(q.UpdatedAt) {
		return nil, virtualnetError(errors.New("SSH profile changed; refresh before removing credentials"))
	}
	if linked.HostID != "" {
		forget = func() error { return virtualnet.ForgetNetworkHost(db, linked.HostID) }
	}
	if e := forget(); e != nil {
		return nil, virtualnetError(e)
	}
	if linked.HostID != "" {
		closeNetworkHostSessions(linked.HostID)
	}
	virtualnetAudit(ctx, "delete SSH credentials", q.PeerID)
	hostctl.ClosePeer(q.PeerID)
	return map[string]bool{"deleted": true}, nil
}
func virtualnetTest(ctx context.Context, req *rpc.JsonRpcRequest) (any, *rpc.JsonRpcError) {
	if e := denyAPIKey(ctx); e != nil {
		return nil, e
	}
	p, e := loadVirtualnetProfile(ctx, req)
	if e != nil {
		return nil, virtualnetError(e)
	}
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	e = virtualnet.Test(ctx, p)
	virtualnetAudit(ctx, "test SSH connection", p.PeerID)
	if e != nil {
		return nil, virtualnetError(e)
	}
	return map[string]bool{"ok": true}, nil
}
func virtualnetJobs(ctx context.Context, _ *rpc.JsonRpcRequest) (any, *rpc.JsonRpcError) {
	if e := denyAPIKey(ctx); e != nil {
		return nil, e
	}
	var rows []virtualnet.Job
	if e := dbcore.GetDBInstance().Order("created_at DESC").Limit(50).Find(&rows).Error; e != nil {
		return nil, virtualnetError(errors.New("job query failed"))
	}
	// Older Head versions stored informational text in the error field on success.
	for i := range rows {
		if rows[i].Status == "succeeded" && rows[i].Stage == "node_update_complete" {
			rows[i].Error = ""
		}
	}
	return rows, nil
}
func virtualnetDeploy(ctx context.Context, req *rpc.JsonRpcRequest) (any, *rpc.JsonRpcError) {
	if e := denyAPIKey(ctx); e != nil {
		return nil, e
	}
	var options struct {
		ConfirmationToken  string `json:"confirmation_token"`
		OverwriteConfirmed bool   `json:"overwrite_confirmed"`
		RetireStale        bool   `json:"retire_stale"`
	}
	if e := req.BindParams(&options); e != nil {
		return nil, virtualnetError(errors.New("invalid request"))
	}
	if !virtualnetDeployment.TryLock() {
		return nil, virtualnetError(errors.New("a deployment is already running"))
	}
	p, e := loadVirtualnetProfile(ctx, req)
	if e != nil {
		virtualnetDeployment.Unlock()
		return nil, virtualnetError(e)
	}
	peer, e := virtualnet.FindProfilePeer(ctx, p)
	if e != nil {
		virtualnetDeployment.Unlock()
		return nil, virtualnetError(e)
	}
	settings, e := virtualnet.LoadSettings(dbcore.GetDBInstance())
	if e != nil {
		virtualnetDeployment.Unlock()
		return nil, virtualnetError(e)
	}
	if _, e := settings.Endpoint(); e != nil {
		virtualnetDeployment.Unlock()
		return nil, virtualnetError(e)
	}
	stale, e := consumeVirtualnetActionConfirmation(ctx, options.ConfirmationToken, p, settings, options.OverwriteConfirmed, "deploy")
	if e != nil {
		virtualnetDeployment.Unlock()
		return nil, virtualnetError(e)
	}
	db := dbcore.GetDBInstance()
	job := virtualnet.Job{ID: uuid.NewString(), PeerID: p.PeerID, Status: "running", Stage: "preflight"}
	if e := db.Create(&job).Error; e != nil {
		virtualnetDeployment.Unlock()
		return nil, virtualnetError(errors.New("could not create deployment job"))
	}
	if options.OverwriteConfirmed {
		virtualnetAudit(ctx, "force overwrite managed Node", p.PeerID)
	} else {
		virtualnetAudit(ctx, "deploy Node", p.PeerID)
	}
	auditCtx := context.WithoutCancel(ctx)
	go func() {
		defer virtualnetDeployment.Unlock()
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
		defer cancel()
		update := func(status, stage, message string) bool {
			if e := virtualnet.UpdateJob(db, job.ID, p.NodeUUID, status, stage, message); e != nil {
				logger.Errorf("virtualnet", "Deployment %s: status persistence failed at %s; execution stopped, inspect remote installation", job.ID, stage)
				return false
			}
			return true
		}
		installation, e := virtualnet.InspectInstallation(ctx, p)
		if e != nil {
			update("failed", "preflight", e.Error())
			return
		}
		if installation.Existing() && !options.OverwriteConfirmed {
			update("failed", "preflight", "installation changed; inspect and confirm overwrite again")
			return
		}
		var id, token string
		// Force a fresh trusted catalog before registering a Node or touching
		// remote data. Freeze the chosen digest for this entire transaction.
		releases, _, e := releasefeed.Fetch(ctx, "node", true)
		if e != nil {
			update("failed", "release_check", "could not read Node release catalog; deployment stopped")
			return
		}
		release, e := releasefeed.LatestNodeForInstall(releases, utils.CurrentVersion, "linux/amd64")
		if e != nil {
			update("failed", "release_check", e.Error())
			return
		}
		if !update("running", "image_acquisition", "") {
			return
		}
		var profiles []virtualnet.Profile
		var policies []virtualnet.Policy
		var donors []virtualnet.Profile
		if db.Find(&profiles).Error == nil && db.Find(&policies).Error == nil {
			if discovery, err := virtualnet.Discover(ctx); err == nil {
				donors = virtualnet.RelayCandidates(discovery.Peers, profiles, policies, p.PeerID)
			}
		}
		preparedImage, e := virtualnet.EnsureDeploymentImage(ctx, p, donors, release)
		if e != nil {
			update("failed", "image_acquisition", e.Error())
			return
		}
		if p.NodeUUID != "" {
			id = p.NodeUUID
			token, e = clients.GetClientTokenByUUID(id)
		} else {
			id, token, e = clients.CreateClientWithName(peer.NodeName())
		}
		if e != nil {
			update("failed", "registration", "could not register Node")
			return
		}
		p.NodeUUID = id
		// Persist the association before touching the remote host. Retain it on failure for investigation;
		// never create a second token or silently overwrite a partial installation on retry.
		association := db.Model(&virtualnet.Profile{}).Where("peer_id = ?", p.PeerID).Update("node_uuid", id)
		if association.Error != nil || association.RowsAffected != 1 {
			update("failed", "registration", "could not save Node association")
			return
		}
		compose, e := virtualnet.ComposeRelease(token, settings, release)
		compose = strings.Replace(compose, "image: "+release.Image, "image: "+preparedImage, 1)
		if e != nil {
			update("failed", "compose", e.Error())
			return
		}
		if !update("running", "compose", "") {
			return
		}
		previousUpdatedAt := time.Time{}
		if node, nodeErr := clients.GetClientByUUID(id); nodeErr == nil {
			previousUpdatedAt = node.UpdatedAt
		}
		if e := virtualnet.DeployPrepared(ctx, p, compose, options.OverwriteConfirmed); e != nil {
			update("failed", "compose", e.Error()+"; partial installation is preserved; inspect enb/node in the SSH login user's home before retrying")
			return
		}
		state := db.Model(&virtualnet.Profile{}).Where("peer_id = ?", p.PeerID).Update("paused", false)
		if state.Error != nil || state.RowsAffected != 1 {
			update("failed", "compose", "container started but deployment state could not be saved")
			return
		}
		if !update("running", "awaiting_agent", "") {
			return
		}
		if e := waitNodeVersion(ctx, id, previousUpdatedAt, release.Version); e != nil {
			update("failed", "awaiting_agent", e.Error()+"; verify virtual control URL and TLS")
			return
		}
		if options.OverwriteConfirmed && options.RetireStale && len(stale) > 0 && !retireStaleDevices(ctx, auditCtx, p, stale) {
			update("succeeded", "online", "Node online; some old device records were retained. Review them in Virtual Network.")
			return
		}
		update("succeeded", "online", "")
	}()
	return job, nil
}

// Re-discover only after the replacement Agent connects. A stale dialog must
// never delete a peer that has since returned or changed its association.
func retireStaleDevices(ctx, auditCtx context.Context, p virtualnet.Profile, confirmed []virtualnet.StaleDevice) bool {
	db := dbcore.GetDBInstance()
	eligible, err := virtualnet.StaleDevices(ctx, db, p)
	if err != nil {
		return false
	}
	removed := 0
	for _, old := range eligible {
		for _, request := range confirmed {
			if request.PeerID != old.PeerID || request.NodeUUID != old.NodeUUID || !request.UpdatedAt.Equal(old.UpdatedAt) {
				continue
			}
			if _, err := virtualnet.RemoveDevice(db, old.PeerID, old.UpdatedAt); err == nil {
				hostctl.ClosePeer(old.PeerID)
				virtualnetAudit(auditCtx, "retire replaced device", old.PeerID)
				removed++
			}
			break
		}
	}
	return removed == len(confirmed)
}
