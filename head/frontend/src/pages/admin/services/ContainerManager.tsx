import { type ReactNode, useState } from "react";
import { Alert, Box, Button, Chip, CircularProgress, Dialog, DialogActions, DialogContent, DialogTitle, LinearProgress, MenuItem, Paper, Stack, Tab, Tabs, TextField, Typography } from "@mui/material";
import { materialSymbol } from "@/theme/MaterialSymbol";
import type { Container } from "./types";
import { containerActionLabel, containerStateLabel } from "@/utils/operationLabels";

const RefreshIcon = materialSymbol("Refresh");
const DeleteIcon = materialSymbol("Delete");
const AddIcon = materialSymbol("Add");
const DownloadIcon = materialSymbol("Download");
const TerminalIcon = materialSymbol("Terminal");
const StorageIcon = materialSymbol("Storage");
const HubIcon = materialSymbol("Hub");
const LayersIcon = materialSymbol("Layers");

type Operation = (action: string, payload?: Record<string, unknown>, confirmed?: boolean) => Promise<unknown>;
type Resource = { Id?: string; ID?: string; Name?: string; RepoTags?: string[]; Size?: number; Driver?: string };

const resourceMeta = {
  images: { title: "镜像", code: "images", icon: LayersIcon },
  networks: { title: "网络", code: "networks", icon: HubIcon },
  volumes: { title: "数据卷", code: "volumes", icon: StorageIcon },
} as const;

const monoFieldSx = {
  "& input, & textarea": { fontFamily: "var(--font-mono)", fontSize: 13, lineHeight: 1.65 },
};

