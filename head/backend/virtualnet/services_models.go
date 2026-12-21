package virtualnet

// Service management is a web-console accident guard, NOT an OS sandbox.
// It deliberately does not change SSH accounts, sudoers or terminal permissions.
import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	"gorm.io/gorm"
)

type ServicePolicy struct {
	ProfileID          string             `json:"profile_id" gorm:"primaryKey;type:varchar(64)"`
	Enabled            bool               `json:"enabled"`
	ScanEnabled        bool               `json:"scan_enabled"`
	UseSudo            bool               `json:"use_sudo"`
	Transport          string             `json:"transport"`
	IntervalSeconds    int                `json:"interval_seconds"`
	ProtectedIDs       []string           `json:"protected_ids" gorm:"serializer:json"`
	ProtectedDomains   []string           `json:"protected_domains" gorm:"serializer:json"`
	Revision           uint64             `json:"revision"`
	LastAttempt        time.Time          `json:"last_attempt"`
	LastSuccess        time.Time          `json:"last_success"`
	ScanError          string             `json:"scan_error"`
	NginxStatus        string             `json:"nginx_status"`
	Snapshot           []ServiceContainer `json:"containers" gorm:"serializer:json;type:text"`
	ContainerNotes     map[string]string  `json:"container_notes" gorm:"serializer:json;type:text"`
	ForcedIDs          []string           `json:"forced_ids" gorm:"-"`
	ProtectedNames     []string           `json:"protected_names" gorm:"serializer:json"`
	ContainerRetention map[string]int     `json:"container_retention" gorm:"serializer:json;type:text"`
}

func (ServicePolicy) TableName() string { return "enb_service_policies" }

// Uses the same revision as legacy policy writes to prevent lost protection or
// remark updates. Other permission and scan fields are never replaced here.
func SaveContainerMetadata(db *gorm.DB, p ServicePolicy) error {
	if len(p.ProtectedIDs) > 100 || len(p.ProtectedNames) > 100 || len(p.ContainerNotes) > 2000 || len(p.ContainerRetention) > 2000 {
		return errors.New("too many container metadata entries")
	}
	for key, count := range p.ContainerRetention {
		if !strings.HasPrefix(key, "name:") || len(key) > 260 || count < 0 || count > 100 {
			return errors.New("container version retention must be 0–100")
		}
	}
	if p.Revision == 0 {
		p.Revision = 1
		return db.Create(&p).Error
	}
	r := db.Model(&ServicePolicy{}).Where("profile_id = ? AND revision = ?", p.ProfileID, p.Revision).Select("protected_ids", "protected_names", "container_notes", "container_retention", "revision").Updates(&ServicePolicy{ProtectedIDs: p.ProtectedIDs, ProtectedNames: p.ProtectedNames, ContainerNotes: p.ContainerNotes, ContainerRetention: p.ContainerRetention, Revision: p.Revision + 1})
	if r.Error != nil {
		return r.Error
	}
	if r.RowsAffected != 1 {
		return errors.New("container metadata changed; reload")
	}
	return nil
}

type ServiceTarget struct {
	ID                  string    `json:"id" gorm:"primaryKey;type:varchar(36)"`
	ProfileID           string    `json:"profile_id" gorm:"index"`
	Kind                string    `json:"kind"`
	Name                string    `json:"name"`
	Directory           string    `json:"directory"`
	Files               []string  `json:"files" gorm:"serializer:json"`
	EnvFiles            []string  `json:"env_files" gorm:"serializer:json"`
	ContainerID         string    `json:"container_id"`
	Revision            uint64    `json:"revision"`
	HealthURL           string    `json:"health_url"`
	ContainerConfigPath string    `json:"container_config_path"`
	CreatedAt           time.Time `json:"created_at"`
}

func (ServiceTarget) TableName() string { return "enb_service_targets" }

