package virtualnet

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"net"
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/nodemgt/secretcrypt"
	"github.com/google/uuid"
	"github.com/pelletier/go-toml/v2"
	"gorm.io/gorm"
)

// Network is deliberately a singleton. Identity replacement, key rotation and
// multiple overlays are not supported by the first managed-network implementation.
type Network struct {
	ID                     uint      `json:"-" gorm:"primaryKey"`
	Revision               uint64    `json:"revision"`
	Mode                   string    `json:"mode"`
	Name                   string    `json:"name"`
	CIDR                   string    `json:"cidr"`
	Peers                  []string  `json:"peers" gorm:"serializer:json"`
	Secret                 string    `json:"-"`
	Template               string    `json:"-" gorm:"type:longtext"`
	HasTemplate            bool      `json:"has_template" gorm:"-"`
	Recovery               string    `json:"-" gorm:"type:longtext"`
	NeedsRecovery          bool      `json:"needs_recovery" gorm:"-"`
	HasSecret              bool      `json:"has_secret" gorm:"-"`
	TemplateReviewRequired bool      `json:"template_review_required"`
	ObserverHostID         string    `json:"observer_host_id"`
	UpdatedAt              time.Time `json:"updated_at"`
}

func (Network) TableName() string { return "enb_virtualnet_network" }

type NetworkInput struct {
	Revision               uint64   `json:"revision"`
	Mode                   string   `json:"mode"`
	Name                   string   `json:"name"`
	CIDR                   string   `json:"cidr"`
	Peers                  []string `json:"peers"`
	Secret                 string   `json:"secret"`
	ReadOnly               bool     `json:"read_only"`
	Config                 string   `json:"config"`
	AdvancedTemplate       bool     `json:"advanced_template"`
	ReuseDiscovery         bool     `json:"reuse_discovery"`
	ConfirmedDiscovery     bool     `json:"confirmed_discovery"`
	UseDiscoveredSecret    bool     `json:"use_discovered_secret"`
	DiscoveryRevision      string   `json:"discovery_revision"`
	templateReviewRequired bool
}

func LoadNetwork(db *gorm.DB) (Network, error) {
	var n Network
	err := db.First(&n, "id = ?", 1).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return n, nil
	}
	if err != nil {
		return n, errors.New("could not read EasyTier network")
	}
	n.HasSecret = n.Secret != ""
	n.HasTemplate = n.Template != ""
	n.NeedsRecovery = n.Recovery != ""
	return n, nil
}

// Import only a documented subset. Never silently drop ACLs, secure mode,
// routing or encryption settings and then deploy a less restrictive network.
func importNetworkConfig(in *NetworkInput) error {
	if in.Config == "" {
		return nil
	}
	if in.Mode != "import" || len(in.Config) > 64<<10 {
		return errors.New("invalid EasyTier import; maximum 64 KiB")
	}
	var doc map[string]any
	if toml.Unmarshal([]byte(in.Config), &doc) != nil {
		return errors.New("invalid EasyTier TOML (details hidden to protect secrets)")
	}
	if in.AdvancedTemplate {
		var err error
		doc, err = DecodeNetworkTOML(in.Config)
		if err != nil {
			return err
		}
	}
	for key := range doc {
		if in.AdvancedTemplate {
			continue
		}
		switch key {
		case "network_identity", "peer", "instance_name", "instance_id", "hostname", "ipv4", "dhcp", "listeners":
		default:
			return errors.New("unsupported EasyTier import settings; only basic shared-secret networks are supported")
		}
	}
	var cfg struct {
		Identity struct {
			Name   string `toml:"network_name"`
			Secret string `toml:"network_secret"`
		} `toml:"network_identity"`
		Peers []struct {
			URI string `toml:"uri"`
		} `toml:"peer"`
	}
	if toml.Unmarshal([]byte(in.Config), &cfg) != nil {
		return errors.New("invalid EasyTier network identity or peers")
	}
	if identity, ok := doc["network_identity"].(map[string]any); ok {
		for k := range identity {
			if k != "network_name" && k != "network_secret" {
				return errors.New("unsupported EasyTier network identity")
			}
		}
	}
	if peers, ok := doc["peer"].([]any); ok {
		for _, peer := range peers {
			if p, ok := peer.(map[string]any); ok {
				for k := range p {
					if k != "uri" && !(in.AdvancedTemplate && k == "peer_public_key") {
						return errors.New("unsupported EasyTier peer settings")
					}
				}
			}
		}
	}
	in.Name, in.Secret = cfg.Identity.Name, cfg.Identity.Secret
	in.Peers = nil
	for _, peer := range cfg.Peers {
		in.Peers = append(in.Peers, peer.URI)
	}
	return nil
}

