// Package virtualnet provides EasyTier discovery and explicitly authorized SSH provisioning.
package virtualnet

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"
)

type Peer struct {
	ID        string `json:"id"`
	Hostname  string `json:"hostname"`
	IPv4      string `json:"ipv4"`
	IPv6      string `json:"ipv6"`
	Version   string `json:"version"`
	Local     bool   `json:"local"`
	Hops      int    `json:"hops"`
	LatencyMS int    `json:"latency_ms"`
}

func (p Peer) NodeName() string {
	name := strings.TrimSpace(p.Hostname)
	if name == "" {
		return "EasyTier-" + p.ID
	}
	return string([]rune(name)[:min(len([]rune(name)), 100)])
}

type Discovery struct {
	RPC      string `json:"rpc"`
	Instance string `json:"instance"`
	ReadOnly bool   `json:"read_only"`
	Peers    []Peer `json:"peers"`
}

// boundedBuffer fails closed rather than retaining arbitrary CLI output (which can contain secrets).
type boundedBuffer struct {
	buffer bytes.Buffer
	limit  int
}

func (b *boundedBuffer) Write(p []byte) (int, error) {
	if len(p) > b.limit-b.buffer.Len() {
		return 0, errors.New("output limit exceeded")
	}
	return b.buffer.Write(p)
}

func (b *boundedBuffer) Bytes() []byte  { return b.buffer.Bytes() }
func (b *boundedBuffer) String() string { return b.buffer.String() }

// Set once by database initialization; keeps discovery independent of dbcore.
var DiscoverySettings func() (Settings, error)

// Optional singleton-network observer. Legacy RPC discovery remains available
// until the administrator explicitly selects a managed SSH observation host.
var NetworkObserver func(context.Context) (Discovery, bool, error)

func Discover(ctx context.Context) (Discovery, error) {
	if NetworkObserver != nil {
		if d, selected, err := NetworkObserver(ctx); selected || err != nil {
			return d, err
		}
	}
	d, _, err := discoverRPC(ctx)
	return d, err
}

// Raw verbose output stays server-side; only explicit network enrollment may
// reuse its configuration, never the public device-discovery response.
func discoverRPC(ctx context.Context) (Discovery, []byte, error) {
	portal := os.Getenv("ENB_EASYTIER_RPC")
	instance := os.Getenv("ENB_EASYTIER_INSTANCE")
	if DiscoverySettings != nil {
		s, err := DiscoverySettings()
		if err != nil {
			return Discovery{}, nil, err
		}
		if s.EasyTierRPC != "" {
			portal = s.EasyTierRPC
			instance = s.EasyTierInstance
		}
	}
	if portal == "" {
		return Discovery{}, nil, errors.New("configure ENB_EASYTIER_RPC to enable EasyTier discovery")
	}
	if _, _, err := net.SplitHostPort(portal); err != nil {
		return Discovery{}, nil, errors.New("invalid EasyTier RPC address")
	}
	bin := os.Getenv("ENB_EASYTIER_CLI")
	if bin == "" {
		bin = "easytier-cli"
	}
	args := []string{"-p", portal, "-o", "json", "-v"}
	if instance != "" {
		args = append(args, "--instance-name", instance)
	}
	args = append(args, "route") // No user-supplied subcommands, shell, or configuration mutations.
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	out := &boundedBuffer{limit: 4 << 20}
	cmd.Stdout = out
	cmd.Stderr = io.Discard
	if err := cmd.Run(); err != nil {
		return Discovery{}, nil, errors.New("EasyTier CLI query failed; check binary version, RPC access and instance selection")
	}
	peers, err := ParseRoutes(out.Bytes())
	if err != nil {
		return Discovery{}, nil, err
	}
	return Discovery{RPC: portal, Instance: instance, ReadOnly: true, Peers: peers}, out.Bytes(), nil
}

