package virtualnet

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"time"

	v2 "github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/protocol/v2"
	agent "github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/web/agent"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type containerWaiter struct {
	node string
	ch   chan v2.ContainersResult
}

var containerWaiters = struct {
	sync.Mutex
	items map[string]containerWaiter
}{items: map[string]containerWaiter{}}

var containerCapabilities sync.Map

type containerCapability struct {
	connectionID int64
	version      int
}

// Only a pull read on this exact live WebSocket can advertise this capability.
func SetContainerCapability(node string, connectionID int64, version int) {
	conn := agent.GetConnectedClient(node)
	if conn != nil && conn.ID == connectionID {
		containerCapabilities.Store(node, containerCapability{connectionID, version})
	}
}

func CompleteContainerResult(node string, result v2.ContainersResult) {
	containerWaiters.Lock()
	w, ok := containerWaiters.items[result.RequestID]
	containerWaiters.Unlock()
	if !ok || w.node != node || len(result.Data) > 1<<20 {
		return
	}
	select {
	case w.ch <- result:
	default:
	}
}

// ContainerNodeProfile resolves an explicit host association without opening
// SSH, requiring credentials, or requiring live EasyTier discovery.
func ContainerNodeProfile(db *gorm.DB, id string) (Profile, PolicyInput, error) {
	var p Profile
	if db.First(&p, "peer_id = ?", id).Error != nil {
		return p, PolicyInput{}, errors.New("host association unavailable")
	}
	if hostID, managed := strings.CutPrefix(p.PeerID, "host:"); managed && hostID != "" {
		var linked []Profile
		if db.Where("(host_id = ? OR peer_id = ?) AND node_uuid <> ''", hostID, p.PeerID).Find(&linked).Error != nil {
			return p, PolicyInput{}, errors.New("Node association unavailable")
		}
		ids := map[string]bool{}
		var selected Profile
		for _, candidate := range linked {
			ids[candidate.NodeUUID] = true
			if candidate.PeerID == p.PeerID || selected.PeerID == "" {
				selected = candidate
			}
		}
		if len(ids) != 1 {
			return p, PolicyInput{}, errors.New("configure a unique Node association for this host")
		}
		p = selected
	}
	if p.NodeUUID == "" || p.Paused {
		return p, PolicyInput{}, errors.New("associated running Node required; SSH fallback is disabled")
	}
	policy, e := LoadPolicy(db, p.PeerID)
	if e != nil {
		return p, policy, e
	}
	if !policy.NodeContainers {
		return p, policy, errors.New("enable host container management in Virtual Network → Permissions & host management")
	}
	return p, policy, nil
}

func NodeContainerCall(ctx context.Context, p Profile, action string, payload any) (json.RawMessage, error) {
	conn := agent.GetConnectedClient(p.NodeUUID)
	if conn == nil {
		return nil, errors.New("Node is offline or has no live control connection; no SSH fallback")
	}
	value, _ := containerCapabilities.Load(p.NodeUUID)
	capability, _ := value.(containerCapability)
	if capability.version < 1 || capability.version > 2 || capability.connectionID != conn.ID {
		return nil, errors.New("Node has not advertised host container management v1; upgrade and enable the capability first")
	}
	if containerVersionMutation(action, payload) && capability.version < 2 {
		return nil, errors.New("upgrade Node: host container management v2 is required to preserve per-container versions before changes")
	}
	b, e := json.Marshal(payload)
	if e != nil || len(b) > 512<<10 {
		return nil, errors.New("container request too large")
	}
	id := uuid.NewString()
	deadline := time.Now().Add(3 * time.Minute)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	w := containerWaiter{p.NodeUUID, make(chan v2.ContainersResult, 1)}
	containerWaiters.Lock()
	if len(containerWaiters.items) >= 64 {
		containerWaiters.Unlock()
		return nil, errors.New("too many container operations")
	}
	containerWaiters.items[id] = w
	containerWaiters.Unlock()
	defer func() { containerWaiters.Lock(); delete(containerWaiters.items, id); containerWaiters.Unlock() }()
	if ctx.Err() != nil || agent.GetConnectedClient(p.NodeUUID) != conn {
		return nil, errors.New("Node connection or authorization changed before dispatch")
	}
	// Send once on the live connection; do not queue mutations for later delivery.
	if e = conn.WriteJSON(v2.Request{JSONRPC: v2.Version, Method: v2.MethodAgentContainers, Params: v2.ContainersRequest{RequestID: id, Action: action, Payload: b, Deadline: deadline}}); e != nil {
		return nil, errors.New("container delivery uncertain; inspect host state before retrying")
	}
	timer := time.NewTimer(time.Until(deadline))
	defer timer.Stop()
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case result := <-w.ch:
			if result.Error != "" {
				return nil, errors.New(result.Error)
			}
			return result.Data, nil
		case <-ctx.Done():
		case <-timer.C:
		case <-tick.C:
			if agent.GetConnectedClient(p.NodeUUID) == conn {
				continue
			}
		}
		break
	}
	_ = conn.WriteJSON(v2.Request{JSONRPC: v2.Version, Method: v2.MethodAgentContainersCancel, Params: v2.ContainersRequest{RequestID: id}})
	return nil, errors.New("Node operation interrupted or timed out; verify host state before retrying")
}

func containerVersionMutation(action string, payload any) bool {
	switch action {
	case "container-configure", "container-compose-apply", "container-start", "container-stop", "container-restart", "container-pause", "container-unpause", "container-remove":
		return true
	case "compose":
		b, _ := json.Marshal(payload)
		var q struct {
			Action string `json:"action"`
		}
		_ = json.Unmarshal(b, &q)
		return q.Action == "apply" || q.Action == "start" || q.Action == "stop" || q.Action == "restart"
	}
	return false
}
