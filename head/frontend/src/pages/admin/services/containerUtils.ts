import type { Container } from "./types";

export function imageParts(image: string) {
  if (image.startsWith("sha256:")) return { name: "镜像 ID（无 tag）", tag: image };
  if (image.includes("@")) { const [name, tag] = image.split("@"); return { name, tag }; }
  const colon = image.lastIndexOf(":"), slash = image.lastIndexOf("/");
  return colon > slash ? { name: image.slice(0, colon), tag: image.slice(colon + 1) } : { name: image, tag: "latest" };
}
export function bytes(value?: number | null) {
  if (value == null || !Number.isFinite(value)) return "—";
  if (value < 1024) return `${value} B`;
  const unit = Math.min(3, Math.floor(Math.log(value) / Math.log(1024)));
  return `${(value / 1024 ** unit).toFixed(1)} ${["B", "KiB", "MiB", "GiB"][unit]}`;
}
export function portDraft(c: Container) {
  return JSON.stringify(Object.fromEntries(Object.entries(c.ports || {}).filter(([, v]) => Array.isArray(v))), null, 2);
}
export function parseBasicConfig(command: string, ports: string, networks: string) {
  const args: unknown = JSON.parse(command), bindings: unknown = JSON.parse(ports);
  if (!Array.isArray(args) || !args.every(x => typeof x === "string")) throw Error("启动命令须为字符串数组");
  if (!bindings || Array.isArray(bindings) || typeof bindings !== "object") throw Error("端口映射须为对象");
  const names = networks.split(/[\n,]/).map(x => x.trim()).filter(Boolean);
  if (!names.length) throw Error("至少选择一个网络");
  return { command: args, ports: bindings, networks: names };
}

export type PortRow = { container: string; host: string; ip: string; protocol: string };
export function portRows(c: Container): PortRow[] {
  return Object.entries(c.ports || {}).flatMap(([key, value]) => {
    const [container, protocol] = key.split("/");
    return (Array.isArray(value) ? value : []).map(v => ({ container, protocol: protocol || "tcp", host: String(v.HostPort || ""), ip: String(v.HostIp || "") }));
  });
}
export function portBindings(rows: PortRow[]) {
  const bindings: Record<string, { HostIp: string; HostPort: string }[]> = {};
  for (const r of rows) {
    if (![r.container, r.host].every(x => /^\d+$/.test(x) && Number(x) > 0 && Number(x) < 65536)) throw Error("端口须为 1–65535");
    (bindings[`${r.container}/${r.protocol}`] ||= []).push({ HostIp: r.ip, HostPort: r.host });
  }
  return bindings;
}
