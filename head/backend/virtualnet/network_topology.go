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
	"time"
)

type MeshLink struct {
	Source    string  `json:"source"`
	Target    string  `json:"target"`
	LatencyMS float64 `json:"latency_ms"`
}
type MeshTopology struct {
	Nodes      []Peer     `json:"nodes"`
	Links      []MeshLink `json:"links"`
	ObservedAt time.Time  `json:"observed_at"`
	Partial    bool       `json:"partial"`
}

// The peer-center schema differs between CLI generations. Accept known arrays
// of direct peers only; never infer full-mesh links from a route or hop count.
func ParseMeshTopology(raw []byte, peers []Peer) (MeshTopology, error) {
	t := MeshTopology{Nodes: peers, Links: []MeshLink{}, ObservedAt: time.Now(), Partial: true}
	var rows []struct {
		ID     string `json:"node_id"`
		Direct []struct {
			ID      string  `json:"node_id"`
			Latency float64 `json:"latency_ms"`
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
			links[a+":"+b] = MeshLink{Source: a, Target: b, LatencyMS: direct.Latency}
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

func DiscoverTopology(ctx context.Context, d Discovery, h *NetworkHost, p *Profile) (MeshTopology, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	out := &boundedBuffer{limit: 4 << 20}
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
		if runOutput(ctx, c, profile, networkContainerScript(*h)+`docker exec "$enb_id" /usr/local/bin/easytier-cli -p 127.0.0.1:`+strconv.Itoa(h.RPCPort)+` -o json --instance-name `+quote(instance)+` peer-center`, "", out) != nil {
			return MeshTopology{}, errors.New("peer-center query failed")
		}
	} else {
		bin := os.Getenv("ENB_EASYTIER_CLI")
		if bin == "" {
			bin = "easytier-cli"
		}
		args := []string{"-p", d.RPC, "-o", "json"}
		if d.Instance != "" {
			args = append(args, "--instance-name", d.Instance)
		}
		args = append(args, "peer-center")
		cmd := exec.CommandContext(ctx, bin, args...)
		cmd.Stdout, cmd.Stderr = out, io.Discard
		if cmd.Run() != nil {
			return MeshTopology{}, errors.New("peer-center query failed")
		}
	}
	return ParseMeshTopology(out.Bytes(), d.Peers)
}
