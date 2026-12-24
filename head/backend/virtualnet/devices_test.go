package virtualnet

import (
	"context"
	"testing"
	"time"

	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/web/agent"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func deviceDB(t *testing.T) *gorm.DB {
	t.Helper()
	db := networkTestDB(t)
	require.NoError(t, db.AutoMigrate(&ServicePolicy{}, &ServiceTarget{}, &ServiceTask{}, &NginxSync{}, &Job{}))
	return db
}

func TestRemoveManagedDevice(t *testing.T) {
	db := deviceDB(t)
	h := NetworkHost{ID: "managed", IPv4: "10.0.0.2", PeerID: "42", Hostname: "node"}
	require.NoError(t, db.Create(&h).Error)
	require.NoError(t, db.Create(&Network{ID: 1, ObserverHostID: h.ID}).Error)
	for _, id := range []string{h.ProfileID(), h.PeerID, "other"} {
		p := Profile{PeerID: id, Address: h.IPv4}
		if id == h.PeerID {
			p.HostID, p.NodeUUID = h.ID, "node"
		}
		require.NoError(t, db.Create(&p).Error)
		require.NoError(t, db.Create(&Policy{PeerID: id, NodeContainers: true}).Error)
		require.NoError(t, db.Create(&ServicePolicy{ProfileID: id}).Error)
		require.NoError(t, db.Create(&NginxSync{ProfileID: id}).Error)
		require.NoError(t, db.Create(&ServiceTask{ID: id, ProfileID: id}).Error)
		require.NoError(t, db.Create(&ServiceTarget{ID: id, ProfileID: id}).Error)
	}
	// Legacy bootstrap records lack host_id; their linked Node must still work
	// even after credentials were explicitly forgotten.
	got, _, err := ContainerNodeProfile(db, h.ProfileID())
	require.NoError(t, err)
	require.Equal(t, "node", got.NodeUUID)
	list, err := ListServiceHosts(db)
	require.NoError(t, err)
	require.Equal(t, []ServiceHost{{ID: h.ProfileID(), Name: h.Hostname, Address: h.IPv4}}, list)
	remove := func() error { _, err := RemoveDevice(db, h.ProfileID(), h.UpdatedAt); return err }
	require.ErrorContains(t, remove(), "discovery source")
	require.Error(t, ForgetNetworkHost(db, h.ID))
	require.NoError(t, db.Model(&Network{ID: 1}).Updates(map[string]any{"observer_host_id": "", "recovery": "pending"}).Error)
	require.ErrorContains(t, remove(), "recovery")
	require.NoError(t, db.Model(&Network{ID: 1}).Update("recovery", "").Error)
	unlock, err := LockServiceHost(h.ProfileID())
	require.NoError(t, err)
	require.ErrorContains(t, remove(), "service operation")
	unlock()
	require.NoError(t, db.Exec(`CREATE TRIGGER keep_profiles BEFORE DELETE ON enb_virtualnet_profiles BEGIN SELECT RAISE(ABORT, 'busy'); END`).Error)
	require.Error(t, remove())
	require.NoError(t, db.First(&NetworkHost{}, "id = ?", h.ID).Error)
	require.NoError(t, db.First(&ServicePolicy{}, "profile_id = ?", h.ProfileID()).Error)
	require.NoError(t, db.Exec("DROP TRIGGER keep_profiles").Error)
	require.NoError(t, remove())
	for _, model := range []any{&ServicePolicy{}, &ServiceTarget{}, &NginxSync{}, &ServiceTask{}, &Profile{}, &Policy{}} {
		var count int64
		require.NoError(t, db.Model(model).Count(&count).Error)
		require.Equal(t, int64(1), count)
	}
	require.NoError(t, db.First(&Profile{}, "peer_id = ?", "other").Error)
	require.NoError(t, db.Create(&NetworkHost{ID: "replacement", IPv4: h.IPv4}).Error)
}

