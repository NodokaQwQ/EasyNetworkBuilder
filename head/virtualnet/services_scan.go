package virtualnet

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"
)

// ScanServiceHost must be called while holding the canonical host lock.
func ScanServiceHost(ctx context.Context, db *gorm.DB, id string) (ServicePolicy, error) {
	policy, err := LoadServicePolicy(db, id)
	if err != nil {
		return policy, err
	}
	if !policy.Enabled {
		return policy, errors.New("service management disabled")
	}
	now := time.Now().UTC()
	p, err := ServiceDialProfile(ctx, db, policy)
	var rows []ServiceContainer
	if err == nil {
		rows, err = ScanServices(ctx, p, ServiceRuntimePolicy(db, policy))
	}
	nginx := "unknown"
	// Docker discovery never opens SSH. Host Nginx uses its separate explicit
	// adapter only when the administrator selects a Nginx operation.
	nginx = "not-scanned (Docker via Node)"
	updates := map[string]any{"last_attempt": now, "scan_error": ""}
	if err != nil {
		updates["scan_error"] = "Node/Docker discovery unavailable; showing last successful snapshot"
	} else {
		// Use struct serialization for the snapshot; retain old status on failure.
		policy.Snapshot = rows
		policy.LastSuccess = now
		policy.NginxStatus = nginx
		if e := db.Model(&ServicePolicy{}).Where("profile_id = ? AND revision = ?", id, policy.Revision).Select("snapshot", "last_success", "nginx_status").Updates(&policy).Error; e != nil {
			return policy, e
		}
	}
	if e := db.Model(&ServicePolicy{}).Where("profile_id = ? AND revision = ?", id, policy.Revision).Updates(updates).Error; e != nil {
		return policy, e
	}
	loaded, e := LoadServicePolicy(db, id)
	if e != nil {
		return policy, e
	}
	return loaded, err
}

// Called by the app's context-aware scheduler. Fixed readonly discovery only;
// no interactive grant, deployment, auto-restart or auto-upgrade. Sequential
// hosts bound resource use, a batch cap bounds each tick, and errors back off.
func ScanDueServices(ctx context.Context, db *gorm.DB, enabled func() bool) {
	if !enabled() {
		return
	}
	var rows []ServicePolicy
	if db.Where("enabled = ? AND scan_enabled = ?", true, true).Order("last_attempt ASC").Limit(16).Find(&rows).Error != nil {
		return
	}
	for _, policy := range rows {
		if ctx.Err() != nil || !enabled() {
			return
		}
		interval := time.Duration(policy.IntervalSeconds) * time.Second
		if interval < 30*time.Second {
			interval = 30 * time.Second
		}
		if policy.ScanError != "" && interval < 5*time.Minute {
			interval = 5 * time.Minute
		}
		if time.Since(policy.LastAttempt) < interval {
			continue
		}
		unlock, err := LockServiceHost(policy.ProfileID)
		if err != nil {
			continue
		}
		func() {
			defer unlock()
			c, cancel := context.WithTimeout(ctx, 40*time.Second)
			defer cancel()
			identity, e := CanonicalServiceProfile(db, policy.ProfileID)
			if e != nil {
				return
			}
			nodeIdentity, permission, e := ContainerNodeProfile(db, policy.ProfileID)
			if e != nil {
				return
			}
			go func() {
				tick := time.NewTicker(time.Second)
				defer tick.Stop()
				for {
					select {
					case <-c.Done():
						return
					case <-tick.C:
						current, e := CanonicalServiceProfile(db, policy.ProfileID)
						latest, pe := LoadServicePolicy(db, policy.ProfileID)
						if !enabled() || e != nil || pe != nil || current != identity || latest.Revision != policy.Revision || !latest.ScanEnabled {
							cancel()
							return
						}
						currentNode, currentPermission, e := ContainerNodeProfile(db, policy.ProfileID)
						if e != nil || currentNode != nodeIdentity || currentPermission.Revision != permission.Revision {
							cancel()
							return
						}
					}
				}
			}()
			_, _ = ScanServiceHost(c, db, policy.ProfileID)
		}()
	}
}
