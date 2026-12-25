package virtualnet

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"time"
)

type MeshLink struct {
	Source    string  `json:"source"`
	Target    string  `json:"target"`
	LatencyMS float64 `json:"latency_ms"`
	Protocol  string  `json:"protocol,omitempty"`
}
type MeshTopology struct {
	Nodes      []Peer     `json:"nodes"`
	Links      []MeshLink `json:"links"`
	ObservedAt time.Time  `json:"observed_at"`
	Partial    bool       `json:"partial"`
}

var canonicalProtocols = map[string]string{
	"tcp":     "TCP",
	"udp":     "UDP",
	"ws":      "WS",
	"wss":     "WSS",
	"quic":    "QUIC",
	"faketcp": "FakeTCP",
	"wg":      "WG",
	"ring":    "Ring",
	"txt":     "TXT",
	"srv":     "SRV",
}

func normalizeMeshProtocol(raw string) string {
	parts := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == '/' || r == '+' || r == ' ' || r == '\t' || r == ';'
	})
	seen := map[string]bool{}
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		token := strings.TrimSpace(part)
		lower := strings.ToLower(token)
		if lower == "" || lower == "-" || lower == "none" || lower == "unknown" || lower == "n/a" {
			continue
		}
		label, ok := canonicalProtocols[lower]
		if !ok {
			if len(token) > 16 || !isSafeProtocolToken(token) {
				continue
			}
			label = strings.ToUpper(token)
		}
		if seen[label] {
			continue
		}
		seen[label] = true
		out = append(out, label)
	}
	return strings.Join(out, "/")
}

func isSafeProtocolToken(s string) bool {
	for _, r := range s {
		if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-') {
			return false
		}
	}
	return len(s) > 0
}

func decodeFlexibleID(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return strings.TrimSpace(s)
	}
	var n json.Number
	if json.Unmarshal(raw, &n) == nil {
		return strings.TrimSpace(n.String())
	}
	return ""
}

// The peer-center schema differs between CLI generations. Accept known arrays
// of direct peers only; never infer full-mesh links from a route or hop count.
func ParseMeshTopology(raw []byte, peers []Peer) (MeshTopology, error) {
	t := MeshTopology{Nodes: peers, Links: []MeshLink{}, ObservedAt: time.Now(), Partial: true}
	var rows []struct {
		ID     string `json:"node_id"`
		Direct []struct {
			ID          string  `json:"node_id"`
			Latency     float64 `json:"latency_ms"`
			TunnelProto string  `json:"tunnel_proto"`
			Protocol    string  `json:"protocol"`
		} `json:"direct_peers"`
	}
	if len(raw) > 4<<20 || json.Unmarshal(raw, &rows) != nil || rows == nil {
		return t, errors.New("unsupported peer-center JSON; no inferred links displayed")
	}
	known := map[string]bool{}
	for _, peer := range peers {
		known[peer.ID] = true
	}
	links := map[string]MeshLink{}
	for _, row := range rows {
		if !known[row.ID] {
			continue
		}
		for _, direct := range row.Direct {
			if !known[direct.ID] || row.ID == direct.ID || direct.Latency < 0 {
				continue
			}
			a, b := row.ID, direct.ID
			if a > b {
				a, b = b, a
			}
			key := a + ":" + b
			proto := normalizeMeshProtocol(direct.TunnelProto)
			if proto == "" {
				proto = normalizeMeshProtocol(direct.Protocol)
			}
			if existing, ok := links[key]; ok && proto == "" {
				proto = existing.Protocol
			}
			links[key] = MeshLink{Source: a, Target: b, LatencyMS: direct.Latency, Protocol: proto}
		}
	}
	for _, link := range links {
		t.Links = append(t.Links, link)
	}
	sort.Slice(t.Links, func(i, j int) bool {
		return t.Links[i].Source+":"+t.Links[i].Target < t.Links[j].Source+":"+t.Links[j].Target
	})
	return t, nil
}

