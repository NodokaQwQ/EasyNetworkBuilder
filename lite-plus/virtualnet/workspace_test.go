package virtualnet

import (
	"context"
	"errors"
	"testing"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestWorkspaceRequiresUniqueExplicitAssociation(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.AutoMigrate(&Profile{}); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"", "missing"} {
		if _, err = WorkspaceProfileForNode(db, id); err == nil {
			t.Fatal("accepted missing association")
		}
	}
	p := Profile{PeerID: "peer", NodeUUID: "node", AuthType: "password", Password: "encrypted-fixture"}
	if err = db.Create(&p).Error; err != nil {
		t.Fatal(err)
	}
	got, err := WorkspaceProfileForNode(db, "node")
	if err != nil || got.PeerID != p.PeerID {
		t.Fatal(got, err)
	}
	p.PeerID = "second"
	if err = db.Create(&p).Error; err != nil {
		t.Fatal(err)
	}
	if _, err = WorkspaceProfileForNode(db, "node"); err == nil {
		t.Fatal("ambiguous identity accepted")
	}
	if err = db.Model(&Profile{}).Where("peer_id = ?", "second").Update("node_uuid", "other").Error; err != nil {
		t.Fatal(err)
	}
	if err = ForgetCredentials(db, "peer"); err != nil {
		t.Fatal(err)
	}
	if _, err = WorkspaceProfileForNode(db, "node"); err == nil {
		t.Fatal("forgotten credentials accepted")
	}
}

func TestWorkspaceUsesVirtualEndpointNotBootstrap(t *testing.T) {
	old := NetworkObserver
	t.Cleanup(func() { NetworkObserver = old })
	NetworkObserver = func(context.Context) (Discovery, bool, error) {
		return Discovery{Peers: []Peer{{ID: "peer", IPv4: "100.99.1.2"}, {ID: "local", IPv4: "100.99.1.1", Local: true}}}, true, nil
	}
	p := Profile{PeerID: "peer", HostID: "host", VirtualIPv4: "100.99.1.2", Address: "203.0.113.10", Port: 2222, Username: "operator", Fingerprint: "pinned", Password: "encrypted", Sudo: true, SudoPassword: "never-used"}
	got, err := WorkspaceSSHProfile(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	if got.Address != "100.99.1.2" || got.Port != p.Port || got.Username != p.Username || got.Fingerprint != p.Fingerprint || got.Password != p.Password || got.Sudo || got.SudoPassword != "" {
		t.Fatal("identity or virtual route lost", got.Address)
	}
	if p.Address != "203.0.113.10" || !p.Sudo {
		t.Fatal("mutated bootstrap profile")
	}
	for _, address := range []string{"", "203.0.113.10", "127.0.0.1", "169.254.169.254", "100.99.1.1", "localhost"} {
		bad := p
		bad.VirtualIPv4 = address
		if _, err = WorkspaceSSHProfile(context.Background(), bad); err == nil {
			t.Fatal("accepted non-remote virtual endpoint", address)
		}
	}
	legacy := p
	legacy.HostID = ""
	legacy.Address = "100.99.1.2"
	if _, err = WorkspaceSSHProfile(context.Background(), legacy); err != nil {
		t.Fatal("legacy virtual SSH rejected", err)
	}
	legacy.Address = "203.0.113.10"
	if _, err = WorkspaceSSHProfile(context.Background(), legacy); err == nil {
		t.Fatal("legacy public endpoint accepted")
	}
	NetworkObserver = func(context.Context) (Discovery, bool, error) { return Discovery{}, true, errors.New("offline") }
	if _, err = WorkspaceSSHProfile(context.Background(), p); err == nil {
		t.Fatal("discovery failure fell back to public address")
	}
}
