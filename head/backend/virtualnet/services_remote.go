package virtualnet

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
)

var serviceNamePattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,99}$`)

// Output is a deliberately small whitelist. Docker inspect's Config.Env,
// command arguments and labels may contain credentials and are never cached.
const serviceInventoryScript = `set -eu
if ! command -v docker >/dev/null 2>&1; then printf '[]'; exit 0; fi
ids=$(docker ps -aq --no-trunc)
printf '['
sep=''
for id in $ids; do
 printf '%s' "$sep"
  docker inspect --format '{{$labels := index .Config "Labels"}}{"id":{{json .Id}},"name":{{json .Name}},"image":{{json .Config.Image}},"state":{{json .State.Status}},"health":{{with (index .State "Health")}}{{json .Status}}{{else}}"none"{{end}},"project":{{with $labels}}{{json (index . "com.docker.compose.project")}}{{else}}""{{end}},"service":{{with $labels}}{{json (index . "com.docker.compose.service")}}{{else}}""{{end}},"directory":{{with $labels}}{{json (index . "com.docker.compose.project.working_dir")}}{{else}}""{{end}},"config_files":{{with $labels}}{{json (index . "com.docker.compose.project.config_files")}}{{else}}""{{end}},"environment_file":{{with $labels}}{{json (index . "com.docker.compose.project.environment_file")}}{{else}}""{{end}},"mounts":{{json .Mounts}},"networks":{{json .NetworkSettings.Networks}},"ports":{{json .NetworkSettings.Ports}}}' "$id"
 sep=','
