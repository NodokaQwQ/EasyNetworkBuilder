package jsonrpc

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/database/clients"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/database/dbcore"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/database/models"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/pkg/releasefeed"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/pkg/rpc"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/utils"
	logger "github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/utils/log"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/virtualnet"
	agent_runtime "github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/web/agent"
	"github.com/google/uuid"
)

func init() {
	reg("virtualnet.node.releases", virtualnetNodeReleases, "Read approved ENB Node images and current Agent version")
	reg("virtualnet.node.update", virtualnetNodeUpdate, "Explicitly upgrade a managed Node preserving configuration and snapshots")
}

func virtualnetNodeReleases(ctx context.Context, req *rpc.JsonRpcRequest) (any, *rpc.JsonRpcError) {
	if e := denyAPIKey(ctx); e != nil {
		return nil, e
	}
	p, err := loadVirtualnetProfile(ctx, req)
	if err != nil {
		return nil, virtualnetError(err)
	}
	var options struct {
		Force bool `json:"force"`
	}
	if err := req.BindParams(&options); err != nil {
		return nil, virtualnetError(err)
	}
	releases, checked, feedErr := releasefeed.Fetch(ctx, "node", options.Force)
	result := map[string]any{"releases": []releasefeed.Release{}, "checked_at": checked, "supported": p.NodeUUID != "" && !p.Paused && p.CredentialsPresent(), "scope": "managed ~/enb/node only; SSH preflight required"}
	if feedErr != nil {
		result["check_error"] = feedErr.Error()
	}
	if p.NodeUUID != "" {
		if node, e := clients.GetClientByUUID(p.NodeUUID); e == nil {
			result["current_version"] = node.Version
			compatible := []releasefeed.Release{}
			for _, release := range releases {
				if release.Compatible(node.Version, utils.CurrentVersion, "linux/amd64") {
					compatible = append(compatible, release)
				}
			}
			result["releases"] = compatible
		}
	}
	return result, nil
}

