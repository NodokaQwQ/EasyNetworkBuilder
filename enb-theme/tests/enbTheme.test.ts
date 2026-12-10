import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import test from "node:test";
import { fileURLToPath } from "node:url";

import {
  clampPercent,
  computeCycleTrafficUsed,
  computeResetDaysLeft,
  formatBytesParts,
  formatCurrencySymbol,
  formatSpeedParts,
  parseNodeTags,
  resolveCountryCode,
  shortOsName,
} from "../src/lib/format.ts";
import {
  ALL_SERVERS_SERIES_KEY,
  buildMultiNodePingDataset,
  buildMultiNodeTrafficDataset,
  projectPingChartData,
  projectTrafficChartData,
  type MetricSeries,
} from "../src/lib/rpc.ts";
import {
  CHART_PALETTE_DARK,
  CHART_PALETTE_LIGHT,
  chartSeriesColor,
} from "../src/theme/tokens.ts";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const themeRoot = path.resolve(__dirname, "..");

test("public labels describe current ratios, probe results and the empty fleet", () => {
  const locale = fs.readFileSync(path.join(themeRoot, "src/i18n/locales.ts"), "utf8");
  assert.ok(locale.includes('onlineRate: "Online Ratio"'));
  assert.ok(locale.includes('availability: "平均探测成功率"'));
  assert.ok(locale.includes('bestProbe: "最低平均延迟目标"'));
  assert.equal((locale.match(/noServers:/g) || []).length, 4);
  const hero = fs.readFileSync(path.join(themeRoot, "src/components/OverviewHero.tsx"), "utf8");
  assert.match(hero, /summary.totalNodes === 0\s*\? t\("noServers"\)/);
});

test("enb-theme manifest and MD3 design tokens match the Material You specification", () => {
  const manifestRaw = fs.readFileSync(path.join(themeRoot, "Lite-theme.json"), "utf8");
  const manifest = JSON.parse(manifestRaw) as {
    name: string;
    short: string;
    version: string;
    preview: string;
    navigation: {
      server_detail: string;
      server_network: string;
      ping_task_parameter: string;
    };
    configuration: { type: string; data: unknown[] };
  };

  assert.equal(manifest.name, "ENB Material You");
  assert.equal(manifest.short, "enb-theme");
  assert.equal(manifest.preview, "preview.png");
  assert.equal(manifest.navigation.server_detail, "/server/{uuid}");
  assert.equal(manifest.navigation.server_network, "/server/{uuid}?view=network");
  assert.equal(manifest.navigation.ping_task_parameter, "ping_task");
  assert.equal(manifest.configuration.type, "managed");
  assert.ok(Array.isArray(manifest.configuration.data) && manifest.configuration.data.length >= 6);

  const css = fs.readFileSync(path.join(themeRoot, "src/styles/md3.css"), "utf8");
  for (const expectedToken of [
    "--md-sys-color-primary: #5845FF;",
    "--md-sys-color-surface: #F9F8FC;",
    "--md-sys-color-primary: #ACA3FF;",
    "--md-sys-color-surface: #111118;",
    "--md-sys-shape-lg: 16px;",
    "--md-sys-shape-card: var(--md-sys-shape-lg);",
    "--md-sys-shape-xl: 28px;",
    "--ops-color-healthy: #10B981;",
    "--ops-color-warning: #F59E0B;",
    "--chart-grid-line: rgba(115, 112, 143, 0.18);",
    "--chart-grid-line: rgba(186, 184, 204, 0.14);",
    "background: var(--md-sys-color-surface-container);",
    "background: var(--enb-track-bg);",
    "background: var(--md-sys-color-surface-container-highest);",
  ]) {
    assert.ok(css.includes(expectedToken), `missing expected MD3 token: ${expectedToken}`);
  }

  const icons = fs.readFileSync(path.join(themeRoot, "src/components/Icons.tsx"), "utf8");
  assert.ok(icons.includes('viewBox="0 -960 960 960"'), "enb-theme icons must use Material Symbols Rounded");
  assert.ok(icons.includes("filled?: boolean"), "enb-theme icons must support FILL 0/1 active states");

  const hero = fs.readFileSync(path.join(themeRoot, "src/components/OverviewHero.tsx"), "utf8");
  assert.ok(hero.includes("downloadColor = chartSeriesColor(0, resolved)"), "inbound traffic must use Series 1");
  assert.ok(hero.includes("uploadColor = chartSeriesColor(1, resolved)"), "outbound traffic must use Series 2");
});