func validatePeerURI(value string) bool {
	u, err := url.Parse(value)
	if err != nil || len(value) > 512 || strings.ContainsAny(value, "\r\n\x00\t ") || u.User != nil || u.ForceQuery || u.RawQuery != "" || strings.Contains(value, "#") || u.Opaque != "" || u.RawPath != "" || (u.Path != "" && u.Path != "/") {
		return false
	}
	switch u.Scheme {
	case "tcp", "udp", "ws", "wss", "quic", "faketcp":
	default:
		return false
	}
	port, err := strconv.Atoi(u.Port())
	return err == nil && port > 0 && port <= 65535 && validHostName(u.Hostname(), false)
}

func SaveNetwork(db *gorm.DB, in NetworkInput) (Network, error) {
	if err := importNetworkConfig(&in); err != nil {
		return Network{}, err
	}
	// A TOML import must not restore credentials after read-only was selected.
	if in.ReadOnly {
		in.Secret = ""
	}
	in.Name = strings.TrimSpace(in.Name)
	prefix, err := netip.ParsePrefix(in.CIDR)
	privateRange := false
	for _, cidr := range []string{"10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "100.64.0.0/10"} {
		allowed := netip.MustParsePrefix(cidr)
		privateRange = privateRange || prefix.IsValid() && prefix.Bits() >= allowed.Bits() && allowed.Contains(prefix.Addr())
	}
	if (in.Mode != "create" && in.Mode != "import") || in.Name == "" || len(in.Name) > 128 || strings.ContainsAny(in.Name, "\x00\r\n") || err != nil || !prefix.Addr().Is4() || prefix != prefix.Masked() || prefix.Bits() < 8 || prefix.Bits() > 30 || !privateRange {
		return Network{}, errors.New("network requires a name, create/import mode and a private IPv4 CIDR (/8 through /30)")
	}
	if len(in.Peers) > 16 {
		return Network{}, errors.New("at most 16 EasyTier entry points are supported")
	}
	for _, p := range in.Peers {
		if !validatePeerURI(p) {
			return Network{}, errors.New("entry points require tcp/udp/ws/wss/quic/faketcp://host:port, optional root /, and no credentials, query or fragment")
		}
	}
	if len(in.Secret) > 4096 || strings.ContainsAny(in.Secret, "\r\n\x00") || strings.HasPrefix(in.Secret, secretcrypt.Prefix) {
		return Network{}, errors.New("invalid plaintext network secret")
	}
	var saved Network
	err = db.Transaction(func(tx *gorm.DB) error {
		old, err := LoadNetwork(tx)
		if err != nil {
			return err
		}
		if old.Revision != in.Revision {
			return errors.New("network changed; reload before saving")
		}
		if old.Recovery != "" {
			return errors.New("resolve the pending identity recovery before editing network settings")
		}
		template := old.Template
		reviewRequired := old.TemplateReviewRequired || in.templateReviewRequired
		if in.AdvancedTemplate && in.Config != "" {
			doc, err := DecodeNetworkTOML(in.Config)
			if err != nil {
				return err
			}
			if err := rejectHiddenCredentials(doc); err != nil {
				return err
			}
			prepareDeploymentTemplate(doc)
			doc["network_identity"].(map[string]any)["network_secret"] = HiddenNetworkSecret
			text, err := encodeNetworkTOML(doc)
			if err != nil {
				return err
			}
			template, err = secretcrypt.Seal(text)
			if err != nil {
				return errors.New("could not encrypt imported template")
			}
			reviewRequired = false
		}
		if reviewRequired && in.Secret != "" {
			return errors.New("review and save a supported template before adding deployment credentials")
		}
		if old.ID != 0 && (old.Name != in.Name || old.CIDR != in.CIDR || old.Mode != in.Mode || in.Secret != "" && old.Secret != "") {
			return errors.New("network identity, address range and existing secret cannot be replaced; this panel manages one network")
		}
		secret := old.Secret
		if old.ID == 0 && in.Mode == "create" && in.Secret == "" {
			b := make([]byte, 32)
			if _, err := rand.Read(b); err != nil {
				return errors.New("could not generate network secret")
			}
			in.Secret = base64.RawURLEncoding.EncodeToString(b)
		}
		if in.Secret != "" {
			secret, err = secretcrypt.Seal(in.Secret)
			if err != nil {
				return errors.New("could not encrypt network secret")
			}
		}
		if secret == "" && (!in.ReadOnly || in.Mode == "create") {
			return errors.New("provide a network secret or explicitly import as read only")
		}
		saved = Network{ID: 1, Revision: old.Revision + 1, Mode: in.Mode, Name: in.Name, CIDR: prefix.String(), Peers: in.Peers, Secret: secret, Template: template, ObserverHostID: old.ObserverHostID}
		saved.TemplateReviewRequired = reviewRequired
		if err := tx.Save(&saved).Error; err != nil {
			return errors.New("could not save EasyTier network")
		}
		saved.HasSecret = secret != ""
		return nil
	})
	return saved, err
}

