package jsonrpc

import (
	"testing"

	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/database/models"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/virtualnet"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestContainerServersFollowNodeOrderAndExplicitLinks(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"))
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { sqlDB.Close() })
	require.NoError(t, db.AutoMigrate(&virtualnet.Profile{}))
	require.NoError(t, db.Create(&[]virtualnet.Profile{
		{PeerID: "12", NodeUUID: "direct", Address: "100.64.1.8"},
		{PeerID: "21", NodeUUID: "managed", HostID: "router", Address: "192.168.22.4", VirtualIPv4: "10.0.0.2"},
		{PeerID: "host:router", Address: "192.168.22.4"},
		{PeerID: virtualnet.HeadHostPeerID, NodeUUID: "local", Address: "172.17.0.1"},
		{PeerID: "33", NodeUUID: "duplicate", Address: "10.0.0.3"},
		{PeerID: "34", NodeUUID: "duplicate", Address: "10.0.0.4"},
		{PeerID: "35", NodeUUID: "deleted", Address: "10.0.0.5"},
	}).Error)
	servers, err := containerServers(db, []models.Client{
		{UUID: "managed", Name: " Tokyo ", Region: "SG", RegionOverride: "JP", IPv4: "203.0.113.9", IPv6: "2001:db8::9"},
		{UUID: "direct", IPv4: "100.64.1.8", IPv6: "2001:db8::1", Region: "🇸🇬"},
		{UUID: "abcdef01-test", Name: "client_abcdef01", IPv6: "2001:db8::9"},
		{UUID: "local", IPv4: "192.168.0.7", IPv6: "fd01::1"},
		{UUID: "duplicate", Name: "  ", IPv4: "invalid"},
	})
	require.NoError(t, err)
	require.Equal(t, []containerServer{
		{ID: "managed", Name: "Tokyo", Address: "203.0.113.9", VirtualIP: "10.0.0.2", Region: "JP", ProfileID: "host:router"},
		{ID: "direct", Address: "2001:db8::1", VirtualIP: "100.64.1.8", Region: "🇸🇬", ProfileID: "12"},
		{ID: "abcdef01-test", Address: "2001:db8::9"},
		{ID: "local", ProfileID: virtualnet.HeadHostPeerID},
		{ID: "duplicate"},
	}, servers)
}
