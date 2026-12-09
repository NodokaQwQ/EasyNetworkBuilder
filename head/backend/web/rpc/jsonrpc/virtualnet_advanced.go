package jsonrpc

import (
	"context"
	"crypto/sha256"
	"errors"
	"sync"
	"time"

	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/database/dbcore"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/nodemgt/secretcrypt"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/pkg/rpc"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/virtualnet"
	"github.com/google/uuid"
	"github.com/pelletier/go-toml/v2"
)

func init() {
	reg("virtualnet.network.topology", virtualnetTopology, "Read observed direct Mesh links; never infer full connectivity")
	reg("virtualnet.network.addresses", virtualnetAddresses, "Plan reserved and currently observed virtual IPv4 addresses")
	reg("virtualnet.network.template", virtualnetTemplate, "Read a secret-redacted deployment TOML template")
	reg("virtualnet.network.template.save", virtualnetTemplateSave, "Save an advanced TOML template for future deployments")
	reg("virtualnet.network.config", virtualnetConfig, "Read a managed host TOML with the shared key masked after reauthentication")
	reg("virtualnet.network.change.inspect", virtualnetChangeInspect, "Validate a config/adoption/environment/identity change and issue a one-time confirmation")
	reg("virtualnet.network.change.apply", virtualnetChangeApply, "Execute an explicitly confirmed, reauthenticated EasyTier change")
}

func virtualnetTopology(ctx context.Context, _ *rpc.JsonRpcRequest) (any, *rpc.JsonRpcError) {
	if e := denyAPIKey(ctx); e != nil {
		return nil, e
	}
	d, err := virtualnet.Discover(ctx)
	if err != nil {
		return nil, virtualnetError(err)
	}
	n, err := virtualnet.LoadNetwork(dbcore.GetDBInstance())
	if err != nil {
		return nil, virtualnetError(err)
	}
	var hp *virtualnet.NetworkHost
	var pp *virtualnet.Profile
	if n.ObserverHostID != "" {
		h, p, err := virtualnet.LoadNetworkHost(dbcore.GetDBInstance(), n.ObserverHostID)
		if err != nil {
			return nil, virtualnetError(err)
		}
		hp, pp = &h, &p
	}
	t, err := virtualnet.DiscoverTopology(ctx, d, hp, pp)
	if err != nil {
		return map[string]any{"nodes": d.Peers, "links": []any{}, "partial": true, "warning": err.Error()}, nil
	}
	return t, nil
}

func networkHosts() ([]virtualnet.NetworkHost, error) {
	var hosts []virtualnet.NetworkHost
	if dbcore.GetDBInstance().Order("id").Find(&hosts).Error != nil {
		return nil, errors.New("could not read hosts")
	}
	return hosts, nil
}

func virtualnetAddresses(ctx context.Context, _ *rpc.JsonRpcRequest) (any, *rpc.JsonRpcError) {
	if e := denyAPIKey(ctx); e != nil {
		return nil, e
	}
	n, err := virtualnet.LoadNetwork(dbcore.GetDBInstance())
	if err != nil {
		return nil, virtualnetError(err)
	}
	h, err := networkHosts()
	if err != nil {
		return nil, virtualnetError(err)
	}
	d, discoveryErr := virtualnet.Discover(ctx)
	plan := virtualnet.PlanAddresses(n, h, d.Peers)
	plan.DiscoveryError = discoveryErr != nil
	return plan, nil
}

func virtualnetTemplate(ctx context.Context, _ *rpc.JsonRpcRequest) (any, *rpc.JsonRpcError) {
	if e := denyAPIKey(ctx); e != nil {
		return nil, e
	}
	n, err := virtualnet.LoadNetwork(dbcore.GetDBInstance())
	if err != nil {
		return nil, virtualnetError(err)
	}
	text := ""
	if n.Template != "" {
		text, err = secretcrypt.Open(n.Template)
		if err == nil {
			text, err = virtualnet.PublicNetworkTOML(text)
		}
		if err != nil {
			return nil, virtualnetError(errors.New("template unavailable"))
		}
	}
	return map[string]any{"config": text, "revision": n.Revision}, nil
}