type ServiceTask struct {
	ID         string     `json:"id" gorm:"primaryKey;type:varchar(36)"`
	ProfileID  string     `json:"profile_id" gorm:"index"`
	TargetID   string     `json:"target_id"`
	Action     string     `json:"action"`
	Status     string     `json:"status"`
	Message    string     `json:"message"`
	BackupID   string     `json:"backup_id"`
	CreatedAt  time.Time  `json:"created_at"`
	FinishedAt *time.Time `json:"finished_at"`
}

func (ServiceTask) TableName() string { return "enb_service_tasks" }

type ServiceContainer struct {
	ID              string         `json:"id"`
	Name            string         `json:"name"`
	Image           string         `json:"image"`
	Path            string         `json:"path,omitempty"`
	Args            []string       `json:"args,omitempty"`
	State           string         `json:"state"`
	Health          string         `json:"health"`
	Project         string         `json:"project"`
	Service         string         `json:"service"`
	Directory       string         `json:"directory"`
	ConfigFiles     string         `json:"config_files"`
	EnvironmentFile string         `json:"environment_file"`
	Protected       string         `json:"protected"`
	Mounts          []ServiceMount `json:"mounts"`
	Networks        map[string]struct {
		NetworkID string `json:"NetworkID"`
	} `json:"networks"`
	Ports map[string]any `json:"ports"`
}
type ServiceMount struct {
	Type        string `json:"Type"`
	Name        string `json:"Name"`
	Source      string `json:"Source"`
	Destination string `json:"Destination"`
	RW          bool   `json:"RW"`
}

func LoadServicePolicy(db *gorm.DB, id string) (ServicePolicy, error) {
	p := ServicePolicy{ProfileID: id, Transport: "virtual", IntervalSeconds: 60, Snapshot: []ServiceContainer{}}
	err := db.First(&p, "profile_id = ?", id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return p, nil
	}
	return p, err
}

// Deployment registration supplements names/images and user-pinned IDs. This
// list is runtime-only; never silently overwrite the administrator's policy.
func ServiceRuntimePolicy(db *gorm.DB, policy ServicePolicy) ServicePolicy {
	if p, err := CanonicalServiceProfile(db, policy.ProfileID); err == nil && p.HostID != "" {
		var h NetworkHost
		if db.First(&h, "id = ?", p.HostID).Error == nil && containerIDPattern.MatchString(h.ContainerID) {
			policy.ForcedIDs = append(policy.ForcedIDs, h.ContainerID)
			policy.ProtectedIDs = append(append([]string{}, policy.ProtectedIDs...), h.ContainerID)
		}
	}
	return policy
}

func CanonicalServiceProfile(db *gorm.DB, id string) (Profile, error) {
	var p Profile
	if db.First(&p, "peer_id = ?", id).Error != nil {
		return p, errors.New("host association unavailable")
	}
	// Deduplicate bootstrap and linked peer identities for the same physical host.
	if p.HostID != "" && !strings.HasPrefix(p.PeerID, "host:") {
		hostID := p.HostID
		p = Profile{}
		if db.First(&p, "peer_id = ?", "host:"+hostID).Error != nil {
			return p, errors.New("host SSH identity unavailable")
		}
	}
	// Bootstrap profiles predate the link and store the host ID in their key.
	if id, ok := strings.CutPrefix(p.PeerID, "host:"); ok {
		p.HostID = id
	}
	return p, nil
}

