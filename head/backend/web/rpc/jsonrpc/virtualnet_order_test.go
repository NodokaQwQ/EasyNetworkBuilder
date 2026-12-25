package jsonrpc

import (
	"testing"

	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/database/models"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/virtualnet"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestAnnotateAndSortProfilesFollowsClientOrderAndPlacesUnlinkedLast(t *testing.T) {
	clientList := []models.Client{
		{UUID: "node-first"},
		{UUID: "node-second"},
		{UUID: "node-third"},
	}
	profiles := []virtualnet.Profile{
		{PeerID: "no-node-a"},
		{PeerID: "peer-third", NodeUUID: "node-third"},
		{PeerID: "stale-node", NodeUUID: "deleted-node"},
		{PeerID: "peer-first", NodeUUID: "node-first"},
		{PeerID: "no-node-b"},
		{PeerID: "head:self", NodeUUID: "node-second"},
	}
	rows := annotateAndSortProfiles(profiles, clientList)
	require.Len(t, rows, 6)
	require.Equal(t, []string{"peer-first", "head:self", "peer-third", "no-node-a", "stale-node", "no-node-b"}, []string{
		rows[0].PeerID, rows[1].PeerID, rows[2].PeerID, rows[3].PeerID, rows[4].PeerID, rows[5].PeerID,
	})
	require.NotNil(t, rows[0].NodeOrder)
	require.Equal(t, 0, *rows[0].NodeOrder)
	require.NotNil(t, rows[1].NodeOrder)
	require.Equal(t, 1, *rows[1].NodeOrder)
	require.NotNil(t, rows[2].NodeOrder)
	require.Equal(t, 2, *rows[2].NodeOrder)
	require.Nil(t, rows[3].NodeOrder)
	require.Nil(t, rows[4].NodeOrder)
	require.Nil(t, rows[5].NodeOrder)
}

func TestSortServiceHostsFollowsClientOrderAndPlacesNoNodeLast(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"))
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { sqlDB.Close() })
	require.NoError(t, db.AutoMigrate(&virtualnet.Profile{}))
	require.NoError(t, db.Create(&[]virtualnet.Profile{
		{PeerID: "peer-b", NodeUUID: "node-2"},
		{PeerID: "peer-a", HostID: "h1", NodeUUID: "node-1"},
		{PeerID: "head:self", NodeUUID: "node-3"},
		{PeerID: "peer-stale", NodeUUID: "deleted"},
	}).Error)

	hosts := []virtualnet.ServiceHost{
		{ID: "peer-unlinked-1", Name: "unlinked-1"},
		{ID: "head:self", Name: "Head 宿主机"},
		{ID: "peer-b", Name: "b"},
		{ID: "peer-stale", Name: "stale"},
		{ID: "host:h1", Name: "managed-h1"},
		{ID: "peer-unlinked-2", Name: "unlinked-2"},
	}
	ordered, err := sortServiceHostsByClients(db, hosts, []models.Client{
		{UUID: "node-1"},
		{UUID: "node-2"},
		{UUID: "node-3"},
	})
	require.NoError(t, err)
	require.Equal(t, []string{"host:h1", "peer-b", "head:self", "peer-unlinked-1", "peer-stale", "peer-unlinked-2"}, []string{
		ordered[0].ID, ordered[1].ID, ordered[2].ID, ordered[3].ID, ordered[4].ID, ordered[5].ID,
	})
}

func TestSortNetworkHostsFollowsClientOrderAndPlacesNoNodeLast(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"))
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { sqlDB.Close() })
	require.NoError(t, db.AutoMigrate(&virtualnet.Profile{}))
	require.NoError(t, db.Create(&[]virtualnet.Profile{
		{PeerID: "peer-h2", HostID: "h2", NodeUUID: "node-1"},
		{PeerID: "peer-h3", NodeUUID: "node-2"},
	}).Error)

	hosts := []virtualnet.NetworkHost{
		{ID: "h-no-node-1", Hostname: "no-node-1"},
		{ID: "h3", Hostname: "by-peer", PeerID: "peer-h3"},
		{ID: "h2", Hostname: "by-host-id"},
		{ID: "h-no-node-2", Hostname: "no-node-2"},
	}
	ordered, err := sortNetworkHostsByClients(db, hosts, []models.Client{
		{UUID: "node-1"},
		{UUID: "node-2"},
	})
	require.NoError(t, err)
	require.Equal(t, []string{"h2", "h3", "h-no-node-1", "h-no-node-2"}, []string{
		ordered[0].ID, ordered[1].ID, ordered[2].ID, ordered[3].ID,
	})
}