// ParsePeerProtocols extracts active direct tunnel protocols reported by
// `easytier-cli -o json peer` on the observation node. Only direct links
// connected to the local observation peer receive protocols; unobserved links
// are never inferred.
func ParsePeerProtocols(raw []byte, peers []Peer) map[string]string {
	if len(raw) == 0 || len(raw) > 4<<20 {
		return nil
	}
	localID := ""
	known := map[string]bool{}
	uniqueIP := map[string]string{}
	duplicateIP := map[string]bool{}
	for _, peer := range peers {
		known[peer.ID] = true
		if peer.Local && localID == "" {
			localID = peer.ID
		}
		if peer.IPv4 != "" {
			if _, exists := uniqueIP[peer.IPv4]; exists {
				duplicateIP[peer.IPv4] = true
			} else {
				uniqueIP[peer.IPv4] = peer.ID
			}
		}
	}
	if localID == "" {
		return nil
	}
	var rows []struct {
		ID          json.RawMessage `json:"id"`
		PeerID      json.RawMessage `json:"peer_id"`
		IPv4        string          `json:"ipv4"`
		Cost        json.RawMessage `json:"cost"`
		TunnelProto string          `json:"tunnel_proto"`
		Protocol    string          `json:"protocol"`
		Conns       []struct {
			Tunnel *struct {
				TunnelType string `json:"tunnel_type"`
			} `json:"tunnel"`
		} `json:"conns"`
	}
	if json.Unmarshal(raw, &rows) != nil {
		return nil
	}
	protocols := map[string]string{}
	for _, row := range rows {
		cost := strings.ToLower(decodeFlexibleID(row.Cost))
		if cost == "local" || strings.HasPrefix(cost, "relay") {
			continue
		}
		peerID := decodeFlexibleID(row.ID)
		if peerID == "" {
			peerID = decodeFlexibleID(row.PeerID)
		}
		if peerID == "" && row.IPv4 != "" {
			ip := strings.TrimSpace(strings.Split(row.IPv4, "/")[0])
			if !duplicateIP[ip] {
				peerID = uniqueIP[ip]
			}
		}
		if peerID == "" || peerID == localID || !known[peerID] {
			continue
		}
		proto := normalizeMeshProtocol(row.TunnelProto)
		if proto == "" {
			proto = normalizeMeshProtocol(row.Protocol)
		}
		if proto == "" && len(row.Conns) > 0 {
			var connProtos []string
			for _, conn := range row.Conns {
				if conn.Tunnel != nil && conn.Tunnel.TunnelType != "" {
					connProtos = append(connProtos, conn.Tunnel.TunnelType)
				}
			}
			proto = normalizeMeshProtocol(strings.Join(connProtos, ","))
		}
		if proto == "" {
			continue
		}
		a, b := localID, peerID
		if a > b {
			a, b = b, a
		}
		protocols[a+":"+b] = proto
	}
	return protocols
}

func applyPeerProtocols(t MeshTopology, peerRaw []byte) MeshTopology {
	protocols := ParsePeerProtocols(peerRaw, t.Nodes)
	if len(protocols) == 0 {
		return t
	}
	for i := range t.Links {
		if t.Links[i].Protocol != "" {
			continue
		}
		if proto := protocols[t.Links[i].Source+":"+t.Links[i].Target]; proto != "" {
			t.Links[i].Protocol = proto
		}
	}
	return t
}

func DiscoverTopology(ctx context.Context, d Discovery, h *NetworkHost, p *Profile) (MeshTopology, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	out := &boundedBuffer{limit: 4 << 20}
	var peerRaw []byte
	if h != nil && p != nil {
		profile, err := BootstrapProfile(ctx, *p)
		if err != nil {
			return MeshTopology{}, err
		}
		c, _, err := connect(ctx, profile, false)
		if err != nil {
			return MeshTopology{}, err
		}
		defer c.Close()
		instance := h.InstanceName
		if instance == "" {
			instance = "enb"
		}
		cliPrefix := networkContainerScript(*h) + `docker exec "$enb_id" /usr/local/bin/easytier-cli -p 127.0.0.1:` + strconv.Itoa(h.RPCPort) + ` -o json --instance-name ` + quote(instance)
		if runOutput(ctx, c, profile, cliPrefix+` peer-center`, "", out) != nil {
			return MeshTopology{}, errors.New("peer-center query failed")
		}
		peerOut := &boundedBuffer{limit: 4 << 20}
		if runOutput(ctx, c, profile, cliPrefix+` peer`, "", peerOut) == nil {
			peerRaw = peerOut.Bytes()
		}
	} else {
		bin := os.Getenv("ENB_EASYTIER_CLI")
		if bin == "" {
			bin = "easytier-cli"
		}
		baseArgs := []string{"-p", d.RPC, "-o", "json"}
		if d.Instance != "" {
			baseArgs = append(baseArgs, "--instance-name", d.Instance)
		}
		cmd := exec.CommandContext(ctx, bin, append(append([]string(nil), baseArgs...), "peer-center")...)
		cmd.Stdout, cmd.Stderr = out, io.Discard
		if cmd.Run() != nil {
			return MeshTopology{}, errors.New("peer-center query failed")
		}
		peerOut := &boundedBuffer{limit: 4 << 20}
		peerCmd := exec.CommandContext(ctx, bin, append(append([]string(nil), baseArgs...), "peer")...)
		peerCmd.Stdout, peerCmd.Stderr = peerOut, io.Discard
		if peerCmd.Run() == nil {
			peerRaw = peerOut.Bytes()
		}
	}
	topology, err := ParseMeshTopology(out.Bytes(), d.Peers)
	if err != nil {
		return topology, err
	}
	return applyPeerProtocols(topology, peerRaw), nil
}