// Decode only an allowlist. In particular node_info.config and network secrets never leave this function.
func ParseRoutes(raw []byte) ([]Peer, error) {
	if len(raw) > 4<<20 {
		return nil, errors.New("EasyTier CLI output limit exceeded")
	}
	var doc struct {
		Node struct {
			PeerID   json.Number     `json:"peer_id"`
			Hostname string          `json:"hostname"`
			IPv4     string          `json:"ipv4_addr"`
			IPv6     json.RawMessage `json:"ipv6_addr"`
			Version  string          `json:"version"`
		} `json:"node_info"`
		Routes []struct {
			Route *struct {
				PeerID   json.Number     `json:"peer_id"`
				Hostname string          `json:"hostname"`
				IPv4     json.RawMessage `json:"ipv4_addr"`
				IPv6     json.RawMessage `json:"ipv6_addr"`
				Version  string          `json:"version"`
				Cost     int             `json:"cost"`
				Latency  int             `json:"path_latency"`
			} `json:"route"`
		} `json:"peer_routes"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil || !validPeerID(doc.Node.PeerID) || doc.Routes == nil {
		return nil, errors.New("unsupported EasyTier CLI JSON; select exactly one instance and use a compatible CLI")
	}
	ip4 := parseIP(json.RawMessage(strconv.Quote(doc.Node.IPv4)))
	peers := []Peer{{ID: doc.Node.PeerID.String(), Hostname: doc.Node.Hostname, IPv4: ip4, IPv6: parseIP(doc.Node.IPv6), Version: doc.Node.Version, Local: true}}
	seen := map[string]bool{doc.Node.PeerID.String(): true}
	for _, pair := range doc.Routes {
		r := pair.Route
		if r == nil || !validPeerID(r.PeerID) {
			return nil, errors.New("unsupported EasyTier route entry")
		}
		id := r.PeerID.String()
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		peers = append(peers, Peer{ID: id, Hostname: r.Hostname, IPv4: parseIP(r.IPv4), IPv6: parseIP(r.IPv6), Version: r.Version, Hops: r.Cost, LatencyMS: r.Latency})
	}
	if len(peers) > 2048 {
		return nil, errors.New("EasyTier peer limit exceeded")
	}
	return peers, nil
}

func validPeerID(id json.Number) bool {
	_, err := strconv.ParseUint(id.String(), 10, 32)
	return err == nil
}

func parseIP(raw json.RawMessage) string {
	var text string
	if json.Unmarshal(raw, &text) == nil {
		if p, e := netip.ParsePrefix(text); e == nil {
			return p.Addr().String()
		}
		if a, e := netip.ParseAddr(text); e == nil {
			return a.String()
		}
		return ""
	}
	var obj struct {
		Address json.RawMessage `json:"address"`
		Addr    *uint32         `json:"addr"`
		Part1   *uint32         `json:"part1"`
		Part2   uint32          `json:"part2"`
		Part3   uint32          `json:"part3"`
		Part4   uint32          `json:"part4"`
	}
	if json.Unmarshal(raw, &obj) != nil {
		return ""
	}
	if len(obj.Address) > 0 {
		return parseIP(obj.Address)
	}
	if obj.Addr != nil {
		var b [4]byte
		binary.BigEndian.PutUint32(b[:], *obj.Addr)
		return netip.AddrFrom4(b).String()
	}
	if obj.Part1 != nil {
		var b [16]byte
		for i, v := range []uint32{*obj.Part1, obj.Part2, obj.Part3, obj.Part4} {
			binary.BigEndian.PutUint32(b[i*4:], v)
		}
		return netip.AddrFrom16(b).String()
	}
	return ""
}

func FindPeer(ctx context.Context, id, address string) (Peer, error) {
	d, err := Discover(ctx)
	if err != nil {
		return Peer{}, err
	}
	return d.findPeer(id, address)
}

func (d Discovery) findPeer(id, address string) (Peer, error) {
	a, err := netip.ParseAddr(address)
	if err != nil || a.IsLoopback() || a.IsUnspecified() || a.IsMulticast() {
		return Peer{}, errors.New("invalid virtual address")
	}
	if interfaces, err := net.InterfaceAddrs(); err != nil {
		return Peer{}, errors.New("could not verify local virtual addresses")
	} else {
		for _, value := range interfaces {
			if prefix, err := netip.ParsePrefix(value.String()); err == nil && prefix.Addr().Unmap() == a.Unmap() {
				return Peer{}, errors.New("local virtual address is not a deployment target")
			}
		}
	}
	for _, p := range d.Peers {
		if p.Local && (p.IPv4 == a.String() || p.IPv6 == a.String()) {
			return Peer{}, errors.New("local virtual address is not a deployment target")
		}
	}
	for _, p := range d.Peers {
		if p.ID == id && !p.Local && (p.IPv4 == a.String() || p.IPv6 == a.String()) {
			return p, nil
		}
	}
	return Peer{}, fmt.Errorf("target is not a current remote EasyTier peer")
}

func SaveDiscoveredProfile(ctx context.Context, db *gorm.DB, in ProfileInput) (string, error) {
	d, err := Discover(ctx)
	if err != nil {
		return "", err
	}
	if _, err = d.findPeer(in.PeerID, in.Address); err != nil {
		return "", err
	}
	old, err := previousPeer(db, in, d.Peers)
	if err != nil {
		return "", err
	}
	if old == "" {
		return "", SaveProfile(db, in)
	}
	fp, err := Fingerprint(ctx, in.Address, in.Port)
	if err != nil {
		return "", err
	}
	if fp != strings.TrimSpace(in.Fingerprint) {
		return "", errors.New("SSH host key mismatch")
	}
	return old, replacePeer(db, old, in)
}
