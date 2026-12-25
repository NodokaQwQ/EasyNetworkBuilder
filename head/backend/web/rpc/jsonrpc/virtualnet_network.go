package jsonrpc

import (
	"context"
	"crypto/sha256"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/database/dbcore"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/pkg/rpc"
	logger "github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/utils/log"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/virtualnet"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/web/hostctl"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

func init() {
	reg("virtualnet.network", virtualnetNetwork, "Read the single managed EasyTier network without secrets")
	reg("virtualnet.network.detect", virtualnetNetworkDetect, "Read safe enrollment defaults from the existing discovery source without exposing secrets")
	reg("virtualnet.network.save", virtualnetNetworkSave, "Create/import one EasyTier network; never modify an existing remote service")
	reg("virtualnet.network.hosts", virtualnetNetworkHosts, "List bootstrap hosts and redacted SSH credentials")
	reg("virtualnet.network.fingerprint", virtualnetNetworkFingerprint, "Probe an explicitly authorized remote bootstrap host without credentials")
	reg("virtualnet.network.host.save", virtualnetNetworkHostSave, "Save a pinned bootstrap SSH host before EasyTier membership exists")
	reg("virtualnet.network.host.adopt_existing", virtualnetNetworkHostAdoptExisting, "Register an already discovered EasyTier member without changing the remote host")
	reg("virtualnet.network.host.forget", virtualnetNetworkHostForget, "Forget bootstrap and linked SSH credentials without removing remote services")
	reg("virtualnet.network.inspect", virtualnetNetworkInspect, "Preflight EasyTier installation and issue a session-bound confirmation")
	reg("virtualnet.network.deploy", virtualnetNetworkDeploy, "Deploy EasyTier to a confirmed bootstrap host; Node installation remains separate")
	reg("virtualnet.network.verify", virtualnetNetworkVerify, "Verify a retained EasyTier installation without reinstalling")
	reg("virtualnet.network.observe", virtualnetNetworkObserve, "Explicitly select a verified managed host for discovery")
	reg("virtualnet.network.link", virtualnetNetworkLink, "Link a verified network member to its pinned SSH management endpoint")
}

func networkLock() *rpc.JsonRpcError {
	if !virtualnetDeployment.TryLock() {
		return virtualnetError(errors.New("a deployment is in progress"))
	}
	return nil
}

func virtualnetNetwork(ctx context.Context, _ *rpc.JsonRpcRequest) (any, *rpc.JsonRpcError) {
	if e := denyAPIKey(ctx); e != nil {
		return nil, e
	}
	n, err := virtualnet.LoadNetwork(dbcore.GetDBInstance())
	if err != nil {
		return nil, virtualnetError(err)
	}
	return n, nil
}

func virtualnetNetworkDetect(ctx context.Context, _ *rpc.JsonRpcRequest) (any, *rpc.JsonRpcError) {
	if e := denyAPIKey(ctx); e != nil {
		return nil, e
	}
	d, err := virtualnet.DetectNetwork(ctx)
	if err != nil {
		return nil, virtualnetError(err)
	}
	return d, nil
}

func virtualnetNetworkSave(ctx context.Context, req *rpc.JsonRpcRequest) (any, *rpc.JsonRpcError) {
	if e := denyAPIKey(ctx); e != nil {
		return nil, e
	}
	if e := networkLock(); e != nil {
		return nil, e
	}
	defer virtualnetDeployment.Unlock()
	var in virtualnet.NetworkInput
	if req.BindParams(&in) != nil {
		return nil, virtualnetError(errors.New("invalid network request"))
	}
	var n virtualnet.Network
	var err error
	if in.ReuseDiscovery {
		n, err = virtualnet.SaveDiscoveredNetwork(ctx, dbcore.GetDBInstance(), in)
	} else {
		n, err = virtualnet.SaveNetwork(dbcore.GetDBInstance(), in)
	}
	if err != nil {
		return nil, virtualnetError(err)
	}
	virtualnetAudit(ctx, "save singleton EasyTier network", "network")
	return n, nil
}

func virtualnetNetworkHosts(ctx context.Context, _ *rpc.JsonRpcRequest) (any, *rpc.JsonRpcError) {
	if e := denyAPIKey(ctx); e != nil {
		return nil, e
	}
	db := dbcore.GetDBInstance()
	var hosts []virtualnet.NetworkHost
	if db.Order("updated_at DESC").Find(&hosts).Error != nil {
		return nil, virtualnetError(errors.New("could not read bootstrap hosts"))
	}
	for i := range hosts {
		if db.First(&hosts[i].SSH, "peer_id = ?", hosts[i].ProfileID()).Error != nil {
			return nil, virtualnetError(errors.New("could not read host SSH profile"))
		}
		hosts[i].SSH.HasCredentials = hosts[i].SSH.CredentialsPresent()
	}
	clientList, err := listAdminClients()
	if err != nil {
		return nil, virtualnetError(errors.New("could not load server order"))
	}
	hosts, err = sortNetworkHostsByClients(db, hosts, clientList)
	if err != nil {
		return nil, virtualnetError(errors.New("could not sort bootstrap hosts"))
	}
	return hosts, nil
}

func virtualnetNetworkFingerprint(ctx context.Context, req *rpc.JsonRpcRequest) (any, *rpc.JsonRpcError) {
	if e := denyAPIKey(ctx); e != nil {
		return nil, e
	}
	var in struct {
		Address    string `json:"address"`
		Port       int    `json:"port"`
		Authorized bool   `json:"authorized"`
	}
	if req.BindParams(&in) != nil || !in.Authorized {
		return nil, virtualnetError(errors.New("explicit authorization of the remote SSH target required"))
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	p, err := virtualnet.BootstrapProfile(ctx, virtualnet.Profile{Address: strings.TrimSpace(in.Address), Port: in.Port})
	if err != nil {
		return nil, virtualnetError(err)
	}
	fp, err := virtualnet.Fingerprint(ctx, p.Address, p.Port)
	if err != nil {
		return nil, virtualnetError(err)
	}
	virtualnetAudit(ctx, "probe bootstrap SSH identity", "bootstrap")
	return map[string]string{"fingerprint": fp, "address": p.Address}, nil
}

func virtualnetNetworkHostSave(ctx context.Context, req *rpc.JsonRpcRequest) (any, *rpc.JsonRpcError) {
	if e := denyAPIKey(ctx); e != nil {
		return nil, e
	}
	if e := networkLock(); e != nil {
		return nil, e
	}
	defer virtualnetDeployment.Unlock()
	var in struct {
		virtualnet.NetworkHostInput
		Authorized bool `json:"authorized"`
		Verified   bool `json:"verified"`
	}
	if req.BindParams(&in) != nil || !in.Authorized || !in.Verified {
		return nil, virtualnetError(errors.New("remote target authorization and independent SSH fingerprint verification required"))
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	p, err := virtualnet.BootstrapProfile(ctx, virtualnet.Profile{Address: strings.TrimSpace(in.SSH.Address), Port: in.SSH.Port})
	if err != nil {
		return nil, virtualnetError(err)
	}
	// Store the explicitly checked numeric endpoint; no silent DNS retargeting.
	in.SSH.Address = p.Address
	h, err := virtualnet.SaveNetworkHost(dbcore.GetDBInstance(), in.NetworkHostInput)
	if err != nil {
		return nil, virtualnetError(err)
	}
	virtualnetAudit(ctx, "save bootstrap SSH host", h.ID)
	closeNetworkHostSessions(h.ID)
	return h, nil
}

func virtualnetNetworkHostAdoptExisting(ctx context.Context, req *rpc.JsonRpcRequest) (any, *rpc.JsonRpcError) {
	if e := denyAPIKey(ctx); e != nil {
		return nil, e
	}
	if e := networkLock(); e != nil {
		return nil, e
	}
	defer virtualnetDeployment.Unlock()
	var in struct {
		PeerID      string `json:"peer_id"`
		Hostname    string `json:"hostname"`
		IPv4        string `json:"ipv4"`
		ListenPort  int    `json:"listen_port"`
		WSPort      int    `json:"ws_port"`
		WSSPort     int    `json:"wss_port"`
		QUICPort    int    `json:"quic_port"`
		FakeTCPPort int    `json:"faketcp_port"`
		RPCPort     int    `json:"rpc_port"`
	}
	if req.BindParams(&in) != nil || strings.TrimSpace(in.PeerID) == "" {
		return nil, virtualnetError(errors.New("discovered peer is required"))
	}
	db := dbcore.GetDBInstance()
	n, err := virtualnet.LoadNetwork(db)
	if err != nil || !n.HasSecret {
		return nil, virtualnetError(errors.New("configure a deployable EasyTier network first"))
	}
	var profile virtualnet.Profile
	if db.First(&profile, "peer_id = ?", in.PeerID).Error != nil || !profile.CredentialsPresent() || profile.HostID != "" {
		return nil, virtualnetError(errors.New("save SSH credentials for this discovered peer first"))
	}
	discovery, err := virtualnet.Discover(ctx)
	if err != nil {
		return nil, virtualnetError(err)
	}
	var peer virtualnet.Peer
	found := false
	for _, candidate := range discovery.Peers {
		if candidate.ID == in.PeerID {
			peer, found = candidate, true
			break
		}
	}
	if !found || peer.Local || peer.IPv4 == "" {
		return nil, virtualnetError(errors.New("the discovered peer is not currently visible as a remote EasyTier member"))
	}
	if in.Hostname == "" {
		in.Hostname = peer.NodeName()
	}
	if in.IPv4 == "" {
		in.IPv4 = peer.IPv4
	}
	h := virtualnet.NetworkHost{
		ID:          in.PeerID,
		Hostname:    in.Hostname,
		IPv4:        in.IPv4,
		ListenPort:  in.ListenPort,
		WSPort:      in.WSPort,
		WSSPort:     in.WSSPort,
		QUICPort:    in.QUICPort,
		FakeTCPPort: in.FakeTCPPort,
		RPCPort:     in.RPCPort,
	}
	h.ID = uuid.NewString()
	if err := virtualnet.AdoptExistingNetworkHost(db, n, h, profile); err != nil {
		return nil, virtualnetError(err)
	}
	virtualnetAudit(ctx, "register discovered EasyTier member", in.PeerID)
	return h, nil
}

func closeNetworkHostSessions(id string) {
	var profiles []virtualnet.Profile
	if dbcore.GetDBInstance().Where("host_id = ?", id).Find(&profiles).Error == nil {
		for _, p := range profiles {
			hostctl.ClosePeer(p.PeerID)
		}
	}
}

func virtualnetNetworkHostForget(ctx context.Context, req *rpc.JsonRpcRequest) (any, *rpc.JsonRpcError) {
	if e := denyAPIKey(ctx); e != nil {
		return nil, e
	}
	if e := networkLock(); e != nil {
		return nil, e
	}
	defer virtualnetDeployment.Unlock()
	var in struct {
		HostID    string `json:"host_id"`
		Confirmed bool   `json:"confirmed"`
	}
	if req.BindParams(&in) != nil || !in.Confirmed {
		return nil, virtualnetError(errors.New("explicit host credential deletion confirmation required"))
	}
	if err := virtualnet.ForgetNetworkHost(dbcore.GetDBInstance(), in.HostID); err != nil {
		return nil, virtualnetError(err)
	}
	closeNetworkHostSessions(in.HostID)
	virtualnetAudit(ctx, "forget all bootstrap host credentials", in.HostID)
	return map[string]bool{"deleted": true}, nil
}

type networkConfirmation struct {
	Session  [32]byte
	Host     virtualnet.NetworkHost
	Profile  virtualnet.Profile
	Revision uint64
	Expires  time.Time
}

var networkConfirmations = struct {
	sync.Mutex
	items map[string]networkConfirmation
}{items: make(map[string]networkConfirmation)}

func loadNetworkRequest(req *rpc.JsonRpcRequest) (virtualnet.Network, virtualnet.NetworkHost, virtualnet.Profile, error) {
	var in struct {
		HostID string `json:"host_id"`
	}
	if req.BindParams(&in) != nil {
		return virtualnet.Network{}, virtualnet.NetworkHost{}, virtualnet.Profile{}, errors.New("invalid host request")
	}
	db := dbcore.GetDBInstance()
	n, err := virtualnet.LoadNetwork(db)
	if err != nil || !n.HasSecret {
		return n, virtualnet.NetworkHost{}, virtualnet.Profile{}, errors.New("a deployable EasyTier network is required")
	}
	if n.NeedsRecovery {
		return n, virtualnet.NetworkHost{}, virtualnet.Profile{}, errors.New("resolve pending TOML/identity recovery before further deployment")
	}
	h, p, err := virtualnet.LoadNetworkHost(db, in.HostID)
	return n, h, p, err
}

func virtualnetNetworkInspect(ctx context.Context, req *rpc.JsonRpcRequest) (any, *rpc.JsonRpcError) {
	if e := denyAPIKey(ctx); e != nil {
		return nil, e
	}
	if e := networkLock(); e != nil {
		return nil, e
	}
	defer virtualnetDeployment.Unlock()
	n, h, p, err := loadNetworkRequest(req)
	if err != nil {
		return nil, virtualnetError(err)
	}
	if h.State != "configured" && h.State != "attempted" {
		return nil, virtualnetError(errors.New("verified installation already exists; this operation never reinstalls or overwrites EasyTier"))
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if err := virtualnet.InspectNetworkHost(ctx, p, h, n); err != nil {
		return nil, virtualnetError(err)
	}
	listeners, err := virtualnet.ManagedListeners(h)
	if err != nil {
		return nil, virtualnetError(err)
	}
	token := uuid.NewString()
	networkConfirmations.Lock()
	defer networkConfirmations.Unlock()
	for key, c := range networkConfirmations.items {
		if time.Now().After(c.Expires) {
			delete(networkConfirmations.items, key)
		}
	}
	if len(networkConfirmations.items) >= 256 {
		return nil, virtualnetError(errors.New("too many pending confirmations"))
	}
	networkConfirmations.items[token] = networkConfirmation{Session: sha256.Sum256([]byte(rpc.MetaFromContext(ctx).SessionToken)), Host: h, Profile: p, Revision: n.Revision, Expires: time.Now().Add(5 * time.Minute)}
	return map[string]any{"confirmation_token": token, "directory": "~/enb/easytier", "image": virtualnet.EasyTierImage, "ipv4": h.IPv4, "listen_port": h.ListenPort, "listeners": listeners, "rpc_port": h.RPCPort, "seed": n.Mode == "create" && len(n.Peers) == 0}, nil
}

func consumeNetworkConfirmation(ctx context.Context, token string, n virtualnet.Network, h virtualnet.NetworkHost, p virtualnet.Profile) error {
	networkConfirmations.Lock()
	c, ok := networkConfirmations.items[token]
	delete(networkConfirmations.items, token)
	networkConfirmations.Unlock()
	if !ok || time.Now().After(c.Expires) || c.Session != sha256.Sum256([]byte(rpc.MetaFromContext(ctx).SessionToken)) || c.Host != h || c.Profile != p || c.Revision != n.Revision {
		return errors.New("EasyTier deployment confirmation expired or configuration changed; inspect again")
	}
	return nil
}

func virtualnetNetworkDeploy(ctx context.Context, req *rpc.JsonRpcRequest) (any, *rpc.JsonRpcError) {
	if e := denyAPIKey(ctx); e != nil {
		return nil, e
	}
	var in struct {
		ConfirmationToken string `json:"confirmation_token"`
		Confirmed         bool   `json:"confirmed"`
		virtualnetHostAuth
	}
	if req.BindParams(&in) != nil || !in.Confirmed {
		return nil, virtualnetError(errors.New("explicit EasyTier deployment confirmation required"))
	}
	if e := networkLock(); e != nil {
		return nil, e
	}
	n, h, p, err := loadNetworkRequest(req)
	if err == nil {
		err = consumeNetworkConfirmation(ctx, in.ConfirmationToken, n, h, p)
	}
	if err != nil {
		virtualnetDeployment.Unlock()
		return nil, virtualnetError(err)
	}
	if n.Mode == "import" && len(n.Peers) == 0 {
		virtualnetDeployment.Unlock()
		return nil, virtualnetError(errors.New("imported network requires an entry point before deploying a new member"))
	}
	if n.Mode == "create" && len(n.Peers) == 0 {
		var count int64
		if dbcore.GetDBInstance().Model(&virtualnet.NetworkHost{}).Where("state IN ? AND id <> ?", []string{"seed_ready", "joined"}, h.ID).Count(&count).Error != nil || count > 0 {
			virtualnetDeployment.Unlock()
			return nil, virtualnetError(errors.New("add the first server's reachable tcp/udp entry point before deploying more members"))
		}
	}
	result, err := authorizeVirtualnetHost(ctx, in.virtualnetHostAuth)
	if err != nil {
		virtualnetDeployment.Unlock()
		return nil, virtualnetError(err)
	}
	job, rpcErr := startNetworkJob(ctx, n, h, p, true)
	if rpcErr != nil {
		return nil, rpcErr
	}
	result["job"] = job
	return result, nil
}

func virtualnetNetworkVerify(ctx context.Context, req *rpc.JsonRpcRequest) (any, *rpc.JsonRpcError) {
	if e := denyAPIKey(ctx); e != nil {
		return nil, e
	}
	if e := networkLock(); e != nil {
		return nil, e
	}
	n, h, p, err := loadNetworkRequest(req)
	if err != nil {
		virtualnetDeployment.Unlock()
		return nil, virtualnetError(err)
	}
	if h.State == "configured" {
		virtualnetDeployment.Unlock()
		return nil, virtualnetError(errors.New("deploy EasyTier before verifying the retained installation"))
	}
	return startNetworkJob(ctx, n, h, p, false)
}

func recoverStaleNetworkJob(db *gorm.DB, peerID string) error {
	var jobs []virtualnet.Job
	if err := db.Where("peer_id = ? AND status = ?", peerID, "running").Find(&jobs).Error; err != nil {
		return errors.New("could not inspect unfinished deployment tasks")
	}
	for _, job := range jobs {
		if !strings.HasPrefix(job.Stage, "easytier_") || job.UpdatedAt.IsZero() || time.Since(job.UpdatedAt) <= 30*time.Minute {
			return errors.New("unfinished deployment task requires inspection before another network operation")
		}
		if err := virtualnet.UpdateJob(db, job.ID, job.NodeUUID, "failed", "easytier_interrupted", "Head stopped during EasyTier operation; inspect the retained remote installation"); err != nil {
			return err
		}
	}
	return nil
}

// Caller owns virtualnetDeployment. All network mutations and existing Node
// mutations use this same mutex, including observer selection and SSH edits.
func startNetworkJob(ctx context.Context, n virtualnet.Network, h virtualnet.NetworkHost, p virtualnet.Profile, deploy bool) (any, *rpc.JsonRpcError) {
	db := dbcore.GetDBInstance()
	if err := recoverStaleNetworkJob(db, p.PeerID); err != nil {
		virtualnetDeployment.Unlock()
		return nil, virtualnetError(err)
	}
	job := virtualnet.Job{ID: uuid.NewString(), PeerID: p.PeerID, Status: "running", Stage: "easytier_preflight"}
	if db.Create(&job).Error != nil {
		virtualnetDeployment.Unlock()
		return nil, virtualnetError(errors.New("could not persist EasyTier job"))
	}
	virtualnetAudit(ctx, "start EasyTier deployment/verification", h.ID)
	go func() {
		defer virtualnetDeployment.Unlock()
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
		defer cancel()
		update := func(status, stage, message string) bool {
			if err := virtualnet.UpdateJob(db, job.ID, "", status, stage, message); err != nil {
				logger.Errorf("virtualnet", "EasyTier job %s status persistence failed at %s", job.ID, stage)
				return false
			}
			return true
		}
		if deploy {
			if err := virtualnet.InspectNetworkHost(ctx, p, h, n); err != nil {
				update("failed", "easytier_preflight", err.Error())
				return
			}
			if !update("running", "easytier_install", "") {
				return
			}
			state := db.Model(&h).Where("id = ?", h.ID).Update("state", "attempted")
			if state.Error != nil || state.RowsAffected != 1 {
				update("failed", "easytier_install", "could not save host state; deployment stopped")
				return
			}
			if err := virtualnet.DeployNetworkHost(ctx, p, h, n); err != nil {
				update("failed", "easytier_install", err.Error())
				return
			}
		}
		if !update("running", "easytier_verify", "") {
			return
		}
		verifyCtx, verifyCancel := context.WithTimeout(ctx, 90*time.Second)
		defer verifyCancel()
		var count int64
		if db.Model(&virtualnet.NetworkHost{}).Where("state IN ? AND id <> ?", []string{"seed_ready", "joined"}, h.ID).Count(&count).Error != nil {
			update("failed", "easytier_verify", "could not read network membership")
			return
		}
		seed := n.Mode == "create" && len(n.Peers) == 0 && count == 0
		d, err := virtualnet.VerifyNetworkHost(verifyCtx, p, h, n, seed)
		if err != nil {
			update("failed", "easytier_verify", err.Error())
			return
		}
		state := "joined"
		if seed && len(d.Peers) == 1 {
			state = "seed_ready"
		}
		h.State, h.PeerID = state, d.Peers[0].ID
		if err := saveVerifiedHost(db, h, nil); err != nil {
			update("failed", "easytier_verify", err.Error())
			return
		}
		update("succeeded", "easytier_"+state, "")
	}()
	return job, nil
}

func virtualnetNetworkObserve(ctx context.Context, req *rpc.JsonRpcRequest) (any, *rpc.JsonRpcError) {
	if e := denyAPIKey(ctx); e != nil {
		return nil, e
	}
	if e := networkLock(); e != nil {
		return nil, e
	}
	defer virtualnetDeployment.Unlock()
	var in struct {
		HostID    string `json:"host_id"`
		Revision  uint64 `json:"revision"`
		Confirmed bool   `json:"confirmed"`
	}
	if req.BindParams(&in) != nil || !in.Confirmed {
		return nil, virtualnetError(errors.New("explicit discovery source selection required"))
	}
	db := dbcore.GetDBInstance()
	if in.HostID != "" {
		n, err := virtualnet.LoadNetwork(db)
		if err != nil {
			return nil, virtualnetError(err)
		}
		h, p, err := virtualnet.LoadNetworkHost(db, in.HostID)
		if err != nil || h.State != "joined" && h.State != "seed_ready" {
			return nil, virtualnetError(errors.New("select a verified managed EasyTier host"))
		}
		ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
		defer cancel()
		if _, err := virtualnet.DiscoverNetworkHost(ctx, p, h, n); err != nil {
			return nil, virtualnetError(err)
		}
	}
	result := db.Model(&virtualnet.Network{}).Where("id = ? AND revision = ?", 1, in.Revision).Updates(map[string]any{"observer_host_id": in.HostID, "revision": in.Revision + 1})
	if result.Error != nil || result.RowsAffected != 1 {
		return nil, virtualnetError(errors.New("network changed; reload discovery settings"))
	}
	virtualnetAudit(ctx, "select EasyTier discovery source", in.HostID)
	return map[string]bool{"saved": true}, nil
}

func virtualnetNetworkLink(ctx context.Context, req *rpc.JsonRpcRequest) (any, *rpc.JsonRpcError) {
	if e := denyAPIKey(ctx); e != nil {
		return nil, e
	}
	if e := networkLock(); e != nil {
		return nil, e
	}
	defer virtualnetDeployment.Unlock()
	n, h, p, err := loadNetworkRequest(req)
	if err != nil {
		return nil, virtualnetError(err)
	}
	if h.State != "joined" && h.State != "seed_ready" {
		return nil, virtualnetError(errors.New("verify EasyTier membership first"))
	}
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	d, err := virtualnet.DiscoverNetworkHost(ctx, p, h, n)
	if err != nil {
		return nil, virtualnetError(err)
	}
	visible, err := virtualnet.Discover(ctx)
	if err != nil {
		return nil, virtualnetError(err)
	}
	member := d.Peers[0]
	found := false
	for _, peer := range visible.Peers {
		if peer.ID == member.ID && peer.IPv4 == h.IPv4 {
			found = true
		}
	}
	if !found {
		return nil, virtualnetError(errors.New("choose a managed discovery source that can see this member before linking Node management"))
	}
	h.PeerID = member.ID
	if err := saveVerifiedHost(dbcore.GetDBInstance(), h, &p); err != nil {
		return nil, virtualnetError(err)
	}
	virtualnetAudit(ctx, "link bootstrap SSH host to EasyTier peer", h.ID)
	return map[string]bool{"linked": true}, nil
}

// Only an explicit link request may create a new Node management profile.
func saveVerifiedHost(db *gorm.DB, h virtualnet.NetworkHost, link *virtualnet.Profile) error {
	var previous []string
	err := db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&virtualnet.Profile{}).Where("host_id = ? AND peer_id <> ?", h.ID, h.PeerID).Pluck("peer_id", &previous).Error; err != nil {
			return errors.New("could not read previous host links")
		}
		if err := virtualnet.ReconcileHostPeer(tx, h); err != nil {
			return err
		}
		result := tx.Model(&virtualnet.NetworkHost{}).Where("id = ? AND updated_at = ?", h.ID, h.UpdatedAt).
			Select("State", "PeerID").Updates(&h)
		if result.Error != nil || result.RowsAffected != 1 {
			return errors.New("could not save verified instance")
		}
		if link == nil {
			return nil
		}
		var old virtualnet.Profile
		find := tx.First(&old, "peer_id = ?", h.PeerID).Error
		if find == nil {
			if old.HostID == h.ID {
				return nil
			}
			return errors.New("this peer already has an SSH profile; existing credentials and Node association were not overwritten")
		}
		if !errors.Is(find, gorm.ErrRecordNotFound) {
			return errors.New("could not inspect peer SSH profile")
		}
		p := *link
		p.PeerID = h.PeerID
		p.HostID = h.ID
		p.VirtualIPv4 = h.IPv4
		p.UpdatedAt = time.Now()
		return tx.Create(&p).Error
	})
	if err == nil {
		for _, id := range previous {
			hostctl.ClosePeer(id)
		}
	}
	return err
}