// Host has a stable identity before EasyTier exists. Its encrypted SSH profile
// lives in the existing credential store under a separate, non-peer namespace.
type NetworkHost struct {
	ID           string    `json:"id" gorm:"primaryKey;type:varchar(36)"`
	Hostname     string    `json:"hostname"`
	IPv4         string    `json:"ipv4" gorm:"uniqueIndex"`
	ListenPort   int       `json:"listen_port"`
	WSPort       int       `json:"ws_port"`
	WSSPort      int       `json:"wss_port"`
	QUICPort     int       `json:"quic_port"`
	FakeTCPPort  int       `json:"faketcp_port"`
	RPCPort      int       `json:"rpc_port"`
	PeerID       string    `json:"peer_id"`
	State        string    `json:"state"`
	UpdatedAt    time.Time `json:"updated_at"`
	SSH          Profile   `json:"ssh" gorm:"-"`
	Config       string    `json:"-" gorm:"type:longtext"`
	ContainerID  string    `json:"container_id,omitempty"`
	ConfigPath   string    `json:"config_path,omitempty"`
	InstanceID   string    `json:"instance_id,omitempty"`
	InstanceName string    `json:"instance_name,omitempty"`
	DeviceName   string    `json:"device_name,omitempty"`
}

func (NetworkHost) TableName() string   { return "enb_virtualnet_hosts" }
func (h NetworkHost) ProfileID() string { return "host:" + h.ID }

type NetworkHostInput struct {
	ID          string       `json:"id"`
	Hostname    string       `json:"hostname"`
	IPv4        string       `json:"ipv4"`
	ListenPort  int          `json:"listen_port"`
	WSPort      int          `json:"ws_port"`
	WSSPort     int          `json:"wss_port"`
	QUICPort    int          `json:"quic_port"`
	FakeTCPPort int          `json:"faketcp_port"`
	RPCPort     int          `json:"rpc_port"`
	SSH         ProfileInput `json:"ssh"`
}

// EasyTier 2.6 truncates hostnames at 32 characters. Reject instead of losing
// the expected identity and then failing every subsequent verification.
var hostLabel = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9.-]{0,31}$`)
var dnsName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9.-]*$`)

func validHostName(s string, bootstrap bool) bool {
	if a, err := netip.ParseAddr(s); err == nil {
		a = a.Unmap()
		return a.Zone() == "" && !a.IsUnspecified() && !a.IsMulticast() && (!bootstrap || !a.IsLoopback() && !a.IsLinkLocalUnicast())
	}
	return len(s) <= 253 && dnsName.MatchString(s) && (!bootstrap || !strings.EqualFold(strings.TrimSuffix(s, "."), "localhost"))
}

// Resolve on every use and pin a numeric target for the operation. Host-key
// verification is still mandatory. This prevents DNS rebinding to loopback,
// link-local endpoints and the Head's own local interface addresses.
func BootstrapProfile(ctx context.Context, p Profile) (Profile, error) {
	if !validHostName(p.Address, true) {
		return p, errors.New("invalid bootstrap SSH address")
	}
	addresses, err := net.DefaultResolver.LookupNetIP(ctx, "ip", p.Address)
	if err != nil || len(addresses) == 0 {
		return p, errors.New("SSH endpoint unreachable")
	}
	local := map[netip.Addr]bool{}
	interfaces, err := net.InterfaceAddrs()
	if err != nil {
		return p, errors.New("could not validate local host addresses")
	}
	for _, value := range interfaces {
		if prefix, err := netip.ParsePrefix(value.String()); err == nil {
			local[prefix.Addr().Unmap()] = true
		}
	}
	for _, a := range addresses {
		a = a.Unmap()
		if !validHostName(a.String(), true) || local[a] {
			return p, errors.New("bootstrap SSH must target an authorized remote server, not this Head or link-local services")
		}
	}
	p.Address = addresses[0].Unmap().String()
	return p, nil
}