func TestReplaceDiscoveredPeer(t *testing.T) {
	db := deviceDB(t)
	p := Profile{PeerID: "41", NodeUUID: "stable", Paused: true, Username: "root", Address: "100.64.1.2", Port: 22, Fingerprint: "SHA256:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", AuthType: "password", Password: "old"}
	require.NoError(t, db.Create(&p).Error)
	require.NoError(t, db.Create(&Policy{PeerID: p.PeerID, HostExec: true, NodeContainers: true}).Error)
	require.NoError(t, db.Create(&ServicePolicy{ProfileID: p.PeerID, ContainerNotes: map[string]string{"a": "keep"}}).Error)
	require.NoError(t, db.Create(&ServiceTarget{ID: "project", ProfileID: p.PeerID}).Error)
	in := ProfileInput{PeerID: "42", Address: p.Address, Port: 22, Username: "root", Fingerprint: "other", AuthType: "password"}
	peers := []Peer{{ID: in.PeerID, IPv4: in.Address}}
	old, err := previousPeer(db, in, peers)
	require.NoError(t, err)
	require.Empty(t, old)
	in.Fingerprint = p.Fingerprint
	_, err = previousPeer(db, in, append(peers, Peer{ID: p.PeerID, IPv4: p.Address}))
	require.Error(t, err)
	old, err = previousPeer(db, in, peers)
	require.NoError(t, err)
	require.Equal(t, p.PeerID, old)
	require.Error(t, replacePeer(db, old, in), "must supply credentials for the new peer")
	in.Password = "fresh"
	require.NoError(t, replacePeer(db, old, in))
	var current Profile
	require.NoError(t, db.First(&current, "peer_id = ?", in.PeerID).Error)
	require.Equal(t, p.NodeUUID, current.NodeUUID)
	require.True(t, current.Paused)
	require.NotEqual(t, p.Password, current.Password)
	require.ErrorIs(t, db.First(&Profile{}, "peer_id = ?", old).Error, gorm.ErrRecordNotFound)
	policy, err := LoadPolicy(db, in.PeerID)
	require.NoError(t, err)
	require.True(t, policy.NodeContainers)
	require.False(t, policy.HostExec)
	services, err := LoadServicePolicy(db, in.PeerID)
	require.NoError(t, err)
	require.Equal(t, "keep", services.ContainerNotes["a"])
	require.NoError(t, db.First(&ServiceTarget{}, "profile_id = ?", in.PeerID).Error)
}

func TestLegacyDuplicateServiceHosts(t *testing.T) {
	db := deviceDB(t)
	p := Profile{PeerID: "new", Address: "100.64.0.7", Port: 22, Username: "root", Fingerprint: "key", NodeUUID: "live-node"}
	require.NoError(t, db.Create(&p).Error)
	agent.SetPresence(p.NodeUUID, 7, true)
	t.Cleanup(func() { agent.SetPresence("live-node", 7, false) })
	old := p
	old.PeerID, old.NodeUUID, old.UpdatedAt = "old", "retired", p.UpdatedAt.Add(time.Hour)
	require.NoError(t, db.Create(&old).Error)
	other := p
	other.PeerID, other.NodeUUID, other.Fingerprint = "other", "unrelated", "different"
	require.NoError(t, db.Create(&other).Error)
	list, err := ListServiceHosts(db)
	require.NoError(t, err)
	require.Len(t, list, 2)
	require.ElementsMatch(t, []string{p.PeerID, other.PeerID}, []string{list[0].ID, list[1].ID})
	_, err = RemoveDevice(db, old.PeerID, p.UpdatedAt)
	require.Error(t, err)
	_, err = RemoveDevice(db, old.PeerID, old.UpdatedAt)
	require.NoError(t, err)
	require.NoError(t, db.First(&Profile{}, "peer_id = ?", p.PeerID).Error)
}

func TestStaleDevicesRecheckRoutesAndNodePresence(t *testing.T) {
	db := deviceDB(t)
	current := Profile{PeerID: "42", Address: "100.64.1.9", Port: 22, Username: "root", Fingerprint: "key"}
	old := current
	old.PeerID, old.NodeUUID = "41", "older-node"
	require.NoError(t, db.Create(&old).Error)
	for _, id := range []string{HeadHostPeerID, "host:bootstrap", "43", "44", "45"} {
		other := current
		other.PeerID = id
		switch id {
		case "43":
			other.HostID = "bootstrap"
		case "44":
			other.Fingerprint = "different"
		case "45":
			other.Username = "another-account"
		}
		require.NoError(t, db.Create(&other).Error)
	}
	before := NetworkObserver
	t.Cleanup(func() { NetworkObserver = before })
	routes := []Peer{{ID: current.PeerID, IPv4: current.Address}}
	NetworkObserver = func(context.Context) (Discovery, bool, error) {
		return Discovery{Peers: routes}, true, nil
	}
	check := func() []StaleDevice {
		stale, err := StaleDevices(context.Background(), db, current)
		require.NoError(t, err)
		return stale
	}
	confirmed := check()
	require.Len(t, confirmed, 1)
	require.Equal(t, old.PeerID, confirmed[0].PeerID)
	agent.SetPresence(old.NodeUUID, 8, true)
	t.Cleanup(func() { agent.SetPresence(old.NodeUUID, 8, false) })
	require.Empty(t, check())
	agent.SetPresence(old.NodeUUID, 8, false)
	routes = append(routes, Peer{ID: old.PeerID, IPv4: "100.64.1.10"})
	require.Empty(t, check())
	routes[1] = Peer{ID: "46", IPv4: current.Address}
	require.Empty(t, check())
}