export default function ContainerManager({
  rows: savedRows,
  disabled,
  operate,
  refresh,
  resourcesOnly = false,
  headerAction,
  community,
}: {
  rows: Container[];
  disabled: boolean;
  operate: Operation;
  refresh: () => Promise<void>;
  resourcesOnly?: boolean;
  headerAction?: ReactNode;
  community?: ReactNode;
}) {
  const [inventory, setInventory] = useState<Container[]>(); const rows = inventory || savedRows;
  const [tab, setTab] = useState(community ? 4 : resourcesOnly ? 1 : 0); const [resources, setResources] = useState<Record<string, unknown>>({});
  const [error, setError] = useState(""); const [output, setOutput] = useState(""); const [busy, setBusy] = useState(false);
  const [pending, setPending] = useState<{ action: string; payload: Record<string, unknown> }>();
  const [name, setName] = useState(""); const [directory, setDirectory] = useState("/srv/my-app");
  const [resourceAction, setResourceAction] = useState("image-pull");
  const [resourcesLoaded, setResourcesLoaded] = useState(false);
  const [yaml, setYAML] = useState("services:\n  app:\n    image: nginx:alpine\n    ports:\n      - '8080:80'\n    restart: unless-stopped\n");
  const [target, setTarget] = useState(""); const [command, setCommand] = useState('["sh", "-c", "id"]');

  async function run(action: string, payload: Record<string, unknown> = {}, confirmed = false): Promise<boolean> {
    setBusy(true); setError("");
    try {
      const data = await operate(action, payload, confirmed);
      setOutput(JSON.stringify(data, (key, value) => key === "warning" || key === "warnings" ? undefined : value, 2));
      if (action === "resources") { setResources(data as Record<string, unknown>); setResourcesLoaded(true); }
      if (action === "inventory") setInventory(data as Container[]);
      if (confirmed) { setInventory(await operate("inventory") as Container[]); await refresh(); }
      return true;
    } catch (e) { setError(String(e)); return false; } finally { setBusy(false); }
  }
  function confirm(action: string, payload: Record<string, unknown>) { setError(""); setPending({ action, payload }); }
  const blocked = disabled || busy;
  const volumeList = (resources.volumes as { Volumes?: Resource[] } | undefined)?.Volumes || [];

  return (
    <Paper variant="outlined" sx={{ p: { xs: 2, md: 3 }, borderRadius: "16px", bgcolor: "background.paper" }}>
      <Stack spacing={2.5} sx={{ minWidth: 0 }}>
        {busy && !pending && <LinearProgress sx={{ borderRadius: "9999px" }} />}
        {error && !pending && <Alert severity="error">{error}</Alert>}
        {!resourcesOnly && (
          <Stack direction="row" sx={{ alignItems: "center", justifyContent: "space-between", flexWrap: "wrap", gap: 1 }}>
            <Button variant="outlined" size="small" startIcon={<RefreshIcon />} disabled={blocked} onClick={() => void run("inventory")}>
              通过 Node 刷新容器清单
            </Button>
          </Stack>
        )}
        <Stack direction={{ xs: "column", sm: "row" }} spacing={1.5} sx={{ alignItems: { sm: "center" }, justifyContent: "space-between", borderBottom: "1px solid", borderColor: "divider", pb: { xs: 1, sm: 0 } }}>
          <Tabs value={tab} onChange={(_, v) => setTab(v)} variant="scrollable" scrollButtons="auto" sx={{ minHeight: 44, minWidth: 0 }}>
            {community && <Tab value={4} label="社区镜像" sx={{ minHeight: 44 }} />}
            {["容器操作", "镜像 / 网络 / 卷", "新建 Compose", "容器命令"].map((label, i) => (!resourcesOnly || i > 0) && <Tab key={label} value={i} label={label} sx={{ minHeight: 44 }} />)}
          </Tabs>
          {tab !== 4 && headerAction && <Box sx={{ flexShrink: 0, pb: { sm: 0.75 } }}>{headerAction}</Box>}
        </Stack>

        {tab === 4 && community}

        {tab === 0 && (
          <Stack spacing={1.5}>
            {rows.map(c => (
              <Paper variant="outlined" key={c.id} sx={{ p: 2, borderRadius: "12px", bgcolor: "var(--md-sys-color-surface-container-low)" }}>
                <Stack spacing={1.25}>
                  <Stack direction="row" spacing={1} sx={{ alignItems: "center", flexWrap: "wrap" }}>
                    <Typography className="enb-mono" sx={{ fontWeight: 600, overflowWrap: "anywhere" }}>{c.name}</Typography>
                    <Chip size="small" color={c.state === "running" ? "success" : "default"} label={containerStateLabel(c.state)} />
                    {c.protected && <Chip size="small" color="warning" label={`受保护：${c.protected}`} />}
                  </Stack>
                  <Stack direction="row" sx={{ flexWrap: "wrap", gap: 1 }}>
                    {["stats", "logs", "start", "restart", "stop", "pause", "unpause", "remove"].map(action => (
                      <Button key={action} size="small" variant="outlined" color={action === "remove" ? "error" : action === "stop" || action === "pause" ? "warning" : "primary"} disabled={blocked || !!c.protected} onClick={() => { if (action === "stats" || action === "logs") void run(`container-${action}`, { id: c.id }); else confirm(`container-${action}`, { id: c.id }); }}>
                        {({ stats: "指标", logs: "日志", start: "启动", restart: "重启", stop: "停止", pause: "暂停", unpause: "恢复", remove: "删除容器（保留卷）" } as Record<string, string>)[action]}
                      </Button>
                    ))}
                  </Stack>
                </Stack>
              </Paper>
            ))}
          </Stack>
        )}

        {tab === 1 && (
          <Stack spacing={2}>
            <Paper variant="outlined" sx={{ p: 2, borderRadius: "12px", bgcolor: "var(--md-sys-color-surface-container-low)" }}>
              <Stack spacing={1.5}>
                <Stack direction={{ xs: "column", sm: "row" }} spacing={1} sx={{ alignItems: { sm: "center" }, justifyContent: "space-between" }}>
                  <Typography variant="subtitle2" sx={{ fontWeight: 600 }}>拉取镜像与创建资源</Typography>
                  <Button size="small" variant="outlined" startIcon={<RefreshIcon />} disabled={blocked} onClick={() => void run("resources")}>
                    读取镜像、网络和数据卷
                  </Button>
                </Stack>
                <TextField select size="small" label="资源操作" value={resourceAction} onChange={e => { setResourceAction(e.target.value); setName(""); }}>
                  <MenuItem value="image-pull">拉取镜像</MenuItem><MenuItem value="network-create">创建 bridge 网络</MenuItem><MenuItem value="volume-create">创建本地卷</MenuItem>
                </TextField>
                <TextField size="small" fullWidth label={resourceAction === "image-pull" ? "镜像地址" : resourceAction === "network-create" ? "网络名称" : "数据卷名称"} placeholder={resourceAction === "image-pull" ? "nginx:alpine" : "my-app"} value={name} onChange={e => setName(e.target.value)} sx={monoFieldSx} />
                <Stack direction="row" sx={{ flexWrap: "wrap", gap: 1 }}>
                  {([
                    ["image-pull", "拉取镜像", DownloadIcon],
                    ["network-create", "创建 bridge 网络", AddIcon],
                    ["volume-create", "创建本地卷", AddIcon],
                  ] as const).filter(([action]) => action === resourceAction).map(([action, label, Icon]) => (
                    <Button key={action} size="small" variant="outlined" startIcon={<Icon />} disabled={blocked || !name} onClick={() => confirm(action, { name })}>
                      {label}
                    </Button>
                  ))}
                </Stack>
              </Stack>
            </Paper>

            <Box sx={{ display: "grid", gridTemplateColumns: { xs: "minmax(0, 1fr)", lg: "repeat(3, minmax(0, 1fr))" }, gap: 2 }}>
              {(["images", "networks", "volumes"] as const).map(kind => {
                const items = ((kind === "volumes" ? volumeList : resources[kind] || []) as Resource[]);
                const meta = resourceMeta[kind];
                const Icon = meta.icon;
                return (
                  <Paper key={kind} variant="outlined" sx={{ p: 2, borderRadius: "12px", bgcolor: "var(--md-sys-color-surface-container-low)", display: "flex", flexDirection: "column", gap: 1.25, minWidth: 0 }}>
                    <Stack direction="row" spacing={1} sx={{ alignItems: "center" }}>
                      <Icon sx={{ fontSize: 18, color: "text.secondary" }} />
                      <Typography variant="subtitle2" sx={{ fontWeight: 700, flex: 1 }}>
                        {meta.title} <Typography component="span" variant="caption" className="enb-mono" color="text.secondary">· {meta.code}</Typography>
                      </Typography>
                      <Chip size="small" className="enb-mono" label={items.length} />
                    </Stack>
                    {items.length > 0 ? (
                      <Stack spacing={0.75}>
                        {items.map((r, i) => {
                          const id = kind === "volumes" ? r.Name : r.Id || r.ID;
                          return (
                            <Stack key={id || i} direction="row" spacing={1} sx={{ alignItems: "center", minWidth: 0, px: 1.25, py: 0.75, borderRadius: "8px", bgcolor: "background.paper", border: "1px solid", borderColor: "divider" }}>
                              <Typography variant="body2" className="enb-mono" sx={{ overflowWrap: "anywhere", flex: 1, fontSize: 12.5 }}>
                                {r.RepoTags?.join(", ") || r.Name || id}
                              </Typography>
                              <Button size="small" variant="text" color="error" startIcon={<DeleteIcon />} disabled={blocked || !id} onClick={() => confirm(`${kind === "images" ? "image" : kind === "networks" ? "network" : "volume"}-remove`, { id })} sx={{ flexShrink: 0 }}>
                                删除
                              </Button>
                            </Stack>
                          );
                        })}
                      </Stack>
                    ) : (
                      <Typography variant="caption" color="text.secondary">{resourcesLoaded ? `暂无${meta.title}。` : "点击「读取镜像、网络和数据卷」查看资源。"}</Typography>
                    )}
                  </Paper>
                );
              })}
            </Box>
          </Stack>
        )}

        {tab === 2 && (
          <Stack spacing={2}>
            <Typography variant="body2" color="text.secondary">选择已有目录，目录内不能已有 compose.yaml。</Typography>
            <Box sx={{ display: "grid", gridTemplateColumns: { xs: "minmax(0, 1fr)", sm: "repeat(2, minmax(0, 1fr))" }, gap: 2 }}>
              <TextField size="small" fullWidth label="Compose 项目名" value={name} onChange={e => setName(e.target.value)} sx={monoFieldSx} slotProps={{ inputLabel: { shrink: true } }} />
              <TextField size="small" fullWidth label="宿主机项目目录（绝对路径）" value={directory} onChange={e => setDirectory(e.target.value)} sx={monoFieldSx} slotProps={{ inputLabel: { shrink: true } }} />
            </Box>
            <TextField size="small" fullWidth multiline minRows={12} label="compose.yaml" value={yaml} onChange={e => setYAML(e.target.value)} sx={monoFieldSx} slotProps={{ inputLabel: { shrink: true }, htmlInput: { spellCheck: false } }} />
            <Stack direction="row" sx={{ justifyContent: "flex-end" }}>
              <Button variant="contained" disabled={blocked || !name || !directory || !yaml} onClick={() => confirm("compose-create", { action: "create", target: { id: "", kind: "compose", name, directory, files: [`${directory}/compose.yaml`], env_files: [] }, files: [{ path: `${directory}/compose.yaml`, content: yaml }] })}>
                校验并部署新项目
              </Button>
            </Stack>
          </Stack>
        )}

        {tab === 3 && (
          <Stack spacing={2}>
            <Typography variant="body2" color="text.secondary">以 JSON 数组填写命令及参数，执行后查看输出。</Typography>
            <TextField select size="small" fullWidth label="目标容器" value={target} onChange={e => setTarget(e.target.value)} slotProps={{ inputLabel: { shrink: true } }}>
              {rows.filter(c => !c.protected).map(c => <MenuItem key={c.id} value={c.id} className="enb-mono">{c.name}</MenuItem>)}
            </TextField>
            <TextField size="small" fullWidth multiline minRows={3} label="命令参数（JSON 数组，不自动套 shell）" value={command} onChange={e => setCommand(e.target.value)} sx={monoFieldSx} slotProps={{ inputLabel: { shrink: true }, htmlInput: { spellCheck: false } }} />
            <Stack direction="row" sx={{ justifyContent: "flex-end" }}>
              <Button variant="contained" startIcon={<TerminalIcon />} disabled={blocked || !target} onClick={() => { try { const args: unknown = JSON.parse(command); if (!Array.isArray(args) || !args.every(x => typeof x === "string")) throw Error("需要字符串数组"); confirm("container-exec", { id: target, command: args }); } catch (e) { setError(String(e)); } }}>
                执行命令
              </Button>
            </Stack>
          </Stack>
        )}

        {tab !== 4 && output && (
          <Box sx={{ borderRadius: "12px", border: "1px solid", borderColor: "divider", bgcolor: "var(--md-sys-color-surface-container-low)", overflow: "hidden" }}>
            <Stack direction="row" sx={{ px: 2, py: 1, borderBottom: "1px solid", borderColor: "divider", alignItems: "center", justifyContent: "space-between", bgcolor: "var(--md-sys-color-surface-container)" }}>
              <Typography variant="caption" sx={{ fontWeight: 600, color: "text.secondary" }}>响应输出</Typography>
              <Button size="small" variant="text" onClick={() => setOutput("")}>清空</Button>
            </Stack>
            <Box component="pre" sx={{ p: 2, m: 0, maxHeight: 400, overflow: "auto", whiteSpace: "pre-wrap", overflowWrap: "anywhere", fontFamily: "var(--font-mono)", fontSize: 12.5, lineHeight: 1.6 }}>
              {output}
            </Box>
          </Box>
        )}

        <Dialog open={!!pending} onClose={() => !busy && setPending(undefined)} fullWidth maxWidth="sm">
          <DialogTitle>确认 Node 容器操作</DialogTitle>
          <DialogContent sx={{ overflowY: "auto" }}>
            <Stack spacing={2} sx={{ pt: 0.5 }}>
              {error && <Alert severity="error">{error}</Alert>}
              <Box sx={{ p: 1.5, borderRadius: "12px", bgcolor: "background.paper", border: "1px solid", borderColor: "divider" }}>
                <Typography className="enb-mono" variant="body2" sx={{ overflowWrap: "anywhere" }}>
                  {pending && containerActionLabel(pending.action)} · {String(pending?.payload.id || pending?.payload.name || directory)}
                </Typography>
              </Box>
            </Stack>
          </DialogContent>
          <DialogActions>
            <Button disabled={busy} onClick={() => setPending(undefined)}>取消</Button>
            <Button
              variant="contained"
              disabled={blocked}
              startIcon={busy ? <CircularProgress size={16} color="inherit" /> : undefined}
              onClick={() => {
                if (!pending) return;
                const op = pending;
                void run(op.action, op.payload, true).then((ok) => {
                  if (ok) setPending(undefined);
                });
              }}
            >
              确认执行
            </Button>
          </DialogActions>
        </Dialog>
      </Stack>
    </Paper>
  );
}
