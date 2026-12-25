import { useEffect, useId, useRef, useState } from "react";
import { Box, Button, Chip, FormControlLabel, Stack, Switch, Typography } from "@mui/material";
import { CARD_HEIGHT, CARD_WIDTH, layoutMesh, meshConnections, meshLatency, meshLinkLabel, meshPath, visibleMeshLinks } from "./easyTierTopologyLayout";
import type { MeshTopology } from "./easyTierTopologyLayout";

const primary = "var(--md-sys-color-primary)";
const directColor = "var(--chart-series-1)";
const surface = "var(--md-sys-color-surface-container-lowest)";
const outline = "var(--md-sys-color-outline-variant)";
const text = "var(--md-sys-color-on-surface)";
const muted = "var(--md-sys-color-on-surface-variant)";

export default function EasyTierTopology({ topology }: { topology: MeshTopology }) {
  const patternID = useId();
  const [selectedID, setSelectedID] = useState("");
  const [hoveredID, setHoveredID] = useState("");
  const [hoveredLink, setHoveredLink] = useState("");
  const [showAll, setShowAll] = useState(false);
  const canvas = useRef<HTMLDivElement>(null);
  const { shown, anchor, positions, width, height } = layoutMesh(topology.nodes);
  const links = visibleMeshLinks(topology.links, positions);
  const selected = shown.find(node => node.id === selectedID) || anchor;
  const focus = shown.find(node => node.id === hoveredID) || selected;
  const connections = focus ? meshConnections(focus.id, shown, links) : [];
  const neighbors = new Set(connections.map(item => item.node.id));
  const activeLink = links.find(link => `${link.source}:${link.target}` === hoveredLink);
  const activeA = activeLink && positions.get(activeLink.source);
  const activeB = activeLink && positions.get(activeLink.target);
  const observed = topology.observed_at ? new Date(topology.observed_at) : undefined;

  useEffect(() => {
    const element = canvas.current;
    if (element) {
      element.scrollLeft = (element.scrollWidth - element.clientWidth) / 2;
      element.scrollTop = (element.scrollHeight - element.clientHeight) / 2;
    }
  }, [anchor?.id, height]);

  if (!anchor) return <Typography color="text.secondary">暂无可用观测数据；可先创建种子或配置发现来源。</Typography>;

  return <Stack spacing={1.5}>
    <Stack direction="row" sx={{ alignItems: "center", flexWrap: "wrap", gap: 1 }}>
      <Chip size="small" variant="outlined" label={`${shown.length} 个节点`} />
      <Chip size="small" variant="outlined" label={`${links.length} 条已观测直连`} />
      <Typography variant="caption" color="text.secondary" sx={{ flexGrow: 1 }}>
        {topology.partial ? "部分观测快照" : "观测快照"}{observed && !Number.isNaN(observed.getTime()) ? ` · ${observed.toLocaleTimeString()}` : ""}
      </Typography>
      <FormControlLabel sx={{ m: 0 }} control={<Switch size="small" checked={showAll} onChange={(_, value) => setShowAll(value)} />} label={<Typography variant="body2">全网连线</Typography>} />
    </Stack>

    <Box sx={{ display: "grid", gridTemplateColumns: { xs: "minmax(0, 1fr)", lg: "minmax(0, 1fr) 280px" }, border: "1px solid", borderColor: "divider", borderRadius: "16px", overflow: "hidden", bgcolor: surface }}>
      <Box sx={{ minWidth: 0, fontFamily: "var(--font-sans)", "& .mesh-mark": { transition: "stroke 150ms cubic-bezier(0.2, 0, 0, 1), fill 150ms cubic-bezier(0.2, 0, 0, 1), opacity 150ms cubic-bezier(0.2, 0, 0, 1)" }, "& .mesh-focus-ring": { transition: "opacity 150ms cubic-bezier(0.2, 0, 0, 1)" }, "& .mesh-node:focus": { outline: "none" }, "& .mesh-node:focus-visible .mesh-focus-ring": { opacity: 1 }, "@media (prefers-reduced-motion: reduce)": { "& .mesh-mark, & .mesh-focus-ring": { transition: "none" } } }}>
        <Stack direction="row" sx={{ px: 2, pt: 1.5, gap: 1, alignItems: "center", flexWrap: "wrap" }}>
          <Box sx={{ width: 18, borderTop: `2px solid ${directColor}` }} />
          <Typography variant="caption" color="text.secondary">P2P 直连 · {focus?.hostname || focus?.id}</Typography>
          <Typography variant="caption" color="text.secondary" sx={{ ml: "auto" }}>点击固定 · 悬停预览</Typography>
        </Stack>
        <Box ref={canvas} sx={{ overflow: "auto", maxHeight: 560 }}>
          <svg viewBox={`0 0 ${width} ${height}`} role="group" aria-label="EasyTier 已观测 Mesh 直连拓扑" style={{ display: "block", width: "100%", minWidth: 720 }} onMouseLeave={() => { setHoveredID(""); setHoveredLink(""); }}>
            {/* Chart rules: subdued horizontal guides only; no vertical grid or plot frame. */}
            {Array.from({ length: Math.ceil(height / 108) }, (_, index) => <line key={index} x1="36" x2={width - 36} y1={54 + index * 108} y2={54 + index * 108} stroke="var(--chart-grid-line)" strokeDasharray="4 6" pointerEvents="none" />)}
            {links.map(link => {
              const key = `${link.source}:${link.target}`;
              const related = link.source === focus?.id || link.target === focus?.id;
              return <path className="mesh-mark" key={key} d={meshPath(positions.get(link.source)!, positions.get(link.target)!)} fill="none" stroke={directColor} strokeWidth="2" strokeLinecap="round" opacity={key === hoveredLink ? 1 : related ? 0.75 : showAll ? 0.32 : 0.06} pointerEvents="none" />;
            })}
            {links.filter(link => showAll || link.source === focus?.id || link.target === focus?.id).map(link => {
              const key = `${link.source}:${link.target}`;
              return <path key={key} d={meshPath(positions.get(link.source)!, positions.get(link.target)!)} fill="none" stroke="transparent" strokeWidth="14" onMouseEnter={() => setHoveredLink(key)} onMouseLeave={() => setHoveredLink("")}><title>{`${shown.find(node => node.id === link.source)?.hostname || link.source} ↔ ${shown.find(node => node.id === link.target)?.hostname || link.target} · ${meshLinkLabel(link)}`}</title></path>;
            })}
            {activeLink && activeA && activeB && (() => {
              const label = meshLinkLabel(activeLink);
              const pillWidth = Math.max(88, Math.ceil(label.length * 7.5 + 24));
              return <g pointerEvents="none" transform={`translate(${(activeA.x + activeB.x) / 2}, ${(activeA.y + activeB.y) / 2})`}>
                <rect x={-pillWidth / 2} y="-14" width={pillWidth} height="28" rx="12" fill="var(--md-sys-color-surface-container-highest)" stroke={outline} strokeWidth="1" />
                <text textAnchor="middle" y="4" fill={text} fontSize="12" fontFamily="var(--font-mono)">{label}</text>
              </g>;
            })()}
            {shown.map(node => {
              const p = positions.get(node.id)!;
              const isFocus = node.id === focus?.id;
              const name = node.hostname || node.id;
              return <g key={node.id} className="mesh-node" role="button" tabIndex={0} aria-label={`${name} ${node.ipv4}${node.local ? " 本机" : ""}，查看直连`} aria-pressed={node.id === selected?.id}
                onClick={() => setSelectedID(node.id)} onMouseEnter={() => { setHoveredID(node.id); setHoveredLink(""); }} onMouseLeave={() => setHoveredID("")}
                onFocus={() => setHoveredID(node.id)} onBlur={() => setHoveredID("")}
                onKeyDown={event => { if (event.key === "Enter" || event.key === " ") { event.preventDefault(); setSelectedID(node.id); } }}
                style={{ cursor: "pointer" }} transform={`translate(${p.x}, ${p.y})`}>
                <title>{`${name} · Peer ${node.id} · ${node.ipv4 || "无 IPv4"}${node.local ? " · 本机" : ""}`}</title>
                <defs><clipPath id={`${patternID}-${node.id}`}><rect x="-61" y="-22" width={node.local ? 102 : 140} height="25" /></clipPath></defs>
                <rect className="mesh-focus-ring" x={-CARD_WIDTH / 2 - 5} y={-CARD_HEIGHT / 2 - 5} width={CARD_WIDTH + 10} height={CARD_HEIGHT + 10} rx="20" fill="none" stroke={primary} strokeWidth="2.5" opacity="0" pointerEvents="none" />
                <rect className="mesh-mark" x={-CARD_WIDTH / 2} y={-CARD_HEIGHT / 2} width={CARD_WIDTH} height={CARD_HEIGHT} rx="16" fill={isFocus ? "var(--md-sys-color-primary-container)" : surface} stroke={isFocus ? primary : outline} strokeWidth={isFocus ? 2 : 1} />
                <circle cx="-73" cy="-9" r="4" fill={node.local || isFocus ? primary : neighbors.has(node.id) ? "var(--md-sys-color-secondary)" : outline} />
                <text x="-61" y="-5" clipPath={`url(#${patternID}-${node.id})`} fill={isFocus ? "var(--md-sys-color-on-primary-container)" : text} fontSize="13" fontWeight="600">{name.length > (node.local ? 12 : 18) ? `${name.slice(0, node.local ? 11 : 17)}…` : name}</text>
                {node.local && <text x="78" y="-5" textAnchor="end" fill={primary} fontSize="10" fontWeight="600">本机</text>}
                <text x="-61" y="17" fill={muted} fontSize="11" fontFamily="var(--font-mono)">{node.ipv4 || "无 IPv4"}</text>
              </g>;
            })}
          </svg>
        </Box>
        <Typography variant="caption" color="text.secondary" sx={{ display: "block", px: 2, pb: 1.5 }}>滚动画布查看其他节点，在「节点直连」列表中比较延迟。</Typography>
      </Box>

      <Stack spacing={1.5} sx={{ minWidth: 0, p: 2, borderLeft: { lg: "1px solid" }, borderTop: { xs: "1px solid", lg: "none" }, borderColor: { xs: "divider", lg: "divider" }, bgcolor: "var(--md-sys-color-surface-container-low)" }}>
        <Stack direction="row" sx={{ alignItems: "center", gap: 1 }}><Typography variant="overline" color="text.secondary" sx={{ flexGrow: 1 }}>节点直连</Typography><Button size="small" onClick={() => { setSelectedID(anchor.id); setHoveredID(""); }}>{anchor.local ? "回到本机" : "重置选择"}</Button></Stack>
        <Box>
          <Typography sx={{ fontWeight: 700, overflowWrap: "anywhere" }}>{focus?.hostname || focus?.id}</Typography>
          <Typography variant="caption" color="text.secondary" sx={{ fontFamily: "var(--font-mono)", overflowWrap: "anywhere" }}>{focus?.ipv4 || "无 IPv4"} · Peer {focus?.id}</Typography>
        </Box>
        <Typography variant="caption" color="text.secondary">{connections.length} 条已观测直连 · 按延迟排序</Typography>
        <Stack spacing={0.5} sx={{ maxHeight: 340, overflowY: "auto" }}>
          {connections.map(({ node, link }) => <Button key={node.id} onClick={() => setSelectedID(node.id)} sx={{ justifyContent: "space-between", gap: 1, px: 1, py: 1, textTransform: "none", color: "text.primary", borderRadius: "8px" }}>
            <Typography variant="body2" noWrap sx={{ minWidth: 0, textAlign: "left" }}>{node.hostname || node.id}</Typography>
            <Stack direction="row" spacing={0.75} sx={{ flexShrink: 0, alignItems: "center" }}>
              <Typography variant="caption" sx={{ fontFamily: "var(--font-mono)", color: "text.secondary" }}>{meshLatency(link.latency_ms)}</Typography>
              {link.protocol && <Chip size="small" variant="outlined" className="enb-mono" label={link.protocol} sx={{ height: 20, fontSize: 11, "& .MuiChip-label": { px: 0.75 } }} />}
            </Stack>
          </Button>)}
          {!connections.length && <Typography variant="body2" color="text.secondary">当前快照中没有该节点的直连记录。</Typography>}
        </Stack>
      </Stack>
    </Box>
    {topology.nodes.length > shown.length && <Typography variant="caption" color="text.secondary">图形仅显示前 80 个节点及其已观测直连，完整成员请查看下方设备表。</Typography>}
  </Stack>;
}
