package virtualnet

import (
	"context"
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/web/agent"
	"gorm.io/gorm"
)

type StaleDevice struct {
	PeerID    string    `json:"peer_id"`
	NodeUUID  string    `json:"node_uuid"`
	UpdatedAt time.Time `json:"updated_at"`
}

func StaleDevices(ctx context.Context, db *gorm.DB, p Profile) ([]StaleDevice, error) {
	if p.HostID != "" || strings.Contains(p.PeerID, ":") || p.Fingerprint == "" {
		return nil, nil
	}
	var rows []Profile
	if err := db.Where("address = ? AND port = ? AND username = ? AND fingerprint = ? AND peer_id <> ?", p.Address, p.Port, p.Username, p.Fingerprint, p.PeerID).Find(&rows).Error; err != nil || len(rows) == 0 {
		return nil, err
	}
	d, err := Discover(ctx)
	if err != nil {
		return nil, err
	}
	if _, err := d.findPeer(p.PeerID, p.Address); err != nil {
		return nil, err
	}
	visible := map[string]bool{}
	for _, peer := range d.Peers {
		visible[peer.ID] = true
		if peer.ID != p.PeerID && (peer.IPv4 == p.Address || peer.IPv6 == p.Address) {
			return nil, nil
		}
	}
	var stale []StaleDevice
	for _, old := range rows {
		if old.HostID != "" || strings.Contains(old.PeerID, ":") || visible[old.PeerID] || old.NodeUUID != "" && agent.IsPresent(old.NodeUUID) {
			continue
		}
		stale = append(stale, StaleDevice{old.PeerID, old.NodeUUID, old.UpdatedAt})
	}
	return stale, nil
}

// The deployment mutex is held by the caller. Service scans and writes use
// separate per-host locks, which must span the commit as well.
func lockDevices(ids ...string) (func(), error) {
	unique := make(map[string]struct{}, len(ids))
	ordered := make([]string, 0, len(ids))
	for _, id := range ids {
		if id == "" {
			continue
		}
		if _, ok := unique[id]; ok {
			continue
		}
		unique[id] = struct{}{}
		ordered = append(ordered, id)
	}
	sort.Strings(ordered)
	var releases []func()
	unlock := func() {
		for _, release := range releases {
			release()
		}
	}
	for _, id := range ordered {
		release, err := LockServiceHost(id)
		if err != nil {
			unlock()
			return nil, err
		}
		releases = append(releases, release)
	}
	return unlock, nil
}

func checkHostRemoval(db *gorm.DB, id string) error {
	n, err := LoadNetwork(db)
	if err != nil {
		return err
	}
	if n.NeedsRecovery {
		return errors.New("resolve pending network recovery before removing host access")
	}
	if n.ObserverHostID == id {
		return errors.New("switch the EasyTier discovery source before removing host access")
	}
	return nil
}