func TestReconcileDiscoveredProfileMovesHostAndNodeAssociation(t *testing.T) {
	db := deviceDB(t)
	host := NetworkHost{ID: "host-la2", Hostname: "Ncat-LA2", IPv4: "100.64.0.2", State: "configured"}
	require.NoError(t, db.Create(&host).Error)
	old := Profile{PeerID: "old", HostID: host.ID, VirtualIPv4: host.IPv4, Address: host.IPv4, Port: 22, Username: "root", Fingerprint: "SHA256:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", AuthType: "password", Password: "old", NodeUUID: "node-la2"}
	current := Profile{PeerID: "current", Address: host.IPv4, Port: 22, Username: "root", Fingerprint: "SHA256:BBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB", AuthType: "password", Password: "current"}
	require.NoError(t, db.Create(&old).Error)
	require.NoError(t, db.Create(&current).Error)
	require.NoError(t, db.Create(&Policy{PeerID: old.PeerID, NodeTerminal: true, NodeDocker: true, Revision: 4}).Error)
	require.NoError(t, db.Create(&Policy{PeerID: current.PeerID, NodeDocker: true, Revision: 2}).Error)

	require.NoError(t, ReconcileDiscoveredProfiles(db, []Peer{{ID: current.PeerID, IPv4: host.IPv4}}))

	var got Profile
	require.NoError(t, db.First(&got, "peer_id = ?", current.PeerID).Error)
	require.Equal(t, host.ID, got.HostID)
	require.Equal(t, "node-la2", got.NodeUUID)
	require.Equal(t, host.IPv4, got.VirtualIPv4)
	require.ErrorIs(t, db.First(&Profile{}, "peer_id = ?", old.PeerID).Error, gorm.ErrRecordNotFound)
	var savedHost NetworkHost
	require.NoError(t, db.First(&savedHost, "id = ?", host.ID).Error)
	require.Equal(t, current.PeerID, savedHost.PeerID)
	policy, err := LoadPolicy(db, current.PeerID)
	require.NoError(t, err)
	require.True(t, policy.NodeTerminal)
	require.True(t, policy.NodeDocker)
}

func TestReconcileDiscoveredProfileCreatesMissingCurrentPeerProfile(t *testing.T) {
	db := deviceDB(t)
	host := NetworkHost{ID: "host-la4", Hostname: "Ncat-LA4", IPv4: "100.64.0.4", State: "configured"}
	require.NoError(t, db.Create(&host).Error)
	old := Profile{PeerID: "old", HostID: host.ID, VirtualIPv4: host.IPv4, Address: host.IPv4, Port: 22, Username: "root", Fingerprint: "SHA256:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", AuthType: "key", PrivateKey: "sealed-key", NodeUUID: "node-la4"}
	require.NoError(t, db.Create(&old).Error)
	require.NoError(t, db.Create(&Policy{PeerID: old.PeerID, NodeContainers: true}).Error)

	require.NoError(t, ReconcileDiscoveredProfiles(db, []Peer{{ID: "current", IPv4: host.IPv4}}))

	var got Profile
	require.NoError(t, db.First(&got, "peer_id = ?", "current").Error)
	require.Equal(t, host.ID, got.HostID)
	require.Equal(t, "node-la4", got.NodeUUID)
	require.Equal(t, old.PrivateKey, got.PrivateKey)
	require.ErrorIs(t, db.First(&Profile{}, "peer_id = ?", old.PeerID).Error, gorm.ErrRecordNotFound)
	var savedHost NetworkHost
	require.NoError(t, db.First(&savedHost, "id = ?", host.ID).Error)
	require.Equal(t, "current", savedHost.PeerID)
}
