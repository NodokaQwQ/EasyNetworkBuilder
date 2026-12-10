import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";

const source = readFileSync(new URL("../src/pages/admin/EasyTierNetwork.tsx", import.meta.url), "utf8");
const page = readFileSync(new URL("../src/pages/admin/virtualnet.tsx", import.meta.url), "utf8");

test("multi-protocol entry points and optional host listener ports are visible and confirmed", () => {
  assert.match(source, /支持 TCP、UDP、WS、WSS、QUIC、FakeTCP/);
  for (const field of ["ws_port", "wss_port", "quic_port", "faketcp_port"]) {
    assert.ok(source.includes(field));
    assert.ok(source.includes(`h?.${field} || 0`));
  }
  assert.match(source, /0 关闭/);
  assert.match(source, /check\.listeners\?\.join/);
  const advanced = readFileSync(new URL("../src/pages/admin/EasyTierAdvanced.tsx", import.meta.url), "utf8");
  assert.match(advanced, /模板用于后续新部署/);
  assert.match(advanced, /监听协议和端口须在服务器表单配置/);
  assert.match(advanced, /允许放行上述 EasyTier 监听计划端口/);
});

test("single EasyTier manager preserves legacy peer management and separates Node deployment", () => {
  assert.match(page, /<EasyTierNetwork onChanged=\{refresh\}/);
  assert.match(page, /admin:virtualnet\.deploy/);
  assert.match(source, /每个 Head 管理一个 EasyTier 网络/);
  assert.match(source, /admin:virtualnet\.network\.deploy/);
  assert.match(source, /admin:virtualnet\.network\.link/);
  assert.doesNotMatch(source, /call\("admin:virtualnet\.deploy/);
});

test("bootstrap credentials are never restored from redacted API responses", () => {
  assert.match(source, /password: "", private_key: "", passphrase: "", sudo_password: ""/);
  assert.match(source, /setVerified\(false\)/);
  assert.match(source, /setAuthorizedTarget\(false\)/);
  assert.match(source, /disabled=\{busy \|\| !verified \|\| !authorizedTarget\}/);
  assert.match(source, /独立可信渠道核实此指纹/);
  assert.match(source, /file\.size > 65536/);
});

test("network imports do not display saved secrets and retain singleton identity", () => {
  assert.match(source, /secret: "", read_only:/);
  assert.match(source, /revision: network\.revision/);
  assert.match(source, /disabled=\{!!network\?\.name\}/);
  assert.match(source, /包含 ACL、路由或安全模式时，请勾选高级模板导入/);
  assert.match(source, /网络身份与地址范围保存后固定/);
});

test("deployment needs preflight, one-time confirmation and administrator reauthentication", () => {
  assert.match(source, /admin:virtualnet\.network\.inspect/);
  assert.match(source, /confirmation_token: check\.check\.confirmation_token/);
  assert.match(source, /disabled=\{busy \|\| !confirmed \|\| !reauthorized\}/);
  assert.match(source, /confirmAdminPasskey/);
  assert.match(source, /grant: grant\.current, page_id: pageID\.current/);
  assert.match(source, /setConfirmed\(false\)/);
  assert.match(source, /fetch\("\/api\/rpc2"/);
  assert.doesNotMatch(source, /call\("admin:virtualnet\.network\.(deploy|host\.save|save)/);
});

test("seed readiness is not reported as verified inter-host connectivity", () => {
  assert.match(source, /"seed_ready" \? "种子就绪" : h.state === "joined" \? "入网与连通已验证"/);
  assert.match(source, /安全重试（仅目标无安装时）/);
  assert.match(source, /SSH 管理 IP \/ 域名（入网后不自动切换）/);
  assert.match(source, /setSelection\(h\)/);
  assert.match(source, /confirmed: true.*await onChanged\(\)/);
});

test("existing discovery offers enrollment with only missing fields, not a full reimport", () => {
  assert.match(page, /hasDiscoveredNetwork=\{!!discovery\?\.peers\.length\}/);
  assert.match(page, /配置 SSH 后即可部署 Node/);
  assert.match(source, /托管已发现网络/);
  assert.match(source, /admin:virtualnet\.network\.detect/);
  assert.match(source, /name: d\.name, cidr: d\.cidr, peers: d\.peers\.join/);
  assert.match(source, /setReuseSecret\(d\.has_secret && d\.can_deploy\)/);
  assert.match(source, /待补全/);
  assert.match(source, /use_discovered_secret:/);
  assert.match(source, /confirmed_discovery: enrollmentConfirmed/);
  assert.match(source, /discovery_revision: detected\?\.source_revision/);
  assert.match(source, /template_review_required/);
  assert.match(source, /!enrollmentConfirmed/);
  assert.doesNotMatch(source.slice(source.indexOf("async function enrollDiscovered"), source.indexOf("function editHost")), /10\.144\.144\.0\/24/);
});
