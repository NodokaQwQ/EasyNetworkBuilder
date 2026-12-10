package virtualnet

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

type NginxStatus struct {
	Package      string `json:"package"`
	Version      string `json:"version"`
	Service      string `json:"service"`
	APTAvailable bool   `json:"apt_available"`
	CanManage    bool   `json:"can_manage"`
}

// Resolve only the existing service-management host. The saved bootstrap SSH
// endpoint is used for configured servers, even when their Agent is offline.
func NginxSSHProfile(ctx context.Context, p Profile) (Profile, error) {
	if !p.CredentialsPresent() || !validFingerprint(p.Fingerprint) {
		return p, errors.New("configure SSH credentials and verify the host fingerprint in Virtual Network first")
	}
	if p.PeerID == HeadHostPeerID {
		return ResolveHeadHost(ctx, p)
	}
	if strings.HasPrefix(p.PeerID, "host:") {
		return BootstrapProfile(ctx, p)
	}
	_, err := FindPeer(ctx, p.PeerID, p.Address)
	return p, err
}

// Use the host package database and systemd independently. An inactive service,
// a custom binary and an interrupted dpkg transaction are not a missing package.
const nginxProbe = `set -eu
export PATH=/usr/sbin:/usr/bin:/sbin:/bin LC_ALL=C
probe() {
  package=missing version=- service=unknown apt=no unit=no common=no
  if [ -x /usr/bin/dpkg-query ]; then
    query_exit=0
    packages=$(/usr/bin/dpkg-query -W -f='${Package} ${db:Status-Status} ${Version}\n' nginx nginx-core nginx-full nginx-light nginx-extras nginx-common 2>/dev/null) || query_exit=$?
    [ "$query_exit" -le 1 ] || exit 90
    while read -r name state candidate; do
      case "$state" in
        installed)
          if [ "$name" = nginx-common ]; then common=yes; else package=apt; version="$candidate"; fi;;
        ''|not-installed|config-files) ;;
        *) package=incomplete; break;;
      esac
    done <<EOF
$packages
EOF
    if [ -x /usr/bin/apt-get ] && [ -x /usr/bin/timeout ]; then apt=yes; fi
  fi
  if [ -x /usr/bin/systemctl ] && [ "$(/usr/bin/systemctl show -p LoadState --value nginx.service 2>/dev/null)" = loaded ]; then
    unit=yes
    service=$(/usr/bin/systemctl is-active nginx.service 2>/dev/null) || :
    case "$service" in
      active|inactive|failed|activating|deactivating|reloading) ;;
      *) service=unknown;;
    esac
  fi
  if [ "$package" = apt ] && [ ! -x /usr/sbin/nginx ]; then package=incomplete; fi
  if [ "$package" = missing ]; then
    # nginx-common can leave the distro unit installed after the server is removed.
    if { [ "$unit" = yes ] && [ "$common" = no ]; } || command -v nginx >/dev/null 2>&1 || [ -x /usr/local/sbin/nginx ] ||
       [ -x /usr/local/bin/nginx ] || [ -x /usr/local/nginx/sbin/nginx ]; then package=other; fi
    case "$service" in active|activating|deactivating|reloading) package=other;; esac
  fi
}
`

const nginxInstall = `
[ "$package" = missing ] && [ "$apt" = yes ] || exit 92
export DEBIAN_FRONTEND=noninteractive
unset APT_CONFIG
/usr/bin/timeout -k 10 100 /usr/bin/apt-get -o APT::Update::Error-Mode=any update >/dev/null 2>&1 || exit 93
/usr/bin/timeout -k 10 150 /usr/bin/apt-get -y --no-remove --no-upgrade -o DPkg::Lock::Timeout=0 \
  -o Dpkg::Options::=--force-confdef -o Dpkg::Options::=--force-confold install nginx >/dev/null 2>&1 || exit 94
probe
[ "$package" = apt ] || exit 94
`

const nginxTest = `
[ "$package" = apt ] || exit 92
/usr/sbin/nginx -t >/dev/null 2>&1 || exit 95
`

func ValidNginxAction(action string) bool {
	switch action {
	case "status", "install", "test", "start", "reload":
		return true
	}
	return false
}

func nginxScript(action string) string {
	script := nginxProbe + "\nprobe\n"
	if action != "status" {
		script += "[ \"$(/usr/bin/id -u)\" = 0 ] || exit 91\n"
		switch action {
		case "install":
			script += nginxInstall
		case "test":
			script += nginxTest
		case "start":
			script += "case \"$service\" in inactive|failed) ;; *) exit 92;; esac\n" + nginxTest +
				"/usr/bin/systemctl start nginx.service >/dev/null 2>&1 || exit 96\nprobe\n[ \"$service\" = active ] || exit 96\n"
		case "reload":
			script += "[ \"$service\" = active ] || exit 92\n" + nginxTest +
				"/usr/bin/systemctl reload nginx.service >/dev/null 2>&1 || exit 96\nprobe\n[ \"$service\" = active ] || exit 96\n"
		}
	}
	return script + `printf '%s\t%s\t%s\t%s\n' "$package" "$version" "$service" "$apt"`
}

func NginxOperation(ctx context.Context, p Profile, action string) (NginxStatus, error) {
	status := NginxStatus{CanManage: p.Sudo || p.Username == "root"}
	if !ValidNginxAction(action) {
		return status, errors.New("unsupported Nginx operation")
	}
	if err := ctx.Err(); err != nil {
		return status, err
	}
	if action == "status" {
		p.Sudo = false
		p.SudoPassword = ""
	} else if !status.CanManage {
		return status, errors.New("Nginx management requires root SSH or explicitly authorized sudo")
	}
	output, err := serviceRemote(ctx, p, nginxScript(action), "")
	if err != nil {
		var exit remoteExitError
		if errors.As(err, &exit) {
			switch exit.code {
			case 90:
				return status, errors.New("could not read Nginx package information from dpkg")
			case 91:
				return status, errors.New("Nginx management requires root privileges on the selected host")
			case 92:
				return status, errors.New("Nginx package or service state does not allow this action; refresh the status")
			case 93:
				return status, errors.New("APT update failed; check the host's package sources, network and APT lock")
			case 94:
				return status, errors.New("APT installation did not complete; check dpkg and nginx.service on the host before retrying")
			case 95:
				return status, errors.New("nginx -t failed; check the configuration on the selected host")
			case 96:
				return status, fmt.Errorf("Nginx %s failed; check nginx.service on the selected host", action)
			default:
				return status, errors.New("Nginx command failed; check the selected host's SSH and sudo permissions")
			}
		}
		return status, err
	}
	fields := strings.Split(strings.TrimSpace(output), "\t")
	if len(fields) != 4 || (fields[3] != "yes" && fields[3] != "no") {
		return status, errors.New("invalid Nginx status from selected host")
	}
	switch fields[0] {
	case "apt", "missing", "incomplete", "other":
	default:
		return status, errors.New("invalid Nginx package state from selected host")
	}
	status.Package, status.Version, status.Service = fields[0], fields[1], fields[2]
	if status.Version == "-" {
		status.Version = ""
	}
	status.APTAvailable = fields[3] == "yes"
	return status, nil
}
