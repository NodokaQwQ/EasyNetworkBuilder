package virtualnet

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/netip"
	"strings"

	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/utils/instancekey"
	"github.com/pelletier/go-toml/v2"
	"gorm.io/gorm"
)

// DetectedNetwork is a proposal, not a managed network or permission grant.
// Secrets/configuration never leave the server, even in parser diagnostics.
type DetectedNetwork struct {
	SourceRevision string   `json:"source_revision"`
	RPC            string   `json:"rpc"`
	Instance       string   `json:"instance"`
	PeerCount      int      `json:"peer_count"`
	Name           string   `json:"name"`
	CIDR           string   `json:"cidr"`
	Peers          []string `json:"peers"`
	HasSecret      bool     `json:"has_secret"`
	Missing        []string `json:"missing"`
	Warnings       []string `json:"warnings"`
	CanDeploy      bool     `json:"can_deploy"`
	secret         string
	template       string
}

func DetectNetwork(ctx context.Context) (DetectedNetwork, error) {
	d, raw, err := discoverRPC(ctx)
	if err != nil {
		return DetectedNetwork{}, err
	}
	out, err := parseDetectedNetwork(d, raw)
	if err != nil {
		return DetectedNetwork{}, err
	}
	// A keyed fingerprint binds confirmation to the source and its configuration
	// (including the secret), without publishing a brute-forceable secret hash.
	key, err := instancekey.LoadOrCreate()
	if err != nil {
		return DetectedNetwork{}, errors.New("could not bind discovered network confirmation")
	}
	var report struct {
		Node struct {
			Config string `json:"config"`
			IPv4   string `json:"ipv4_addr"`
		} `json:"node_info"`
	}
	if json.Unmarshal(raw, &report) != nil {
		return DetectedNetwork{}, errors.New("invalid discovery report")
	}
	data, _ := json.Marshal([]string{d.RPC, d.Instance, report.Node.Config, report.Node.IPv4})
	mac := hmac.New(sha256.New, key)
	mac.Write(data)
	out.SourceRevision = hex.EncodeToString(mac.Sum(nil))
	return out, nil
}

func parseDetectedNetwork(d Discovery, raw []byte) (DetectedNetwork, error) {
	out := DetectedNetwork{RPC: d.RPC, Instance: d.Instance, PeerCount: len(d.Peers), Peers: []string{}, Missing: []string{}, Warnings: []string{}, CanDeploy: true}
	var report struct {
		Node struct {
			Config string `json:"config"`
			IPv4   string `json:"ipv4_addr"`
		} `json:"node_info"`
	}
	if len(raw) > 4<<20 || json.Unmarshal(raw, &report) != nil {
		return out, errors.New("invalid discovery report (configuration details hidden)")
	}
	var doc map[string]any
	if report.Node.Config != "" {
		if len(report.Node.Config) > 64<<10 || toml.Unmarshal([]byte(report.Node.Config), &doc) != nil {
			return out, errors.New("could not read discovered network configuration (details hidden)")
		}
		if identity, ok := doc["network_identity"].(map[string]any); ok {
			out.Name, _ = identity["network_name"].(string)
			out.secret, _ = identity["network_secret"].(string)
			out.HasSecret = out.secret != ""
		}
		if entries, ok := doc["peer"].([]any); ok {
			seen := map[string]bool{}
			for _, entry := range entries {
				p, ok := entry.(map[string]any)
				if !ok {
					continue
				}
				uri, _ := p["uri"].(string)
				if validatePeerURI(uri) && !seen[uri] {
					out.Peers = append(out.Peers, uri)
					seen[uri] = true
				}
			}
		}
		// Retain supported ACL/routing/flags as a template, rather than silently
		// reducing an existing network to a less restrictive basic configuration.
		// Missing identity is a completion, not an unsupported advanced field.
		validationDoc := make(map[string]any, len(doc)+1)
		for k, v := range doc {
			validationDoc[k] = v
		}
		if _, exists := validationDoc["network_identity"]; !exists {
			validationDoc["network_identity"] = map[string]any{}
		}
		text, err := encodeNetworkTOML(validationDoc)
		if err == nil {
			_, err = DecodeNetworkTOML(text)
		}
		if err != nil {
			out.CanDeploy = false
			out.Warnings = append(out.Warnings, "发现配置含当前托管适配器不支持的字段；可登记为只读，部署新成员前需核对并导入受支持模板，不会静默丢弃。")
		} else {
			out.template = report.Node.Config
		}
	}
	// Only a reported prefix is evidence. A plain member IP or RPC instance
	// name is not a network range or shared network identity.
	address := report.Node.IPv4
	if configured, ok := doc["ipv4"].(string); ok && strings.Contains(configured, "/") {
		address = configured
	}
	if prefix, err := netip.ParsePrefix(address); err == nil && prefix.Addr().Is4() {
		prefix = prefix.Masked()
		// A /32 host route or public prefix is not a usable panel address pool.
		privateRange := false
		for _, cidr := range []string{"10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "100.64.0.0/10"} {
			allowed := netip.MustParsePrefix(cidr)
			privateRange = privateRange || prefix.Bits() >= allowed.Bits() && allowed.Contains(prefix.Addr())
		}
		consistent := privateRange && prefix.Bits() >= 8 && prefix.Bits() <= 30
		for _, p := range d.Peers {
			if ip, err := netip.ParseAddr(p.IPv4); err == nil && !prefix.Contains(ip) {
				consistent = false
			}
		}
		if consistent {
			out.CIDR = prefix.String()
		} else {
			out.Warnings = append(out.Warnings, "报告前缀不适合作为托管地址池，或与发现地址不一致，请人工核实私有 IPv4 地址范围。")
		}
	}
	if out.Name == "" {
		out.Missing = append(out.Missing, "name")
	}
	if out.CIDR == "" {
		out.Missing = append(out.Missing, "cidr")
	}
	if len(out.Peers) == 0 {
		out.Missing = append(out.Missing, "peers")
	}
	if !out.HasSecret {
		out.Missing = append(out.Missing, "secret")
	}
	return out, nil
}