func SaveNetworkHost(db *gorm.DB, in NetworkHostInput) (NetworkHost, error) {
	n, err := LoadNetwork(db)
	if err != nil || n.ID == 0 || !n.HasSecret {
		return NetworkHost{}, errors.New("configure a deployable EasyTier network first")
	}
	if in.ID == "" {
		in.ID = uuid.NewString()
	} else if _, err := uuid.Parse(in.ID); err != nil {
		return NetworkHost{}, errors.New("invalid host identity")
	}
	if !validHostName(in.SSH.Address, true) {
		return NetworkHost{}, errors.New("valid SSH host address required")
	}
	h := NetworkHost{ID: in.ID, Hostname: in.Hostname, IPv4: in.IPv4, ListenPort: in.ListenPort, WSPort: in.WSPort, WSSPort: in.WSSPort, QUICPort: in.QUICPort, FakeTCPPort: in.FakeTCPPort, RPCPort: in.RPCPort, State: "configured"}
	if err := validateNetworkHost(n, &h); err != nil {
		return NetworkHost{}, err
	}
	if _, err := plannedListeners(h); err != nil {
		return h, err
	}
	err = db.Transaction(func(tx *gorm.DB) error {
		var old NetworkHost
		err := tx.First(&old, "id = ?", in.ID).Error
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return errors.New("could not read bootstrap host")
		}
		if old.ID != "" && old.State != "configured" {
			if old.Hostname != h.Hostname || old.IPv4 != h.IPv4 || old.ListenPort != h.ListenPort || old.WSPort != h.WSPort || old.WSSPort != h.WSSPort || old.QUICPort != h.QUICPort || old.FakeTCPPort != h.FakeTCPPort || old.RPCPort != h.RPCPort {
				return errors.New("deployment has already been attempted; instance configuration cannot be replaced")
			}
			h.State, h.PeerID = old.State, old.PeerID
		}
		h.Config, h.ContainerID, h.ConfigPath = old.Config, old.ContainerID, old.ConfigPath
		h.InstanceID, h.InstanceName, h.DeviceName = old.InstanceID, old.InstanceName, old.DeviceName
		in.SSH.PeerID = h.ProfileID()
		if err := SaveProfile(tx, in.SSH); err != nil {
			return err
		}
		var saved Profile
		if tx.First(&saved, "peer_id = ?", h.ProfileID()).Error != nil {
			return errors.New("could not load saved host credentials")
		}
		var linked []Profile
		if tx.Where("host_id = ?", h.ID).Find(&linked).Error != nil {
			return errors.New("could not load linked host profiles")
		}
		for _, p := range linked {
			if err := RevokeHostPolicy(tx, p.PeerID); err != nil {
				return err
			}
			copy := saved
			copy.PeerID = p.PeerID
			copy.HostID = h.ID
			copy.VirtualIPv4 = h.IPv4
			copy.NodeUUID = p.NodeUUID
			copy.Paused = p.Paused
			if tx.Save(&copy).Error != nil {
				return errors.New("could not update linked host credentials")
			}
		}
		if tx.Save(&h).Error != nil {
			return errors.New("could not save host; the IPv4 address may already be assigned")
		}
		return nil
	})
	return h, err
}

func validateNetworkHost(n Network, h *NetworkHost) error {
	prefix, err := netip.ParsePrefix(n.CIDR)
	a, addrErr := netip.ParseAddr(h.IPv4)
	if err != nil || addrErr != nil || !a.Is4() || !prefix.Contains(a) || a == prefix.Addr() || a.Next().IsValid() && !prefix.Contains(a.Next()) || !hostLabel.MatchString(h.Hostname) || h.ListenPort < 1 || h.ListenPort > 65535 || h.RPCPort < 1 || h.RPCPort > 65535 || h.ListenPort == h.RPCPort {
		return errors.New("provide a valid hostname, unused network IPv4 and distinct listener/RPC ports")
	}
	if _, err := plannedListeners(*h); err != nil {
		return err
	}
	return nil
}