test("24-color MD3 chart palettes cover light and dark modes with deterministic wraparound", () => {
  assert.equal(CHART_PALETTE_LIGHT.length, 24);
  assert.equal(CHART_PALETTE_DARK.length, 24);
  assert.equal(new Set(CHART_PALETTE_LIGHT).size, 24);
  assert.equal(new Set(CHART_PALETTE_DARK).size, 24);
  assert.equal(chartSeriesColor(0, "light"), "#5845FF");
  assert.equal(chartSeriesColor(0, "dark"), "#9D92FF");
  assert.equal(chartSeriesColor(24, "light"), CHART_PALETTE_LIGHT[0]);
  assert.equal(chartSeriesColor(-1, "dark"), CHART_PALETTE_DARK[23]);
});

test("traffic, speed, cycle billing, and region flag helpers format values accurately", () => {
  assert.deepEqual(formatBytesParts(0), { value: "0.00", unit: "B", full: "0 B" });
  assert.deepEqual(formatBytesParts(1536), { value: "1.50", unit: "KB", full: "1.50 KB" });
  assert.deepEqual(formatSpeedParts(605_460), {
    value: "591.3",
    unit: "K/s",
    full: "591.3 K/s",
  });
  assert.equal(clampPercent(150, 300), 50);
  assert.equal(clampPercent(400, 300), 100);

  assert.equal(computeCycleTrafficUsed("sum", 70, 80), 150);
  assert.equal(computeCycleTrafficUsed("max", 70, 80), 80);
  assert.equal(computeCycleTrafficUsed("min", 70, 80), 70);
  assert.equal(computeCycleTrafficUsed("up", 70, 80), 70);
  assert.equal(computeCycleTrafficUsed("down", 70, 80), 80);

  const inFiveDays = new Date(Date.now() + 5 * 86_400_000 - 10_000).toISOString();
  assert.equal(computeResetDaysLeft(inFiveDays, null), 5);

  assert.equal(resolveCountryCode("🇲🇾"), "MY");
  assert.equal(resolveCountryCode("🇺🇸"), "US");
  assert.equal(resolveCountryCode("🇨🇳"), "CN");
  assert.equal(resolveCountryCode("hk"), "HK");
  assert.equal(resolveCountryCode("UK"), "GB");
  assert.equal(resolveCountryCode("新加坡"), "SG");
  assert.equal(resolveCountryCode(""), "UN");

  assert.equal(shortOsName("Alpine Linux v3.21"), "Alpine");
  assert.equal(formatCurrencySymbol("CNY", "USD", "¥"), "¥");
  assert.equal(formatCurrencySymbol("CNY", "USD", "CNY"), "CNY ");
  assert.deepEqual(parseNodeTags("CN2 GIA; BGP, Premium"), ["CN2 GIA", "BGP", "Premium"]);
});

test("multi-node traffic dataset aggregates per-server and all-servers series across modes and directions", () => {
  const t1 = "2026-11-28T10:00:00Z";
  const t2 = "2026-11-28T10:05:00Z";
  const series: MetricSeries[] = [
    {
      metric_key: "traffic.up",
      entity_id: "node-a",
      interval_seconds: 300,
      points: [
        { time: t1, value: 1000 },
        { time: t2, value: 2000 },
      ],
    },
    {
      metric_key: "traffic.down",
      entity_id: "node-a",
      interval_seconds: 300,
      points: [
        { time: t1, value: 3000 },
        { time: t2, value: 4000 },
      ],
    },
    {
      metric_key: "traffic.up",
      entity_id: "node-b",
      interval_seconds: 300,
      points: [
        { time: t1, value: 500 },
        { time: t2, value: 1500 },
      ],
    },
    {
      metric_key: "traffic.down",
      entity_id: "node-b",
      interval_seconds: 300,
      points: [
        { time: t1, value: 1500 },
        { time: t2, value: 2500 },
      ],
    },
  ];

  const dataset = buildMultiNodeTrafficDataset(series, ["node-a", "node-b"], 6);
  assert.equal(dataset.buckets.length, 2);
  assert.equal(dataset.summaryByEntity["node-a"].totalBytes, 10_000);
  assert.equal(dataset.summaryByEntity["node-b"].totalBytes, 6_000);
  assert.equal(dataset.summaryByEntity[ALL_SERVERS_SERIES_KEY].totalBytes, 16_000);

  const bothBytes = projectTrafficChartData(dataset, ["node-a", "node-b"], "bytes", "both");
  assert.equal(bothBytes.points[0]["node-a"], 4000);
  assert.equal(bothBytes.points[0]["node-b"], 2000);
  assert.equal(bothBytes.points[0][ALL_SERVERS_SERIES_KEY], 6000);
  assert.equal(bothBytes.points[1][ALL_SERVERS_SERIES_KEY], 10_000);

  const upOnly = projectTrafficChartData(dataset, ["node-a", "node-b"], "bytes", "up");
  assert.equal(upOnly.points[0][ALL_SERVERS_SERIES_KEY], 1500);
  assert.equal(upOnly.valueByEntity[ALL_SERVERS_SERIES_KEY], 5000);
});

