import { useCallback, useEffect, useRef, useState } from "react";
import { Alert, Box, Button, Card, CardActionArea, CardContent, Chip, Dialog, DialogActions, DialogContent, DialogTitle, Divider, List, ListItemButton, ListItemText, MenuItem, Paper, Stack, Tab, Tabs, TextField, Typography } from "@mui/material";
import AdminPageTitle from "@/components/admin/AdminPageTitle";
import { materialSymbol } from "@/theme/MaterialSymbol";
import { useRPC2Call } from "@/contexts/RPC2Context";
import { createRandomId } from "@/utils/randomId";
import { confirmAdminPasskey } from "@/utils/webauthn";
import { bytes, imageParts, portBindings, portRows, type PortRow } from "./containerUtils";
import { sourceDiff, type ConfigFile, type Container, type Preview } from "./types";
import ContainerManager from "./ContainerManager";

const ArrowBackIcon = materialSymbol("ArrowBack");

type Host = { id: string; name: string; address: string };
type Result = { data: unknown; notes?: Record<string, string>; retention?: Record<string, number>; protected_ids?: string[]; next_grant?: string; error?: string };

export default function ServiceManagement() {
  const { call } = useRPC2Call();
  const [hosts, setHosts] = useState<Host[]>([]), [hostID, setHostID] = useState("");
  const [rows, setRows] = useState<Container[]>([]), [notes, setNotes] = useState<Record<string, string>>({});
  const [query, setQuery] = useState(""), [tab, setTab] = useState(0), [busy, setBusy] = useState(false), [loading, setLoading] = useState(false);
  const [error, setError] = useState(""), [notice, setNotice] = useState(""), [updated, setUpdated] = useState("");
  const [selected, setSelected] = useState<Container>(), [note, setNote] = useState("");
  const [command, setCommand] = useState<string[]>([]), [ports, setPorts] = useState<PortRow[]>([]), [networks, setNetworks] = useState("");
  const [composeImage, setComposeImage] = useState("");
  const [retention, setRetention] = useState<Record<string, number>>({}), [retentionCount, setRetentionCount] = useState("1"), [disableBackupOpen, setDisableBackupOpen] = useState(false);
  const formBaseline = useRef<Record<string, string>>({});
  const [preview, setPreview] = useState<Preview>(), [files, setFiles] = useState<ConfigFile[]>([]), [validated, setValidated] = useState(false);
  const [pending, setPending] = useState<{ action: string; payload: Record<string, unknown>; label: string }>();
  const [auth, setAuth] = useState(false), [password, setPassword] = useState(""), [otp, setOTP] = useState("");
  const grant = useRef(""), pageID = useRef(createRandomId()), currentHost = useRef(hostID), active = useRef(""), paused = useRef(false);
  currentHost.current = hostID;
  paused.current = busy || !!selected;

  const operate = useCallback(async (action: string, payload: Record<string, unknown> = {}, confirmed = false): Promise<Result> => {
    // One HTTP attempt, never replay a mutation via WebSocket.
    const response = await fetch("/api/rpc2", { method: "POST", credentials: "same-origin", headers: { "Content-Type": "application/json" }, signal: AbortSignal.timeout(200000), body: JSON.stringify({ jsonrpc: "2.0", id: createRandomId(), method: "admin:containers.operation", params: { profile_id: hostID, action, payload, confirmed, grant: grant.current, page_id: pageID.current } }) });
    const data = await response.json(); const result = data.result as Result | undefined;
    if (result?.next_grant) grant.current = result.next_grant;
    if (!response.ok || data.error || !result || result.error) throw Error(data.error?.message || result?.error || `HTTP ${response.status}`);
    if ((result.data as { failed?: boolean })?.failed) throw Error("配置应用失败；请检查宿主机、操作前版本和容器实际状态，不要盲目重试");
    const warning = (result.data as { retention_warning?: string })?.retention_warning;
    if (warning) setNotice(warning);
    return result;
  }, [hostID]);

  const reload = useCallback(async () => {
    if (!hostID || active.current === hostID) return;
    active.current = hostID; setLoading(true);
    try {
      const result = await operate("inventory");
      if (currentHost.current !== hostID) return;
      setRows(result.data as Container[]); setNotes(result.notes || {}); setRetention(result.retention || {}); setUpdated(new Date().toLocaleTimeString()); setError("");
    } catch (e) { if (currentHost.current === hostID) setError(String(e)); }
    finally { if (active.current === hostID) active.current = ""; if (currentHost.current === hostID) setLoading(false); }
  }, [hostID, operate]);
  useEffect(() => { let live = true; void call("admin:services.list", {}).then(data => { if (live) { setHosts(data.hosts || []); setHostID(data.hosts?.[0]?.id || ""); } }).catch(e => live && setError(String(e))); return () => { live = false; }; }, [call]);
  useEffect(() => { setRows([]); setNotes({}); setSelected(undefined); setPending(undefined); setPreview(undefined); setUpdated(""); void reload(); const timer = window.setInterval(() => { if (document.visibilityState === "visible" && !paused.current) void reload(); }, 15000); return () => window.clearInterval(timer); }, [reload]);
  useEffect(() => () => { if (grant.current) void fetch("/api/admin/client/remote/revoke", { method: "POST", credentials: "same-origin", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ grant: grant.current }), keepalive: true }); }, []);

  async function run(fn: () => Promise<void>) { setBusy(true); setError(""); try { await fn(); } catch (e) { setError(String(e)); } finally { setBusy(false); } }
  function open(c: Container) { formBaseline.current = {}; setSelected(c); setNote(notes[c.id] || ""); setRetentionCount(String(retention[c.id] ?? 1)); setCommand(c.command || []); setPorts(portRows(c)); setNetworks(Object.keys(c.networks || {}).join("\n")); setComposeImage(c.image); setPreview(undefined); setFiles([]); setValidated(false); setNotice(""); }
  async function saveRetention(disableConfirmed = false) {
    if (!selected) return;
    const count = Number(retentionCount);
    if (!retentionCount.trim() || !Number.isInteger(count) || count < 0 || count > 100) throw Error("请输入 0–100 的整数");
    await operate("metadata", { id: selected.id, backup_retention: count, disable_backup_confirmed: disableConfirmed }, true);
    setRetention(r => ({ ...r, [selected.id]: count })); setDisableBackupOpen(false); setNotice("此容器的版本保留数量已保存");
  }
  function backToServices() { setSelected(undefined); setNotice(""); setError(""); void reload(); }
  function composeFields(image: string, args: string[], mappings: PortRow[], names: string[]) { return { image, command: JSON.stringify(args), ports: JSON.stringify(mappings.map(p => ({ target: Number(p.container), published: p.host, host_ip: p.ip || "0.0.0.0", protocol: p.protocol }))), networks: JSON.stringify(names) }; }
  async function loadCompose(c: Container) {
    const result = await operate("container-compose-read", { id: c.id }); const p = result.data as Preview; const form = p.service_fields?.[c.service];
    if (form) {
      const image = form.image || c.image, args = form.command || [], mappings = (form.ports || []).filter(v => v.published).map(v => ({ container: String(v.target), host: String(v.published), ip: v.host_ip || "", protocol: v.protocol || "tcp" })), names = Object.keys(form.networks || {});
      setComposeImage(image); setCommand(args); setPorts(mappings); setNetworks(names.join("\n")); formBaseline.current = composeFields(image, args, mappings, names);
    }
    setPreview(p); setFiles(p.files); setValidated(false);
  }
  async function writeComposeDraft(c: Container) {
    const config = basicFields(), all = composeFields(composeImage, command, ports, config.networks);
    const fields = Object.fromEntries(Object.entries(all).filter(([k, v]) => v !== formBaseline.current[k]));
    if (!Object.keys(fields).length) { setNotice("常用配置未修改"); return; }
    const r = await operate("container-compose-fields", { id: c.id, files, file: files[0].path, service: c.service, fields }); setFiles((r.data as { files: ConfigFile[] }).files); setValidated(false);
  }
  function basicFields() { const config = { command, ports: portBindings(ports), networks: networks.split(/[\n,]/).map(x => x.trim()).filter(Boolean) }; if (!config.networks.length) throw Error("至少选择一个网络"); return config; }
  const blocked = busy || loading, protectedContainer = !!selected?.protected;
  const configurationForm = <Stack spacing={1.5}>
    <Typography variant="subtitle2">启动命令</Typography>
    <Typography variant="caption" color="text.secondary">按顺序填写程序和参数；不自动套 shell。空格是参数的一部分。</Typography>
    {command.map((arg, i) => <Stack direction="row" spacing={1} key={i}><TextField fullWidth size="small" label={i === 0 ? "程序 / 第一个参数" : `参数 ${i}`} value={arg} disabled={protectedContainer || blocked} onChange={e => { setCommand(a => a.map((v, n) => n === i ? e.target.value : v)); setValidated(false); }} /><Button sx={{ minWidth: 64, flexShrink: 0 }} disabled={protectedContainer || blocked} onClick={() => { setCommand(a => a.filter((_, n) => n !== i)); setValidated(false); }}>移除</Button></Stack>)}
    <Button sx={{ alignSelf: "start" }} disabled={protectedContainer || blocked} onClick={() => { setCommand(a => [...a, ""]); setValidated(false); }}>＋ 添加命令参数</Button>
    <Typography variant="subtitle2">端口映射</Typography>
    {ports.map((p, i) => <Box key={i} sx={{ display: "grid", gridTemplateColumns: { xs: "1fr 1fr", sm: "1fr 1fr 1.5fr 90px auto" }, gap: 1 }}>{(["host", "container", "ip", "protocol"] as const).map(key => <TextField key={key} size="small" select={key === "protocol"} label={{ host: "宿主机端口", container: "容器端口", ip: "绑定 IP（空为全部）", protocol: "协议" }[key]} value={p[key]} disabled={protectedContainer || blocked} onChange={e => { setPorts(a => a.map((v, n) => n === i ? { ...v, [key]: e.target.value } : v)); setValidated(false); }}>{key === "protocol" ? ["tcp", "udp", "sctp"].map(v => <MenuItem key={v} value={v}>{v.toUpperCase()}</MenuItem>) : null}</TextField>)}<Button disabled={protectedContainer || blocked} onClick={() => { setPorts(a => a.filter((_, n) => n !== i)); setValidated(false); }}>移除</Button></Box>)}
    <Button sx={{ alignSelf: "start" }} disabled={protectedContainer || blocked} onClick={() => { setPorts(a => [...a, { host: "8080", container: "80", ip: "127.0.0.1", protocol: "tcp" }]); setValidated(false); }}>＋ 添加端口映射</Button>
    <TextField size="small" label="网络（每行一个已有网络名）" multiline value={networks} disabled={protectedContainer || blocked} onChange={e => { setNetworks(e.target.value); setValidated(false); }} />
  </Stack>;
  async function authorize(passkey = false) {
    const credentials = passkey ? await confirmAdminPasskey() : { password, otp }; setPassword(""); setOTP("");
    const response = await fetch("/api/admin/client/remote/authorize", { method: "POST", credentials: "same-origin", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ ...credentials, scope: "remote", page_id: pageID.current }) });
    const data = await response.json(); if (!response.ok || !data.data?.grant) throw Error(data.message || "身份验证失败"); grant.current = data.data.grant; setAuth(false);
  }
  const host = hosts.find(h => h.id === hostID), filtered = rows.filter(c => `${notes[c.id] || ""} ${c.name} ${c.image}`.toLowerCase().includes(query.toLowerCase()));
  return <Stack spacing={2.5} sx={{ minWidth: 0 }}>
    {!selected ? <>
    <AdminPageTitle description="选择服务器，点开容器即可管理。普通容器无需重复验证身份；ENB 控制组件始终强制保护。">容器与服务</AdminPageTitle>
    <Box sx={{ display: "grid", gridTemplateColumns: { xs: "minmax(0, 1fr)", md: "220px minmax(0, 1fr)" }, gap: 2.5, alignItems: "start" }}>
      <Paper component="aside" variant="outlined" sx={{ p: 1.5, borderRadius: 4, position: { md: "sticky" }, top: 16 }}>
        <Typography variant="subtitle2" sx={{ px: 1, py: 1 }}>服务器 · {hosts.length}</Typography>
        <List aria-label="服务器快速切换" sx={{ display: { xs: "flex", md: "block" }, overflowX: "auto", gap: 1 }}>
          {hosts.map(h => <ListItemButton key={h.id} selected={h.id === hostID} disabled={blocked} onClick={() => { setSelected(undefined); setHostID(h.id); setNotice(""); setError(""); }} sx={{ borderRadius: 3, minWidth: 150 }}><ListItemText primary={h.name} secondary={h.address} slotProps={{ primary: { sx: { overflowWrap: "anywhere" } }, secondary: { sx: { overflowWrap: "anywhere" } } }} /></ListItemButton>)}
        </List>
        {!hosts.length && <Typography variant="body2" color="text.secondary">暂无关联服务器，请先在虚拟内网关联 Node。</Typography>}
      </Paper>
      <Stack spacing={2} sx={{ minWidth: 0 }}>
        {error && <Alert severity="error">{error}{updated && "（保留上次清单，当前状态可能已过期）"}</Alert>}
        {notice && <Alert severity="info" sx={{ whiteSpace: "pre-wrap", overflowWrap: "anywhere" }}>{notice}</Alert>}
        <Stack direction="row" sx={{ alignItems: "center", flexWrap: "wrap", gap: 1 }}><Typography variant="h6" sx={{ flex: 1 }}>{host?.name || "选择服务器"}</Typography><Chip size="small" label={`${rows.length} 个容器`} /><Button disabled={blocked || !hostID} onClick={() => void reload()}>{loading ? "正在读取…" : "刷新"}</Button></Stack>
        <Tabs value={tab} onChange={(_, v) => setTab(v)}><Tab label="容器" /><Tab label="部署与资源" /></Tabs>
        {tab === 0 && <>
          <TextField size="small" label="搜索备注、容器名或镜像" value={query} onChange={e => setQuery(e.target.value)} />
          <Typography variant="caption" color="text.secondary">通过 Node 读取 · {updated ? `更新于 ${updated}，每 15 秒刷新` : "等待容器清单"} · 磁盘仅含容器可写层，不含镜像及数据卷；— 表示未采集。</Typography>
          <Box sx={{ display: "grid", gridTemplateColumns: { xs: "minmax(0, 1fr)", lg: "repeat(2, minmax(0, 1fr))", xl: "repeat(3, minmax(0, 1fr))" }, gap: 2 }}>
            {filtered.map(c => { const image = imageParts(c.image); return <Card key={c.id} variant="outlined" sx={{ borderRadius: 4 }}><CardActionArea onClick={() => open(c)} aria-label={`管理 ${notes[c.id] || c.name}`}><CardContent><Stack spacing={1.5}>
              <Stack direction="row" sx={{ gap: 1, alignItems: "center", flexWrap: "wrap" }}><Typography variant="h6" sx={{ flex: 1, overflowWrap: "anywhere" }}>{notes[c.id] || c.name}</Typography><Chip size="small" color={c.state === "running" ? "success" : "default"} label={c.state} /></Stack>
              <Typography variant="body2" color="text.secondary" sx={{ overflowWrap: "anywhere" }}>容器名 · {c.name}</Typography>
              <Typography variant="body2" sx={{ overflowWrap: "anywhere" }}>镜像 · {image.name}</Typography>
              <Stack direction="row" sx={{ gap: 1, flexWrap: "wrap" }}><Chip size="small" variant="outlined" label={`版本 · ${image.tag}`} />{c.protected && <Chip size="small" color="warning" label={c.forced_protected ? "强制保护" : "已保护"} />}{c.project && <Chip size="small" variant="outlined" label="Compose" />}</Stack>
              <Divider /><Box sx={{ display: "grid", gridTemplateColumns: "repeat(3, minmax(0, 1fr))", gap: 1 }}>{[["CPU", c.metrics?.cpu != null ? `${c.metrics.cpu.toFixed(1)}%` : "—"], ["内存", bytes(c.metrics?.memory)], ["磁盘", bytes(c.size_rw)]].map(([label, value]) => <Box key={label}><Typography variant="caption" color="text.secondary">{label}</Typography><Typography variant="body2">{value}</Typography></Box>)}</Box>
              <Typography variant="caption" color="text.secondary">{c.health !== "none" && c.health ? `健康 · ${c.health} · ` : ""}点击查看配置与操作 →</Typography>
            </Stack></CardContent></CardActionArea></Card>; })}
          </Box>
          {!filtered.length && !loading && <Paper variant="outlined" sx={{ p: 4, textAlign: "center", borderRadius: 4 }}>没有匹配的容器。请确认 Node 在线并已启用宿主机容器权限。</Paper>}
        </>}
        {tab === 1 && <><Button onClick={() => setAuth(true)}>验证高级操作身份</Button><ContainerManager resourcesOnly key={hostID} rows={rows} disabled={blocked || !hostID} refresh={reload} operate={async (action, payload, confirmed) => { setBusy(true); try { const result = await operate(action, payload, confirmed); return result.data; } finally { setBusy(false); } }} /></>}
      </Stack>
    </Box>
    </> : <Stack component="section" aria-label="容器详情" spacing={2.5} sx={{ minWidth: 0 }}>
      <Button startIcon={<ArrowBackIcon />} disabled={busy} onClick={backToServices} sx={{ alignSelf: "flex-start" }}>返回容器与服务</Button>
      <AdminPageTitle description={`服务器 · ${host?.name || hostID}`}>{notes[selected.id] || selected.name} · 容器详情</AdminPageTitle>
      {error && <Alert severity="error">{error}</Alert>}{notice && <Alert severity="info" sx={{ whiteSpace: "pre-wrap" }}>{notice}</Alert>}
        <Typography variant="body2" sx={{ overflowWrap: "anywhere" }}>{selected.name} · {selected.image} · {selected.state}</Typography>
        {protectedContainer && <Typography variant="body2" color="text.secondary">{selected.forced_protected ? "强制保护 · 不可解除" : "用户保护 · 解除需验证身份"} · {selected.protected}</Typography>}
        <TextField size="small" label="自定义备注名" value={note} onChange={e => setNote(e.target.value)} />
        <Stack direction="row" sx={{ gap: 1, flexWrap: "wrap" }}><Button disabled={blocked} onClick={() => void run(async () => { await operate("metadata", { id: selected.id, note }, true); setNotes(n => ({ ...n, [selected.id]: note })); setNotice("备注已保存"); })}>保存备注</Button><Button disabled={blocked || selected.forced_protected} color={protectedContainer ? "warning" : "primary"} onClick={() => { if (protectedContainer && !grant.current) setAuth(true); setPending({ action: "metadata", payload: { id: selected.id, protected: !protectedContainer }, label: protectedContainer ? "解除用户保护（需验证身份）" : "保护这个容器" }); }}>{protectedContainer ? "解除用户保护" : "开启保护"}</Button></Stack>
        <Divider /><Typography variant="subtitle1">版本保留</Typography>
        <Typography variant="body2" color="text.secondary">按此服务器的容器名独立保存，重建后继续生效。默认保留 1 个操作前版本，可设置 0–100；0 表示关闭。修改数量不立即删除已有版本，下次成功变更后轮换，失败时保留现场。</Typography>
        <Typography variant="body2" color="text.secondary">版本包含原配置和实际镜像，不备份容器可写层、数据库或数据卷，不保证恢复成功。Compose 应用会分别为项目内各容器保存版本。</Typography>
        <Stack direction={{ xs: "column", sm: "row" }} spacing={1} sx={{ alignItems: { sm: "flex-start" } }}>
          <TextField size="small" type="number" label="此容器保留版本数" value={retentionCount} disabled={blocked || protectedContainer} slotProps={{ htmlInput: { min: 0, max: 100, step: 1 } }} helperText={`当前策略：保留 ${retention[selected.id] ?? 1} 个版本`} onChange={e => setRetentionCount(e.target.value)} />
          <Button disabled={blocked || protectedContainer || !retentionCount.trim() || !Number.isInteger(Number(retentionCount)) || Number(retentionCount) < 0 || Number(retentionCount) > 100} onClick={() => { if (Number(retentionCount) === 0) setDisableBackupOpen(true); else void run(() => saveRetention()); }}>保存版本策略</Button>
        </Stack>
        <Divider /><Typography variant="subtitle1">配置</Typography>
        <Typography variant="body2" color="text.secondary">入口命令：{JSON.stringify(selected.entrypoint || [])} · 工作目录：{selected.working_dir || "/"}</Typography>
        {selected.project ? <>
          <Typography variant="body2" color="text.secondary">Compose 项目 · {selected.project}</Typography>
          <Typography component="pre" variant="body2" sx={{ overflow: "auto", whiteSpace: "pre-wrap" }}>端口：{JSON.stringify(selected.ports, null, 2)}{"\n"}网络：{Object.keys(selected.networks || {}).join(", ")}{"\n"}启动命令：{JSON.stringify(selected.command || [])}</Typography>
          <Button disabled={blocked || protectedContainer} onClick={() => void run(() => loadCompose(selected))}>编辑端口 / 网络 / 启动配置</Button>
          {preview && <>
            <TextField label="镜像 / tag" value={composeImage} onChange={e => { setComposeImage(e.target.value); setValidated(false); }} />
            {configurationForm}
            <Button disabled={blocked || protectedContainer || files.length !== 1 || !preview.service_fields} onClick={() => void run(() => writeComposeDraft(selected))}>将表单写入配置草稿</Button>
            {files.length > 1 && <Typography variant="body2" color="text.secondary">多文件 Compose 请在下方编辑原始 YAML。</Typography>}
            {files.map((file, i) => <TextField key={file.path} label={file.path} multiline minRows={8} value={file.content} onChange={e => { setFiles(f => f.map((v, n) => n === i ? { ...v, content: e.target.value } : v)); setValidated(false); }} />)}
            <Box component="pre" sx={{ whiteSpace: "pre-wrap", overflowWrap: "anywhere", fontSize: 12 }}>{sourceDiff(preview.files, files)}</Box>
            <Button disabled={blocked || protectedContainer} onClick={() => void run(async () => { await operate("container-compose-validate", { id: selected.id, digest: preview.digest, files }); setValidated(true); })}>校验配置</Button>
            <Button variant="contained" disabled={blocked || protectedContainer || !validated} onClick={() => setPending({ action: "container-compose-apply", payload: { id: selected.id, digest: preview.digest, files }, label: "应用 Compose 配置并重建项目" })}>保存并应用</Button>
          </>}
        </> : <>
          {configurationForm}
          <Button variant="contained" disabled={blocked || protectedContainer} onClick={() => { try { setPending({ action: "container-configure", payload: { id: selected.id, digest: selected.config_digest, config: basicFields() }, label: "保存配置并重建容器" }); } catch (e) { setError(String(e)); } }}>保存并重建</Button>
        </>}
        <Divider /><Typography variant="subtitle1">容器操作</Typography><Stack direction="row" sx={{ gap: 1, flexWrap: "wrap" }}>{[["start", "启动"], ["restart", "重启"], ["stop", "停止"], ["remove", "删除容器（保留卷）"]].map(([action, label]) => <Button key={action} color={action === "remove" ? "error" : "primary"} disabled={blocked || protectedContainer} onClick={() => setPending({ action: `container-${action}`, payload: { id: selected.id }, label })}>{label}</Button>)}<Button disabled={blocked || protectedContainer} onClick={() => void run(async () => { const r = await operate("container-logs", { id: selected.id }); setNotice((r.data as { output: string }).output); })}>查看最近日志</Button></Stack>
    </Stack>}
    <Dialog open={disableBackupOpen} onClose={() => !busy && setDisableBackupOpen(false)} fullWidth maxWidth="sm"><DialogTitle>关闭此容器的版本保存？</DialogTitle><DialogContent><Stack spacing={2}>{error && <Alert severity="error">{error}</Alert>}<Typography>{selected?.name} · {host?.name}</Typography><Typography>关闭后，后续操作不再保存此容器的操作前版本；操作失败可能无法回滚。数据库和数据卷始终不在备份范围内。已有版本不会因关闭而立即删除。</Typography></Stack></DialogContent><DialogActions><Button disabled={busy} onClick={() => setDisableBackupOpen(false)}>取消</Button><Button color="error" disabled={blocked} onClick={() => void run(() => saveRetention(true))}>确认关闭版本保存</Button></DialogActions></Dialog>
    <Dialog open={!!pending} onClose={() => !busy && setPending(undefined)} fullWidth maxWidth="sm"><DialogTitle>确认 · {pending?.label}</DialogTitle><DialogContent><Stack spacing={2}>{error && <Alert severity="error">{error}</Alert>}<Typography>{selected?.name} · {host?.name}</Typography></Stack></DialogContent><DialogActions><Button disabled={busy} onClick={() => setPending(undefined)}>取消</Button><Button variant="contained" disabled={blocked} onClick={() => void run(async () => { if (!pending) return; const r = await operate(pending.action, pending.payload, true); const data = r.data as { backup_id?: string; retention_warning?: string }; setPending(undefined); setSelected(undefined); setNotice([data?.backup_id ? `操作完成 · 保留项 ID：${data.backup_id}` : "操作完成", data?.retention_warning].filter(Boolean).join("\n")); await reload(); })}>确认操作</Button></DialogActions></Dialog>
    <Dialog open={auth} onClose={() => !busy && setAuth(false)} fullWidth maxWidth="sm"><DialogTitle>验证高级操作身份</DialogTitle><DialogContent><Stack spacing={2} sx={{ pt: 1 }}>{error && <Alert severity="error">{error}</Alert>}<TextField label="管理员密码" type="password" value={password} onChange={e => setPassword(e.target.value)} /><TextField label="两步验证码" value={otp} onChange={e => setOTP(e.target.value)} /></Stack></DialogContent><DialogActions><Button onClick={() => setAuth(false)}>取消</Button><Button disabled={busy} onClick={() => void run(() => authorize(true))}>通行密钥</Button><Button disabled={busy} onClick={() => void run(() => authorize())}>验证身份</Button></DialogActions></Dialog>
  </Stack>;
}
