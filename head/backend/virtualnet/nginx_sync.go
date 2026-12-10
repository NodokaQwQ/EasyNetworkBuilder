package virtualnet

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

//go:embed nginx_sync.py
var nginxSyncHelper string

type NginxConfigSite struct {
	Names    []string `json:"names"`
	Listen   []string `json:"listen"`
	Upstream string   `json:"upstream"`
	TLS      bool     `json:"tls"`
}

type NginxConfigFile struct {
	Path     string            `json:"path"`
	Digest   string            `json:"digest"`
	Sites    []NginxConfigSite `json:"sites"`
	Form     bool              `json:"form"`
	ReadOnly string            `json:"read_only,omitempty"`
}

type NginxSync struct {
	ProfileID string            `json:"profile_id" gorm:"primaryKey;type:varchar(64)"`
	Identity  string            `json:"-"`
	Minutes   int               `json:"minutes" gorm:"index"`
	Files     []NginxConfigFile `json:"files" gorm:"serializer:json;type:text"`
	SyncedAt  *time.Time        `json:"synced_at"`
	Attempted *time.Time        `json:"attempted_at" gorm:"index"`
	NextScan  *time.Time        `json:"-" gorm:"index"`
	Error     string            `json:"error,omitempty"`
	PanelHost string            `json:"-"`
}

func (NginxSync) TableName() string { return "enb_nginx_sync" }

type NginxConfigRequest struct {
	Action    string   `json:"action"`
	Path      string   `json:"path,omitempty"`
	Digest    string   `json:"digest,omitempty"`
	Content   *string  `json:"content,omitempty"`
	Domain    string   `json:"domain,omitempty"`
	Upstream  string   `json:"upstream,omitempty"`
	Protected []string `json:"protected"`
}

type NginxConfigResult struct {
	Files   []NginxConfigFile `json:"files,omitempty"`
	Content string            `json:"content,omitempty"`
	Error   string            `json:"error,omitempty"`
}

func LoadNginxSync(db *gorm.DB, p Profile) (NginxSync, error) {
	identity := fmt.Sprintf("%x", sha256.Sum256(fmt.Appendf(nil, "%q %q %q %d %q %q %q %t %t", p.PeerID, p.HostID, p.Address, p.Port, p.Username, p.Fingerprint, p.AuthType, p.CredentialsPresent(), p.Sudo)))
	state := NginxSync{ProfileID: p.PeerID, Identity: identity, Files: []NginxConfigFile{}}
	var stored NginxSync
	err := db.First(&stored, "profile_id = ?", p.PeerID).Error
	if errors.Is(err, gorm.ErrRecordNotFound) || (err == nil && stored.Identity != identity) {
		return state, nil
	}
	return stored, err
}

// Manual sync, schedule changes and edits share the existing per-host lock.
func SaveNginxSync(db *gorm.DB, state NginxSync) error {
	state.NextScan = nil
	if state.Minutes > 0 {
		base := time.Now().UTC()
		if state.Attempted != nil {
			base = *state.Attempted
		}
		interval := time.Duration(state.Minutes) * time.Minute
		if state.Error != "" && interval < 5*time.Minute {
			interval = 5 * time.Minute
		}
		next := base.Add(interval)
		state.NextScan = &next
	}
	return db.Clauses(clause.OnConflict{UpdateAll: true}).Create(&state).Error
}

func (s *NginxSync) Record(files []NginxConfigFile, err error) {
	now := time.Now().UTC()
	s.Attempted = &now
	if err != nil {
		s.Error = err.Error()
		return
	}
	s.Files, s.SyncedAt, s.Error = files, &now, ""
}

func NginxProtectedDomains(db *gorm.DB, profileID, panelHost string) ([]string, error) {
	policy, err := LoadServicePolicy(db, profileID)
	if err != nil {
		return nil, err
	}
	settings, err := LoadSettings(db)
	if err != nil {
		return nil, err
	}
	protected := append([]string{}, policy.ProtectedDomains...)
	for _, raw := range []string{settings.ControlURL, "//" + panelHost} {
		if u, err := url.Parse(raw); err == nil && u.Hostname() != "" {
			protected = append(protected, u.Hostname())
		}
	}
	return protected, nil
}

