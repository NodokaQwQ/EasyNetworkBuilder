import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import { orderVirtualnetTableRows, virtualnetErrorKey } from "../src/utils/virtualnet.ts";

const source = readFileSync(new URL("../src/pages/admin/virtualnet.tsx", import.meta.url), "utf8");

test("virtual network requires actual credentials, not just a retained Node association", () => {
  assert.match(source, /!managedProfile\?\.has_credentials/);
  assert.match(source, /!managedProfile\?\.has_credentials \|\| !settings\?\.control_url/);
  assert.match(source, /setVerified\(false\)/);
  assert.match(source, /disabled=\{busy \|\| !verified \|\| \(isHeadForm/);
});

test("virtual network exposes one management entry with two-level Node and server tabs", () => {
  assert.match(source, /common\.manage/);
  assert.match(source, /openDeviceManager\(peer\)/);
  assert.match(source, /virtualnet\.tab_node/);
  assert.match(source, /virtualnet\.tab_server/);
  assert.match(source, /virtualnet\.tab_node_deploy/);
  assert.match(source, /virtualnet\.tab_node_upgrade/);
  assert.match(source, /virtualnet\.tab_node_permissions/);
  assert.match(source, /virtualnet\.tab_server_ssh/);
  assert.match(source, /virtualnet\.tab_server_permissions/);
  assert.match(source, /virtualnet\.tab_server_danger/);
  assert.doesNotMatch(source, /onClick=\{\(\) => .*inspectDeployment\(peer\)\}/);
});

test("Head host has a dedicated SSH identity independent of discovery and requires reauthentication", () => {
  assert.match(source, /headHostID = "head:self"/);
  assert.match(source, /\[headHostPeer, \.\.\.\(discovery\?\.peers \|\| \[\]\)\]/);
  assert.match(source, /head_host_confirmed: headConfirmed/);
  assert.match(source, /grant: headGrant.current/);
  assert.match(source, /admin\/client\/remote\/authorize/);
  assert.match(source, /if \(!isHeadForm\) return call\(method, params\)/);
  assert.match(source, /await sshProfileCall\("admin:virtualnet.save", form\)/);
  assert.match(source, /host.docker.internal/);
  assert.match(source, /!peer.local &&/);
  assert.match(source, /\/api\/admin\/client\/remote\/revoke/);
});

test("deployment settings have a persistent RPC editor and block installation until configured", () => {
  assert.match(source, /admin:virtualnet.settings.save/);
  assert.match(source, /admin:virtualnet.settings/);
  assert.match(source, /settingsForm.control_url/);
  assert.match(source, /settingsForm.control_ip/);
  assert.match(source, /virtualnet.control_missing/);
  assert.doesNotMatch(source, /virtualnet.control_required/);
  assert.doesNotMatch(source, /network\.nodoka\.top|100\.64\.0\.3|ENB_NODE_CONTROL_URL/);
});

test("virtual network refreshes server associations when returning and while jobs finish", () => {
  assert.match(source, /window.addEventListener\("focus", onReturn\)/);
  assert.match(source, /document.addEventListener\("visibilitychange", onReturn\)/);
  assert.match(source, /window.setInterval\(onReturn, 5000\)/);
  assert.doesNotMatch(source, /<Alert severity="info">\{t\("virtualnet.deletion_notice"\)\}/);
  assert.match(source, /setProfiles\(p \|\| \[\]\); setJobs\(j \|\| \[\]\)/);
});

test("SSH fields reserve compact input and label space instead of medium border-box sizing", () => {
  assert.match(source, /size="small" fullWidth/);
  assert.match(source, /inputLabel: \{ shrink: true \}/);
  assert.match(source, /height: 40, minHeight: 40/);
  assert.match(source, /virtualnet.connection_hint/);
});

test("SSH errors distinguish host identity, account authentication, timeout and invalid keys", () => {
  for (const [message, key] of [
    ["SSH host key mismatch", "host_key"],
    ["SSH authentication failed", "authentication"],
    ["SSH handshake timed out", "timeout"],
    ["SSH endpoint unreachable", "unreachable"],
    ["SSH handshake failed", "handshake"],
    ["invalid SSH private key or passphrase", "private_key"],
  ]) assert.equal(virtualnetErrorKey(new Error(`RPC Error -32602: ${message}`)), `virtualnet.errors.${key}`);
  assert.equal(virtualnetErrorKey(new Error("other error")), undefined);
});

test("virtual network never restores secrets from profile responses", () => {
  assert.match(source, /password: "", private_key: "", passphrase: "", sudo_password: ""/);
  assert.match(source, /setConfirm\(peer\)/);
  assert.match(source, /virtualnet.confirm_deploy/);
});

test("overwrite requires server inspection and explicit confirmation before deploy", () => {
  assert.match(source,/admin:virtualnet.inspect/);
  assert.match(source,/setOverwriteConfirmed\(false\)/);
  assert.match(source,/requires_overwrite && !overwriteConfirmed/);
  assert.match(source,/confirmation_token: installationCheck.confirmation_token/);
  assert.match(source,/overwrite_confirmed: overwriteConfirmed/);
  assert.match(source,/virtualnet.overwrite_warning/);
});

test("withdraw and resume use separate confirmed actions without overwrite", () => {
  assert.match(source, /inspectLifecycle\(managedPeer,\s*"pause"\)/);
  assert.match(source, /inspectLifecycle\(managedPeer,\s*"resume"\)/);
  assert.match(source, /confirmation_token:\s*lifecycleConfirm\.check\.confirmation_token/);
  assert.match(source, /virtualnet\.resume_notice/);
  assert.match(source, /virtualnet\.pause_notice/);
  assert.match(source, /\.paused && !force\) \{ await inspectLifecycle\(peer,\s*"resume"\)/);
});

test("managed server removal uses the highest-level virtual network action", () => {
  const source = readFileSync(new URL("../src/pages/admin/EasyTierNetwork.tsx", import.meta.url), "utf8");
  const removal = readFileSync(new URL("../src/pages/admin/RemoveVirtualNetworkHost.tsx", import.meta.url), "utf8");
  assert.match(source, /RemoveVirtualNetworkHost/);
  const request = readFileSync(new URL("../src/utils/virtualnetRemoval.ts", import.meta.url), "utf8");
  assert.match(request, /admin:virtualnet\.network\.host\.remove/);
  assert.match(request, /updated_at: host\.updated_at/);
  assert.match(request, /confirmed: true/);
  assert.match(removal, /从虚拟内网移除服务器/);
});

test("discovered SSH devices can be registered as existing EasyTier hosts without redeployment", () => {
  assert.match(source, /登记已有 EasyTier 成员/);
  assert.match(source, /登记为 EasyTier 服务器/);
  assert.match(source, /admin:virtualnet\.network\.host\.adopt_existing/);
  assert.match(source, /不会重装、停止或修改远端实例/);
});

test("deployment copy places Node under the SSH login user's home in every locale", () => {
  for (const locale of ["zh_CN", "zh_TW", "en", "ja_JP"]) {
    const data = JSON.parse(readFileSync(new URL(`../src/i18n/locales/${locale}.json`, import.meta.url), "utf8"));
    assert.match(data.virtualnet.deploy_notice, /enb\/node/);
    assert.doesNotMatch(data.virtualnet.deploy_notice, /\/opt\/enb/);
    assert.match(data.virtualnet.deploy_notice, /host/);
    assert.match(data.virtualnet.deploy_notice, /iproute2/);
  }
});

test("virtual network device table follows Servers page order and places peers without Node last", () => {
  assert.match(source, /orderVirtualnetTableRows\(visible, missing, profiles\)/);
  const visible = [
    { id: "head:self" },
    { id: "peer-no-node" },
    { id: "peer-second" },
    { id: "peer-first" },
  ];
  const profiles = [
    { peer_id: "peer-first", node_order: 0 },
    { peer_id: "missing-third", node_order: 2 },
    { peer_id: "peer-second", node_order: 1 },
    { peer_id: "missing-no-node" },
  ];
  const missing = [
    { peer_id: "missing-third", node_order: 2 },
    { peer_id: "missing-no-node" },
  ];
  const rows = orderVirtualnetTableRows(visible, missing, profiles);
  assert.deepEqual(
    rows.map((r) => (r.kind === "visible" ? r.peer.id : r.profile.peer_id)),
    ["peer-first", "peer-second", "missing-third", "head:self", "peer-no-node", "missing-no-node"],
  );
});
