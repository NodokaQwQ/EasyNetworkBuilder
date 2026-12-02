import { useState } from "react";
import { Alert, Box, Button, Checkbox, Dialog, DialogActions, DialogContent, DialogTitle, FormControlLabel, MenuItem, Paper, Stack, Tab, Tabs, TextField, Typography } from "@mui/material";
import type { Container } from "./types";

type Operation = (action: string, payload?: Record<string, unknown>, confirmed?: boolean) => Promise<unknown>;
type Resource = { Id?: string; ID?: string; Name?: string; RepoTags?: string[]; Size?: number; Driver?: string };

export default function ContainerManager({ rows: savedRows, disabled, operate, refresh }: { rows: Container[]; disabled: boolean; operate: Operation; refresh: () => Promise<void> }) {
  const [inventory, setInventory] = useState<Container[]>(); const rows = inventory || savedRows;
  const [tab, setTab] = useState(0); const [resources, setResources] = useState<Record<string, unknown>>({});
  const [error, setError] = useState(""); const [output, setOutput] = useState(""); const [busy, setBusy] = useState(false);
  const [pending, setPending] = useState<{ action: string; payload: Record<string, unknown> }>(); const [confirmed, setConfirmed] = useState(false);
  const [name, setName] = useState(""); const [directory, setDirectory] = useState("/srv/my-app");
  const [yaml, setYAML] = useState("services:\n  app:\n    image: nginx:alpine\n    ports:\n      - '8080:80'\n    restart: unless-stopped\n");
  const [target, setTarget] = useState(""); const [command, setCommand] = useState('["sh", "-c", "id"]');
  async function run(action: string, payload: Record<string, unknown> = {}, confirmed = false) {
    setBusy(true); setError("");
    try { const data = await operate(action, payload, confirmed); setOutput(JSON.stringify(data, null, 2)); if (action === "resources") setResources(data as Record<string, unknown>); if (action === "inventory") setInventory(data as Container[]); if (confirmed) { setInventory(await operate("inventory") as Container[]); await refresh(); } }
    catch (e) { setError(String(e)); } finally { setBusy(false); }
  }
  function confirm(action: string, payload: Record<string, unknown>) { setPending({ action, payload }); setConfirmed(false); }
  const blocked = disabled || busy;
  const volumeList = (resources.volumes as { Volumes?: Resource[] } | undefined)?.Volumes || [];
  return <Stack spacing={2}>
    <Alert severity="warning">容器操作通过 Node 执行，不使用 SSH。Docker 权限通常等同宿主机 root；控制组件继续受保护。删除不可撤销，配置备份不包含数据卷。当前终端入口为命令执行，不是交互式 PTY。</Alert>
    {error && <Alert severity="error">{error}</Alert>}
    <Button disabled={blocked} onClick={() => void run("inventory")}>通过 Node 刷新容器清单</Button>
    <Tabs value={tab} onChange={(_, v) => setTab(v)} variant="scrollable" scrollButtons="auto">{["容器操作", "镜像 / 网络 / 卷", "新建 Compose", "容器命令"].map(label => <Tab key={label} label={label} />)}</Tabs>
    {tab === 0 && rows.map(c => <Paper variant="outlined" key={c.id} sx={{ p: 2, borderRadius: 3 }}><Stack spacing={1}>
      <Typography sx={{ overflowWrap: "anywhere" }}>{c.name} · {c.state}{c.protected ? ` · 受保护：${c.protected}` : ""}</Typography>
      <Stack direction="row" sx={{ flexWrap: "wrap", gap: 1 }}>{["stats", "logs", "start", "restart", "stop", "pause", "unpause", "remove"].map(action => <Button key={action} size="small" variant="outlined" color={action === "remove" ? "error" : "primary"} disabled={blocked || !!c.protected} onClick={() => { if (action === "stats" || action === "logs") void run(`container-${action}`, { id: c.id }); else confirm(`container-${action}`, { id: c.id }); }}>{({ stats: "指标", logs: "日志", start: "启动", restart: "重启", stop: "停止", pause: "暂停", unpause: "恢复", remove: "删除容器（保留卷）" } as Record<string, string>)[action]}</Button>)}</Stack>
    </Stack></Paper>)}
    {tab === 1 && <>
      <Button disabled={blocked} onClick={() => void run("resources")}>读取镜像、网络和数据卷</Button>
      <TextField size="small" label="镜像引用 / 新网络名 / 新卷名" value={name} onChange={e => setName(e.target.value)} />
      <Stack direction="row" sx={{ flexWrap: "wrap", gap: 1 }}>{["image-pull", "network-create", "volume-create"].map(action => <Button key={action} disabled={blocked || !name} onClick={() => confirm(action, { name })}>{({ "image-pull": "拉取镜像", "network-create": "创建 bridge 网络", "volume-create": "创建本地卷" } as Record<string, string>)[action]}</Button>)}</Stack>
      {(["images", "networks", "volumes"] as const).map(kind => <Stack key={kind} spacing={1}><Typography variant="h6">{kind}</Typography>{((kind === "volumes" ? volumeList : resources[kind] || []) as Resource[]).map((r, i) => { const id = kind === "volumes" ? r.Name : r.Id || r.ID; return <Stack key={id || i} direction="row" sx={{ gap: 1, alignItems: "center", minWidth: 0 }}><Typography variant="body2" sx={{ overflowWrap: "anywhere", flex: 1 }}>{r.RepoTags?.join(", ") || r.Name || id}</Typography><Button color="error" disabled={blocked || !id} onClick={() => confirm(`${kind === "images" ? "image" : kind === "networks" ? "network" : "volume"}-remove`, { id })}>删除</Button></Stack>; })}</Stack>)}
    </>}
    {tab === 2 && <>
      <Alert severity="info">目标目录必须已存在，且目录内不能已有 compose.yaml；新建不会覆盖已有项目。请先检查 YAML 和宿主机端口。高级特权配置仍需命令行管理。</Alert>
      <TextField size="small" label="Compose 项目名" value={name} onChange={e => setName(e.target.value)} />
      <TextField size="small" label="宿主机项目目录（绝对路径）" value={directory} onChange={e => setDirectory(e.target.value)} />
      <TextField multiline minRows={12} label="compose.yaml" value={yaml} onChange={e => setYAML(e.target.value)} />
      <Button variant="contained" disabled={blocked || !name || !directory || !yaml} onClick={() => confirm("compose-create", { action: "create", target: { id: "", kind: "compose", name, directory, files: [`${directory}/compose.yaml`], env_files: [] }, files: [{ path: `${directory}/compose.yaml`, content: yaml }] })}>校验并部署新项目</Button>
    </>}
    {tab === 3 && <>
      <TextField select size="small" label="目标容器" value={target} onChange={e => setTarget(e.target.value)}>{rows.filter(c => !c.protected).map(c => <MenuItem key={c.id} value={c.id}>{c.name}</MenuItem>)}</TextField>
      <TextField multiline minRows={3} label="命令参数（JSON 数组，不自动套 shell）" value={command} onChange={e => setCommand(e.target.value)} />
      <Button disabled={blocked || !target} onClick={() => { try { const args: unknown = JSON.parse(command); if (!Array.isArray(args) || !args.every(x => typeof x === "string")) throw Error("需要字符串数组"); confirm("container-exec", { id: target, command: args }); } catch (e) { setError(String(e)); } }}>执行命令</Button>
    </>}
    {output && <Box component="pre" sx={{ p: 2, maxHeight: 400, overflow: "auto", whiteSpace: "pre-wrap", overflowWrap: "anywhere", fontFamily: "var(--font-mono)", fontSize: 12 }}>{output}</Box>}
    <Dialog open={!!pending} onClose={() => !busy && setPending(undefined)} fullWidth maxWidth="sm"><DialogTitle>确认 Node 容器操作</DialogTitle><DialogContent><Stack spacing={2}><Typography sx={{ overflowWrap: "anywhere" }}>{pending?.action} · {String(pending?.payload.id || pending?.payload.name || directory)}</Typography><Alert severity="warning">此操作可能中断业务或永久删除资源。不会备份数据库和数据卷；失败时检查实际状态，不要盲目重试。</Alert><FormControlLabel control={<Checkbox checked={confirmed} onChange={(_, v) => setConfirmed(v)} />} label="我已核对目标、配置和风险" /></Stack></DialogContent><DialogActions><Button disabled={busy} onClick={() => setPending(undefined)}>取消</Button><Button variant="contained" color="warning" disabled={blocked || !confirmed} onClick={() => { const op = pending; setPending(undefined); if (op) void run(op.action, op.payload, true); }}>确认执行</Button></DialogActions></Dialog>
  </Stack>;
}