func virtualnetNodeUpdate(ctx context.Context, req *rpc.JsonRpcRequest) (any, *rpc.JsonRpcError) {
	if e := denyAPIKey(ctx); e != nil {
		return nil, e
	}
	var in struct {
		virtualnetHostAuth
		Version   string `json:"version"`
		Image     string `json:"image"`
		Confirmed bool   `json:"confirmed"`
	}
	if err := req.BindParams(&in); err != nil || !in.Confirmed {
		return nil, virtualnetError(errors.New("explicit Node downtime and snapshot rollback confirmation required"))
	}
	if !virtualnetDeployment.TryLock() {
		return nil, virtualnetError(errors.New("a deployment is in progress"))
	}
	locked := true
	defer func() {
		if locked {
			virtualnetDeployment.Unlock()
		}
	}()
	p, err := loadVirtualnetProfile(ctx, req)
	if err != nil {
		return nil, virtualnetError(err)
	}
	if p.NodeUUID == "" || p.Paused {
		return nil, virtualnetError(errors.New("associated running managed Node required"))
	}
	db := dbcore.GetDBInstance()
	var runningJobs []virtualnet.Job
	if err := db.Where("peer_id = ? AND status = ?", p.PeerID, "running").Find(&runningJobs).Error; err != nil {
		return nil, virtualnetError(errors.New("could not inspect unfinished deployment tasks"))
	}
	for _, running := range runningJobs {
		if strings.HasPrefix(running.Stage, "node_update_") && !running.UpdatedAt.IsZero() && time.Since(running.UpdatedAt) > 30*time.Minute {
			if err := virtualnet.UpdateJob(db, running.ID, p.NodeUUID, "rollback_failed", "node_update_interrupted", "Head stopped during Node update; inspect the remote transaction before retrying"); err != nil {
				return nil, virtualnetError(err)
			}
		}
	}
	policy, err := virtualnet.LoadPolicy(db, p.PeerID)
	if err != nil {
		return nil, virtualnetError(err)
	}
	if !policy.NodeDocker {
		return nil, virtualnetError(errors.New("managed Node Docker permission required"))
	}
	node, err := clients.GetClientByUUID(p.NodeUUID)
	if err != nil {
		return nil, virtualnetError(err)
	}
	// Re-fetch at submission. Freeze this validated release in the transaction;
	// rollback must not depend on the network/feed remaining available.
	releases, _, err := releasefeed.Fetch(ctx, "node", true)
	if err != nil {
		return nil, virtualnetError(err)
	}
	var release virtualnet.NodeRelease
	for _, candidate := range releases {
		if candidate.Version == in.Version && candidate.Image == in.Image && candidate.Compatible(node.Version, utils.CurrentVersion, "linux/amd64") {
			release = candidate
			break
		}
	}
	if release.Image == "" {
		return nil, virtualnetError(errors.New("target is not a compatible approved ENB Node release"))
	}
	// Existing policy format uses the Docker Hub short repository name.
	policyImage := strings.TrimPrefix(release.Image, "docker.io/")
	previous, online := agent_runtime.ActiveConnectionID(p.NodeUUID)
	if !online {
		return nil, virtualnetError(errors.New("Node must be online before update"))
	}
	result, err := authorizeHostOperation(ctx, in.virtualnetHostAuth, true)
	if err != nil {
		return nil, virtualnetError(err)
	}
	var active int64
	if err := db.Model(&virtualnet.Job{}).Where("peer_id = ? AND status IN ?", p.PeerID, []string{"running", "rollback_failed"}).Count(&active).Error; err != nil || active != 0 {
		result["error"] = "unfinished task requires inspection before another update"
		return result, nil
	}
	id := strings.ReplaceAll(uuid.NewString(), "-", "")
	job := virtualnet.Job{ID: id, PeerID: p.PeerID, NodeUUID: p.NodeUUID, Status: "running", Stage: "node_update_preflight"}
	if err := db.Create(&job).Error; err != nil {
		result["error"] = "could not persist Node update task"
		return result, nil
	}
	oldVersion, oldPermissions, oldRemote := node.Version, node.RemotePermissions, node.RemoteControlEnabled
	virtualnetAudit(ctx, "upgrade managed Node to "+release.Version, p.PeerID)
	locked = false
	go func() {
		defer virtualnetDeployment.Unlock()
		operation, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		defer cancel()
		update := func(status, stage, message string) error {
			return virtualnet.UpdateJob(db, id, p.NodeUUID, status, stage, message)
		}
		started := time.Now().UTC()
		var donors []virtualnet.Profile
		var profiles []virtualnet.Profile
		var policies []virtualnet.Policy
		if db.Find(&profiles).Error == nil && db.Find(&policies).Error == nil {
			if discovery, discoveryErr := virtualnet.Discover(operation); discoveryErr == nil {
				donors = virtualnet.RelayCandidates(discovery.Peers, profiles, policies, p.PeerID)
			}
		}
		preparedImage, imageErr := virtualnet.EnsureDeploymentImage(operation, p, donors, release)
		prepared := release
		if imageErr == nil {
			prepared.Image = preparedImage
		}
		err := imageErr
		if err == nil {
			err = update("running", "node_update_prepared_image", "")
		}
		if err != nil {
			if update("failed", "node_update_prepared_image", err.Error()) != nil {
				logger.Errorf("virtualnet", "Node update %s image preparation failure could not be saved", id)
			}
			return
		}
		err = virtualnet.NodeUpdate(operation, p, prepared, id, "prepare")
		if err == nil {
			err = update("running", "node_update_awaiting_agent", "")
		}
		if err == nil {
			verify, done := context.WithTimeout(operation, 90*time.Second)
			err = waitNodeUpdate(verify, p.NodeUUID, started, release.Version, oldPermissions, oldRemote)
			done()
		}
		if err == nil {
			err = virtualnet.NodeUpdate(operation, p, prepared, id, "commit")
		}
		if err == nil {
			// Preserve every permission; only record the successfully verified image.
			result := db.Model(&virtualnet.Policy{}).Where("peer_id = ? AND revision = ?", p.PeerID, policy.Revision).Updates(map[string]any{"node_image": policyImage, "revision": policy.Revision + 1})
			if result.Error != nil || result.RowsAffected != 1 {
				if update("rollback_failed", "node_update_state", "Node upgraded but policy image state could not be saved; inspect before changing permissions") != nil {
					logger.Errorf("virtualnet", "Node %s upgraded but policy state persistence failed", id)
				}
				return
			}
			if update("succeeded", "node_update_complete", "") != nil {
				logger.Errorf("virtualnet", "Node update %s completed but final status persistence failed", id)
			}
			return
		}
		_ = update("running", "node_update_rollback", "Upgrade not confirmed; attempting previous image and snapshot")
		rollback, done := context.WithTimeout(context.Background(), 3*time.Minute)
		defer done()
		after := time.Now().UTC()
		if e := virtualnet.NodeUpdate(rollback, p, prepared, id, "rollback"); e != nil {
			_ = update("rollback_failed", "node_update_manual_recovery", "SSH rollback failed; installation/transaction backups retained; host inspection required")
			return
		}
		// A preflight failure may leave the original connection untouched.
		connection, stillOnline := agent_runtime.ActiveConnectionID(p.NodeUUID)
		if !(stillOnline && connection == previous) {
			if e := waitNodeUpdate(rollback, p.NodeUUID, after, oldVersion, oldPermissions, oldRemote); e != nil {
				_ = update("rollback_failed", "node_update_manual_recovery", "Old Agent reconnect not confirmed; inspect remote transaction")
				return
			}
		}
		if e := virtualnet.NodeUpdate(rollback, p, prepared, id, "finish_rollback"); e != nil {
			_ = update("rollback_failed", "node_update_manual_recovery", "Could not finalize rollback marker")
			return
		}
		_ = update("rolled_back", "node_update_rolled_back", "Upgrade not applied; old Agent and permissions verified; inspect retained backup before retry")
	}()
	result["job"] = job
	return result, nil
}