done
printf ']'
`

func ScanNginxStatus(ctx context.Context, p Profile) (string, error) {
	output, err := serviceRemote(ctx, p, `if ! command -v nginx >/dev/null 2>&1; then printf 'not-installed'; elif command -v systemctl >/dev/null 2>&1 && systemctl is-active --quiet nginx; then printf 'active'; elif pgrep -x nginx >/dev/null 2>&1; then printf 'running'; else printf 'inactive'; fi`, "")
	if err != nil {
		return "unknown", err
	}
	switch output {
	case "not-installed", "active", "running", "inactive":
		return output, nil
	}
	return "unknown", errors.New("invalid Nginx status")
}

func serviceRemote(ctx context.Context, p Profile, script, input string) (string, error) {
	c, _, err := connect(ctx, p, false)
	if err != nil {
		return "", err
	}
	defer c.Close()
	output := &limitedOutput{}
	if err = runOutput(ctx, c, p, script, input, output); err != nil {
		return "", err
	}
	if output.truncated {
		return "", errors.New("remote result exceeds 1 MiB; operation result must be inspected manually")
	}
	return string(output.data), nil
}

func ScanServices(ctx context.Context, p Profile, policy ServicePolicy) ([]ServiceContainer, error) {
	output, err := NodeContainerCall(ctx, p, "inventory", map[string]any{"policy": policy})
	if err != nil {
		return nil, err
	}
	var rows []ServiceContainer
	if json.Unmarshal(output, &rows) != nil || len(rows) > 1000 {
		return nil, errors.New("invalid or oversized Docker inventory")
	}
	for i := range rows {
		rows[i].Name = strings.TrimPrefix(rows[i].Name, "/")
		if !containerIDPattern.MatchString(rows[i].ID) {
			return nil, errors.New("invalid container identity")
		}
		if reason := directProtection(rows[i], policy); reason != "" {
			rows[i].Protected = reason
		}
	}
	// Protect all members of a control-stack project and all services mounting
	// the same data. This is conservative by design, only in this web module.
	for changed := true; changed; {
		changed = false
		for i := range rows {
			if rows[i].Protected != "" {
				continue
			}
			for _, other := range rows {
				if other.Protected == "" {
					continue
				}
				if rows[i].Project != "" && rows[i].Project == other.Project {
					rows[i].Protected = "control-stack Compose project"
					changed = true
					break
				}
				if sharedServiceMount(rows[i].Mounts, other.Mounts) {
					rows[i].Protected = "shared control-stack storage"
					changed = true
					break
				}
			}
		}
	}
	return rows, nil
}

func directProtection(c ServiceContainer, p ServicePolicy) string {
	for _, id := range p.ProtectedIDs {
		if id == c.ID {
			return "explicitly protected container"
		}
	}
	text := strings.ToLower(c.Name + " " + c.Image + " " + c.Project + " " + c.Directory)
	for _, s := range []string{"enb", "easynetworkbuilder", "enb-managed-node", "easytier", "lite-plus", "komari", "/enb/node", "/enb/head"} {
		if strings.Contains(text, s) {
			return "ENB / Node / management-network component"
		}
	}
	for _, m := range c.Mounts {
		s := strings.ToLower(m.Source)
		if strings.Contains(s, "docker.sock") || s == "/" || strings.HasPrefix(s, "/proc") || strings.HasPrefix(s, "/sys") || strings.HasPrefix(s, "/etc") || strings.Contains(s, "/enb/") {
			return "control-plane or sensitive host mount"
		}
	}
	// Mark common control-plane listening ports conservatively. Custom panel
	// deployments can additionally pin container IDs in the web policy.
	for port := range c.Ports {
		if port == "25774/tcp" {
			return "possible panel control endpoint"
		}
	}
	return ""
}

func sharedServiceMount(a, b []ServiceMount) bool {
	for _, x := range a {
		for _, y := range b {
			if x.Type == "volume" && x.Name != "" && x.Name == y.Name {
				return true
			}
			if x.Type == "bind" && y.Type == "bind" && x.Source != "" && y.Source != "" && (x.Source == y.Source || strings.HasPrefix(x.Source, y.Source+"/") || strings.HasPrefix(y.Source, x.Source+"/")) {
				return true
			}
		}
	}
	return false
}

func serviceTargetGuard(t ServiceTarget, rows []ServiceContainer) error {
	found := false
	for _, c := range rows {
		match := t.Kind == "compose" && c.Project == t.Name || t.Kind == "container" && c.ID == t.ContainerID || t.Kind == "nginx-container" && c.ID == t.ContainerID
		if !match {
			continue
		}
		found = true
		if c.Protected != "" {
			return errors.New("this resource is protected from service-management web operations: " + c.Protected)
		}
		if t.Kind == "compose" && c.Directory != t.Directory {
			return errors.New("Compose project working directory changed")
		}
		if t.Kind == "compose" {
			if c.ConfigFiles == "" || strings.Join(t.Files, ",") != c.ConfigFiles {
				return errors.New("config file order differs from Docker Compose discovery; verify original project context")
			}
			if c.EnvironmentFile != "" && strings.Join(t.EnvFiles, ",") != c.EnvironmentFile {
				return errors.New("environment file context differs from Compose discovery")
			}
		}
	}
	if t.Kind != "nginx" && !found {
		return errors.New("target container/project disappeared; rediscover before operating")
	}
	return nil
}

func ServiceContainerAction(ctx context.Context, p Profile, policy ServicePolicy, t ServiceTarget, action string) (string, error) {
	rows, err := ScanServices(ctx, p, policy)
	if err != nil {
		return "", err
	}
	if err = serviceTargetGuard(t, rows); err != nil {
		return "", err
	}
	if t.Kind != "container" {
		return "", errors.New("not a standalone container")
	}
	for _, c := range rows {
		if c.ID == t.ContainerID && c.Project != "" {
			return "", errors.New("use the Compose project instead of individual containers")
		}
	}
	switch action {
	case "start", "stop", "restart":
		b, e := NodeContainerCall(ctx, p, "container-"+action, map[string]any{"id": t.ContainerID, "policy": policy})
		return string(b), e
	case "logs":
		b, e := NodeContainerCall(ctx, p, "container-logs", map[string]any{"id": t.ContainerID, "policy": policy})
		var result struct {
			Output string `json:"output"`
		}
		_ = json.Unmarshal(b, &result)
		return result.Output, e
	}
	return "", errors.New("unsupported container operation")
}
