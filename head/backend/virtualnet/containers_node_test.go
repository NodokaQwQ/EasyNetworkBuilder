package virtualnet

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	v2 "github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/protocol/v2"
	agent "github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/web/agent"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/web/connection"
)

func TestContainerNodeRequiresExplicitPermissionNotSSH(t *testing.T) {
	db := serviceTestDB(t)
	if e := db.AutoMigrate(&Policy{}); e != nil {
		t.Fatal(e)
	}
	p := Profile{PeerID: "peer", NodeUUID: "node"}
	if e := db.Create(&p).Error; e != nil {
		t.Fatal(e)
	}
	if _, _, e := ContainerNodeProfile(db, p.PeerID); e == nil {
		t.Fatal("default enabled")
	}
	if e := SavePolicy(db, PolicyInput{Policy: Policy{PeerID: p.PeerID, NodeContainers: true}}); e != nil {
		t.Fatal(e)
	}
	got, _, e := ContainerNodeProfile(db, p.PeerID)
	if e != nil || got.NodeUUID != "node" {
		t.Fatal(got, e)
	}
	if _, e = NodeContainerCall(context.Background(), got, "inventory", map[string]any{}); e == nil {
		t.Fatal("offline Node accepted or SSH fallback attempted")
	}
}

func TestHeadHostContainersRequireNodeAndPermission(t *testing.T) {
	db := serviceTestDB(t)
	if err := db.AutoMigrate(&Policy{}); err != nil {
		t.Fatal(err)
	}
	p := Profile{PeerID: HeadHostPeerID, Address: "127.0.0.1"}
	if err := db.Create(&p).Error; err != nil {
		t.Fatal(err)
	}
	if _, _, err := ContainerNodeProfile(db, p.PeerID); err == nil {
		t.Fatal("Head identity alone granted Docker access")
	}
	p.NodeUUID = "local-node"
	if err := db.Save(&p).Error; err != nil {
		t.Fatal(err)
	}
	if _, _, err := ContainerNodeProfile(db, p.PeerID); err == nil {
		t.Fatal("default container permissions enabled")
	}
	if err := SavePolicy(db, PolicyInput{Policy: Policy{PeerID: p.PeerID, NodeContainers: true}}); err != nil {
		t.Fatal(err)
	}
	if got, _, err := ContainerNodeProfile(db, p.PeerID); err != nil || got.NodeUUID != p.NodeUUID {
		t.Fatal(got, err)
	}
	p.Paused = true
	if err := db.Save(&p).Error; err != nil {
		t.Fatal(err)
	}
	if _, _, err := ContainerNodeProfile(db, p.PeerID); err == nil {
		t.Fatal("paused local Node accepted")
	}
}

func TestVersionMutationsRequireNewNodeCapability(t *testing.T) {
	for _, action := range []string{"container-start", "container-stop", "container-restart", "container-remove", "container-configure", "container-compose-apply"} {
		if !containerVersionMutation(action, nil) {
			t.Fatal("mutation lacks version gate", action)
		}
	}
	for _, action := range []string{"inventory", "container-stats", "container-logs", "container-compose-read", "container-compose-validate"} {
		if containerVersionMutation(action, nil) {
			t.Fatal("read gated", action)
		}
	}
	if !containerVersionMutation("compose", map[string]any{"action": "apply"}) || containerVersionMutation("compose", map[string]any{"action": "read"}) {
		t.Fatal("legacy Compose gate")
	}
}

func TestContainerCapabilityBoundToCurrentConnection(t *testing.T) {
	const node = "container-capability-test"
	first := &connection.SafeConn{ID: connection.NextID()}
	second := &connection.SafeConn{ID: connection.NextID()}
	agent.SetConnectedClients(node, first)
	t.Cleanup(func() { agent.DeleteClientConditionally(node, second); containerCapabilities.Delete(node) })
	SetContainerCapability(node, second.ID, 1)
	if _, ok := containerCapabilities.Load(node); ok {
		t.Fatal("different connection advertised capability")
	}
	SetContainerCapability(node, first.ID, 1)
	agent.SetConnectedClients(node, second)
	SetContainerCapability(node, first.ID, 1)
	_, err := NodeContainerCall(context.Background(), Profile{NodeUUID: node}, "inventory", map[string]any{})
	if err == nil || !strings.Contains(err.Error(), "advertised") {
		t.Fatal("new connection inherited old capability", err)
	}
}
func TestContainerResultBoundToNodeAndRequest(t *testing.T) {
	w := containerWaiter{"node-a", make(chan v2.ContainersResult, 1)}
	containerWaiters.Lock()
	containerWaiters.items["request"] = w
	containerWaiters.Unlock()
	defer func() { containerWaiters.Lock(); delete(containerWaiters.items, "request"); containerWaiters.Unlock() }()
	CompleteContainerResult("node-b", v2.ContainersResult{RequestID: "request", Data: json.RawMessage(`{}`)})
	select {
	case <-w.ch:
		t.Fatal("cross-node result accepted")
	default:
	}
	CompleteContainerResult("node-a", v2.ContainersResult{RequestID: "request", Data: json.RawMessage(`{}`)})
	select {
	case <-w.ch:
	default:
		t.Fatal("matching result ignored")
	}
}
func TestContainersPermissionOverrideIsExplicitAndRevocable(t *testing.T) {
	on := nodePermissionsScript(Policy{NodeContainers: true})
	off := nodePermissionsScript(Policy{})
	if !strings.Contains(on, "--host-containers-supported") || !strings.Contains(on, "source: /var/run/docker.sock") || !strings.Contains(on, "--remote-permissions=containers") {
		t.Fatal("missing capability/mount gate")
	}
	if strings.Contains(off, "source: /var/run/docker.sock") {
		t.Fatal("socket retained when disabled")
	}
	if (Policy{}).NodeAllowlist() != "none" {
		t.Fatal("default permission")
	}
}
