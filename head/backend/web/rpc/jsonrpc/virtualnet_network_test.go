package jsonrpc

import (
	"context"
	"crypto/sha256"
	"strings"
	"testing"
	"time"

	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/pkg/rpc"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/virtualnet"
)

func TestNetworkManagementRequiresHumanAdminSession(t *testing.T) {
	for name, handler := range map[string]rpc.Handler{
		"network": virtualnetNetwork, "detect": virtualnetNetworkDetect, "save": virtualnetNetworkSave, "hosts": virtualnetNetworkHosts, "fingerprint": virtualnetNetworkFingerprint,
		"host.save": virtualnetNetworkHostSave, "host.forget": virtualnetNetworkHostForget, "inspect": virtualnetNetworkInspect, "deploy": virtualnetNetworkDeploy,
		"verify": virtualnetNetworkVerify, "observe": virtualnetNetworkObserve, "link": virtualnetNetworkLink, "remove": virtualnetRemoveDevice, "host.remove": virtualnetNetworkHostRemove,
		"topology": virtualnetTopology, "addresses": virtualnetAddresses, "template": virtualnetTemplate, "template.save": virtualnetTemplateSave, "config": virtualnetConfig, "change.inspect": virtualnetChangeInspect, "change.apply": virtualnetChangeApply,
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := handler(context.Background(), &rpc.JsonRpcRequest{}); err == nil {
				t.Fatal("anonymous network management allowed")
			}
			ctx := rpc.NewContextWithMeta(context.Background(), &rpc.ContextMeta{Principal: rpc.NewAPIKeyPrincipal(), SessionToken: "not-human"})
			if _, err := handler(ctx, &rpc.JsonRpcRequest{}); err == nil {
				t.Fatal("API key network management allowed")
			}
		})
	}
}

func TestNetworkDeploymentRequiresRecentRemoteGrant(t *testing.T) {
	ctx := rpc.NewContextWithMeta(context.Background(), &rpc.ContextMeta{Principal: rpc.NewUserPrincipal("admin"), SessionToken: "human"})
	if _, err := authorizeVirtualnetHost(ctx, virtualnetHostAuth{}); err == nil {
		t.Fatal("missing administrator reauthentication grant accepted")
	}
}

func TestNetworkConfirmationBoundToSessionHostCredentialsAndRevision(t *testing.T) {
	ctx := rpc.NewContextWithMeta(context.Background(), &rpc.ContextMeta{SessionToken: "session"})
	n := virtualnet.Network{Revision: 7}
	h := virtualnet.NetworkHost{ID: "host", IPv4: "10.144.144.1"}
	p := virtualnet.Profile{Address: "192.0.2.1", Password: "encrypted"}
	issue := func() {
		networkConfirmations.items["test"] = networkConfirmation{Session: sha256.Sum256([]byte("session")), Host: h, Profile: p, Revision: n.Revision, Expires: time.Now().Add(time.Minute)}
	}
	for _, change := range []string{"session", "host", "ws", "wss", "quic", "faketcp", "credential", "revision", "expiry"} {
		issue()
		c, n2, h2, p2 := ctx, n, h, p
		switch change {
		case "session":
			c = rpc.NewContextWithMeta(context.Background(), &rpc.ContextMeta{SessionToken: "other"})
		case "host":
			h2.IPv4 = "10.144.144.2"
		case "ws":
			h2.WSPort = 11011
		case "wss":
			h2.WSSPort = 11012
		case "quic":
			h2.QUICPort = 11012
		case "faketcp":
			h2.FakeTCPPort = 11013
		case "credential":
			p2.Password = "other"
		case "revision":
			n2.Revision++
		case "expiry":
			v := networkConfirmations.items["test"]
			v.Expires = time.Now().Add(-time.Second)
			networkConfirmations.items["test"] = v
		}
		if err := consumeNetworkConfirmation(c, "test", n2, h2, p2); err == nil {
			t.Fatal("confirmation mismatch accepted", change)
		}
	}
	issue()
	if err := consumeNetworkConfirmation(ctx, "test", n, h, p); err != nil {
		t.Fatal(err)
	}
	if err := consumeNetworkConfirmation(ctx, "test", n, h, p); err == nil {
		t.Fatal("confirmation replay allowed")
	}
}

func TestNetworkDeploymentRequiresExplicitConfirmationBeforeLockOrSSH(t *testing.T) {
	ctx := rpc.NewContextWithMeta(context.Background(), &rpc.ContextMeta{Principal: rpc.PrincipalFromRole(rpc.RoleAdmin), SessionToken: "human"})
	_, err := virtualnetNetworkDeploy(ctx, &rpc.JsonRpcRequest{Params: map[string]any{"confirmed": false}})
	if err == nil || !strings.Contains(err.Message, "explicit") {
		t.Fatal("missing confirmation accepted", err)
	}
	if !virtualnetDeployment.TryLock() {
		t.Fatal("rejected request leaked deployment mutex")
	}
	virtualnetDeployment.Unlock()
}

func TestAdvancedConfirmationIsOneTimeSessionRevisionAndRecoveryBound(t *testing.T) {
	ctx := rpc.NewContextWithMeta(context.Background(), &rpc.ContextMeta{SessionToken: "human"})
	n := virtualnet.Network{Revision: 3}
	issue := func() {
		advancedConfirmations.Items["fixture"] = advancedConfirmation{Session: sha256.Sum256([]byte("human")), Network: n, Expires: time.Now().Add(time.Minute), Change: advancedChange{Kind: "config"}}
	}
	for _, kind := range []string{"session", "revision", "expiry", "recovery"} {
		issue()
		current := n
		session := ctx
		switch kind {
		case "session":
			session = rpc.NewContextWithMeta(context.Background(), &rpc.ContextMeta{SessionToken: "other"})
		case "revision":
			current.Revision++
		case "expiry":
			v := advancedConfirmations.Items["fixture"]
			v.Expires = time.Now().Add(-time.Minute)
			advancedConfirmations.Items["fixture"] = v
		case "recovery":
			current.NeedsRecovery = true
		}
		if _, err := consumeAdvancedConfirmation(session, "fixture", current); err == nil {
			t.Fatal("confirmation mismatch accepted", kind)
		}
	}
	issue()
	if _, err := consumeAdvancedConfirmation(ctx, "fixture", n); err != nil {
		t.Fatal(err)
	}
	if _, err := consumeAdvancedConfirmation(ctx, "fixture", n); err == nil {
		t.Fatal("confirmation replay accepted")
	}
}