// nodeUpdateConfirmed uses the fresh basic-info write as the restart marker.
// HTTP presence can retain its connection ID across a short container restart,
// so a changed connection ID is not a reliable proof that the new Agent is up.
func nodeUpdateConfirmed(node models.Client, online bool, after time.Time, version, permissions string, remote bool) bool {
	return nodeVersionReportedAfter(node, online, after, version) && nodePermissionsConfirmed(node, permissions, remote)
}

func nodeVersionReportedAfter(node models.Client, online bool, after time.Time, version string) bool {
	return nodeReportedAfter(node, online, after) && reportedNodeVersionMatches(node.Version, version)
}

func reportedNodeVersionMatches(reported, expected string) bool {
	reported = strings.TrimSpace(reported)
	expected = strings.TrimSpace(expected)
	if reported == expected {
		return true
	}
	base, build, hasBuild := strings.Cut(reported, "+")
	return hasBuild && base == expected && strings.TrimSpace(build) != ""
}

func nodeReportedAfter(node models.Client, online bool, after time.Time) bool {
	return online && node.UpdatedAt.After(after)
}

func nodePermissionsConfirmed(node models.Client, permissions string, remote bool) bool {
	return node.RemotePermissions == permissions && node.RemoteControlEnabled == remote
}

func waitNodeVersion(ctx context.Context, id string, after time.Time, version string) error {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		node, err := clients.GetClientByUUID(id)
		_, online := agent_runtime.ActiveConnectionID(id)
		if err == nil && nodeVersionReportedAfter(node, online, after, version) {
			return nil
		}
		select {
		case <-ctx.Done():
			return errors.New("new Agent version not confirmed")
		case <-ticker.C:
		}
	}
}

func waitNodeUpdate(ctx context.Context, id string, after time.Time, version, permissions string, remote bool) error {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		node, err := clients.GetClientByUUID(id)
		_, online := agent_runtime.ActiveConnectionID(id)
		if err == nil && nodeUpdateConfirmed(node, online, after, version, permissions, remote) {
			return nil
		}
		select {
		case <-ctx.Done():
			return errors.New("new Agent version/permissions not confirmed")
		case <-ticker.C:
		}
	}
}