func virtualnetTemplateSave(ctx context.Context, req *rpc.JsonRpcRequest) (any, *rpc.JsonRpcError) {
	if e := denyAPIKey(ctx); e != nil {
		return nil, e
	}
	var in struct {
		Revision  uint64 `json:"revision"`
		Config    string `json:"config"`
		Confirmed bool   `json:"confirmed"`
	}
	if req.BindParams(&in) != nil || !in.Confirmed {
		return nil, virtualnetError(errors.New("explicit advanced template risk confirmation required"))
	}
	if e := networkLock(); e != nil {
		return nil, e
	}
	defer virtualnetDeployment.Unlock()
	if err := virtualnet.SaveNetworkTemplate(dbcore.GetDBInstance(), in.Revision, in.Config); err != nil {
		return nil, virtualnetError(err)
	}
	virtualnetAudit(ctx, "save advanced TOML template", "network")
	return map[string]bool{"saved": true}, nil
}

func virtualnetConfig(ctx context.Context, req *rpc.JsonRpcRequest) (any, *rpc.JsonRpcError) {
	if e := denyAPIKey(ctx); e != nil {
		return nil, e
	}
	var auth virtualnetHostAuth
	if req.BindParams(&auth) != nil {
		return nil, virtualnetError(errors.New("invalid request"))
	}
	result, err := authorizeVirtualnetHost(ctx, auth)
	if err != nil {
		return nil, virtualnetError(err)
	}
	_, h, p, err := loadNetworkRequest(req)
	if err != nil {
		result["error"] = err.Error()
		return result, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	text, err := virtualnet.ReadHostTOML(ctx, p, h)
	if err == nil {
		result["digest"] = virtualnet.ConfigDigest(text)
		text, err = virtualnet.PublicNetworkTOML(text)
	}
	if err != nil {
		result["error"] = err.Error()
		return result, nil
	}
	result["config"] = text
	virtualnetAudit(ctx, "read masked host TOML", h.ID)
	return result, nil
}

type advancedChange struct {
	Kind              string `json:"kind"`
	HostID            string `json:"host_id"`
	Config            string `json:"config"`
	Digest            string `json:"digest"`
	ContainerID       string `json:"container_id"`
	ConfigPath        string `json:"config_path"`
	InstallDocker     bool   `json:"install_docker"`
	OpenFirewall      bool   `json:"open_firewall"`
	Name              string `json:"name"`
	Secret            string `json:"secret"`
	Revision          uint64 `json:"revision"`
	AllMembersManaged bool   `json:"all_members_managed"`
}
type advancedConfirmation struct {
	Session [32]byte
	Change  advancedChange
	Network virtualnet.Network
	Host    virtualnet.NetworkHost
	Profile virtualnet.Profile
	Expires time.Time
}

var advancedConfirmations = struct {
	sync.Mutex
	Items map[string]advancedConfirmation
}{Items: map[string]advancedConfirmation{}}

func consumeAdvancedConfirmation(ctx context.Context, token string, n virtualnet.Network) (advancedConfirmation, error) {
	advancedConfirmations.Lock()
	c, ok := advancedConfirmations.Items[token]
	delete(advancedConfirmations.Items, token)
	advancedConfirmations.Unlock()
	if !ok || time.Now().After(c.Expires) || c.Session != sha256.Sum256([]byte(rpc.MetaFromContext(ctx).SessionToken)) || n.Revision != c.Network.Revision || n.NeedsRecovery && c.Change.Kind != "recover" {
		return c, errors.New("change confirmation expired, recovery required or network changed; inspect again")
	}
	return c, nil
}

func virtualnetChangeInspect(ctx context.Context, req *rpc.JsonRpcRequest) (any, *rpc.JsonRpcError) {
	if e := denyAPIKey(ctx); e != nil {
		return nil, e
	}
	var in advancedChange
	if req.BindParams(&in) != nil {
		return nil, virtualnetError(errors.New("invalid change"))
	}
	if e := networkLock(); e != nil {
		return nil, e
	}
	defer virtualnetDeployment.Unlock()
	n, err := virtualnet.LoadNetwork(dbcore.GetDBInstance())
	if err != nil || !n.HasSecret || n.Revision != in.Revision {
		return nil, virtualnetError(errors.New("reload a deployable network before changing it"))
	}
	if n.NeedsRecovery && in.Kind != "recover" {
		return nil, virtualnetError(errors.New("resolve identity recovery before making further changes"))
	}
	c := advancedConfirmation{Session: sha256.Sum256([]byte(rpc.MetaFromContext(ctx).SessionToken)), Change: in, Network: n, Expires: time.Now().Add(5 * time.Minute)}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if in.Kind != "identity" && in.Kind != "recover" {
		c.Host, c.Profile, err = virtualnet.LoadNetworkHost(dbcore.GetDBInstance(), in.HostID)
		if err != nil {
			return nil, virtualnetError(err)
		}
	}
	switch in.Kind {
	case "recover":
		_, _, err = virtualnet.LoadIdentityJournal(dbcore.GetDBInstance())
	case "config":
		if virtualnet.AddressIsInCIDR(c.Profile.Address, n.CIDR) {
			return nil, virtualnetError(errors.New("TOML changes require independent SSH outside the virtual network"))
		}
		if c.Host.State == "configured" {
			return nil, virtualnetError(errors.New("deploy or adopt the instance before editing"))
		}
		var candidate virtualnet.NetworkHost
		var current string
		current, err = virtualnet.ReadHostTOML(ctx, c.Profile, c.Host)
		if err == nil && virtualnet.ConfigDigest(current) != in.Digest {
			err = errors.New("remote TOML changed; read it again")
		}
		if err == nil {
			c.Change.Config, err = virtualnet.RestoreHiddenConfig(in.Config, current)
		}
		if err == nil {
			c.Change.Config, candidate, err = virtualnet.ValidateHostTOML(c.Change.Config, n, c.Host)
		}
		if err == nil {
			var hosts []virtualnet.NetworkHost
			hosts, err = networkHosts()
			if err == nil {
				err = virtualnet.ValidateCandidateAddress(n, candidate, hosts)
			}
		}
	case "adopt":
		if c.Host.State != "configured" {
			err = errors.New("only an undeployed host can be adopted")
		} else {
			var found virtualnet.NetworkHost
			found, err = virtualnet.InspectAdoption(ctx, c.Profile, c.Host, n, in.ContainerID, in.ConfigPath)
			if err == nil {
				c.Change.ContainerID, c.Change.ConfigPath = found.ContainerID, found.ConfigPath
			}
		}
	case "environment":
		if !in.InstallDocker && !in.OpenFirewall {
			err = errors.New("select Docker installation and/or firewall port opening")
		} else {
			err = virtualnet.InspectHostEnvironment(ctx, c.Profile, c.Host, in.InstallDocker, in.OpenFirewall)
		}
	case "identity":
		if !in.AllMembersManaged {
			err = errors.New("explicitly confirm every network member is managed, with an independent SSH route")
		} else if in.Name == "" || len(in.Name) > 128 || len(in.Secret) < 16 || len(in.Secret) > 4096 {
			err = errors.New("network name and a new secret of 16–4096 bytes required")
		} else {
			_, err = identityTargets(ctx, n)
		}
	default:
		err = errors.New("unsupported change kind")
	}
	if err != nil {
		return nil, virtualnetError(err)
	}
	// Pending plaintext is encrypted too, not retained as an unguarded draft.
	var listeners []string
	if in.Kind == "environment" && in.OpenFirewall {
		listeners, err = virtualnet.ManagedListeners(c.Host)
		if err != nil {
			return nil, virtualnetError(err)
		}
	}
	if c.Change.Config != "" {
		c.Change.Config, err = secretcrypt.Seal(c.Change.Config)
	}
	if err == nil && c.Change.Secret != "" {
		c.Change.Secret, err = secretcrypt.Seal(c.Change.Secret)
	}
	if err != nil {
		return nil, virtualnetError(errors.New("could not encrypt pending change"))
	}
	advancedConfirmations.Lock()
	defer advancedConfirmations.Unlock()
	for key, value := range advancedConfirmations.Items {
		if time.Now().After(value.Expires) {
			delete(advancedConfirmations.Items, key)
		}
	}
	if len(advancedConfirmations.Items) >= 128 {
		return nil, virtualnetError(errors.New("too many pending changes"))
	}
	token := uuid.NewString()
	advancedConfirmations.Items[token] = c
	return map[string]any{"confirmation_token": token, "kind": in.Kind, "restart": in.Kind == "config" || in.Kind == "identity", "watchdog_seconds": 900, "container_id": c.Change.ContainerID, "config_path": c.Change.ConfigPath, "listeners": listeners}, nil
}

func virtualnetChangeApply(ctx context.Context, req *rpc.JsonRpcRequest) (any, *rpc.JsonRpcError) {
	if e := denyAPIKey(ctx); e != nil {
		return nil, e
	}
	var in struct {
		Token     string `json:"confirmation_token"`
		Confirmed bool   `json:"confirmed"`
		virtualnetHostAuth
	}
	if req.BindParams(&in) != nil || !in.Confirmed {
		return nil, virtualnetError(errors.New("explicit risk confirmation required"))
	}
	if e := networkLock(); e != nil {
		return nil, e
	}
	n, err := virtualnet.LoadNetwork(dbcore.GetDBInstance())
	if err != nil {
		virtualnetDeployment.Unlock()
		return nil, virtualnetError(err)
	}
	c, err := consumeAdvancedConfirmation(ctx, in.Token, n)
	if err != nil {
		virtualnetDeployment.Unlock()
		return nil, virtualnetError(err)
	}
	if c.Change.HostID != "" {
		h, p, e := virtualnet.LoadNetworkHost(dbcore.GetDBInstance(), c.Change.HostID)
		if e != nil || h != c.Host || p != c.Profile {
			virtualnetDeployment.Unlock()
			return nil, virtualnetError(errors.New("host credentials/configuration changed; inspect again"))
		}
	}
	result, err := authorizeVirtualnetHost(ctx, in.virtualnetHostAuth)
	if err != nil {
		virtualnetDeployment.Unlock()
		return nil, virtualnetError(err)
	}
	job := virtualnet.Job{ID: uuid.NewString(), PeerID: c.Host.ProfileID(), Status: "running", Stage: "easytier_" + c.Change.Kind}
	if c.Change.Kind == "identity" {
		job.PeerID = "network"
	}
	if dbcore.GetDBInstance().Create(&job).Error != nil {
		virtualnetDeployment.Unlock()
		result["error"] = "could not persist task; no changes made"
		return result, nil
	}
	virtualnetAudit(ctx, "confirmed EasyTier "+c.Change.Kind, job.PeerID)
	go func() {
		defer virtualnetDeployment.Unlock()
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
		defer cancel()
		err := executeAdvancedChange(ctx, c)
		status, message := "succeeded", ""
		if err != nil {
			status, message = "failed", err.Error()
		}
		_ = virtualnet.UpdateJob(dbcore.GetDBInstance(), job.ID, "", status, job.Stage, message)
	}()
	result["job"] = job
	return result, nil
}

func executeAdvancedChange(ctx context.Context, c advancedConfirmation) error {
	db := dbcore.GetDBInstance()
	switch c.Change.Kind {
	case "environment":
		return virtualnet.PrepareHostEnvironment(ctx, c.Profile, c.Host, c.Change.InstallDocker, c.Change.OpenFirewall)
	case "adopt":
		h, err := virtualnet.InspectAdoption(ctx, c.Profile, c.Host, c.Network, c.Change.ContainerID, c.Change.ConfigPath)
		if err != nil {
			return err
		}
		h.Config, err = secretcrypt.Seal(h.Config)
		if err != nil {
			return errors.New("could not encrypt adopted configuration")
		}
		h.State = "attempted"
		if db.Save(&h).Error != nil {
			return errors.New("could not persist adoption; remote service unchanged")
		}
		d, err := virtualnet.VerifyNetworkHost(ctx, c.Profile, h, c.Network, len(c.Network.Peers) == 0)
		if err != nil {
			return err
		}
		h.State, h.PeerID = "joined", d.Peers[0].ID
		if len(d.Peers) == 1 {
			h.State = "seed_ready"
		}
		if db.Save(&h).Error != nil {
			return errors.New("could not save verified adoption")
		}
		return nil
	case "config":
		text, err := secretcrypt.Open(c.Change.Config)
		if err != nil {
			return errors.New("pending config unavailable")
		}
		text, h, err := virtualnet.ValidateHostTOML(text, c.Network, c.Host)
		if err != nil {
			return err
		}
		if virtualnet.AddressIsInCIDR(c.Profile.Address, c.Network.CIDR) {
			return errors.New("TOML changes require an independent SSH address outside the virtual CIDR")
		}
		hosts, err := networkHosts()
		if err != nil {
			return err
		}
		if err := virtualnet.ValidateCandidateAddress(c.Network, h, hosts); err != nil {
			return err
		}
		h.Config, err = secretcrypt.Seal(text)
		if err != nil {
			return errors.New("could not encrypt candidate TOML")
		}
		tx := virtualnet.ConfigTransaction{ID: uuid.NewString(), Host: c.Host, Profile: c.Profile}
		next := c.Network
		next.Revision++
		if err := virtualnet.SaveIdentityJournal(db, c.Network, next, []virtualnet.ConfigTransaction{tx}, []virtualnet.NetworkHost{h}, []string{c.Change.Digest}); err != nil {
			return err
		}
		tx, err = virtualnet.BeginHostConfigTransaction(ctx, tx, c.Change.Digest, text)
		if err != nil {
			return err
		}
		verifyCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
		d, err := virtualnet.VerifyNetworkHost(verifyCtx, c.Profile, h, c.Network, len(c.Network.Peers) == 0)
		cancel()
		if err != nil {
			_ = virtualnet.FinishHostConfig(context.WithoutCancel(ctx), tx, false)
			return err
		}
		h.Config, err = secretcrypt.Seal(text)
		if err != nil {
			_ = virtualnet.FinishHostConfig(context.WithoutCancel(ctx), tx, false)
			return errors.New("could not encrypt config")
		}
		h.PeerID = d.Peers[0].ID
		h.State = "joined"
		if len(d.Peers) == 1 {
			h.State = "seed_ready"
		}
		if err := virtualnet.FinishHostConfig(ctx, tx, true); err != nil {
			return err
		}
		return virtualnet.CommitIdentityJournal(db, next, []virtualnet.NetworkHost{h})
	case "identity":
		return applyNetworkIdentity(ctx, c)
	case "recover":
		n, j, err := virtualnet.LoadIdentityJournal(db)
		if err != nil {
			return err
		}
		for _, target := range j.Targets {
			h, p, err := virtualnet.LoadNetworkHost(db, target.HostID)
			if err != nil {
				return err
			}
			if err := virtualnet.RecoverHostConfig(ctx, virtualnet.ConfigTransaction{ID: target.ID, Host: h, Profile: p}); err != nil {
				return errors.New("recovery incomplete; journal retained, restore SSH reachability and retry")
			}
		}
		for _, target := range j.Targets {
			h, p, err := virtualnet.LoadNetworkHost(db, target.HostID)
			if err != nil {
				return err
			}
			text, readErr := virtualnet.ReadHostTOML(ctx, p, h)
			if readErr != nil || virtualnet.ConfigDigest(text) != target.Digest {
				return errors.New("old TOML digest not restored; journal retained for manual recovery")
			}
			verifyCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
			d, verifyErr := virtualnet.VerifyNetworkHost(verifyCtx, p, h, n, len(j.Targets) == 1)
			cancel()
			if verifyErr != nil {
				return errors.New("old identity restored but connectivity not verified; recovery journal retained")
			}
			h.PeerID = d.Peers[0].ID
			if err := virtualnet.ReconcileHostPeer(db, h); err != nil {
				return err
			}
			if db.Model(&h).Update("peer_id", h.PeerID).Error != nil {
				return errors.New("could not persist recovered peer ID")
			}
		}
		return db.Model(&virtualnet.Network{}).Where("id = 1").Update("recovery", "").Error
	}
	return errors.New("unsupported change")
}

func identityTargets(ctx context.Context, n virtualnet.Network) ([]virtualnet.NetworkHost, error) {
	hosts, err := networkHosts()
	if err != nil {
		return nil, err
	}
	if len(hosts) > 16 {
		return nil, errors.New("identity transaction supports at most 16 managed hosts")
	}
	if len(hosts) == 0 && n.Mode == "import" {
		return nil, errors.New("adopt all imported network members before replacing its identity")
	}
	known := map[string]bool{}
	for _, h := range hosts {
		if h.State != "joined" && h.State != "seed_ready" {
			return nil, errors.New("deploy/verify every host before a coordinated identity change")
		}
		_, p, err := virtualnet.LoadNetworkHost(dbcore.GetDBInstance(), h.ID)
		if err != nil {
			return nil, err
		}
		if virtualnet.AddressIsInCIDR(p.Address, n.CIDR) {
			return nil, errors.New("identity changes require SSH outside the virtual CIDR")
		}
		known[h.PeerID] = true
	}
	if len(hosts) > 0 {
		d, err := virtualnet.Discover(ctx)
		if err != nil {
			return nil, errors.New("current membership discovery required before identity change")
		}
		for _, peer := range d.Peers {
			if !known[peer.ID] {
				return nil, errors.New("unmanaged members exist; adopt them first or migrate them manually outside this workflow")
			}
		}
	}
	return hosts, nil
}

func applyNetworkIdentity(ctx context.Context, c advancedConfirmation) error {
	hosts, err := identityTargets(ctx, c.Network)
	if err != nil {
		return err
	}
	secret, err := secretcrypt.Open(c.Change.Secret)
	if err != nil {
		return errors.New("new secret unavailable")
	}
	n := c.Network
	n.Name = c.Change.Name
	n.Secret = c.Change.Secret
	n.Revision++
	var transactions []virtualnet.ConfigTransaction
	var updated []virtualnet.NetworkHost
	var texts, digests []string
	rollback := func() {
		for i := len(transactions) - 1; i >= 0; i-- {
			_ = virtualnet.FinishHostConfig(context.WithoutCancel(ctx), transactions[i], false)
		}
	}
	for _, h := range hosts {
		_, p, err := virtualnet.LoadNetworkHost(dbcore.GetDBInstance(), h.ID)
		if err != nil {
			rollback()
			return err
		}
		text, err := virtualnet.ReadHostTOML(ctx, p, h)
		if err != nil {
			rollback()
			return err
		}
		if _, _, err := virtualnet.ValidateHostTOML(text, c.Network, h); err != nil {
			rollback()
			return errors.New("current TOML does not match the original network identity; no replacement attempted")
		}
		digest := virtualnet.ConfigDigest(text)
		doc, err := virtualnet.DecodeNetworkTOML(text)
		if err != nil {
			rollback()
			return err
		}
		identity := doc["network_identity"].(map[string]any)
		identity["network_name"], identity["network_secret"] = n.Name, secret
		b, err := toml.Marshal(doc)
		if err != nil {
			rollback()
			return errors.New("could not render new identity")
		}
		text, h, err = virtualnet.ValidateHostTOML(string(b), n, h)
		if err != nil {
			rollback()
			return err
		}
		tx := virtualnet.ConfigTransaction{ID: uuid.NewString(), Host: h, Profile: p}
		transactions = append(transactions, tx)
		texts, digests = append(texts, text), append(digests, digest)
		h.Config, err = secretcrypt.Seal(text)
		if err != nil {
			rollback()
			return errors.New("could not encrypt new host identity")
		}
		updated = append(updated, h)
	}
	// Journal all planned targets BEFORE the first remote side effect. An
	// interrupted process can then restore the original network explicitly.
	if err := virtualnet.SaveIdentityJournal(dbcore.GetDBInstance(), c.Network, n, transactions, updated, digests); err != nil {
		return err
	}
	for i, tx := range transactions {
		if _, err := virtualnet.BeginHostConfigTransaction(ctx, tx, digests[i], texts[i]); err != nil {
			rollback()
			return errors.New("identity apply failed; rollback requested, recovery journal retained")
		}
	}
	for i, tx := range transactions {
		verifyCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
		d, err := virtualnet.VerifyNetworkHost(verifyCtx, tx.Profile, tx.Host, n, len(hosts) == 1)
		cancel()
		if err != nil {
			rollback()
			return errors.New("new network membership failed; rollback requested on every changed host")
		}
		updated[i].PeerID = d.Peers[0].ID
	}
	// There is no distributed atomic commit over independent SSH hosts. Persist
	// a recovery journal before finalization; it survives process loss and does
	// not contain plaintext secrets. Never label partial commits successful.
	for _, tx := range transactions {
		if err := virtualnet.FinishHostConfig(ctx, tx, true); err != nil {
			return errors.New("identity finalization incomplete; encrypted recovery journal retained; stop changes and reconcile all hosts")
		}
	}
	return virtualnet.CommitIdentityJournal(dbcore.GetDBInstance(), n, updated)
}
