package virtualnet

import (
	"context"
	"errors"
	"testing"
)

func TestHeadHostEndpointIsExplicitAndNumeric(t *testing.T) {
	for _, address := range []string{"127.0.0.1", "::1", "192.0.2.1", "172.17.0.1"} {
		p, err := ResolveHeadHost(context.Background(), Profile{PeerID: HeadHostPeerID, Address: address})
		if err != nil {
			t.Fatal(address, err)
		}
		if _, err = HeadHostPeer(p); err != nil {
			t.Fatal(err)
		}
	}
	for _, address := range []string{"", "0.0.0.0", "::", "169.254.169.254", "fe80::1", "fe80::1%lo", "224.0.0.1", "::ffff:169.254.169.254", "127.0.0.1\ncommand", "-oProxyCommand=bad"} {
		if _, err := ResolveHeadHost(context.Background(), Profile{PeerID: HeadHostPeerID, Address: address}); err == nil {
			t.Fatal("unsafe local endpoint accepted", address)
		}
	}
	for _, p := range []Profile{{PeerID: "1", Address: "127.0.0.1"}, {PeerID: HeadHostPeerID, HostID: "other", Address: "127.0.0.1"}} {
		if _, err := ResolveHeadHost(context.Background(), p); err == nil {
			t.Fatal("exception granted to another identity")
		}
	}
	if _, err := HeadHostPeer(Profile{PeerID: HeadHostPeerID, Address: "localhost"}); err == nil {
		t.Fatal("unresolved hostname accepted at use time")
	}
}

func TestHeadHostManagementWorksWithoutDiscovery(t *testing.T) {
	old := NetworkObserver
	t.Cleanup(func() { NetworkObserver = old })
	NetworkObserver = func(context.Context) (Discovery, bool, error) {
		t.Error("Head host must not depend on EasyTier discovery")
		return Discovery{}, true, errors.New("offline")
	}
	p := Profile{PeerID: HeadHostPeerID, Address: "127.0.0.1", Port: 2222, Username: "operator", Fingerprint: "pinned", Password: "encrypted", Sudo: true, SudoPassword: "not-for-workspace"}
	peer, err := FindProfilePeer(context.Background(), p)
	if err != nil || peer.ID != HeadHostPeerID || peer.NodeName() != "Head host" {
		t.Fatal(peer, err)
	}
	workspace, err := WorkspaceSSHProfile(context.Background(), p)
	if err != nil || workspace.Address != p.Address || workspace.Fingerprint != p.Fingerprint || workspace.Port != p.Port || workspace.Sudo || workspace.SudoPassword != "" || !p.Sudo {
		t.Fatal("workspace changed identity or inherited sudo", err)
	}
	db := serviceTestDB(t)
	if err = db.Create(&p).Error; err != nil {
		t.Fatal(err)
	}
	for _, transport := range []string{"virtual", "management"} {
		got, err := ServiceSSHProfile(context.Background(), db, ServicePolicy{ProfileID: p.PeerID, Enabled: true, Transport: transport})
		if err != nil || got.Address != p.Address || got.Sudo || got.SudoPassword != "" {
			t.Fatal("host service transport failed", got, err)
		}
	}
	if _, err := ServiceSSHProfile(context.Background(), db, ServicePolicy{ProfileID: p.PeerID, Enabled: false}); err == nil {
		t.Fatal("Head host bypassed service authorization")
	}
}
