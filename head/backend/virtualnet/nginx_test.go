package virtualnet

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestNginxHostScripts(t *testing.T) {
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("requires a POSIX shell")
	}
	for _, tc := range []struct {
		name, action, dpkg, unit, state    string
		binary, testFailure, updateFailure bool
		exit                               int
		status, calls                      string
	}{
		{name: "installed but stopped", action: "status", dpkg: "nginx installed 1.26.3-1", unit: "loaded", state: "inactive", binary: true, status: "apt\t1.26.3-1\tinactive\tyes"},
		{name: "removed with residual config and unit", action: "status", dpkg: "nginx config-files 1.26.3-1\nnginx-common installed 1.26.3-1", unit: "loaded", state: "inactive", status: "missing\t-\tinactive\tyes"},
		{name: "interrupted dpkg", action: "install", dpkg: "nginx unpacked 1.26.3-1", exit: 92},
		{name: "custom unit", action: "install", unit: "loaded", state: "inactive", exit: 92},
		{name: "existing package", action: "install", dpkg: "nginx installed 1.26.3-1", binary: true, exit: 92},
		{name: "apt index failure aborts install", action: "install", updateFailure: true, exit: 93, calls: "update\n"},
		{name: "successful apt install", action: "install", status: "apt\t1.26.3-1\tactive\tyes", calls: "update\ninstall nginx\n"},
		{name: "test before start", action: "start", dpkg: "nginx installed 1.26.3-1", unit: "loaded", state: "inactive", binary: true, status: "apt\t1.26.3-1\tactive\tyes", calls: "nginx -t\nstart nginx.service\n"},
		{name: "invalid config prevents reload", action: "reload", dpkg: "nginx installed 1.26.3-1", unit: "loaded", state: "active", binary: true, testFailure: true, exit: 95, calls: "nginx -t\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			write := func(name, src string) {
				t.Helper()
				if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+src), 0700); err != nil {
					t.Fatal(err)
				}
			}
			write("id", "echo 0\n")
			write("dpkg-query", `if [ -f installed ]; then echo 'nginx installed 1.26.3-1'; else printf '%s\n' "$DPKG_STATUS"; fi; exit 1`)
			write("timeout", `shift 3; exec "$@"`)
			write("nginx-stub", `echo "nginx $*" >>calls; [ "$TEST_FAILURE" != yes ]`)
			write("apt-get", `case " $* " in
  *' update '*) echo update >>calls; [ "$UPDATE_FAILURE" != yes ];;
  *' install nginx ') echo 'install nginx' >>calls; cp nginx-stub nginx; touch installed started;;
  *) exit 1;;
esac`)
			write("systemctl", `case "$1" in
  show) if [ -f installed ]; then echo loaded; else echo "$UNIT_STATE"; fi;;
  is-active) if [ -f started ]; then echo active; else echo "$SERVICE_STATE"; [ "$SERVICE_STATE" = active ]; fi;;
  start|reload) echo "$*" >>calls; touch started;;
  *) exit 1;;
esac`)
			if tc.binary {
				data, err := os.ReadFile(filepath.Join(dir, "nginx-stub"))
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(dir, "nginx"), data, 0700); err != nil {
					t.Fatal(err)
				}
			}
			// Redirect all host-tool paths to fixtures. The real package manager is never run.
			script := strings.NewReplacer(
				"PATH=/usr/sbin:/usr/bin:/sbin:/bin", "PATH="+quote(dir)+":/usr/bin:/bin",
				"/usr/bin/", dir+"/", "/usr/sbin/", dir+"/", "/usr/local/", dir+"/local/",
				"command -v nginx >/dev/null 2>&1", "[ -x ./nginx ]",
			).Replace(nginxScript(tc.action))
			cmd := exec.Command("sh", "-c", script)
			cmd.Dir = dir
			cmd.Env = append(os.Environ(), "DPKG_STATUS="+tc.dpkg, "UNIT_STATE="+tc.unit, "SERVICE_STATE="+tc.state)
			if tc.testFailure {
				cmd.Env = append(cmd.Env, "TEST_FAILURE=yes")
			}
			if tc.updateFailure {
				cmd.Env = append(cmd.Env, "UPDATE_FAILURE=yes")
			}
			out, err := cmd.CombinedOutput()
			exit := cmd.ProcessState.ExitCode()
			if exit != tc.exit || string(bytes.TrimSpace(out)) != tc.status {
				t.Fatalf("exit=%d output=%q error=%v; want exit=%d output=%q", exit, out, err, tc.exit, tc.status)
			}
			calls, err := os.ReadFile(filepath.Join(dir, "calls"))
			if err != nil && !os.IsNotExist(err) {
				t.Fatal(err)
			}
			if string(calls) != tc.calls {
				t.Fatalf("commands %q; want %q", calls, tc.calls)
			}
		})
	}
}
