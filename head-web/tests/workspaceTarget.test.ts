import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import { defaultWorkspaceTarget, workspaceCanOpen } from "../src/pages/terminal/workspaceTarget.ts";

const workspace = readFileSync("src/pages/terminal/index.tsx", "utf8");
const session = readFileSync("src/pages/terminal/RemoteSession.tsx", "utf8");
test("default host SSH can open while Agent is offline; container needs online Agent", () => {
  assert.equal(defaultWorkspaceTarget, "host");
  const online = new Set(["online"]);
  assert.equal(workspaceCanOpen("host", "offline", online), true);
  assert.equal(workspaceCanOpen("container", "offline", online), false);
  assert.equal(workspaceCanOpen("container", "online", online), true);
  assert.equal(workspaceCanOpen("host", "", online), false);
});
test("independent target tabs preserve duplicate target and default launches to host", () => {
  assert.match(workspace, /target: WorkspaceTarget = defaultWorkspaceTarget/);
  assert.match(workspace, /id: createRandomId\(\), uuid, target/);
  assert.match(workspace, /onDuplicate=\{\(\) => openNode\(tab.uuid, tab.target\)\}/);
  assert.match(workspace, /onOpenTarget=\{\(target\) => openNode\(tab.uuid, target\)\}/);
  assert.match(workspace, /allowOffline=\{pickerTarget === "host"\}/);
});
test("SSH operations serialize rotating grants with Agent session creation and never replay", () => {
  const section = workspace.slice(workspace.indexOf("const callHost ="), workspace.indexOf("const callHost =") + 3000);
  assert.match(section, /sessionQueue.current.catch/);
  assert.match(section, /fetch\("\/api\/rpc2"/);
  assert.match(section, /captureRotatedRemoteGrant\(result\)/);
  assert.doesNotMatch(section, /callViaHTTP|await call\(/);
  assert.match(section, /virtualnet.workspace.terminal/);
});
test("SSH transport keeps tickets out of URLs and Agent files never cross into host tabs", () => {
  assert.match(session, /target === "host" \? \{ ticket: payload.ticket \}/);
  assert.doesNotMatch(session, /ticket=|browser_ticket=/);
  assert.match(session, /target === "container" && node.remote_protocol/);
  assert.match(session, /target === "container" && fileManager.current\?\.handleBinary/);
  assert.match(session, /target === "host"[\s\S]*\? <HostFiles/);
  assert.match(session, /featurePermissionsRef.current = \{ terminal: false, files: false \}/);
  assert.match(session, /message.ready === true/);
});
test("all locales label both targets and explain virtual-only behavior", () => {
  for (const locale of ["zh_CN", "zh_TW", "en", "ja_JP"]) {
    const data = JSON.parse(readFileSync(`src/i18n/locales/${locale}.json`, "utf8"));
    for (const key of ["host", "container", "host_hint", "container_hint", "open_container", "open_host", "files_unavailable", "upload_path", "ssh_timeout"]) assert.ok(data.workspace_target[key]);
  }
});