func SaveServicePolicy(db *gorm.DB, in ServicePolicy) error {
	p, err := CanonicalServiceProfile(db, in.ProfileID)
	if err != nil || p.PeerID != in.ProfileID {
		return errors.New("select the canonical SSH host")
	}
	if in.Transport != "virtual" && in.Transport != "management" {
		return errors.New("invalid SSH transport")
	}
	if in.IntervalSeconds < 30 || in.IntervalSeconds > 3600 {
		return errors.New("scan interval must be 30–3600 seconds")
	}
	if len(in.ProtectedIDs) > 100 || len(in.ProtectedDomains) > 100 {
		return errors.New("too many protection rules")
	}
	for _, id := range in.ProtectedIDs {
		if !containerIDPattern.MatchString(id) {
			return errors.New("invalid protected container ID")
		}
	}
	for i, d := range in.ProtectedDomains {
		d = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(d), "."))
		if d == "" || !dnsName.MatchString(d) {
			return errors.New("invalid protected domain")
		}
		in.ProtectedDomains[i] = d
	}
	return db.Transaction(func(tx *gorm.DB) error {
		old, err := LoadServicePolicy(tx, in.ProfileID)
		if err != nil {
			return err
		}
		if old.Revision != in.Revision {
			return errors.New("service permissions changed; reload")
		}
		in.Revision++
		in.LastAttempt = old.LastAttempt
		in.LastSuccess = old.LastSuccess
		in.ScanError = old.ScanError
		in.NginxStatus = old.NginxStatus
		in.Snapshot = old.Snapshot
		in.ContainerNotes = old.ContainerNotes
		in.ProtectedNames = old.ProtectedNames
		in.ContainerRetention = old.ContainerRetention
		if old.Revision == 0 {
			return tx.Create(&in).Error
		}
		r := tx.Model(&ServicePolicy{}).Where("profile_id = ? AND revision = ?", in.ProfileID, old.Revision).Select("enabled", "scan_enabled", "use_sudo", "transport", "interval_seconds", "protected_ids", "protected_domains", "revision").Updates(&in)
		if r.Error != nil {
			return r.Error
		}
		if r.RowsAffected != 1 {
			return errors.New("service permissions changed; reload")
		}
		return nil
	})
}

func ServiceDialProfile(ctx context.Context, db *gorm.DB, policy ServicePolicy) (Profile, error) {
	if !policy.Enabled {
		return Profile{}, errors.New("service management is not authorized for this host")
	}
	p, _, err := ContainerNodeProfile(db, policy.ProfileID)
	return p, err
}

// Host Nginx is not Docker: retain its explicit SSH adapter separately.
func ServiceSSHProfile(ctx context.Context, db *gorm.DB, policy ServicePolicy) (Profile, error) {
	p, err := CanonicalServiceProfile(db, policy.ProfileID)
	if err != nil {
		return p, err
	}
	if !policy.Enabled {
		return p, errors.New("service management is not authorized for this host")
	}
	if p.PeerID == HeadHostPeerID && (policy.Transport == "virtual" || policy.Transport == "management") {
		if _, err = HeadHostPeer(p); err != nil {
			return p, err
		}
	} else if policy.Transport == "virtual" {
		if strings.HasPrefix(p.PeerID, "host:") {
			var h NetworkHost
			if db.First(&h, "id = ?", p.HostID).Error != nil || h.PeerID == "" {
				return p, errors.New("host has no verified virtual network association")
			}
			p.PeerID = h.PeerID
			p.Address = h.IPv4
		}
		if _, err = FindPeer(ctx, p.PeerID, p.Address); err != nil {
			return p, err
		}
	} else if policy.Transport == "management" {
		p, err = BootstrapProfile(ctx, p)
		if err != nil {
			return p, err
		}
	} else {
		return p, errors.New("invalid transport")
	}
	if !policy.UseSudo {
		p.Sudo = false
		p.SudoPassword = ""
	}
	return p, nil
}

// Serializes scans, adoption, previews and writes per canonical host; unrelated
// hosts are independent. TryLock avoids accumulating expired HTTP operations.
var serviceLocks sync.Map

func LockServiceHost(id string) (func(), error) {
	v, _ := serviceLocks.LoadOrStore(id, &sync.Mutex{})
	m := v.(*sync.Mutex)
	if !m.TryLock() {
		return nil, errors.New("a service operation is in progress on this host")
	}
	return m.Unlock, nil
}
