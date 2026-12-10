package jsonrpc

import (
	"context"
	"errors"
	"net/url"
	"time"

	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/database/accounts"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/database/dbcore"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/nodemgt/models"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/nodemgt/secretcrypt"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/pkg/rpc"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/virtualnet"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/web/api/remote"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

const nginxTaskTarget = "host-nginx"

func init() {
	reg("services.nginx", servicesNginx, "Inspect and manage the selected host's APT Nginx service")
}

func servicesNginx(ctx context.Context, req *rpc.JsonRpcRequest) (any, *rpc.JsonRpcError) {
	if e := denyAPIKey(ctx); e != nil {
		return nil, e
	}
	if !remote.RemoteManagementEnabled() {
		return nil, virtualnetError(errors.New("站点未启用远程管理"))
	}
	var in struct {
		virtualnetHostAuth
		ProfileID string                   `json:"profile_id"`
		Action    string                   `json:"action"`
		Confirmed bool                     `json:"confirmed"`
		Site      virtualnet.NginxProxy    `json:"site"`
		PEM       virtualnet.NginxProxyPEM `json:"pem"`
	}
	if req.BindParams(&in) != nil {
		return nil, virtualnetError(errors.New("invalid Nginx request"))
	}
	proxy := in.Action == "proxy-list" || in.Action == "proxy-preview" || in.Action == "proxy-save" || in.Action == "proxy-remove"
	if !proxy && !virtualnet.ValidNginxAction(in.Action) {
		return nil, virtualnetError(errors.New("invalid Nginx request"))
	}
	meta := rpc.MetaFromContext(ctx)
	epoch := accounts.UserSecurityEpoch(meta.Principal.UserUUID)
	if !accounts.SessionStillValid(meta.Principal.UserUUID, meta.SessionToken) {
		return nil, virtualnetError(errors.New("session expired"))
	}
	db := dbcore.GetDBInstance()
	p, err := virtualnet.CanonicalServiceProfile(db, in.ProfileID)
	if err != nil || p.PeerID != in.ProfileID {
		return nil, virtualnetError(errors.New("select a configured service host"))
	}
	var protected []string
	if proxy && in.Action != "proxy-list" {
		policy, err := virtualnet.LoadServicePolicy(db, p.PeerID)
		if err != nil {
			return nil, virtualnetError(err)
		}
		settings, err := virtualnet.LoadSettings(db)
		if err != nil {
			return nil, virtualnetError(err)
		}
		protected = append(protected, policy.ProtectedDomains...)
		for _, raw := range []string{settings.ControlURL, "//" + meta.RequestHost} {
			if u, err := url.Parse(raw); err == nil && u.Hostname() != "" {
				protected = append(protected, u.Hostname())
			}
		}
		if in.Action == "proxy-preview" {
			site, config, err := virtualnet.PreviewNginxProxy(in.Site, protected)
			if err != nil {
				return nil, virtualnetError(err)
			}
			return map[string]any{"site": site, "config": config}, nil
		}
	}
	result := map[string]any{}
	fail := func(err error) (any, *rpc.JsonRpcError) {
		result["error"] = err.Error()
		return result, nil
	}
	if in.Action == "status" {
		var task virtualnet.ServiceTask
		err = db.Where("profile_id = ? AND target_id = ?", p.PeerID, nginxTaskTarget).Order("created_at DESC").First(&task).Error
		if err == nil {
			result["task"] = task
			if task.Status == "running" {
				return result, nil
			}
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			return fail(errors.New("could not read Nginx installation status"))
		}
	} else if in.Action != "proxy-list" {
		if !in.Confirmed {
			return nil, virtualnetError(errors.New("explicit Nginx operation confirmation required"))
		}
		result, err = authorizeVirtualnetHost(ctx, in.virtualnetHostAuth)
		if err != nil {
			return nil, virtualnetError(err)
		}
	}
	unlock, err := virtualnet.LockServiceHost(p.PeerID)
	if err != nil {
		return fail(err)
	}
	allowed := func() bool {
		current, err := virtualnet.CanonicalServiceProfile(db, p.PeerID)
		return err == nil && current == p && remote.RemoteManagementEnabled() &&
			accounts.UserSecurityEpoch(meta.Principal.UserUUID) == epoch &&
			accounts.SessionStillValid(meta.Principal.UserUUID, meta.SessionToken)
	}
	if in.Action == "install" {
		if ctx.Err() != nil || !allowed() {
			unlock()
			return fail(errors.New("host authorization changed; refresh before retrying"))
		}
		// APT can outlast the browser or reverse proxy request. The host lock
		// belongs to the task until it finishes; a status read never replays it.
		task := virtualnet.ServiceTask{ID: uuid.NewString(), ProfileID: p.PeerID, TargetID: nginxTaskTarget, Action: "install", Status: "running"}
		if err := db.Create(&task).Error; err != nil {
			unlock()
			return fail(errors.New("could not record the Nginx installation task"))
		}
		virtualnetAudit(ctx, "install host Nginx via APT", p.PeerID)
		go func(task virtualnet.ServiceTask) {
			defer unlock()
			err := withHostNginx(context.WithoutCancel(ctx), p, 5*time.Minute, allowed, func(ctx context.Context, dial virtualnet.Profile) error {
				_, err := virtualnet.NginxOperation(ctx, dial, "install")
				return err
			})
			finished := time.Now().UTC()
			status, message := "succeeded", "Nginx package installed; check the service status"
			if err != nil {
				status, message = "failed", err.Error()
			}
			if err := db.Model(&task).Updates(map[string]any{"status": status, "message": message, "finished_at": finished}).Error; err != nil {
				virtualnetAudit(ctx, "could not save Nginx installation result", p.PeerID)
			}
		}(task)
		result["task"] = task
		return result, nil
	}
	defer unlock()
	if proxy {
		pem := in.PEM
		if in.Action == "proxy-save" && in.Site.TLS == "upload" && !meta.RequestHTTPS {
			return fail(errors.New("请通过 HTTPS 打开控制台后再上传证书和私钥"))
		}
		if in.Action == "proxy-save" && in.Site.TLS == "library" {
			row, err := nodemgtST().GetRootCert(in.Site.CertID)
			if err != nil || row.Status != models.CertIssued || row.KeyPEM == "" || row.ChainPEM == "" {
				return fail(errors.New("所选证书不可用，请选择节点管理中已签发且包含私钥的证书"))
			}
			key, err := secretcrypt.Open(row.KeyPEM)
			if err != nil {
				return fail(errors.New("无法读取所选证书的私钥"))
			}
			pem = virtualnet.NginxProxyPEM{Chain: row.ChainPEM, Key: key}
		}
		if in.Action != "proxy-list" {
			virtualnetAudit(ctx, "host Nginx "+in.Action, p.PeerID)
		}
		var out virtualnet.NginxProxyResult
		err = withHostNginx(ctx, p, 65*time.Second, allowed, func(ctx context.Context, dial virtualnet.Profile) error {
			var err error
			out, err = virtualnet.NginxProxyOperation(ctx, dial, in.Action, in.Site, protected, pem)
			return err
		})
		if err != nil {
			return fail(err)
		}
		result["sites"] = out.Sites
		result["warning"] = out.Warning
		return result, nil
	}
	if in.Action != "status" {
		virtualnetAudit(ctx, "host Nginx "+in.Action, p.PeerID)
	}
	var status virtualnet.NginxStatus
	err = withHostNginx(ctx, p, 35*time.Second, allowed, func(ctx context.Context, dial virtualnet.Profile) error {
		var err error
		status, err = virtualnet.NginxOperation(ctx, dial, in.Action)
		return err
	})
	if err != nil {
		return fail(err)
	}
	result["status"] = status
	return result, nil
}

func withHostNginx(ctx context.Context, p virtualnet.Profile, timeout time.Duration, allowed func() bool, run func(context.Context, virtualnet.Profile) error) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	dial, err := virtualnet.NginxSSHProfile(ctx, p)
	if err != nil {
		return err
	}
	if !allowed() {
		return errors.New("host authorization changed; refresh before retrying")
	}
	go func() {
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if !allowed() {
					cancel()
					return
				}
			}
		}
	}()
	return run(ctx, dial)
}
