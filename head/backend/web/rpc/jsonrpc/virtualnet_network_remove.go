package jsonrpc

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/database/clients"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/database/dbcore"
	d_notification "github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/database/notification"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/pkg/rpc"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/utils/notifier"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/virtualnet"
	agent_runtime "github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/web/agent"
	remote_api "github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/web/api/remote"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/web/firewall"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/web/hostctl"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type networkRemovalHost struct {
	host    virtualnet.NetworkHost
	profile virtualnet.Profile
}

func init() {
	reg("virtualnet.network.host.remove", virtualnetNetworkHostRemove, "Permanently remove a managed EasyTier member, Node and Head server record")
}

func virtualnetNetworkHostRemove(ctx context.Context, req *rpc.JsonRpcRequest) (any, *rpc.JsonRpcError) {
	if e := denyAPIKey(ctx); e != nil {
		return nil, e
	}
	var in struct {
		virtualnetHostAuth
		HostID    string    `json:"host_id"`
		UpdatedAt time.Time `json:"updated_at"`
		Confirmed bool      `json:"confirmed"`
	}
	if req.BindParams(&in) != nil || in.HostID == "" || in.UpdatedAt.IsZero() || !in.Confirmed {
		return nil, virtualnetError(errors.New("explicit virtual network member removal confirmation required"))
	}
	if e := networkLock(); e != nil {
		return nil, e
	}
	accepted := false
	defer func() {
		if !accepted {
			virtualnetDeployment.Unlock()
		}
	}()
	db := dbcore.GetDBInstance()
	n, err := virtualnet.LoadNetwork(db)
	if err != nil {
		return nil, virtualnetError(err)
	}
	if n.NeedsRecovery {
		return nil, virtualnetError(errors.New("resolve pending TOML/identity recovery before removing a member"))
	}
	var h virtualnet.NetworkHost
	if db.First(&h, "id = ?", in.HostID).Error != nil || !h.UpdatedAt.Equal(in.UpdatedAt) {
		return nil, virtualnetError(errors.New("server changed or missing; refresh before removing it"))
	}
	if n.ObserverHostID == h.ID {
		return nil, virtualnetError(errors.New("switch the EasyTier discovery source before removing this server"))
	}
	if h.State != "joined" && h.State != "seed_ready" || h.PeerID == "" {
		return nil, virtualnetError(errors.New("only a verified EasyTier member can be removed from the virtual network"))
	}
	grantResult, err := authorizeVirtualnetHost(ctx, in.virtualnetHostAuth)
	if err != nil {
		return nil, virtualnetError(err)
	}
	if err := virtualnet.ReconcileHostPeer(db, h); err != nil {
		return nil, virtualnetError(err)
	}
	if db.First(&h, "id = ?", in.HostID).Error != nil || !h.UpdatedAt.Equal(in.UpdatedAt) {
		return nil, virtualnetError(errors.New("server changed during verification; refresh before removing it"))
	}
	var hostProfile virtualnet.Profile
	if db.First(&hostProfile, "peer_id = ?", h.ProfileID()).Error != nil || !hostProfile.CredentialsPresent() {
		return nil, virtualnetError(errors.New("managed server SSH credentials are unavailable; removal cannot be completed"))
	}
	nodeProfile := hostProfile
	var linkedProfile virtualnet.Profile
	if db.First(&linkedProfile, "peer_id = ?", h.PeerID).Error == nil && linkedProfile.HostID == h.ID {
		if linkedProfile.NodeUUID != "" && !linkedProfile.CredentialsPresent() {
			return nil, virtualnetError(errors.New("managed Node SSH credentials are unavailable; removal cannot be completed"))
		}
		if linkedProfile.NodeUUID != "" {
			nodeProfile = linkedProfile
		}
	}
	var hosts []virtualnet.NetworkHost
	if db.Where("id <> ? AND state <> ?", h.ID, "configured").Find(&hosts).Error != nil {
		return nil, virtualnetError(errors.New("could not inspect the other managed EasyTier servers"))
	}
	remaining := make([]networkRemovalHost, 0, len(hosts))
	for _, other := range hosts {
		var profile virtualnet.Profile
		if db.First(&profile, "peer_id = ?", other.ProfileID()).Error != nil || !profile.CredentialsPresent() {
			return nil, virtualnetError(errors.New("another managed EasyTier server has no usable SSH credentials; removal stopped"))
		}
		remaining = append(remaining, networkRemovalHost{host: other, profile: profile})
	}
	job := virtualnet.Job{ID: uuid.NewString(), PeerID: h.ProfileID(), NodeUUID: nodeProfile.NodeUUID, Status: "running", Stage: "easytier_remove_node"}
	if db.Create(&job).Error != nil {
		return nil, virtualnetError(errors.New("could not create EasyTier removal job"))
	}
	virtualnetAudit(ctx, "remove EasyTier member, Node and managed server", h.ID)
	accepted = true
	go runNetworkHostRemoval(context.Background(), db, n, h, hostProfile, nodeProfile, remaining, job)
	grantResult["job"] = job
	return grantResult, nil
}

