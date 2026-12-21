package jsonrpc

import (
	"net/netip"
	"strings"

	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/database/models"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/virtualnet"
	"gorm.io/gorm"
)

type containerServer struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Address   string `json:"address"`
	VirtualIP string `json:"virtual_ip"`
	Region    string `json:"region"`
	ProfileID string `json:"profile_id"`
}

var sharedIPv4 = netip.MustParsePrefix("100.64.0.0/10")

func publicAddress(c models.Client) string {
	for _, raw := range []string{c.IPv4, c.IPv6} {
		ip, err := netip.ParseAddr(strings.TrimSpace(raw))
		ip = ip.Unmap()
		if err == nil && ip.IsGlobalUnicast() && !ip.IsPrivate() && !sharedIPv4.Contains(ip) && ip.Zone() == "" {
			return ip.String()
		}
	}
	return ""
}

// Preserve the admin server list and its order, including offline Nodes. Only
// an explicit, unique association supplies a target for container operations.
func containerServers(db *gorm.DB, clients []models.Client) ([]containerServer, error) {
	var links []virtualnet.Profile
	if err := db.Select("peer_id", "node_uuid", "host_id", "virtual_ipv4", "address").Where("node_uuid <> ''").Find(&links).Error; err != nil {
		return nil, err
	}
	byNode := make(map[string][]virtualnet.Profile)
	for _, link := range links {
		byNode[link.NodeUUID] = append(byNode[link.NodeUUID], link)
	}
	nodes := make([]containerServer, 0, len(clients))
	for _, c := range clients {
		node := containerServer{ID: c.UUID, Name: strings.TrimSpace(c.Name), Address: publicAddress(c), Region: strings.TrimSpace(c.RegionOverride)}
		if node.Region == "" {
			node.Region = strings.TrimSpace(c.Region)
		}
		if len(c.UUID) >= 8 && node.Name == "client_"+c.UUID[:8] {
			node.Name = ""
		}
		if matches := byNode[c.UUID]; len(matches) == 1 {
			p := matches[0]
			node.ProfileID = p.PeerID
			address := p.VirtualIPv4
			if p.HostID != "" {
				node.ProfileID = "host:" + p.HostID
			} else if address == "" && !strings.Contains(p.PeerID, ":") {
				address = p.Address
			}
			if ip, err := netip.ParseAddr(address); err == nil && ip.IsGlobalUnicast() {
				node.VirtualIP = ip.String()
			}
		}
		nodes = append(nodes, node)
	}
	return nodes, nil
}
