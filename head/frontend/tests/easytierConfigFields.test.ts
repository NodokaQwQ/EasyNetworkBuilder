import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";

const network = readFileSync(new URL("../src/pages/admin/EasyTierNetwork.tsx", import.meta.url), "utf8");
const advanced = readFileSync(new URL("../src/pages/admin/EasyTierAdvanced.tsx", import.meta.url), "utf8");

test("extra protocol listeners have explicit per-host fields, default off and freeze after deployment", () => {
  for (const key of ["ws_port", "wss_port", "quic_port", "faketcp_port"]) {
    assert.match(network, new RegExp(`${key}: h\\?\\.${key} \\|\\| 0`));
    assert.match(advanced, new RegExp(`draft.host\\?\\.${key} \\|\\| 0`));
  }
  assert.match(network, /check\.listeners\?\.join/);
  assert.match(network, /value=\{hostForm\[key\]\}/);
  assert.match(network, /state !== "configured"\} value=\{hostForm\[key\]\}/);
});

test("editor links the field reference and explains secrets and service ports at the point of use", () => {
  assert.match(advanced, /deploy\/easytier\/CONFIG\.md/);
  assert.match(advanced, /密钥使用占位符保留/);
  assert.match(advanced, /重命名 ACL 组时请填写新密钥/);
  assert.match(advanced, /节点密钥由内核生成/);
  assert.match(advanced, /请核对绑定地址并放行服务端口/);
  const config = readFileSync(new URL("../../../deploy/easytier/CONFIG.md", import.meta.url), "utf8");
  assert.match(config, /acl_v1/);
  assert.match(config, /manual_routes/);
  assert.match(config, /netns/);
  assert.match(config, /credential_file/);
});
