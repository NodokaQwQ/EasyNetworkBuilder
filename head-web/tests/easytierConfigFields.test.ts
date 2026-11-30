import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";

const network = readFileSync(new URL("../src/pages/admin/EasyTierNetwork.tsx", import.meta.url), "utf8");
const advanced = readFileSync(new URL("../src/pages/admin/EasyTierAdvanced.tsx", import.meta.url), "utf8");

test("extra protocol listeners have explicit per-host fields, default off and freeze after deployment", () => {
  for (const key of ["ws_port", "wss_port", "quic_port", "faketcp_port"]) {
    assert.match(network, new RegExp(`${key}: h\\?\\.${key} \\|\\| 0`));
    assert.match(network, new RegExp(`confirmation.host.${key}`));
    assert.match(advanced, new RegExp(`draft.host\\?\\.${key} \\|\\| 0`));
  }
  assert.match(network, /value=\{hostForm\[key\]\}/);
  assert.match(network, /state !== "configured"\} value=\{hostForm\[key\]\}/);
});

test("editor documents actual schema names, credential masking and separately authorized service exposure", () => {
  assert.match(advanced, /全部 41 项 flags/);
  assert.match(advanced, /acl\.acl_v1，而非 default_policy/);
  assert.match(advanced, /routes，不是 manual_routes/);
  assert.match(advanced, /私钥／ACL 组密钥用占位符保留/);
  assert.match(advanced, /节点私钥／公钥不会复制到新成员/);
  assert.match(advanced, /不包含 SOCKS5、VPN 和端口转发/);
  assert.match(advanced, /netns、credential_file/);
});
