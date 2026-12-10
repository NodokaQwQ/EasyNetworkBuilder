import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";

const source = readFileSync(new URL("../src/pages/admin/EasyTierAdvanced.tsx", import.meta.url), "utf8");
const network = readFileSync(new URL("../src/pages/admin/EasyTierNetwork.tsx", import.meta.url), "utf8");
const topology = readFileSync(new URL("../src/pages/admin/EasyTierTopology.tsx", import.meta.url), "utf8");

test("Mesh topology renders observed direct links, never manufactures full mesh", () => {
  assert.match(source, /admin:virtualnet\.network\.topology/);
  assert.match(source, /<EasyTierTopology topology=/);
  assert.match(topology, /visibleMeshLinks\(topology\.links/);
  assert.match(source, /peer-center 最近一次观测到的直连/);
  assert.match(topology, /tabIndex=\{0\}/);
  assert.match(topology, /var\(--md-sys-color-primary/);
  assert.match(source, /materialSymbol\("Hub"\)/);
});

test("address planning distinguishes reservations from incomplete observations", () => {
  assert.match(source, /plan\?\.discovery_error/);
  assert.match(source, /建议地址仅依据面板预留记录生成/);
  assert.match(source, /plan\?\.conflicts/);
  assert.match(network, /ipv4: plan\.next/);
});

test("TOML editing requires reauthentication, digest, inspect token and risk consent", () => {
  assert.match(source, /admin:virtualnet\.network\.config/);
  assert.match(source, /digest: result\.digest/);
  assert.match(source, /admin:virtualnet\.network\.change\.inspect/);
  assert.match(source, /busy \|\| !token \|\| !confirmed \|\| !authorized/);
  assert.match(source, /confirmation_token: current, confirmed: true/);
  assert.match(source, /setToken\(""\); setConfirmed\(false\)/);
  assert.match(source, /AbortSignal\.timeout/);
  assert.match(source, /confirmAdminPasskey/);
  assert.doesNotMatch(source, /call\("admin:virtualnet\.network\.(change\.apply|template\.save)/);
});

test("advanced import is explicit and host preparation does not expose RPC", () => {
  assert.match(network, /advanced_template: false/);
  assert.match(network, /高级模板导入/);
  assert.match(source, /向已启用的 UFW／firewalld 添加监听规则/);
  assert.match(source, /登记符合 ENB 受管布局的 Docker 实例/);
  assert.match(source, /needs_recovery/);
  assert.match(source, /kind === "recover"/);
});