func runNetworkHostRemoval(ctx context.Context, db *gorm.DB, n virtualnet.Network, target virtualnet.NetworkHost, hostProfile, nodeProfile virtualnet.Profile, remaining []networkRemovalHost, job virtualnet.Job) {
	defer virtualnetDeployment.Unlock()
	ctx, cancel := context.WithTimeout(ctx, 20*time.Minute)
	defer cancel()
	update := func(status, stage, message string) bool {
		return virtualnet.UpdateJob(db, job.ID, nodeProfile.NodeUUID, status, stage, message) == nil
	}
	fail := func(stage string, err error) {
		update("failed", stage, err.Error())
	}

	if nodeProfile.NodeUUID != "" {
		if !update("running", "easytier_stop_node", "") {
			return
		}
		if !nodeProfile.Paused {
			if err := virtualnet.Lifecycle(ctx, nodeProfile, false); err != nil {
				fail("easytier_stop_node", errors.New("could not stop the managed Node; the server was kept"))
				return
			}
		}
	}

	issues := []string{}
	if !update("running", "easytier_clean_peers", "") {
		return
	}
	for _, other := range remaining {
		text, err := virtualnet.ReadHostTOML(ctx, other.profile, other.host)
		if err != nil {
			issues = append(issues, other.host.Hostname+": could not read configuration")
			continue
		}
		candidate, changed, err := virtualnet.RemovePeerFromTOML(text, target, hostProfile.Address)
		if err != nil {
			issues = append(issues, other.host.Hostname+": configuration could not be inspected")
			continue
		}
		if !changed {
			continue
		}
		tx, err := virtualnet.BeginHostConfig(ctx, other.profile, other.host, virtualnet.ConfigDigest(text), candidate)
		if err != nil {
			issues = append(issues, other.host.Hostname+": configuration was not applied")
			continue
		}
		if err := virtualnet.FinishHostConfig(ctx, tx, true); err != nil {
			issues = append(issues, other.host.Hostname+": configuration commit failed")
		}
	}
	// Do not stop or delete the target while another member may still point at
	// it. A failed remote edit leaves the target and all credentials available
	// for a later retry; successful edits are idempotent on the next attempt.
	if len(issues) > 0 {
		update("failed", "easytier_clean_peers", fmt.Sprintf("peer configuration cleanup needs retry: %s", strings.Join(issues, "; ")))
		return
	}
	if peers, changed := virtualnet.RemoveNetworkPeerEntries(n.Peers, target, hostProfile.Address); changed {
		result := db.Model(&virtualnet.Network{}).Where("id = ? AND revision = ?", n.ID, n.Revision).
			Select("Peers", "Revision").Updates(&virtualnet.Network{Peers: peers, Revision: n.Revision + 1})
		if result.Error != nil || result.RowsAffected != 1 {
			fail("easytier_remove_network_peer", errors.New("Head network changed; reload and retry member removal"))
			return
		}
	}

	if !update("running", "easytier_stop_target", "") {
		return
	}
	if err := virtualnet.StopNetworkHost(ctx, hostProfile, target); err != nil {
		fail("easytier_stop_target", err)
		return
	}
	if nodeProfile.NodeUUID != "" {
		if err := deleteNetworkNode(nodeProfile.NodeUUID); err != nil {
			// The remote services are already stopped, so retain the Head host and
			// encrypted profiles. A retry can finish local Node cleanup safely.
			fail("easytier_delete_node", err)
			return
		}
	}
	if !update("running", "easytier_delete_host", "") {
		return
	}
	ids, err := virtualnet.RemoveDevice(db, target.ProfileID(), target.UpdatedAt)
	if err != nil {
		fail("easytier_delete_host", err)
		return
	}
	for _, id := range ids {
		hostctl.ClosePeer(id)
	}
	var hosts int64
	if err := db.Model(&virtualnet.NetworkHost{}).Where("id = ?", target.ID).Count(&hosts).Error; err != nil || hosts != 0 {
		fail("easytier_delete_host", errors.New("Head server removal could not be verified"))
		return
	}
	var profiles int64
	if err := db.Model(&virtualnet.Profile{}).Where("peer_id = ? OR host_id = ?", target.ProfileID(), target.ID).Count(&profiles).Error; err != nil || profiles != 0 {
		fail("easytier_delete_host", errors.New("Head server profile removal could not be verified"))
		return
	}
	update("succeeded", "easytier_removed", "")
}

func deleteNetworkNode(nodeUUID string) error {
	remote_api.CloseClientSessions(nodeUUID)
	agent_runtime.DeleteConnectedClients(nodeUUID)
	firewall.ClearNode(nodeUUID)
	notifier.ForgetClient(nodeUUID)
	if _, err := clients.GetClientByUUID(nodeUUID); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		return errors.New("could not inspect the Node panel record")
	}
	if err := clients.DeleteClient(nodeUUID); err != nil {
		if _, lookupErr := clients.GetClientByUUID(nodeUUID); !errors.Is(lookupErr, gorm.ErrRecordNotFound) {
			return errors.New("could not delete the Node panel record")
		}
	}
	remote_api.CloseClientSessions(nodeUUID)
	agent_runtime.DeleteConnectedClients(nodeUUID)
	notifier.ForgetClient(nodeUUID)
	_ = d_notification.ReloadLoadNotificationSchedule()
	return nil
}
