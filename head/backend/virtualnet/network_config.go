package virtualnet

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/netip"
	"strings"

	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/nodemgt/secretcrypt"
	"github.com/pelletier/go-toml/v2"
	"gorm.io/gorm"
)

const HiddenNetworkSecret = "__ENB_KEEP_NETWORK_SECRET__"
const HiddenPrivateKey = "__ENB_KEEP_PRIVATE_KEY__"
const HiddenGroupSecret = "__ENB_KEEP_GROUP_SECRET__"

// Never include parser diagnostics: they quote the source, which contains secrets.
func DecodeNetworkTOML(text string) (map[string]any, error) {
	var doc map[string]any
	if len(text) == 0 || len(text) > 64<<10 || strings.ContainsRune(text, 0) || toml.Unmarshal([]byte(text), &doc) != nil {
		return nil, errors.New("invalid TOML; maximum 64 KiB (source details hidden)")
	}
	if err := networkSchema(doc); err != nil {
		return nil, err
	}
	if _, ok := doc["network_identity"].(map[string]any); !ok {
		return nil, errors.New("shared-secret network_identity required")
	}
	return doc, nil
}

func encodeNetworkTOML(doc map[string]any) (string, error) {
	b, err := toml.Marshal(doc)
	if err != nil {
		return "", errors.New("could not encode TOML")
	}
	return string(b), nil
}

func ConfigDigest(text string) string {
	h := sha256.Sum256([]byte(text))
	return hex.EncodeToString(h[:])
}

func PublicNetworkTOML(text string) (string, error) {
	doc, err := DecodeNetworkTOML(text)
	if err != nil {
		return "", err
	}
	doc["network_identity"].(map[string]any)["network_secret"] = HiddenNetworkSecret
	if secure, ok := doc["secure_mode"].(map[string]any); ok {
		if _, exists := secure["local_private_key"]; exists {
			secure["local_private_key"] = HiddenPrivateKey
		}
	}
	for _, group := range aclGroups(doc) {
		group["group_secret"] = HiddenGroupSecret
	}
	return encodeNetworkTOML(doc)
}

func aclGroups(doc map[string]any) []map[string]any {
	acl, _ := doc["acl"].(map[string]any)
	v1, _ := acl["acl_v1"].(map[string]any)
	group, _ := v1["group"].(map[string]any)
	declares, _ := group["declares"].([]any)
	var result []map[string]any
	for _, entry := range declares {
		if m, ok := entry.(map[string]any); ok {
			result = append(result, m)
		}
	}
	return result
}

// Resolve masked values against the actual file (or existing encrypted template),
// never substitute a database snapshot for a remote host's current credentials.
func RestoreHiddenConfig(text, original string) (string, error) {
	doc, err := DecodeNetworkTOML(text)
	if err != nil {
		return "", err
	}
	var old map[string]any
	if original != "" {
		old, err = DecodeNetworkTOML(original)
		if err != nil {
			return "", errors.New("original configuration unavailable")
		}
	}
	if secure, ok := doc["secure_mode"].(map[string]any); ok && secure["local_private_key"] == HiddenPrivateKey {
		previous, _ := old["secure_mode"].(map[string]any)
		key, ok := previous["local_private_key"].(string)
		if !ok || key == HiddenPrivateKey {
			return "", errors.New("masked private key has no original value")
		}
		secure["local_private_key"] = key
	}
	for _, group := range aclGroups(doc) {
		if group["group_secret"] != HiddenGroupSecret {
			continue
		}
		found := false
		for _, previous := range aclGroups(old) {
			if previous["group_name"] == group["group_name"] && previous["group_secret"] != HiddenGroupSecret {
				group["group_secret"] = previous["group_secret"]
				found = true
				break
			}
		}
		if !found {
			return "", errors.New("masked ACL group secret has no original value; provide a new secret for renamed groups")
		}
	}
	return encodeNetworkTOML(doc)
}