func SaveDiscoveredNetwork(ctx context.Context, db *gorm.DB, in NetworkInput) (Network, error) {
	if !in.ConfirmedDiscovery || in.Mode != "import" || in.Config != "" {
		return Network{}, errors.New("confirm enrolling the discovered network; do not create a new network or combine another import")
	}
	old, err := LoadNetwork(db)
	if err != nil {
		return Network{}, err
	}
	if old.ID != 0 {
		return Network{}, errors.New("a network is already managed; reload its settings")
	}
	detected, err := DetectNetwork(ctx)
	if err != nil {
		return Network{}, err
	}
	if in.DiscoveryRevision == "" || !hmac.Equal([]byte(in.DiscoveryRevision), []byte(detected.SourceRevision)) {
		return Network{}, errors.New("discovery source or configuration changed; refresh and confirm again")
	}
	return saveDetectedNetwork(db, in, detected)
}

func saveDetectedNetwork(db *gorm.DB, in NetworkInput, detected DetectedNetwork) (Network, error) {
	if detected.Name != "" && strings.TrimSpace(in.Name) != detected.Name {
		return Network{}, errors.New("discovered network identity changed; refresh before enrolling")
	}
	if detected.CIDR != "" && in.CIDR != detected.CIDR {
		return Network{}, errors.New("discovered network range changed; refresh before enrolling")
	}
	if !detected.CanDeploy && !in.ReadOnly {
		return Network{}, errors.New("unsupported discovered configuration; enroll read only and review a supported template before deployment")
	}
	if !in.ReadOnly && len(in.Peers) == 0 {
		return Network{}, errors.New("complete a reachable entry point before enabling new member deployment")
	}
	if in.ReadOnly {
		in.UseDiscoveredSecret = false
		in.Secret = ""
	}
	if !detected.CanDeploy {
		// A saved secret enables deployment elsewhere; read-only enrollment of
		// unsupported configuration must never accidentally grant that ability.
		in.UseDiscoveredSecret = false
		in.Secret = ""
		in.templateReviewRequired = true
	}
	if detected.HasSecret && in.Secret != "" && in.Secret != detected.secret {
		return Network{}, errors.New("provided secret does not match the discovered network")
	}
	if in.UseDiscoveredSecret {
		if !detected.HasSecret || in.Secret != "" {
			return Network{}, errors.New("discovered secret unavailable or conflicting; refresh before enrolling")
		}
		in.Secret = detected.secret
	}
	if detected.template != "" && detected.CanDeploy {
		// Keep supported advanced sections, while using explicitly confirmed
		// completions for missing identity/secret/entry points.
		var doc map[string]any
		if toml.Unmarshal([]byte(detected.template), &doc) != nil {
			return Network{}, errors.New("invalid discovered template")
		}
		doc["network_identity"] = map[string]any{"network_name": in.Name, "network_secret": in.Secret}
		peers := []map[string]any{}
		for _, uri := range in.Peers {
			peer := map[string]any{"uri": uri}
			if entries, ok := doc["peer"].([]any); ok {
				for _, entry := range entries {
					p, ok := entry.(map[string]any)
					if ok && p["uri"] == uri {
						if key, ok := p["peer_public_key"].(string); ok {
							peer["peer_public_key"] = key
						}
					}
				}
			}
			peers = append(peers, peer)
		}
		doc["peer"] = peers
		text, err := encodeNetworkTOML(doc)
		if err != nil {
			return Network{}, err
		}
		in.Config = text
		in.AdvancedTemplate = true
	}
	return SaveNetwork(db, in)
}