func NginxConfigOperation(ctx context.Context, p Profile, in NginxConfigRequest) (NginxConfigResult, error) {
	var result NginxConfigResult
	if ctx.Err() != nil {
		return result, ctx.Err()
	}
	if !p.Sudo && p.Username != "root" {
		return result, errors.New("读取完整 Nginx 配置需要 root SSH 或已配置的 sudo")
	}
	switch in.Action {
	case "sync":
	case "read", "save":
		if !safeServicePath(in.Path) || !nginxProxyDigest.MatchString(in.Digest) {
			return result, errors.New("请先同步并选择有效的配置文件")
		}
		if in.Action == "save" {
			if in.Content != nil {
				if len(*in.Content) > 256<<10 {
					return result, errors.New("单个配置文件不能超过 256 KiB")
				}
			} else {
				site, _, err := PreviewNginxProxy(NginxProxy{Domain: in.Domain, Upstream: in.Upstream}, in.Protected)
				if err != nil {
					return result, err
				}
				in.Domain, in.Upstream = site.Domain, site.Upstream
			}
		}
	default:
		return result, errors.New("invalid Nginx configuration action")
	}
	payload, err := json.Marshal(in)
	if err != nil {
		return result, err
	}
	script := nginxProbe + "\nprobe\n[ \"$package\" = apt ] || exit 92\nexec /usr/bin/python3 -I -c " + quote(nginxProxyHelper+"\n"+nginxSyncHelper+"\nserve()\n")
	output, err := serviceRemote(ctx, p, script, string(payload))
	if err != nil {
		var exit remoteExitError
		if errors.As(err, &exit) {
			if exit.code == 92 {
				return result, errors.New("请先在宿主机安装 APT 版 Nginx")
			}
			return result, errors.New("无法运行 Nginx 配置助手，请检查 Python 3 和 SSH/sudo 权限")
		}
		return result, err
	}
	if err := json.Unmarshal([]byte(output), &result); err != nil {
		return result, errors.New("无法解析宿主机的 Nginx 配置结果")
	}
	if result.Error != "" {
		return result, errors.New(result.Error)
	}
	return result, nil
}

func ScanDueNginx(ctx context.Context, db *gorm.DB, enabled func() bool) {
	if !enabled() {
		return
	}
	var due []NginxSync
	if db.Select("profile_id").Where("minutes > 0 AND next_scan <= ?", time.Now().UTC()).Order("next_scan ASC").Limit(8).Find(&due).Error != nil {
		return
	}
	for _, row := range due {
		if ctx.Err() != nil || !enabled() {
			return
		}
		scanScheduledNginx(ctx, db, row.ProfileID, enabled)
	}
}

func scanScheduledNginx(ctx context.Context, db *gorm.DB, id string, enabled func() bool) {
	unlock, err := LockServiceHost(id)
	if err != nil {
		return
	}
	defer unlock()
	p, err := CanonicalServiceProfile(db, id)
	if err != nil || p.PeerID != id {
		// Decommissioned or re-associated hosts must not monopolize the queue.
		_ = db.Model(&NginxSync{}).Where("profile_id = ?", id).Update("minutes", 0).Error
		return
	}
	state, err := LoadNginxSync(db, p)
	if err != nil {
		return
	}
	if state.Minutes == 0 {
		_ = SaveNginxSync(db, state)
		return
	}
	if state.NextScan == nil || time.Now().Before(*state.NextScan) {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	dial, err := NginxSSHProfile(ctx, p)
	var result NginxConfigResult
	if err == nil && enabled() && nginxSyncProfileUnchanged(db, p) {
		var domains []string
		domains, err = NginxProtectedDomains(db, id, state.PanelHost)
		if err == nil {
			result, err = NginxConfigOperation(ctx, dial, NginxConfigRequest{Action: "sync", Protected: domains})
		}
	}
	if enabled() && nginxSyncProfileUnchanged(db, p) {
		state.Record(result.Files, err)
		_ = SaveNginxSync(db, state)
	}
}

func nginxSyncProfileUnchanged(db *gorm.DB, p Profile) bool {
	current, err := CanonicalServiceProfile(db, p.PeerID)
	return err == nil && current == p
}
