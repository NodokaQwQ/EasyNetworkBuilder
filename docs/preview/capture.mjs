// Capture real source components with invented data; requires Playwright locally.
import { createRequire } from "node:module";
import { fileURLToPath } from "node:url";
import path from "node:path";
import { copyFileSync } from "node:fs";
import assert from "node:assert/strict";

const require = createRequire(import.meta.url);
const { chromium } = process.env.ENB_PLAYWRIGHT_MODULE
  ? await import(process.env.ENB_PLAYWRIGHT_MODULE)
  : require("playwright");
const root = path.dirname(fileURLToPath(import.meta.url));
const output = path.resolve(root, "../images");
const browser = await chromium.launch({ headless: true, ...(process.env.ENB_CHROMIUM_PATH ? { executablePath: process.env.ENB_CHROMIUM_PATH } : {}) });
const context = await browser.newContext({ viewport: { width: 1440, height: 1100 }, deviceScaleFactor: 1, reducedMotion: "reduce", locale: "zh-CN", timezoneId: "Asia/Shanghai" });
await context.addInitScript(() => {
  const NativeDate = Date;
  const fixed = NativeDate.parse("2026-12-25T08:00:00Z");
  window.Date = class extends NativeDate {
    constructor(...args) { super(...(args.length ? args : [fixed])); }
    static now() { return fixed; }
  };
});
const page = await context.newPage();
page.setDefaultTimeout(15000);
const errors = [];
page.on("pageerror", e => errors.push(e.message));
const base = "http://127.0.0.1:43879";
async function open(view, expected) {
  await page.goto(view === "public" ? `${base}/public.html` : `${base}/?view=${view}`);
  await page.getByText(expected, { exact: true }).filter({ visible: true }).first().waitFor();
  await page.evaluate(() => document.fonts.ready);
  await page.waitForTimeout(250);
}
async function shot(name, fullPage = true) {
  const text = await page.locator("body").innerText();
  assert.doesNotMatch(text, /Unmocked|Preview blocks|无法加载|无法读取最新同步状态/);
  assert.equal(errors.length, 0, errors.join("\n"));
  assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), "Page overflows horizontally");
  await page.screenshot({ path: path.join(output, name), fullPage, scale: "device", animations: "disabled" });
  console.log(name);
}
async function serviceList() { await open("services", "网站入口"); }
async function container(name) { await page.getByRole("button", { name: `管理 ${name}`, exact: true }).click(); await page.getByRole("button", { name: "返回容器与服务", exact: true }).waitFor(); }
try {
  await open("public", "Tokyo Edge");
  await page.locator(".recharts-surface").first().waitFor();
  await shot("public-dashboard.png");
  await open("virtual", "虚拟内网"); await page.getByText("部署任务", { exact: true }).waitFor(); await shot("virtual-network.png");
  await open("network", "TOML 模板导入 / 编辑"); await shot("mesh-ip-planning.png");
  await open("topology", "全网连线"); await page.getByLabel("全网连线", { exact: true }).check(); await shot("mesh-topology-preview.png");
  await open("permissions", "验证身份"); await page.getByRole("button", { name: "验证身份", exact: true }).click(); await page.getByText("Node 容器内功能", { exact: true }).waitFor(); await shot("node-host-permissions.png", false);

  await serviceList(); await shot("container-cards.png"); copyFileSync(path.join(output, "container-cards.png"), path.join(output, "service-inventory.png"));
  await container("应用缓存"); await shot("container-details.png");
  await page.getByLabel("此容器保留版本数", { exact: true }).fill("0");
  await page.getByRole("button", { name: "保存版本策略", exact: true }).click(); await page.getByRole("dialog").waitFor(); await shot("container-retention-disable.png", false);
  await page.getByRole("dialog").getByRole("button", { name: "取消", exact: true }).click();
  await serviceList(); await container("enb-node"); await shot("container-management.png");
  await serviceList(); await container("网站入口");
  await page.getByRole("button", { name: "编辑端口 / 网络 / 启动配置", exact: true }).click();
  await page.getByRole("button", { name: "校验配置", exact: true }).waitFor();
  const yaml = page.locator("textarea").filter({ visible: true }).first();
  await yaml.fill((await yaml.inputValue()).replace("nginx:alpine", "nginx:stable-alpine"));
  await page.getByRole("button", { name: "校验配置", exact: true }).click();
  await shot("service-config-diff.png");
  await serviceList(); await page.getByRole("tab", { name: "部署与资源", exact: true }).click();
  await page.getByRole("tab", { name: "镜像 / 网络 / 卷", exact: true }).click();
  await page.getByRole("button", { name: "读取镜像、网络和数据卷", exact: true }).click();
  await page.getByText("nginx:alpine", { exact: false }).filter({ visible: true }).first().waitFor();
  await shot("container-resources.png");
  await serviceList(); await page.getByRole("tab", { name: "部署与资源", exact: true }).click();
  await page.getByRole("tab", { name: "新建 Compose", exact: true }).click();
  await page.getByLabel("Compose 项目名", { exact: true }).fill("demo-new-app");
  await shot("container-compose-create.png");
  await serviceList(); await page.getByRole("tab", { name: "部署与资源", exact: true }).click();
  await page.getByRole("tab", { name: "容器命令", exact: true }).click();
  await page.getByRole("combobox", { name: "目标容器", exact: true }).click();
  await page.getByRole("option", { name: /demo-web-1/ }).click();
  await page.getByLabel("命令参数（JSON 数组，不自动套 shell）", { exact: true }).fill('["id"]'); await shot("container-command.png");

  await serviceList();
  await page.getByRole("tab", { name: "部署与资源", exact: true }).click();
  await page.getByRole("tab", { name: "镜像 / 网络 / 卷", exact: true }).click();
  await page.getByRole("button", { name: "验证高级操作身份", exact: true }).click();
  await page.getByRole("dialog").getByRole("button", { name: "验证身份", exact: true }).click();
  await page.getByRole("dialog").waitFor({ state: "hidden" });
  await page.getByRole("tab", { name: "本机 Nginx", exact: true }).click();
  await page.getByRole("button", { name: "立即同步", exact: true }).waitFor();
  await page.getByText("app.example.com", { exact: true }).filter({ visible: true }).first().waitFor();
  await shot("nginx-management.png");
  await page.getByRole("region", { name: "反向代理", exact: true }).getByRole("button", { name: "编辑", exact: true }).click();
  await page.getByLabel("节点管理证书", { exact: true }).waitFor();
  await shot("nginx-proxy.png");

  await open("cores&dark=1", "保存并应用"); await shot("proxy-core-manager.png");
  await open("rules", "日常分流 · Mihomo");
  const list = page.locator(".km-admin-node-list");
  const box = await list.boundingBox(); assert.ok(box.width > 1050);
  const table = list.locator("table"); assert.ok((await table.boundingBox()).width > 1050);
  await shot("rule-management.png");
  await page.getByRole("row").filter({ hasText: "日常分流 · Mihomo" }).getByRole("button", { name: "编辑", exact: true }).click();
  await page.getByRole("tab", { name: "基础配置", exact: true }).waitFor(); await shot("rule-basic-settings.png", false);
  await page.getByRole("tab", { name: /分流规则/ }).click();
  await page.getByRole("combobox", { name: "匹配类型", exact: true }).click();
  await page.getByRole("option", { name: "国家 / 地区 IP · GEOIP", exact: true }).click();
  await page.getByRole("combobox", { name: "地区 / 国家代码", exact: true }).fill("CN");
  await page.getByRole("combobox", { name: "动作 / 策略", exact: true }).fill("DIRECT");
  await page.getByRole("checkbox", { name: "不解析域名", exact: true }).check();
  await page.getByRole("combobox", { name: "地区 / 国家代码", exact: true }).press("Escape");
  await shot("rule-form.png", false);
  await page.getByRole("button", { name: "重置表单", exact: true }).click();
  await page.getByRole("tab", { name: "规则集来源", exact: true }).click(); await shot("rule-providers.png", false);
  await page.getByRole("dialog").getByRole("button", { name: "取消", exact: true }).click();
  await page.getByRole("tab", { name: "自定义规则集", exact: true }).click(); await page.getByText("常用直连域名", { exact: true }).waitFor();
  await shot("custom-rule-sets.png");
  await page.getByRole("button", { name: "编辑自定义规则集", exact: true }).first().click(); await shot("rule-set-import.png", false);
  await open("subscription", "Shadowrocket 配置文件订阅");
  await page.getByText("Shadowrocket 配置文件订阅", { exact: true }).click();
  await page.locator('img[alt*="Shadowrocket .conf"]').waitFor(); await shot("shadowrocket-subscription.png");
} catch (error) {
  console.error((await page.locator("body").innerText()).slice(-10000));
  await page.screenshot({ path: "/tmp/opencode/enb-docs-capture-failure.png", fullPage: true });
  throw error;
} finally { await browser.close(); }
