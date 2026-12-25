package jsonrpc

import (
	"sort"

	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/database/models"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/virtualnet"
	"gorm.io/gorm"
)

type virtualnetProfileRow struct {
	virtualnet.Profile
	NodeOrder *int `json:"node_order,omitempty"`
}

func clientOrderIndex(clientList []models.Client) map[string]int {
	rank := make(map[string]int, len(clientList))
	for i, c := range clientList {
		rank[c.UUID] = i
	}
	return rank
}

func recordMinRank(ranks map[string]int, key string, value int) {
	if key == "" {
		return
	}
	if prev, ok := ranks[key]; !ok || value < prev {
		ranks[key] = value
	}
}

func annotateAndSortProfiles(profiles []virtualnet.Profile, clientList []models.Client) []virtualnetProfileRow {
	rank := clientOrderIndex(clientList)
	rows := make([]virtualnetProfileRow, len(profiles))
	for i, p := range profiles {
		row := virtualnetProfileRow{Profile: p}
		if p.NodeUUID != "" {
			if idx, ok := rank[p.NodeUUID]; ok {
				order := idx
				row.NodeOrder = &order
			}
		}
		rows[i] = row
	}
	sort.SliceStable(rows, func(i, j int) bool {
		a, b := rows[i].NodeOrder, rows[j].NodeOrder
		if a != nil && b != nil {
			return *a < *b
		}
		return a != nil && b == nil
	})
	return rows
}

func sortServiceHostsByClients(db *gorm.DB, hosts []virtualnet.ServiceHost, clientList []models.Client) ([]virtualnet.ServiceHost, error) {
	ordered := append([]virtualnet.ServiceHost(nil), hosts...)
	if len(ordered) <= 1 || len(clientList) == 0 {
		return ordered, nil
	}
	rank := clientOrderIndex(clientList)
	var links []virtualnet.Profile
	if err := db.Select("peer_id", "host_id", "node_uuid").Where("node_uuid <> ''").Find(&links).Error; err != nil {
		return nil, err
	}
	hostRank := make(map[string]int, len(links))
	for _, p := range links {
		idx, ok := rank[p.NodeUUID]
		if !ok {
			continue
		}
		recordMinRank(hostRank, p.PeerID, idx)
		if p.HostID != "" {
			recordMinRank(hostRank, "host:"+p.HostID, idx)
		}
	}
	sort.SliceStable(ordered, func(i, j int) bool {
		a, okA := hostRank[ordered[i].ID]
		b, okB := hostRank[ordered[j].ID]
		if okA && okB {
			return a < b
		}
		return okA && !okB
	})
	return ordered, nil
}

func sortNetworkHostsByClients(db *gorm.DB, hosts []virtualnet.NetworkHost, clientList []models.Client) ([]virtualnet.NetworkHost, error) {
	ordered := append([]virtualnet.NetworkHost(nil), hosts...)
	if len(ordered) <= 1 || len(clientList) == 0 {
		return ordered, nil
	}
	rank := clientOrderIndex(clientList)
	var links []virtualnet.Profile
	if err := db.Select("peer_id", "host_id", "node_uuid").Where("node_uuid <> ''").Find(&links).Error; err != nil {
		return nil, err
	}
	byHostID := make(map[string]int, len(links))
	byPeerID := make(map[string]int, len(links))
	for _, p := range links {
		idx, ok := rank[p.NodeUUID]
		if !ok {
			continue
		}
		recordMinRank(byHostID, p.HostID, idx)
		recordMinRank(byPeerID, p.PeerID, idx)
	}
	hostOrder := func(h virtualnet.NetworkHost) (int, bool) {
		best := 0
		found := false
		check := func(val int, ok bool) {
			if ok && (!found || val < best) {
				best = val
				found = true
			}
		}
		if v, ok := byHostID[h.ID]; ok {
			check(v, true)
		}
		if h.PeerID != "" {
			if v, ok := byPeerID[h.PeerID]; ok {
				check(v, true)
			}
		}
		if v, ok := byPeerID[h.ProfileID()]; ok {
			check(v, true)
		}
		return best, found
	}
	sort.SliceStable(ordered, func(i, j int) bool {
		a, okA := hostOrder(ordered[i])
		b, okB := hostOrder(ordered[j])
		if okA && okB {
			return a < b
		}
		return okA && !okB
	})
	return ordered, nil
}
