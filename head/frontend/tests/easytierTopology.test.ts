import assert from "node:assert/strict";
import test from "node:test";
import { readFileSync } from "node:fs";
import { CARD_HEIGHT, CARD_WIDTH, layoutMesh, meshConnections, meshLatency, meshLinkLabel, meshPath, visibleMeshLinks } from "../src/pages/admin/easyTierTopologyLayout.ts";
import type { MeshNode } from "../src/pages/admin/easyTierTopologyLayout.ts";

const nodes: MeshNode[] = Array.from({ length: 9 }, (_, i) => ({ id: String(i), hostname: `demo-${i}`, ipv4: `192.0.2.${i + 1}`, local: i === 3 }));

test("Mesh follows the HTML visual specification rather than a standalone color scheme", () => {
  const source = readFileSync(new URL("../src/pages/admin/EasyTierTopology.tsx", import.meta.url), "utf8");
  const spec = readFileSync(new URL("../../../easynetworkbuilder_material_design_you.html", import.meta.url), "utf8");
  assert.match(spec, /P2P 直连链路用 Series 1 实线/);
  assert.match(source, /var\(--chart-series-1\)/);
  assert.match(source, /strokeWidth="2" strokeLinecap="round"/);
  assert.match(source, /rx="16"/);
  assert.match(source, /rx="12" fill="var\(--md-sys-color-surface-container-highest\)"/);
  assert.match(source, /var\(--font-mono\)/);
  assert.match(source, /prefers-reduced-motion/);
  assert.doesNotMatch(source, /<pattern|#[0-9a-fA-F]{6}|strokeDasharray="5 4"/);
});

test("Mesh layout centers the actual local node and remains stable on refresh", () => {
  const layout = layoutMesh(nodes);
  assert.equal(layout.anchor?.id, "3");
  assert.deepEqual(layout.positions.get("3"), { x: 480, y: layout.height / 2 });
  assert.deepEqual(layoutMesh([...nodes].reverse()), layout);
});

test("Mesh cards stay within bounds and do not overlap, including the 80-node limit", () => {
  for (const count of [0, 1, 2, 3, 9, 40, 80, 100]) {
    const peers = Array.from({ length: count }, (_, i) => ({ ...nodes[0], id: String(i), local: i === count - 1 }));
    const { shown, positions, width, height, anchor } = layoutMesh(peers);
    assert.equal(shown.length, Math.min(count, 80));
    if (count) assert.equal(anchor?.local, true);
    const points = [...positions.values()];
    for (const [i, a] of points.entries()) {
      assert.ok(a.x >= CARD_WIDTH / 2 && a.x <= width - CARD_WIDTH / 2);
      assert.ok(a.y >= CARD_HEIGHT / 2 && a.y <= height - CARD_HEIGHT / 2);
      for (const b of points.slice(i + 1)) assert.ok(Math.abs(a.x - b.x) > CARD_WIDTH || Math.abs(a.y - b.y) > CARD_HEIGHT);
    }
  }
});

test("Mesh handles snapshots without a local node, without inventing a hub or edges", () => {
  const peers = nodes.map(node => ({ ...node, local: false }));
  const { shown, positions } = layoutMesh(peers);
  assert.equal(shown.length, peers.length);
  assert.equal(positions.size, peers.length);
  assert.deepEqual(visibleMeshLinks([], positions), []);
  const direct = { source: "0", target: "1", latency_ms: 9 };
  assert.deepEqual(visibleMeshLinks([direct, { ...direct, target: "missing" }, { ...direct, target: "0" }], positions), [direct]);
});

test("Mesh connection details are bidirectional, sorted, and only use reported links", () => {
  const links = [
    { source: "0", target: "1", latency_ms: 150 },
    { source: "2", target: "0", latency_ms: 9 },
    { source: "1", target: "2", latency_ms: 1 },
    { source: "0", target: "missing", latency_ms: 0 },
  ];
  assert.deepEqual(meshConnections("0", nodes, links).map(item => item.node.id), ["2", "1"]);
  assert.deepEqual(meshConnections("8", nodes, links), []);
  assert.equal(meshLatency(9.123456), "9.1 ms");
  assert.equal(meshLatency(0), "0 ms");
  assert.equal(meshLatency(NaN), "未知延迟");
  assert.equal(meshLatency(-1), "未知延迟");
  assert.equal(meshLinkLabel({ latency_ms: 9.12, protocol: "UDP" }), "9.1 ms · UDP");
  assert.equal(meshLinkLabel({ latency_ms: 9.12, protocol: "  " }), "9.1 ms");
  assert.equal(meshLinkLabel({ latency_ms: 9.12 }), "9.1 ms");
});

test("Mesh paths end outside cards for horizontal, vertical and diagonal links", () => {
  for (const target of [{ x: 480, y: 100 }, { x: 100, y: 400 }, { x: 480, y: 400 }]) {
    const path = meshPath({ x: 100, y: 100 }, target);
    assert.doesNotMatch(path, /NaN|Infinity/);
    const [x, y, endX, endY] = path.match(/-?\d+(?:\.\d+)?/g)!.map(Number);
    assert.ok(Math.abs(x - 100) >= CARD_WIDTH / 2 || Math.abs(y - 100) >= CARD_HEIGHT / 2);
    assert.ok(Math.abs(endX - target.x) >= CARD_WIDTH / 2 || Math.abs(endY - target.y) >= CARD_HEIGHT / 2);
  }
});