// RemoveDevice removes Head's local management records only. Live routes,
// remote installations, independent server registrations and deployment logs
// have separate lifecycles. A host: ID includes all its linked peer profiles.
func RemoveDevice(db *gorm.DB, id string, updated time.Time) ([]string, error) {
	if id == "" || updated.IsZero() {
		return nil, errors.New("device and revision required")
	}
	var parent string
	var host NetworkHost
	lockIDs := []string{id}
	if hostID, managed := strings.CutPrefix(id, "host:"); managed {
		if hostID == "" || db.First(&host, "id = ?", hostID).Error != nil || !host.UpdatedAt.Equal(updated) {
			return nil, errors.New("host changed or missing; refresh before deleting")
		}
		var linked []string
		if db.Model(&Profile{}).Where("host_id = ? OR peer_id = ?", hostID, id).Pluck("peer_id", &linked).Error != nil {
			return nil, errors.New("could not read linked devices")
		}
		lockIDs = append(lockIDs, linked...)
	} else {
		var p Profile
		if db.First(&p, "peer_id = ?", id).Error != nil || !p.UpdatedAt.Equal(updated) {
			return nil, errors.New("device changed or missing; refresh before deleting")
		}
		parent = p.HostID
		if parent != "" {
			lockIDs = append(lockIDs, "host:"+parent)
		}
	}
	unlock, err := lockDevices(lockIDs...)
	if err != nil {
		return nil, err
	}
	defer unlock()
	var removed []string
	err = db.Transaction(func(tx *gorm.DB) error {
		if host.ID != "" {
			var current NetworkHost
			if err := tx.First(&current, "id = ?", host.ID).Error; err != nil || !current.UpdatedAt.Equal(updated) {
				return errors.New("host changed or missing; refresh before deleting")
			}
			if err := checkHostRemoval(tx, current.ID); err != nil {
				return err
			}
			if err := tx.Model(&Profile{}).Where("host_id = ? OR peer_id = ?", current.ID, current.ProfileID()).Pluck("peer_id", &removed).Error; err != nil {
				return errors.New("could not read linked devices")
			}
			if len(removed) == 0 {
				removed = []string{current.ProfileID()}
			}
			if err := tx.Where("profile_id IN ?", removed).Delete(&ServicePolicy{}).Error; err != nil {
				return err
			}
			if err := tx.Where("profile_id IN ?", removed).Delete(&ServiceTarget{}).Error; err != nil {
				return err
			}
			if err := tx.Where("profile_id IN ?", removed).Delete(&ServiceTask{}).Error; err != nil {
				return err
			}
			if err := tx.Where("profile_id IN ?", removed).Delete(&NginxSync{}).Error; err != nil {
				return err
			}
			if err := tx.Where("peer_id IN ?", removed).Delete(&Policy{}).Error; err != nil {
				return err
			}
			if err := tx.Where("peer_id IN ?", removed).Delete(&Profile{}).Error; err != nil {
				return err
			}
			result := tx.Where("id = ? AND updated_at = ?", current.ID, updated).Delete(&NetworkHost{})
			if result.Error != nil {
				return result.Error
			}
			if result.RowsAffected != 1 {
				return errors.New("host changed or missing; refresh before deleting")
			}
			return nil
		}
		var current Profile
		if err := tx.First(&current, "peer_id = ?", id).Error; err != nil || !current.UpdatedAt.Equal(updated) {
			return errors.New("device changed or missing; refresh before deleting")
		}
		removed = []string{id}
		for _, model := range []any{&ServiceTarget{}, &ServiceTask{}, &ServicePolicy{}, &NginxSync{}} {
			if err := tx.Where("profile_id IN ?", removed).Delete(model).Error; err != nil {
				return err
			}
		}
		if err := tx.Where("peer_id IN ?", removed).Delete(&Policy{}).Error; err != nil {
			return err
		}
		result := tx.Where("peer_id = ? AND updated_at = ?", id, updated).Delete(&Profile{})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return errors.New("device changed or missing; refresh before deleting")
		}
		return nil
	})
	return removed, err
}

// A route ID can change on EasyTier restart. Never infer identity from an IP
// alone, or move a profile that is still visible in the same discovery result.
func previousPeer(db *gorm.DB, in ProfileInput, peers []Peer) (string, error) {
	var rows []Profile
	if err := db.Where("peer_id = ? OR address = ?", in.PeerID, in.Address).Find(&rows).Error; err != nil {
		return "", err
	}
	var old string
	matches := 0
	for _, p := range rows {
		if p.PeerID == in.PeerID {
			return "", nil
		}
		if p.HostID != "" || strings.Contains(p.PeerID, ":") || p.Address != in.Address || p.Port != in.Port || p.Username != strings.TrimSpace(in.Username) || p.Fingerprint != strings.TrimSpace(in.Fingerprint) {
			continue
		}
		matches++
		old = p.PeerID
	}
	if matches > 1 {
		return "", errors.New("multiple saved devices match; remove stale profiles first")
	}
	if old != "" {
		for _, peer := range peers {
			if peer.ID == old || peer.ID != in.PeerID && (peer.IPv4 == in.Address || peer.IPv6 == in.Address) {
				return "", errors.New("conflicting EasyTier routes; verify device identity first")
			}
		}
	}
	return old, nil
}

