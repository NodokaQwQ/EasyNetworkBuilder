export type MeshNode = { id: string; hostname: string; ipv4: string; local: boolean };
export type MeshLink = { source: string; target: string; latency_ms: number; protocol?: string };
export type MeshTopology = { nodes: MeshNode[]; links: MeshLink[]; warning?: string; observed_at?: string; partial: boolean };
export type Point = { x: number; y: number };

export const CARD_WIDTH = 184;
export const CARD_HEIGHT = 68;

// Stable ordering keeps refreshes from shuffling the diagram. Only actual nodes
// get positions: the central card is a member, never an inferred router/hub.
export function layoutMesh(nodes: MeshNode[]) {
  const sorted = [...nodes].sort((a, b) => Number(b.local) - Number(a.local) || a.id.localeCompare(b.id, "en"));
  const shown = sorted.slice(0, 80);
  const anchor = shown[0];
  const outer = shown.slice(1);
  const rows = Math.ceil(outer.length / 2);
  const height = Math.max(460, rows * 108 + 80);
  const positions = new Map<string, Point>();
  if (anchor) positions.set(anchor.id, { x: 480, y: height / 2 });
  outer.forEach((node, index) => {
    const sideCount = Math.ceil((outer.length - index % 2) / 2);
    const row = Math.floor(index / 2);
    positions.set(node.id, { x: index % 2 ? 812 : 148, y: height / (sideCount + 1) * (row + 1) });
  });
  return { shown, anchor, positions, width: 960, height };
}

export function visibleMeshLinks(links: MeshLink[], positions: Map<string, Point>) {
  return links.filter(link => link.source !== link.target && positions.has(link.source) && positions.has(link.target));
}

export function meshConnections(id: string, nodes: MeshNode[], links: MeshLink[]) {
  const byID = new Map(nodes.map(node => [node.id, node]));
  return links.flatMap(link => {
    const other = link.source === id ? link.target : link.target === id ? link.source : undefined;
    const node = other && byID.get(other);
    return node ? [{ node, link }] : [];
  }).sort((a, b) => a.link.latency_ms - b.link.latency_ms || a.node.id.localeCompare(b.node.id, "en"));
}

export function meshLatency(value: number) {
  return Number.isFinite(value) && value >= 0 ? `${Number(value.toFixed(1))} ms` : "未知延迟";
}

export function meshLinkLabel(link: Pick<MeshLink, "latency_ms" | "protocol">) {
  const latency = meshLatency(link.latency_ms);
  const protocol = link.protocol?.trim();
  return protocol ? `${latency} · ${protocol}` : latency;
}

// End lines at the card boundary, rather than drawing through node labels.
export function meshPath(a: Point, b: Point) {
  const dx = b.x - a.x;
  const dy = b.y - a.y;
  const scale = Math.min((CARD_WIDTH / 2 + 5) / Math.abs(dx), (CARD_HEIGHT / 2 + 5) / Math.abs(dy));
  const start = { x: a.x + dx * scale, y: a.y + dy * scale };
  const end = { x: b.x - dx * scale, y: b.y - dy * scale };
  return `M ${start.x} ${start.y} L ${end.x} ${end.y}`;
}
