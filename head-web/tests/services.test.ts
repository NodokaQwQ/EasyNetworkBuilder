import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import { sourceDiff } from "../src/pages/admin/services/types.ts";
import { serviceMessages } from "../src/pages/admin/services/messages.ts";
import { isRemoteManagementPath } from "../src/utils/allowRemoteManagement.ts";

test("service menu is between nodes and remote management and guarded", () => {
  const config = JSON.parse(readFileSync("src/config/menuConfig.json", "utf8"));
  const source = JSON.stringify(config);
  assert.ok(source.indexOf('"/admin/services"') > source.indexOf('"/admin/nodemgt"'));
  assert.ok(source.indexOf('"/admin/services"') < source.indexOf('"/admin/remote-management"'));
  assert.equal(isRemoteManagementPath("/admin/services"), true);
  assert.match(readFileSync("src/routes.ts", "utf8"), /path: "services"/);
});
test("source diff preserves unchanged context and highlights image and port edits", () => {
  const before = [{ path: "/srv/app/compose.yaml", content: "services:\n  app:\n    image: app:1\n    ports: [80:80]\n    restart: always" }];
  const after = [{ ...before[0], content: before[0].content.replace("app:1", "app:2") }];
  const diff = sourceDiff(before, after);
  assert.match(diff, /- {5}image: app:1/); assert.match(diff, /\+ {5}image: app:2/); assert.doesNotMatch(diff, /restart/);
  assert.match(sourceDiff(before, before), /no changes/);
});
test("service mutations never replay and capture rotated grants on business errors", () => {
  const source = readFileSync("src/pages/admin/services/index.tsx", "utf8");
  const operation = source.slice(source.indexOf("async function operate"), source.indexOf("async function openEditor"));
  assert.match(operation, /fetch\("\/api\/rpc2"/); assert.match(operation, /next_grant/); assert.doesNotMatch(operation, /call\(|retry\(/);
  assert.ok(operation.indexOf("next_grant") < operation.indexOf("result.error"));
  assert.match(source, /!!c.protected/); assert.match(source, /!token \|\| !confirmed/); assert.match(source, /setToken\(""\)/);
});
test("service messages share keys and explain web-only protection", () => {
  assert.deepEqual(Object.keys(serviceMessages.zh).sort(), Object.keys(serviceMessages.en).sort());
  assert.match(serviceMessages.zh.boundary, /不限制.*SSH/);
  assert.match(serviceMessages.en.boundary, /CLI access is unchanged/);
});
test("saving host authorization does not read a service before permission exists", () => {
  const source = readFileSync("src/pages/admin/services/index.tsx", "utf8");
  const confirmation = source.slice(source.indexOf('let digest = "";'), source.indexOf("const result = await operate(pending.action"));
  assert.match(confirmation, /pending\.action !== "policy"/);
  assert.match(confirmation, /pending\.action !== "release"/);
  assert.match(confirmation, /operate\("read"/);
  const backend = readFileSync("../head/web/rpc/jsonrpc/services.go", "utf8");
  assert.ok(backend.indexOf('if in.Action == "policy"') < backend.indexOf("virtualnet.ServiceDialProfile"));
});

test("host Docker has an explicit permission and one-shot Node resource requests", () => {
  const permissions = readFileSync("src/pages/admin/NodePermissions.tsx", "utf8");
  assert.match(permissions, /"node_containers"/);
  assert.match(permissions, /node_containers_warning/);
  const manager = readFileSync("src/pages/admin/services/ContainerManager.tsx", "utf8");
  assert.match(manager, /通过 Node 刷新容器清单/);
  assert.match(manager, /不是交互式 PTY/);
  assert.match(manager, /!confirmed/);
  const page = readFileSync("src/pages/admin/services/index.tsx", "utf8");
  assert.match(page, /admin:containers.operation/);
  assert.match(page, /kind === "compose-create".*failed/);
});