// Advanced edits preserve all supported sections, including ACLs. The upstream
// binary must additionally accept --check-config before any service is stopped.
func ValidateHostTOML(text string, n Network, h NetworkHost) (string, NetworkHost, error) {
	doc, err := DecodeNetworkTOML(text)
	if err != nil {
		return "", h, err
	}
	if err := rejectHiddenCredentials(doc); err != nil {
		return "", h, err
	}
	identity := doc["network_identity"].(map[string]any)
	secret, err := secretcrypt.Open(n.Secret)
	if err != nil || secret == "" {
		return "", h, errors.New("network secret unavailable")
	}
	if identity["network_secret"] == HiddenNetworkSecret {
		identity["network_secret"] = secret
	}
	if identity["network_name"] != n.Name || identity["network_secret"] != secret {
		return "", h, errors.New("use the network-wide identity/key change workflow, not a single-host edit")
	}
	id := h.InstanceID
	if id == "" {
		id = h.ID
	}
	instance := h.InstanceName
	if instance == "" {
		instance = "enb"
	}
	if doc["instance_id"] != id || doc["instance_name"] != instance {
		return "", h, errors.New("instance ID/name must be preserved; they bind this managed SSH host")
	}
	hostname, _ := doc["hostname"].(string)
	ip, _ := doc["ipv4"].(string)
	prefix, err := netip.ParsePrefix(ip)
	network, netErr := netip.ParsePrefix(n.CIDR)
	if err != nil || netErr != nil || !prefix.Addr().Is4() || prefix.Bits() != network.Bits() || !usableNetworkIP(network, prefix.Addr()) || !hostLabel.MatchString(hostname) || doc["dhcp"] == true {
		return "", h, errors.New("static IPv4 in the planned CIDR and a valid hostname required; DHCP cannot bypass address reservations")
	}
	flags, ok := doc["flags"].(map[string]any)
	device := h.DeviceName
	if device == "" {
		device = "enb-et0"
	}
	if !ok || flags["dev_name"] != device || flags["no_tun"] == true {
		return "", h, errors.New("preserve the managed TUN device and leave TUN enabled")
	}
	listeners, ok := doc["listeners"].([]any)
	if !ok || len(listeners) == 0 {
		return "", h, errors.New("at least one explicit listener required")
	}
	// Ports remain an explicit host setting: edits must not invalidate firewall
	// plans or silently expose management RPC. Additional listener types are not inferred.
	seenListeners := map[string]bool{}
	for _, listener := range listeners {
		s, ok := listener.(string)
		key := strings.TrimSuffix(s, "/")
		if !ok || !validPlannedListener(s, h) || seenListeners[key] {
			return "", h, errors.New("listeners must use the protocols and ports explicitly configured for this host")
		}
		seenListeners[key] = true
	}
	if err := validateServicePorts(doc, h); err != nil {
		return "", h, err
	}
	h.IPv4, h.Hostname = prefix.Addr().String(), hostname
	text, err = encodeNetworkTOML(doc)
	return text, h, err
}

func usableNetworkIP(prefix netip.Prefix, a netip.Addr) bool {
	return a.Is4() && prefix.Contains(a) && a != prefix.Masked().Addr() && a.Next().IsValid() && prefix.Contains(a.Next())
}

func SaveNetworkTemplate(db *gorm.DB, revision uint64, text string) error {
	n, err := LoadNetwork(db)
	if err != nil || n.ID == 0 || n.Revision != revision {
		return errors.New("network changed; reload before saving template")
	}
	if n.NeedsRecovery {
		return errors.New("resolve pending configuration recovery first")
	}
	doc, err := DecodeNetworkTOML(text)
	if err != nil {
		return err
	}
	original := ""
	if n.Template != "" {
		original, err = secretcrypt.Open(n.Template)
		if err != nil {
			return errors.New("template decryption failed")
		}
	}
	text, err = RestoreHiddenConfig(text, original)
	if err != nil {
		return err
	}
	doc, err = DecodeNetworkTOML(text)
	if err != nil {
		return err
	}
	prepareDeploymentTemplate(doc)
	identity := doc["network_identity"].(map[string]any)
	if identity["network_name"] != n.Name {
		return errors.New("template must belong to the current network")
	}
	identity["network_secret"] = HiddenNetworkSecret
	text, err = encodeNetworkTOML(doc)
	if err != nil {
		return err
	}
	sealed, err := secretcrypt.Seal(text)
	if err != nil {
		return errors.New("could not encrypt template")
	}
	r := db.Model(&Network{}).Where("id = 1 AND revision = ?", revision).Updates(map[string]any{"template": sealed, "template_review_required": false, "revision": revision + 1})
	if r.Error != nil || r.RowsAffected != 1 {
		return errors.New("could not save template; reload network")
	}
	return nil
}

type AddressPlan struct {
	CIDR           string            `json:"cidr"`
	Next           string            `json:"next"`
	Reserved       map[string]string `json:"reserved"`
	Observed       map[string]string `json:"observed"`
	Conflicts      []string          `json:"conflicts"`
	DiscoveryError bool              `json:"discovery_error"`
}

func PlanAddresses(n Network, hosts []NetworkHost, peers []Peer) AddressPlan {
	p := AddressPlan{CIDR: n.CIDR, Reserved: map[string]string{}, Observed: map[string]string{}, Conflicts: []string{}}
	prefix, err := netip.ParsePrefix(n.CIDR)
	if err != nil {
		return p
	}
	for _, h := range hosts {
		p.Reserved[h.IPv4] = h.Hostname
	}
	for _, peer := range peers {
		if peer.IPv4 == "" {
			continue
		}
		if previous, exists := p.Observed[peer.IPv4]; exists && previous != peer.ID {
			p.Conflicts = append(p.Conflicts, peer.IPv4)
		}
		p.Observed[peer.IPv4] = peer.ID
		for _, h := range hosts {
			if h.IPv4 == peer.IPv4 && h.PeerID != "" && h.PeerID != peer.ID {
				p.Conflicts = append(p.Conflicts, peer.IPv4)
			}
		}
	}
	for a := prefix.Addr().Next(); usableNetworkIP(prefix, a); a = a.Next() {
		if p.Reserved[a.String()] == "" && p.Observed[a.String()] == "" {
			p.Next = a.String()
			break
		}
	}
	return p
}
