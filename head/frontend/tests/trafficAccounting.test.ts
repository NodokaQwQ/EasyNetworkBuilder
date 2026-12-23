import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";

import { nodeTrafficType, trafficUsed } from "../src/utils/trafficAccounting.ts";
import {
  dailyFromLedger,
  dailyFromNetworkRecords,
} from "../src/utils/nodeDailyTraffic.ts";

test("trafficUsed follows each server's accounting mode", () => {
  assert.equal(trafficUsed("up", 10, 20), 10);
  assert.equal(trafficUsed("down", 10, 20), 20);
  assert.equal(trafficUsed("sum", 10, 20), 30);
  assert.equal(trafficUsed("min", 10, 20), 10);
  assert.equal(trafficUsed("max", 10, 20), 20);
  assert.equal(trafficUsed("", 10, 20), 30);
  assert.equal(trafficUsed("unknown", 10, 20), 30);
  assert.equal(nodeTrafficType({ traffic_limit_type: "up" }), "up");
  assert.equal(nodeTrafficType({ traffic_limit_type: "down" }), "down");
  assert.equal(nodeTrafficType({ traffic_limit_type: "sum" }), "sum");
  assert.equal(nodeTrafficType({ traffic_limit_type: "max" }), "max");
  assert.equal(
    nodeTrafficType({ effective_traffic_type: "down", traffic_limit_type: "sum" }),
    "down",
  );
});

test("usage stats read the per-server type instead of a fixed sum", () => {
  const usageSource = readFileSync("src/pages/admin/NodeUsageStats.tsx", "utf8");
  const helperSource = readFileSync("src/utils/trafficAccounting.ts", "utf8");
  assert.match(usageSource, /nodeTrafficType\(node\)/);
  assert.doesNotMatch(usageSource, /Math\.max\(inbound/);
  assert.doesNotMatch(usageSource, /effective_traffic_type \|\| "sum"/);
  assert.doesNotMatch(helperSource, /return null/);
  assert.doesNotMatch(helperSource, /default:\s*return Math\.max/);
  assert.match(helperSource, /effective_traffic_type \|\| node\.traffic_limit_type/);
});

test("daily fallback sorts samples, keeps the first day, and leaves missing days absent", () => {
  const now = Date.parse("2026-08-05T04:00:00+08:00");
  const rows = [
    { time: "2026-08-05T00:00:00+08:00", net_total_up: 180, net_total_down: 280 },
    { time: "2026-08-04T23:00:00+08:00", net_total_up: 150, net_total_down: 260 },
    { time: "2026-08-04T22:00:00+08:00", net_total_up: 100, net_total_down: 200 },
    { time: "2026-08-04T21:00:00+08:00", net_total_up: 80, net_total_down: 180 },
    { time: "2026-08-03T21:00:00+08:00", net_total_up: 70, net_total_down: 170 },
  ];

  assert.deepEqual(
    dailyFromNetworkRecords(rows, now).map(({ day, up, down }) => ({ day, up, down })),
    [
      { day: "2026-08-04", up: 70, down: 80 },
      { day: "2026-08-05", up: 30, down: 20 },
    ],
  );
});

test("daily fallback resets a cumulative counter without negative or duplicate traffic", () => {
  const now = Date.parse("2026-08-05T04:00:00+08:00");
  const rows = [
    { time: "2026-08-05T02:00:00+08:00", net_total_up: 50, net_total_down: 50 },
    { time: "2026-08-05T01:00:00+08:00", net_total_up: 20, net_total_down: 30 },
    { time: "2026-08-05T00:30:00+08:00", net_total_up: 150, net_total_down: 260 },
    { time: "2026-08-05T00:00:00+08:00", net_total_up: 150, net_total_down: 260 },
  ];

  assert.deepEqual(
    dailyFromNetworkRecords(rows, now).map(({ day, up, down }) => ({ day, up, down })),
    [{ day: "2026-08-05", up: 30, down: 20 }],
  );
});

test("daily fallback counts a short counter dip once after recovery", () => {
  const now = Date.parse("2026-08-05T04:00:00+08:00");
  const rows = [
    { time: "2026-08-05T00:20:00+08:00", net_total_up: 110, net_total_down: 210 },
    { time: "2026-08-05T00:10:00+08:00", net_total_up: 80, net_total_down: 180 },
    { time: "2026-08-05T00:00:00+08:00", net_total_up: 100, net_total_down: 200 },
  ];

  assert.deepEqual(dailyFromNetworkRecords(rows, now).map(({ up, down }) => ({ up, down })), [{ up: 10, down: 10 }]);
});

test("ledger daily data is sorted and preserves real zero traffic", () => {
  const rows = [
    { day: "2026-08-05", label: "", up: 0, down: 0, billable: 0 },
    { day: "2026-08-03", label: "", up: 10, down: 20, billable: 10 },
  ];
  assert.deepEqual(dailyFromLedger(rows).map(({ day, up, down }) => ({ day, up, down })), [
    { day: "2026-08-03", up: 10, down: 20 },
    { day: "2026-08-05", up: 0, down: 0 },
  ]);
});

test("selector table stays full width without a compact row override", () => {
  const selector = readFileSync("src/components/Selector.tsx", "utf8");
  const nodeSelector = readFileSync("src/components/NodeSelectorDialog.tsx", "utf8");
  const pingSelector = readFileSync("src/components/PingTaskSelectorDialog.tsx", "utf8");
  const globalCss = readFileSync("src/global.css", "utf8");
  assert.doesNotMatch(selector, /w-fit max-w-full/);
  assert.doesNotMatch(selector, /className="w-auto"/);
  assert.doesNotMatch(nodeSelector, /maxWidth="360px"/);
  assert.doesNotMatch(pingSelector, /maxWidth="360px"/);
  assert.doesNotMatch(globalCss, /\.selector \.km-table td[\s\S]*height: 36px/);
  assert.doesNotMatch(selector, /w-8 px-1/);
});