// AdoptExistingNetworkHost creates the local management records for a peer
// that already has a verified SSH profile. It does not touch the remote host.
func AdoptExistingNetworkHost(db *gorm.DB, n Network, h NetworkHost, existing Profile) error {
	if existing.PeerID == "" || existing.HostID != "" || !existing.CredentialsPresent() {
		return errors.New("an existing discovered SSH profile with credentials is required")
	}
	if h.ID == "" {
		h.ID = uuid.NewString()
	}
	if _, err := uuid.Parse(h.ID); err != nil {
		return errors.New("invalid host identity")
	}
	if err := validateNetworkHost(n, &h); err != nil {
		return err
	}
	h.State = "configured"
	h.PeerID = ""
	now := time.Now().UTC()
	return db.Transaction(func(tx *gorm.DB) error {
		var count int64
		if tx.Model(&NetworkHost{}).Where("ipv4 = ? OR peer_id = ?", h.IPv4, existing.PeerID).Count(&count).Error != nil || count != 0 {
			return errors.New("this EasyTier member is already registered")
		}
		var current Profile
		if tx.First(&current, "peer_id = ?", existing.PeerID).Error != nil || current.HostID != "" {
			return errors.New("the discovered SSH profile changed; refresh before registering it")
		}
		hostProfile := existing
		hostProfile.PeerID = h.ProfileID()
		hostProfile.HostID = ""
		hostProfile.VirtualIPv4 = h.IPv4
		hostProfile.NodeUUID = ""
		hostProfile.Paused = false
		hostProfile.UpdatedAt = now
		if err := tx.Create(&h).Error; err != nil {
			return errors.New("could not create EasyTier host record")
		}
		if err := tx.Create(&hostProfile).Error; err != nil {
			return errors.New("could not copy host SSH credentials")
		}
		result := tx.Model(&Profile{}).Where("peer_id = ? AND (host_id = '' OR host_id IS NULL)", existing.PeerID).
			Updates(map[string]any{"host_id": h.ID, "virtual_ipv4": h.IPv4, "updated_at": now})
		if result.Error != nil || result.RowsAffected != 1 {
			return errors.New("could not link the discovered SSH profile")
		}
		return nil
	})
}

// Forget all copies of a bootstrap host's credentials, retaining installation,
// Node associations and task history. Never leave a hidden observer credential.
func ForgetNetworkHost(db *gorm.DB, id string) error {
	return db.Transaction(func(tx *gorm.DB) error {
		if err := checkHostRemoval(tx, id); err != nil {
			return err
		}
		var h NetworkHost
		if tx.First(&h, "id = ?", id).Error != nil {
			return errors.New("bootstrap host not found")
		}
		var profiles []Profile
		if tx.Where("peer_id = ? OR host_id = ?", h.ProfileID(), id).Find(&profiles).Error != nil {
			return errors.New("could not read host credentials")
		}
		for _, p := range profiles {
			if err := ForgetCredentials(tx, p.PeerID); err != nil {
				return err
			}
		}
		return nil
	})
}

func LoadNetworkHost(db *gorm.DB, id string) (NetworkHost, Profile, error) {
	var h NetworkHost
	var p Profile
	if db.First(&h, "id = ?", id).Error != nil || db.First(&p, "peer_id = ?", h.ProfileID()).Error != nil || !p.CredentialsPresent() {
		return h, p, errors.New("configured host credentials not found")
	}
	return h, p, nil
}

// Explicitly linked hosts retain their independently pinned management endpoint.
// Legacy discovered profiles keep the original virtual-IP-only authorization.
func FindProfilePeer(ctx context.Context, p Profile) (Peer, error) {
	if p.PeerID == HeadHostPeerID {
		return HeadHostPeer(p)
	}
	if p.HostID == "" {
		return FindPeer(ctx, p.PeerID, p.Address)
	}
	d, err := Discover(ctx)
	if err != nil {
		return Peer{}, err
	}
	for _, peer := range d.Peers {
		if peer.ID == p.PeerID && peer.IPv4 == p.VirtualIPv4 {
			if _, err := BootstrapProfile(ctx, p); err != nil {
				return Peer{}, err
			}
			return peer, nil
		}
	}
	return Peer{}, errors.New("managed host is not currently visible in the EasyTier network")
}
