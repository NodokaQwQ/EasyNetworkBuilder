package virtualnet

import (
	"context"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/url"
	"path"
	"strings"
)

// The fixed Python helper is retained only for host Nginx over pinned SSH.
// Docker/Compose use the Node implementation, never this SSH adapter.
//
//go:embed services_helper.py
var serviceHelper string

type ServiceFile struct {
	Path    string `json:"path"`
	Content string `json:"content"`
}
type ServicePreview struct {
	Files    []ServiceFile `json:"files"`
	Digest   string        `json:"digest"`
	Warnings []string      `json:"warnings"`
	Failed   bool          `json:"failed"`
	BackupID string        `json:"backup_id"`
}

func ValidateServiceTarget(t ServiceTarget) error {
	if t.Kind == "nginx-container" {
		return errors.New("container Nginx is inventory-only in this version; use the existing SSH terminal for configuration")
	}
	if t.HealthURL != "" {
		u, err := url.Parse(t.HealthURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.Hostname() == "" || u.RawQuery != "" || u.Fragment != "" {
			return errors.New("health URL must be HTTP(S), without credentials, query or fragment")
		}
	}
	if !serviceNamePattern.MatchString(t.Name) {
		return errors.New("invalid service/project name")
	}
	switch t.Kind {
	case "container":
		if !containerIDPattern.MatchString(t.ContainerID) {
			return errors.New("invalid container ID")
		}
		return nil
	case "compose", "nginx", "nginx-container":
	default:
		return errors.New("unsupported service type")
	}
	if t.Kind == "nginx-container" && !containerIDPattern.MatchString(t.ContainerID) {
		return errors.New("invalid Nginx container ID")
	}
	if !safeServicePath(t.Directory) || len(t.Files) == 0 || len(t.Files) > 8 || len(t.EnvFiles) > 8 {
		return errors.New("absolute working directory and 1–8 config files required")
	}
	seen := map[string]bool{}
	for _, f := range append(append([]string{}, t.Files...), t.EnvFiles...) {
		if !safeServicePath(f) || seen[f] {
			return errors.New("config paths must be unique absolute regular file paths")
		}
		seen[f] = true
	}
	if t.Kind != "compose" {
		nginxPath := t.Files[0]
		if t.Kind == "nginx-container" {
			nginxPath = t.ContainerConfigPath
		}
		if len(t.EnvFiles) != 0 || len(t.Files) != 1 || !safeServicePath(nginxPath) || !strings.HasPrefix(nginxPath, "/etc/nginx/") || nginxPath == "/etc/nginx/nginx.conf" || !strings.HasSuffix(nginxPath, ".conf") {
			return errors.New("Nginx requires one explicitly selected site .conf under /etc/nginx; global config is read-only")
		}
		if t.HealthURL == "" {
			return errors.New("Nginx requires an explicit post-reload health URL")
		}
	}
	return nil
}

func safeServicePath(s string) bool {
	return strings.HasPrefix(s, "/") && s != "/" && path.Clean(s) == s && !strings.ContainsAny(s, "\x00\r\n") && len(s) < 4096
}

func ServiceFileOperation(ctx context.Context, p Profile, policy ServicePolicy, t ServiceTarget, action, digest string, files []ServiceFile, backup string) (ServicePreview, error) {
	var result ServicePreview
	if err := ValidateServiceTarget(t); err != nil {
		return result, err
	}
	var rows []ServiceContainer
	var err error
	if t.Kind == "compose" || t.Kind == "container" {
		rows, err = ScanServices(ctx, p, policy)
	}
	if err != nil {
		return result, err
	}
	if err = serviceTargetGuard(t, rows); err != nil {
		return result, err
	}
	if t.Kind == "container" {
		return result, errors.New("standalone containers have no editable source; migrate through CLI")
	}
	if (t.Kind == "nginx" || t.Kind == "nginx-container") && len(policy.ProtectedDomains) == 0 {
		return result, errors.New("register the panel entry domains before adopting Nginx sites")
	}
	if len(files) > 8 {
		return result, errors.New("too many candidate files")
	}
	size := 0
	for _, f := range files {
		size += len(f.Content)
	}
	if size > 256<<10 {
		return result, errors.New("configuration exceeds 256 KiB")
	}
	input, _ := json.Marshal(map[string]any{"target": t, "action": action, "digest": digest, "files": files, "backup": backup, "policy": policy, "inventory": rows})
	if t.Kind == "compose" {
		output, e := NodeContainerCall(ctx, p, "compose", json.RawMessage(input))
		if e != nil {
			return result, e
		}
		if json.Unmarshal(output, &result) != nil {
			return result, errors.New("invalid Node Compose result")
		}
		return result, nil
	}
	// The request is stdin, never argv or shell interpolation. Helper stderr is
	// captured only to a discarded pipe; credential-bearing diagnostics stay remote.
	script := "python3 -c " + quote("import base64;exec(base64.b64decode("+"'"+base64.StdEncoding.EncodeToString([]byte(serviceHelper))+"'))")
	output, err := serviceRemote(ctx, p, script, string(input))
	if err != nil {
		return result, errors.New("service preflight/apply failed; source may have changed, config may be invalid, or protected resources were referenced; inspect task and remote backup before retrying")
	}
	if json.Unmarshal([]byte(output), &result) != nil {
		return result, errors.New("invalid service result")
	}
	return result, nil
}
