package virtualnet

import (
	"strings"
	"testing"
)

func TestRemovePeerFromTOMLOnlyRemovesTheTargetEntryPoints(t *testing.T) {
	text := `instance_id = "host-a"
instance_name = "enb"
hostname = "server-a"
ipv4 = "10.144.0.3/24"
dhcp = false
listeners = ["tcp://0.0.0.0:11010", "udp://0.0.0.0:11010"]
[network_identity]
network_name = "private"
network_secret = "secret"
[[peer]]
uri = "tcp://10.144.0.2:11010"
[[peer]]
uri = "tcp://10.144.0.9:11010"
`
	host := NetworkHost{Hostname: "server-b", IPv4: "10.144.0.2", ListenPort: 11010}
	candidate, changed, err := RemovePeerFromTOML(text, host)
	if err != nil || !changed {
		t.Fatalf("remove peer: changed=%v err=%v", changed, err)
	}
	if strings.Contains(candidate, "10.144.0.2:11010") || !strings.Contains(candidate, "10.144.0.9:11010") || !strings.Contains(candidate, "network_name = 'private'") {
		t.Fatalf("candidate did not preserve the expected configuration: %s", candidate)
	}
	if _, changed, err := RemovePeerFromTOML(candidate, host); err != nil || changed {
		t.Fatalf("second removal was not idempotent: changed=%v err=%v", changed, err)
	}
}

func TestRemoveNetworkPeerEntriesMatchesConfiguredHostAndPort(t *testing.T) {
	host := NetworkHost{Hostname: "server-b", IPv4: "10.144.0.2", ListenPort: 11010, WSPort: 11011}
	peers, changed := RemoveNetworkPeerEntries([]string{
		"tcp://server-b:11010",
		"wss://10.144.0.2:11011/",
		"tcp://10.144.0.9:11010",
		"tcp://server-b:22000",
		"tcp://203.0.113.4:11010",
		"udp://[2001:db8::4]:11010",
		"tcp://203.0.113.4:22000",
	}, host, "203.0.113.4", "2001:0db8:0:0:0:0:0:4")
	if !changed || len(peers) != 3 || peers[0] != "tcp://10.144.0.9:11010" || peers[1] != "tcp://server-b:22000" || peers[2] != "tcp://203.0.113.4:22000" {
		t.Fatalf("unexpected remaining peers: changed=%v peers=%v", changed, peers)
	}
}