test("multi-node ping dataset projects latency, packet loss, probe filters, and 100%-loss gaps", () => {
  const t1 = "2026-11-28T10:00:00Z";
  const t2 = "2026-11-28T10:05:00Z";
  const series: MetricSeries[] = [
    {
      metric_key: "ping.latency_ms",
      entity_id: "node-a",
      interval_seconds: 300,
      tags: { task_id: "1" },
      points: [
        { time: t1, value: 40, count: 4 },
        { time: t2, value: 0, count: 4 }, // 100% loss bucket comes back as 0 latency + 1.0 loss
      ],
    },
    {
      metric_key: "ping.loss",
      entity_id: "node-a",
      interval_seconds: 300,
      tags: { task_id: "1" },
      points: [
        { time: t1, value: 0, count: 4 },
        { time: t2, value: 1, count: 4 },
      ],
    },
    {
      metric_key: "ping.latency_ms",
      entity_id: "node-b",
      interval_seconds: 300,
      tags: { task_id: "2" },
      points: [
        { time: t1, value: 120, count: 4 },
        { time: t2, value: 130, count: 4 },
      ],
    },
    {
      metric_key: "ping.loss",
      entity_id: "node-b",
      interval_seconds: 300,
      tags: { task_id: "2" },
      points: [
        { time: t1, value: 0.25, count: 4 },
        { time: t2, value: 0, count: 4 },
      ],
    },
  ];

  const dataset = buildMultiNodePingDataset(series, ["node-a", "node-b"], 6);
  assert.deepEqual(dataset.taskIds, ["1", "2"]);

  const latencyAll = projectPingChartData(
    dataset,
    ["node-a", "node-b"],
    "latency",
    ALL_SERVERS_SERIES_KEY,
    false,
  );
  assert.equal(latencyAll.points[0]["node-a"], 40);
  assert.equal(latencyAll.points[1]["node-a"], null); // 100% packet loss bucket must not plot 0ms
  assert.equal(latencyAll.points[0]["node-b"], 120);
  assert.equal(latencyAll.points[1]["node-b"], 130);

  const lossAll = projectPingChartData(
    dataset,
    ["node-a", "node-b"],
    "loss",
    ALL_SERVERS_SERIES_KEY,
    false,
  );
  assert.equal(lossAll.points[0]["node-a"], 0);
  assert.equal(lossAll.points[1]["node-a"], 100);
  assert.equal(lossAll.points[0]["node-b"], 25);
  assert.equal(lossAll.avgByEntity["node-a"], 50);

  const taskOneOnly = projectPingChartData(
    dataset,
    ["node-a", "node-b"],
    "latency",
    "1",
    false,
  );
  assert.equal(taskOneOnly.points[0]["node-a"], 40);
  assert.equal(taskOneOnly.points[0]["node-b"], null);
});

