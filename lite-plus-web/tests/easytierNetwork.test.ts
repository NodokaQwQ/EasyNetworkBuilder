import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";

const source = readFileSync(new URL("../src/pages/admin/EasyTierNetwork.tsx", import.meta.url), "utf8");
const page = readFileSync(new URL("../src/pages/admin/virtualnet.tsx", import.meta.url), "utf8");

test("single EasyTier manager preserves legacy peer management and separates Node deployment", () => {
  assert.match(page, /<EasyTierNetwork onChanged=\{refresh\}/);
  assert.match(page, /admin:virtualnet\.deploy/);
  assert.match(source, /仅管理一个网络/);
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
  assert.match(source, /ACL、路由、安全模式等高级配置将拒绝导入/);
  assert.match(source, /网络身份与地址范围保存后不可替换/);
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
  assert.match(source, /种子就绪（尚无成员间连通验收）/);
  assert.match(source, /成员入网需实际虚拟地址连通验证/);
  assert.match(source, /安全重试（仅目标无安装时）/);
  assert.match(source, /SSH 管理 IP \/ 域名（入网后不自动切换）/);
  assert.match(source, /setSelection\(h\)/);
  assert.match(source, /confirmed: true.*await onChanged\(\)/);
});
