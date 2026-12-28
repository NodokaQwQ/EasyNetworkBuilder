import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import { sourceDiff } from "../src/pages/admin/services/types.ts";
import { serviceMessages } from "../src/pages/admin/services/messages.ts";
import { isRemoteManagementPath } from "../src/utils/allowRemoteManagement.ts";
import { imageParts, bytes, portBindings } from "../src/pages/admin/services/containerUtils.ts";
import { nginxGrantLive, requestNginxGrant, withNginxGrant } from "../src/pages/admin/services/nginxGrant.ts";

test("Nginx resumes only the remaining confirmation window, including after a refresh", async t => {
  const clock = t.mock.method(Date, "now", () => 1000);
  const requests: object[] = [];
  const responses = [
    { authorized: false },
    { scope: "nginx", grant: "first", remaining_ms: 1_800_000 },
    { scope: "nginx", grant: "resumed", remaining_ms: 60_000 },
    { authorized: false },
  ];
  t.mock.method(globalThis, "fetch", async (_url: string, init: RequestInit) => {
    requests.push(JSON.parse(String(init.body)));
    return Response.json({ data: responses.shift() });
  });
  const first = { current: "", expiresAt: 0 };
  assert.equal(await requestNginxGrant(first, "a"), false);
  assert.equal(await requestNginxGrant(first, "a", { password: "test", otp: "otp" }), true);
  clock.mock.mockImplementation(() => 1_741_000);
  await withNginxGrant(first, "a", async () => ({ next_grant: "second" }));
  assert.equal(await requestNginxGrant(first, "a"), true);
  assert.equal(requests.length, 2);
  const refreshed = { current: "", expiresAt: 0 };
  assert.equal(await requestNginxGrant(refreshed, "b"), true);
  assert.equal(refreshed.expiresAt, first.expiresAt);
  clock.mock.mockImplementation(() => 1_801_000);
  assert.equal(nginxGrantLive(first), false);
  assert.equal(await requestNginxGrant(refreshed, "b"), false);
  assert.deepEqual(requests, [
    { scope: "nginx", page_id: "a", resume: true },
    { scope: "nginx", page_id: "a", password: "test", otp: "otp" },
    { scope: "nginx", page_id: "b", resume: true },
    { scope: "nginx", page_id: "b", resume: true },
  ]);
});

test("a pending Nginx request owns its grant until the server rotates it, even on business errors", async () => {
  const grant = { current: "first" };
  const response = Promise.withResolvers<{ error: string; next_grant: string }>();
  const list = withNginxGrant(grant, "page", auth => {
    assert.deepEqual(auth, { grant: "first", page_id: "page", confirmed: true });
    return response.promise;
  });
  await assert.rejects(withNginxGrant(grant, "page", () => assert.fail("reused pending grant")), /重新验证/);
  response.resolve({ error: "host busy", next_grant: "second" });
  assert.equal((await list).error, "host busy");
  await withNginxGrant(grant, "page", async auth => {
    assert.equal(auth.grant, "second");
    return { next_grant: "third" };
  });
  assert.equal(grant.current, "third");
});

