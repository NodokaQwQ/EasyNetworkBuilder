import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import { containerActionLabel, containerStateLabel, taskStageLabel, taskStatusLabel } from "../src/utils/operationLabels.ts";

const read = (path: string) => readFileSync(new URL(path, import.meta.url), "utf8");

test("permission and deployment copy gives defaults and preserves destructive consequences in every locale", () => {
  for (const locale of ["zh_CN", "zh_TW", "en", "ja_JP"]) {
    const data = JSON.parse(read(`../src/i18n/locales/${locale}.json`));
    assert.match(data.hostctl.image_hint, /Node.*sha256/s);
    assert.doesNotMatch(data.hostctl.image_hint, /Agent|假装|fail closed|ビルド/);
    assert.ok(data.hostctl.applied);
    assert.match(data.virtualnet.overwrite_warning, /永久|permanent|完全に/);
    assert.match(data.virtualnet.overwrite_warning, /enb\/node/);
    assert.match(data.virtualnet.forget_notice, /SSH/);
    assert.match(data.virtualnet.deploy_notice, /iproute2/);
    assert.doesNotMatch(data.warn_https, /！|!|serious risk/);
    assert.doesNotMatch(JSON.stringify(data.firewall), /Lite Plus|\bPlus\b/);
  }
});

test("routine permission edits do not repeat container activation warnings", () => {
  const permissions = read("../src/pages/admin/NodePermissions.tsx");
  assert.match(permissions, /applyNode && <Alert severity="warning">\{t\("hostctl.apply_notice"\)/);
  assert.match(permissions, /applyNode \? "hostctl.applied" : "hostctl.saved"/);
  assert.match(permissions, /open=\{containerRiskOpen\}/);
  assert.doesNotMatch(permissions, /容器与资源/);
  assert.match(read("../src/pages/admin/virtualnet.tsx"), /t\("virtualnet.forget_notice"\)/);
});

test("tasks and container actions use readable labels while keeping protocol codes separate", () => {
  assert.equal(taskStatusLabel("rollback_failed"), "恢复失败，请检查宿主机");
  assert.equal(taskStageLabel("node_update_awaiting_agent"), "等待 Node 重新上线");
  assert.equal(taskStageLabel("image_acquisition"), "获取 Node 镜像");
  assert.equal(containerStateLabel("exited"), "已停止");
  assert.equal(containerActionLabel("volume-remove"), "删除数据卷");
  assert.equal(taskStatusLabel("future_status"), "状态待确认");
  assert.equal(taskStageLabel("future_stage"), "查看任务详情");
});

test("empty search results are distinct from read errors and unread resource lists", () => {
  const page = read("../src/pages/admin/services/index.tsx");
  assert.match(page, /!filtered.length && !loading && !error/);
  assert.match(page, /没有匹配的容器，请清空搜索重试/);
  assert.match(page, /此服务器暂无容器/);
  const resources = read("../src/pages/admin/services/ContainerManager.tsx");
  assert.match(resources, /setResourcesLoaded\(true\)/);
  assert.doesNotMatch(resources, /尚未读取或当前无条目|镜像引用 \/ 新网络名 \/ 新卷名/);
});

test("usage notice reflects component licensing rather than an inherited privacy policy", () => {
  const notice = read("../src/utils/field.ts");
  assert.match(notice, /Head 前后端保留上游 MIT；Node 使用 GPLv3/);
  assert.doesNotMatch(notice, /上游授权.*待确认/);
  assert.doesNotMatch(notice, /我们可能会收集|全部且唯一|极其重要|本软件\/Lite-Plus/);
});