func replacePeer(db *gorm.DB, old string, in ProfileInput) error {
	unlock, err := lockDevices(old, in.PeerID)
	if err != nil {
		return err
	}
	defer unlock()
	return db.Transaction(func(tx *gorm.DB) error {
		var previous Profile
		if err := tx.First(&previous, "peer_id = ?", old).Error; err != nil {
			return err
		}
		// Require fresh credentials for the new ID. Keep the original Node
		// registration so inspection still requires overwrite confirmation.
		if err := SaveProfile(tx, in); err != nil {
			return err
		}
		if err := tx.Model(&Profile{}).Where("peer_id = ?", in.PeerID).Updates(map[string]any{"node_uuid": previous.NodeUUID, "paused": previous.Paused}).Error; err != nil {
			return err
		}
		if err := movePeerPolicy(tx, old, in.PeerID); err != nil {
			return err
		}
		for _, model := range []any{&ServicePolicy{}, &ServiceTarget{}, &ServiceTask{}, &NginxSync{}} {
			if err := tx.Model(model).Where("profile_id = ?", old).Update("profile_id", in.PeerID).Error; err != nil {
				return err
			}
		}
		return tx.Delete(&previous).Error
	})
}

func movePeerPolicy(tx *gorm.DB, old, next string) error {
	if err := RevokeHostPolicy(tx, old); err != nil {
		return err
	}
	return tx.Model(&Policy{}).Where("peer_id = ?", old).Update("peer_id", next).Error
}

type ServiceHost struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Address string `json:"address"`
	Sudo    bool   `json:"sudo"`
}

// Older deployments sometimes registered a new route without retiring its
// predecessor. Pick a usable identity without rewriting data on a list request.
func ListServiceHosts(db *gorm.DB) ([]ServiceHost, error) {
	var profiles []Profile
	var hosts []NetworkHost
	if err := db.Order("updated_at DESC, peer_id").Find(&profiles).Error; err != nil {
		return nil, err
	}
	if err := db.Find(&hosts).Error; err != nil {
		return nil, err
	}
	managed := make(map[string]NetworkHost)
	for _, h := range hosts {
		managed[h.ProfileID()] = h
	}
	linked := make(map[string]bool)
	for _, p := range profiles {
		if p.HostID != "" && p.NodeUUID != "" {
			linked[p.HostID] = true
		}
	}
	type endpoint struct {
		address, fingerprint, username string
		port                           int
	}
	seen := map[endpoint]int{}
	result := []ServiceHost{}
	ranks := []int{}
	for _, p := range profiles {
		h, bootstrap := managed[p.PeerID]
		if !bootstrap && (p.HostID != "" || strings.HasPrefix(p.PeerID, "host:")) {
			continue
		}
		if !p.CredentialsPresent() && p.NodeUUID == "" && !linked[h.ID] {
			continue
		}
		item := ServiceHost{p.PeerID, p.Address, p.Address, p.Sudo}
		rank := 0
		switch {
		case bootstrap:
			item.Name = h.Hostname
		case p.PeerID == HeadHostPeerID:
			item.Name = "Head 宿主机"
		case p.Fingerprint != "" && p.Address != "":
			key := endpoint{p.Address, p.Fingerprint, p.Username, p.Port}
			if p.NodeUUID != "" {
				rank = 1
				if agent.IsPresent(p.NodeUUID) && !p.Paused {
					rank = 2
				}
			}
			if i, ok := seen[key]; ok {
				if rank > ranks[i] {
					result[i], ranks[i] = item, rank
				}
				continue
			}
			seen[key] = len(result)
		}
		result = append(result, item)
		ranks = append(ranks, rank)
	}
	return result, nil
}