test("a lost Nginx response requires reauthentication and a late rotation cannot replace it", async () => {
  const grant = { current: "first" };
  await assert.rejects(withNginxGrant(grant, "page", async () => { throw Error("timeout"); }), /timeout/);
  await assert.rejects(withNginxGrant(grant, "page", () => assert.fail("replayed after timeout")), /重新验证/);
  grant.current = "second";
  const late = withNginxGrant(grant, "page", async () => ({ next_grant: "old rotation" }));
  grant.current = "new login";
  await late;
  assert.equal(grant.current, "new login");
});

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
test("container mutations never replay and capture rotated grants on business errors", () => {
  const source = readFileSync("src/pages/admin/services/index.tsx", "utf8");
  const operation = source.slice(source.indexOf("const operate"), source.indexOf("const reload"));
  assert.match(operation, /fetch\("\/api\/rpc2"/); assert.match(operation, /next_grant/); assert.doesNotMatch(operation, /call\(|retry\(/);
  assert.ok(operation.indexOf("next_grant") < operation.indexOf("result.error"));
  assert.match(source, /protectedContainer/); assert.match(source, /!validated/); assert.match(source, /setValidated\(false\)/);
});
test("service messages share keys and explain web-only protection", () => {
  assert.deepEqual(Object.keys(serviceMessages.zh).sort(), Object.keys(serviceMessages.en).sort());
  assert.match(serviceMessages.zh.boundary, /不限制.*SSH/);
  assert.match(serviceMessages.en.boundary, /CLI access is unchanged/);
});
test("container-first page has server sidebar and no adoption requirement", () => {
  const source = readFileSync("src/pages/admin/services/index.tsx", "utf8");
  assert.match(source, /服务器快速切换/); assert.match(source, /CardActionArea/); assert.doesNotMatch(source, /services\.adopt|services\.managed/);
  const backend = readFileSync(new URL("../../backend/web/rpc/jsonrpc/services.go", import.meta.url), "utf8");
  assert.ok(backend.indexOf('if in.Action == "policy"') < backend.indexOf("virtualnet.ServiceDialProfile"));
});

test("container details replace the service overview with a full-page view and return action", () => {
  const source = readFileSync("src/pages/admin/services/index.tsx", "utf8");
  assert.match(source, /!selected \? <>/);
  assert.match(source, /<Stack component="section" aria-label="容器详情"/);
  assert.match(source, /onClick=\{backToServices\}[^>]*>返回容器与服务/);
  const back = source.slice(source.indexOf("function backToServices"), source.indexOf("function composeFields"));
  assert.match(back, /setSelected\(undefined\)/);
  assert.match(back, /void reload\(\)/);
  assert.doesNotMatch(back, /setHostID|setQuery|setTab/);
  assert.doesNotMatch(source, /<Dialog open=\{!!selected\}/);
  assert.match(source, /<Dialog open=\{!!pending\}/);
  assert.match(source, /<Dialog open=\{auth\}/);
});

test("host Docker has an explicit permission and one-shot Node resource requests", () => {
  const permissions = readFileSync("src/pages/admin/NodePermissions.tsx", "utf8");
  assert.match(permissions, /"node_containers"/);
  assert.match(permissions, /node_containers_warning/);
  const manager = readFileSync("src/pages/admin/services/ContainerManager.tsx", "utf8");
  assert.match(manager, /通过 Node 刷新容器清单/);
  assert.match(manager, /confirm\("container-exec", \{ id: target, command: args \}\)/);
  assert.match(manager, /void run\(op.action, op.payload, true\)/);
  const page = readFileSync("src/pages/admin/services/index.tsx", "utf8");
  assert.match(page, /admin:containers.operation/);
  assert.match(page, /failed\?: boolean/);
});

test("container risk acknowledgement is centralized at permission enablement", () => {
  const permissions = readFileSync("src/pages/admin/NodePermissions.tsx", "utf8");
  assert.match(permissions, /key === "node_containers" && value && !policy.node_containers/);
  const toggle = permissions.slice(permissions.indexOf("const toggle"), permissions.indexOf("return <Dialog"));
  assert.match(toggle, /setContainerRiskOpen\(true\); return/);
  assert.match(permissions, /open=\{containerRiskOpen\}/);
  assert.match(permissions, /disabled=\{!containerRiskConfirmed \|\| !policy\}/);
  assert.doesNotMatch(permissions, /policy.node_containers && <Alert/);
  for (const file of ["index.tsx", "ContainerManager.tsx"]) {
    const source = readFileSync(`src/pages/admin/services/${file}`, "utf8");
    assert.doesNotMatch(source, /<Alert severity="warning"|我已核对目标、配置和风险/);
    assert.match(source, /确认操作|确认执行/);
    assert.match(source, /severity="error"/);
  }
  for (const locale of ["zh_CN", "zh_TW", "en", "ja_JP"]) {
    const { hostctl } = JSON.parse(readFileSync(`src/i18n/locales/${locale}.json`, "utf8"));
    for (const key of ["node_containers_risk_title", "node_containers_risk_confirm", "node_containers_warning"]) assert.ok(hostctl[key], `${locale}.${key}`);
    assert.match(hostctl.node_containers_warning, /root/);
    assert.match(hostctl.node_containers_warning, /Head \/ Node/);
  }
});

test("image versions handle registry ports and digests, missing metrics stay unknown", () => {
  assert.deepEqual(imageParts("registry.example.com:5000/team/app:2"), { name: "registry.example.com:5000/team/app", tag: "2" });
  assert.deepEqual(imageParts("app@sha256:abc"), { name: "app", tag: "sha256:abc" });
  assert.equal(bytes(undefined), "—"); assert.equal(bytes(0), "0 B");
  assert.deepEqual(portBindings([{ host: "8080", container: "80", ip: "127.0.0.1", protocol: "tcp" }]), { "80/tcp": [{ HostIp: "127.0.0.1", HostPort: "8080" }] });
  assert.throws(() => portBindings([{ host: "0", container: "80", ip: "", protocol: "tcp" }]));
});

test("version retention is independently editable per container with explicit disable confirmation", () => {
  const source = readFileSync("src/pages/admin/services/index.tsx", "utf8");
  assert.match(source, /此容器保留版本数/);
  assert.match(source, /保存版本策略/);
  assert.match(source, /retention\[c.id\] \?\? 1/);
  assert.match(source, /backup_retention: count/);
  assert.match(source, /disable_backup_confirmed: disableConfirmed/);
  assert.match(source, /Number\.isInteger\(count\)/);
  assert.match(source, /<Dialog open=\{disableBackupOpen\}/);
  assert.match(source, /操作失败可能无法回滚/);
  assert.match(source, /saveRetention\(true\)/);
});