test("enb-theme interaction states, reduced-motion, focus-visible rings, and keyboard a11y rules hold", () => {
  const css = fs.readFileSync(path.join(themeRoot, "src/styles/md3.css"), "utf8");

  for (const expectedCss of [
    "--md-state-focus: rgba(88, 69, 255, 0.10);",
    "--md-state-focus: rgba(172, 163, 255, 0.10);",
    "@media (prefers-reduced-motion: reduce)",
    ".enb-brand:focus-visible",
    ".enb-icon-btn:focus-visible",
    ".enb-btn:focus-visible",
    ".enb-avatar-btn:focus-visible",
    ".enb-menu-item:focus-visible",
    ".enb-filter-chip:focus-visible",
    ".enb-segmented button:focus-visible",
    ".enb-server-card:focus-visible",
    ".enb-probe-row:focus-visible",
    ".enb-table tbody tr:focus-visible",
    ".enb-tab:focus-visible",
    ".enb-switch:focus-visible",
    ".enb-mini-segmented button:focus-visible",
    ".enb-probe-select:focus-visible",
    ".enb-mini-chip-btn:focus-visible",
    ".enb-series-chip:focus-visible",
    ".enb-footer a:focus-visible",
    ".enb-btn-primary-tonal:hover",
    ".enb-switch:hover .enb-switch-thumb",
    ".enb-probe-select:hover",
    ".enb-menu-item.is-active:hover",
    ".enb-filter-chip.is-selected:hover",
    ".enb-segmented button.is-active:hover",
    ".enb-mini-segmented button.is-active:hover",
    ".enb-mini-chip-btn.is-active:hover",
    ".enb-btn:disabled",
    ".enb-switch:disabled",
    ".enb-probe-select:disabled",
    ".enb-table tbody tr.is-selected",
    ".enb-chart-loading-bar",
    "@keyframes enb-tab-indicator-in",
    "opacity: 0.38;",
  ]) {
    assert.ok(css.includes(expectedCss), `missing expected interaction/a11y CSS rule: ${expectedCss}`);
  }

  assert.ok(!css.includes("transition: all 160ms"), ".enb-filter-chip must not use transition: all");
  assert.ok(!css.includes("outline: none;"), ".enb-probe-select must not suppress focus outline without :focus-visible");

  const topBar = fs.readFileSync(path.join(themeRoot, "src/components/TopBar.tsx"), "utf8");
  for (const snippet of [
    'e.key !== "Escape"',
    'aria-haspopup="menu"',
    "aria-expanded={langOpen}",
    "aria-expanded={themeOpen}",
    'role="menuitemradio"',
    "aria-checked={locale === code}",
    "aria-checked={preference === mode}",
    "langBtnRef.current?.focus()",
    "themeBtnRef.current?.focus()",
  ]) {
    assert.ok(topBar.includes(snippet), `TopBar.tsx missing expected a11y pattern: ${snippet}`);
  }

  const homePage = fs.readFileSync(path.join(themeRoot, "src/pages/HomePage.tsx"), "utf8");
  for (const snippet of [
    'e.key === "Escape"',
    "sortBtnRef.current?.focus()",
    'aria-haspopup="menu"',
    "aria-expanded={sortOpen}",
    'role="menuitemradio"',
    "aria-checked={sortBy === key}",
    'aria-pressed={viewMode === "grid"}',
    'aria-pressed={viewMode === "table"}',
    'role="link"',
    "tabIndex={0}",
  ]) {
    assert.ok(homePage.includes(snippet), `HomePage.tsx missing expected a11y pattern: ${snippet}`);
  }

  const serverCard = fs.readFileSync(path.join(themeRoot, "src/components/ServerCard.tsx"), "utf8");
  for (const snippet of ['role="button"', "tabIndex={0}", "e.stopPropagation();"]) {
    assert.ok(serverCard.includes(snippet), `ServerCard.tsx missing expected keyboard a11y pattern: ${snippet}`);
  }

  const trendsRow = fs.readFileSync(path.join(themeRoot, "src/components/OverviewTrendsRow.tsx"), "utf8");
  for (const snippet of [
    "aria-busy={trafficLoading}",
    "aria-busy={pingLoading}",
    "enb-chart-loading-bar",
    "aria-pressed={!muted}",
    "onFocus={() => !muted && setHoveredTrafficKey(seriesKey)}",
    "onBlur={() => setHoveredTrafficKey(null)}",
    "onFocus={() => !muted && setHoveredPingKey(uid)}",
    "onBlur={() => setHoveredPingKey(null)}",
  ]) {
    assert.ok(trendsRow.includes(snippet), `OverviewTrendsRow.tsx missing expected a11y/loading pattern: ${snippet}`);
  }

  const detailPage = fs.readFileSync(path.join(themeRoot, "src/pages/ServerDetailPage.tsx"), "utf8");
  for (const snippet of [
    "aria-busy={resLoading}",
    "aria-busy={loadingChart}",
    "enb-chart-loading-bar",
    "aria-pressed={resHours === h}",
    "aria-pressed={netHours === h}",
    "aria-pressed={selectedTasks.length === 0}",
    "aria-pressed={active}",
    "aria-selected={isSelected}",
    'className={isSelected ? "is-selected" : undefined}',
    'loadingChart ? t("loading") : t("noPingTasks")',
  ]) {
    assert.ok(detailPage.includes(snippet), `ServerDetailPage.tsx missing expected a11y/loading pattern: ${snippet}`);
  }
});
