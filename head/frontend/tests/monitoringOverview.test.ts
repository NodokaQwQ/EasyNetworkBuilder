import assert from "node:assert/strict";
import test from "node:test";
import { pingTrend, routeDistribution, type PingWindow } from "../src/utils/monitoringOverview.ts";

const start = "2026-01-01T00:00:00Z";
const end = "2026-01-01T00:10:00Z";
const window: PingWindow = {
  start, end,
  series: [
    { entity_id: "a", tags: { task_id: "1" }, metric_key: "ping.latency_ms", interval_seconds: 60,
      points: [{ time: start, value: 20, count: 3 }, { time: "2026-01-01T00:01:00Z", value: -1 },
        { time: "2026-01-01T00:02:00Z", value: 0 }] },
    { entity_id: "b", tags: { task_id: "1" }, metric_key: "ping.latency_ms", interval_seconds: 60,
      points: [{ time: start, value: 100 }] },
    { entity_id: "a", tags: { task_id: "2" }, metric_key: "ping.loss", interval_seconds: 60,
      points: [{ time: start, value: 0.25, count: 4 }, { time: "2026-01-01T00:01:00Z", value: 1 }] },
  ],
};

test("weights both the plotted buckets and the whole range by the sample count", () => {
  const latency = pingTrend(window, "ping.latency_ms", "", "");
  assert.equal(latency.average, 32);
  assert.deepEqual(latency.points.map((p) => p.value), [40, null, 0]);
  assert.equal(pingTrend(window, "ping.loss", "", "").average, 40);
});

test("filters by both assignment keys and keeps absent data distinct from zero", () => {
  assert.equal(pingTrend(window, "ping.latency_ms", "a", "1").average, 15);
  assert.equal(pingTrend(window, "ping.loss", "a", "1").average, null);
  assert.equal(pingTrend(window, "ping.loss", "b", "2").average, null);
});

test("route slices count active tasks without double counting blocked nodes", () => {
  assert.deepEqual(routeDistribution({ active: 10, healthy: 4, switched: 2, abnormal: 1, suspected_blocked: 2 }),
    { healthy: 4, switched: 2, abnormal: 1, other: 3 });
});

test("numeric task tags match the string selection", () => {
  const data: PingWindow = { start, end, series: [{ entity_id: "a", tags: { task_id: 7 }, metric_key: "ping.latency_ms", interval_seconds: 60, points: [{ time: start, value: 30 }] }] };
  assert.equal(pingTrend(data, "ping.latency_ms", "a", "7").average, 30);
  assert.equal(pingTrend(data, "ping.latency_ms", "a", "8").average, null);
});

test("all-lost buckets are gaps and do not lower the latency average", () => {
  const times = [start, "2026-01-01T00:01:00Z", "2026-01-01T00:02:00Z"];
  const data: PingWindow = { start, end, series: [
    { entity_id: "a", tags: { task_id: "1" }, metric_key: "ping.latency_ms", interval_seconds: 60,
      points: times.map((time, i) => ({ time, value: [20, 0, 100][i], count: 10 })) },
    { entity_id: "a", tags: { task_id: "1" }, metric_key: "ping.loss", interval_seconds: 60,
      points: times.map((time, i) => ({ time, value: [0, 1, 0.5][i], count: 10 })) },
  ] };
  const result = pingTrend(data, "ping.latency_ms", "", "1");
  assert.deepEqual(result.points.map(p => p.value), [20, null, 100]);
  assert.equal(result.average, (20 * 10 + 100 * 5) / 15);
  data.series.forEach(s => { s.points = [s.points[1]]; });
  assert.equal(pingTrend(data, "ping.latency_ms", "a", "1").average, null);
  assert.equal(pingTrend(data, "ping.loss", "a", "1").average, 100);
});
