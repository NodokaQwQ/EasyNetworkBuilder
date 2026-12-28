import { useCallback, useEffect, useRef, useState } from "react";
import { useLocation } from "react-router-dom";
import { Alert, Box, Button, Card, CardActionArea, CardContent, Chip, CircularProgress, Dialog, DialogActions, DialogContent, DialogTitle, InputAdornment, LinearProgress, List, ListItemButton, ListItemText, MenuItem, Paper, Stack, Tab, Tabs, TextField, Typography } from "@mui/material";
import AdminPageTitle from "@/components/admin/AdminPageTitle";
import Flag from "@/components/Flag";
import { getRegionCode } from "@/utils/regionHelper";
import { materialSymbol } from "@/theme/MaterialSymbol";
import { useRPC2Call } from "@/contexts/RPC2Context";
import { createRandomId } from "@/utils/randomId";
import { confirmAdminPasskey } from "@/utils/webauthn";
import { bytes, imageParts, portBindings, portRows, type PortRow } from "./containerUtils";
import { sourceDiff, type ConfigFile, type Container, type NginxAction, type NginxConfigOperation, type NginxConfigResult, type NginxProxy, type NginxProxyOperation, type NginxResult, type Preview } from "./types";
import { nginxGrantLive, requestNginxGrant, withNginxGrant } from "./nginxGrant";
import ContainerManager from "./ContainerManager";
import CommunityApps from "./CommunityApps";
import NginxManager from "./NginxManager";
import { nginxActionLabels } from "./messages";
import { containerStateLabel } from "@/utils/operationLabels";

const ArrowBackIcon = materialSymbol("ArrowBack");
const ArrowForwardIcon = materialSymbol("ArrowForward");
const ChevronRightIcon = materialSymbol("ChevronRight");
const RefreshIcon = materialSymbol("Refresh");
const SearchIcon = materialSymbol("Search");
const DnsIcon = materialSymbol("Dns");
const LayersIcon = materialSymbol("Layers");
const SaveIcon = materialSymbol("Save");
const LockIcon = materialSymbol("Lock");
const HistoryIcon = materialSymbol("History");
const TuneIcon = materialSymbol("Tune");
const EditIcon = materialSymbol("Edit");
const AddIcon = materialSymbol("Add");
const DeleteIcon = materialSymbol("Delete");
const PlayArrowIcon = materialSymbol("PlayArrow");
const StopIcon = materialSymbol("Stop");
const DescriptionIcon = materialSymbol("Description");
const CheckCircleIcon = materialSymbol("CheckCircle");
const VpnKeyIcon = materialSymbol("VpnKey");
const TerminalIcon = materialSymbol("Terminal");

type Host = { id: string; name: string; address: string; region?: string; virtual_ip?: string; profile_id?: string };

function hostTitle(host: Host) {
  return host.name || host.address || host.virtual_ip || host.id;
}

function hostAddresses(host: Host) {
  const title = hostTitle(host);
  return [
    host.address && host.address !== title && host.address,
    host.virtual_ip && host.virtual_ip !== title && host.virtual_ip !== host.address && `内网 ${host.virtual_ip}`,
  ].filter(Boolean).join("\n");
}
type Result = { data: unknown; notes?: Record<string, string>; retention?: Record<string, number>; protected_ids?: string[]; next_grant?: string; error?: string; community_unsupported_version?: string };
type PendingNginx =
  | { nginx: NginxAction | NginxProxyOperation; onSites?: (sites: NginxProxy[]) => void; label: string }
  | { config: NginxConfigOperation; complete: (result: NginxConfigResult) => void; label: string };
type PendingOperation = PendingNginx | { action: string; payload: Record<string, unknown>; label: string };

const sectionCardSx = {
  p: { xs: 2, md: 3 },
  borderRadius: "16px",
  bgcolor: "background.paper",
} as const;

const subPanelSx = {
  p: 2,
  borderRadius: "12px",
  bgcolor: "var(--md-sys-color-surface-container-low)",
  border: "1px solid",
  borderColor: "divider",
} as const;

const codeBlockSx = {
  p: 2,
  m: 0,
  borderRadius: "12px",
  border: "1px solid",
  borderColor: "divider",
  bgcolor: "var(--md-sys-color-surface-container-low)",
  fontFamily: "var(--font-mono)",
  fontSize: 12.5,
  lineHeight: 1.65,
  overflow: "auto",
  whiteSpace: "pre-wrap",
  overflowWrap: "anywhere",
} as const;

const monoInputSx = {
  "& input, & textarea": { fontFamily: "var(--font-mono)", fontSize: 13, lineHeight: 1.65 },
};

function containerStateColor(state: string): "success" | "warning" | "default" {
  if (state === "running") return "success";
  if (state === "paused" || state === "restarting") return "warning";
  return "default";
}

export default function ServiceManagement() {
  const { call, callViaHTTP } = useRPC2Call();
  const { pathname } = useLocation();
  const wasActiveRoute = useRef(pathname.startsWith("/admin/services"));
  const [nodes, setNodes] = useState<Host[]>([]), [sshHosts, setSSHHosts] = useState<Host[]>([]);
  const [nodeID, setNodeID] = useState(""), [sshID, setSSHID] = useState("");
  const [unsupportedVersion, setUnsupportedVersion] = useState<string>();
  const [rows, setRows] = useState<Container[]>([]), [notes, setNotes] = useState<Record<string, string>>({});
  const [query, setQuery] = useState(""), [tab, setTab] = useState(0), [busy, setBusy] = useState(false), [loading, setLoading] = useState(false);
  const [error, setError] = useState(""), [notice, setNotice] = useState(""), [updated, setUpdated] = useState("");
  const [selected, setSelected] = useState<Container>(), [note, setNote] = useState("");
  const [command, setCommand] = useState<string[]>([]), [ports, setPorts] = useState<PortRow[]>([]), [networks, setNetworks] = useState("");
  const [composeImage, setComposeImage] = useState("");
  const [retention, setRetention] = useState<Record<string, number>>({}), [retentionCount, setRetentionCount] = useState("1"), [disableBackupOpen, setDisableBackupOpen] = useState(false);
  const formBaseline = useRef<Record<string, string>>({});
  const [preview, setPreview] = useState<Preview>(), [files, setFiles] = useState<ConfigFile[]>([]), [validated, setValidated] = useState(false);
  const [pending, setPending] = useState<PendingOperation>();
  const queuedPending = useRef<PendingOperation | undefined>(undefined);
  const [auth, setAuth] = useState(false), [password, setPassword] = useState(""), [otp, setOTP] = useState("");
  const [nginxRefresh, setNginxRefresh] = useState(0);
  const showContainers = tab !== 2;
  const hosts = showContainers ? nodes : sshHosts;
  const hostID = showContainers ? nodeID : sshID;
  const host = hosts.find(h => h.id === hostID);
  const profileID = showContainers ? host?.profile_id : undefined;
  const title = host ? hostTitle(host) : "选择服务器";
  const addresses = host ? hostAddresses(host) : "";
  const identity = [title, addresses.replace("\n", " · ")].filter(Boolean).join(" · ");
  const serverList = useRef<HTMLUListElement>(null);
  useEffect(() => {
    const list = serverList.current;
    const item = list?.querySelector<HTMLElement>('[aria-current="true"]');
    if (!list || !item || list.scrollWidth <= list.clientWidth) return;
    const { left, right } = item.getBoundingClientRect();
    const bounds = list.getBoundingClientRect();
    if (left < bounds.left || right > bounds.right) {
      list.scrollLeft += (left + right - bounds.left - bounds.right) / 2;
    }
  }, [hostID, selected]);
  function changeTab(next: number) {
    if (next === 2 && profileID && sshHosts.some(h => h.id === profileID)) setSSHID(profileID);
    if (tab === 2 && next !== 2) {
      const linked = sshID && nodes.find(n => n.profile_id === sshID);
      if (linked) setNodeID(linked.id);
    }
    setTab(next); setNotice(""); setError("");
  }
  const containersVisible = useRef(showContainers);
  const grant = useRef(""), pageID = useRef(createRandomId()), currentHost = useRef(hostID), active = useRef(""), paused = useRef(false);
  const nginxGrant = useRef({ current: "", expiresAt: 0 }).current;
  containersVisible.current = showContainers;
  currentHost.current = hostID;
  paused.current = busy || !!selected;

  const operate = useCallback(async (action: string, payload: Record<string, unknown> = {}, confirmed = false): Promise<Result> => {
    if (!profileID || !hostID) throw Error("此节点尚未关联唯一的虚拟内网设备");
    // One HTTP attempt, never replay a mutation via WebSocket.
    const response = await fetch("/api/rpc2", { method: "POST", credentials: "same-origin", headers: { "Content-Type": "application/json" }, signal: AbortSignal.timeout(200000), body: JSON.stringify({ jsonrpc: "2.0", id: createRandomId(), method: "admin:containers.operation", params: { profile_id: profileID, node_uuid: hostID, action, payload, confirmed, grant: grant.current, page_id: pageID.current } }) });
    const data = await response.json(); const result = data.result as Result | undefined;
    if (result?.next_grant) grant.current = result.next_grant;
    if (result?.error === "enable host container management in Virtual Network → Permissions & host management") {
      throw Error("此节点尚未开启宿主机容器管理权限");
    }
    if (!response.ok || data.error || !result || result.error) throw Error(data.error?.message || result?.error || `HTTP ${response.status}`);
    if ((result.data as { failed?: boolean })?.failed) throw Error("配置应用失败；请检查宿主机、操作前版本和容器实际状态，不要盲目重试");
    const warning = (result.data as { retention_warning?: string })?.retention_warning;
    if (warning) setNotice(warning);
    return result;
  }, [hostID, profileID]);

  const reload = useCallback(async () => {
    if (!profileID || !hostID || active.current === hostID) return;
    active.current = hostID; setLoading(true);
    try {
      const result = await operate("inventory");
      if (currentHost.current !== hostID) return;
      setUnsupportedVersion(result.community_unsupported_version);
      setRows(result.data as Container[]); setNotes(result.notes || {}); setRetention(result.retention || {}); setUpdated(new Date().toLocaleTimeString());
      if (containersVisible.current) setError("");
    } catch (e) { if (currentHost.current === hostID && containersVisible.current) setError(e instanceof Error ? e.message : String(e)); }
    finally { if (active.current === hostID) active.current = ""; if (currentHost.current === hostID) setLoading(false); }
  }, [hostID, profileID, operate]);

  const refreshHostsRef = useRef<() => Promise<void>>(() => Promise.resolve());
  useEffect(() => {
    let live = true, fetching = false;
    const refreshHosts = async () => {
      if (fetching || document.visibilityState !== "visible") return;
      fetching = true;
      try {
        const data = await call("admin:services.list", {});
        if (!live) return;
        const next: Host[] = data.nodes || [];
        const ssh: Host[] = data.hosts || [];
        setNodes(next); setSSHHosts(ssh);
        setNodeID(id => next.some(h => h.id === id) ? id : next.find(h => h.profile_id)?.id || next[0]?.id || "");
        setSSHID(id => ssh.some(h => h.id === id) ? id : ssh[0]?.id || "");
      } catch (e) { if (live) setError(String(e)); }
      finally { fetching = false; }
    };
    refreshHostsRef.current = refreshHosts;
    void refreshHosts();
    window.addEventListener("focus", refreshHosts);
    document.addEventListener("visibilitychange", refreshHosts);
    return () => {
      live = false;
      window.removeEventListener("focus", refreshHosts);
      document.removeEventListener("visibilitychange", refreshHosts);
    };
  }, [call]);
  useEffect(() => {
    const isActive = pathname.startsWith("/admin/services");
    if (isActive && !wasActiveRoute.current) {
      void refreshHostsRef.current();
    }
    wasActiveRoute.current = isActive;
  }, [pathname]);
  useEffect(() => { setLoading(false); setRows([]); setUnsupportedVersion(undefined); setNotes({}); setSelected(undefined); setPending(undefined); setAuth(false); queuedPending.current = undefined; setPreview(undefined); setUpdated(""); setError(""); setNotice(""); }, [hostID, profileID]);
  useEffect(() => {
    if (!showContainers) return;
    void reload();
    const timer = window.setInterval(() => { if (document.visibilityState === "visible" && !paused.current) void reload(); }, 15000);
    return () => window.clearInterval(timer);
  }, [reload, showContainers]);
  useEffect(() => () => {
    for (const token of [grant.current, nginxGrant.current]) {
      if (token) void fetch("/api/admin/client/remote/revoke", { method: "POST", credentials: "same-origin", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ grant: token }), keepalive: true }).catch(() => {});
    }
  }, [nginxGrant]);

  async function run(fn: () => Promise<void>) { setBusy(true); setError(""); try { await fn(); } catch (e) { setError(String(e)); } finally { setBusy(false); } }
  function open(c: Container) { formBaseline.current = {}; queuedPending.current = undefined; setSelected(c); setNote(notes[c.id] || ""); setRetentionCount(String(retention[c.id] ?? 1)); setCommand(c.command || []); setPorts(portRows(c)); setNetworks(Object.keys(c.networks || {}).join("\n")); setComposeImage(c.image); setPreview(undefined); setFiles([]); setValidated(false); setNotice(""); }
  async function saveRetention(disableConfirmed = false) {
    if (!selected) return;
    const count = Number(retentionCount);
    if (!retentionCount.trim() || !Number.isInteger(count) || count < 0 || count > 100) throw Error("请输入 0–100 的整数");
    await operate("metadata", { id: selected.id, backup_retention: count, disable_backup_confirmed: disableConfirmed }, true);
    setRetention(r => ({ ...r, [selected.id]: count })); setDisableBackupOpen(false); setNotice("此容器的版本保留数量已保存");
  }
  function backToServices() { queuedPending.current = undefined; setSelected(undefined); setNotice(""); setError(""); void reload(); }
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
  const blocked = busy || (showContainers && loading), protectedContainer = !!selected?.protected;

  const configurationForm = (
    <Stack spacing={2}>
      <Box sx={subPanelSx}>
        <Stack spacing={1.5}>
          <Box>
            <Typography variant="subtitle2" sx={{ fontWeight: 600 }}>启动命令</Typography>
            <Typography variant="caption" color="text.secondary">按顺序填写程序和参数；不自动套 shell。空格是参数的一部分。</Typography>
          </Box>
          {command.map((arg, i) => (
            <Stack direction="row" spacing={1} key={i} sx={{ alignItems: "center" }}>
              <TextField fullWidth size="small" label={i === 0 ? "程序 / 第一个参数" : `参数 ${i}`} value={arg} disabled={protectedContainer || blocked} sx={monoInputSx} slotProps={{ inputLabel: { shrink: true } }} onChange={e => { setCommand(a => a.map((v, n) => n === i ? e.target.value : v)); setValidated(false); }} />
              <Button size="small" variant="text" color="error" sx={{ minWidth: 64, flexShrink: 0 }} disabled={protectedContainer || blocked} onClick={() => { setCommand(a => a.filter((_, n) => n !== i)); setValidated(false); }}>移除</Button>
            </Stack>
          ))}
          <Button size="small" variant="outlined" startIcon={<AddIcon />} sx={{ alignSelf: "flex-start" }} disabled={protectedContainer || blocked} onClick={() => { setCommand(a => [...a, ""]); setValidated(false); }}>添加命令参数</Button>
        </Stack>
      </Box>

      <Box sx={subPanelSx}>
        <Stack spacing={1.5}>
          <Typography variant="subtitle2" sx={{ fontWeight: 600 }}>端口映射</Typography>
          {ports.map((p, i) => (
            <Box key={i} sx={{ display: "grid", gridTemplateColumns: { xs: "1fr 1fr", sm: "1fr 1fr 1.5fr 104px auto" }, gap: 1, alignItems: "center" }}>
              {(["host", "container", "ip", "protocol"] as const).map(key => (
                <TextField key={key} size="small" select={key === "protocol"} label={{ host: "宿主机端口", container: "容器端口", ip: "绑定 IP（空为全部）", protocol: "协议" }[key]} value={p[key]} disabled={protectedContainer || blocked} sx={key === "protocol" ? undefined : monoInputSx} slotProps={{ inputLabel: { shrink: true } }} onChange={e => { setPorts(a => a.map((v, n) => n === i ? { ...v, [key]: e.target.value } : v)); setValidated(false); }}>
                  {key === "protocol" ? ["tcp", "udp", "sctp"].map(v => <MenuItem key={v} value={v}>{v.toUpperCase()}</MenuItem>) : null}
                </TextField>
              ))}
              <Button size="small" variant="text" color="error" disabled={protectedContainer || blocked} onClick={() => { setPorts(a => a.filter((_, n) => n !== i)); setValidated(false); }}>移除</Button>
            </Box>
          ))}
          <Button size="small" variant="outlined" startIcon={<AddIcon />} sx={{ alignSelf: "flex-start" }} disabled={protectedContainer || blocked} onClick={() => { setPorts(a => [...a, { host: "8080", container: "80", ip: "127.0.0.1", protocol: "tcp" }]); setValidated(false); }}>添加端口映射</Button>
        </Stack>
      </Box>

      <Box sx={subPanelSx}>
        <TextField size="small" fullWidth label="网络（每行一个已有网络名）" multiline minRows={2} value={networks} disabled={protectedContainer || blocked} sx={monoInputSx} slotProps={{ inputLabel: { shrink: true } }} onChange={e => { setNetworks(e.target.value); setValidated(false); }} />
      </Box>
    </Stack>
  );

  async function authorize(passkey = false) {
    const operation = queuedPending.current;
    const credentials = passkey ? await confirmAdminPasskey() : { password, otp }; setPassword(""); setOTP("");
    if (operation && !("action" in operation)) {
      if (!await requestNginxGrant(nginxGrant, pageID.current, credentials)) throw Error("身份验证失败");
    } else {
      const response = await fetch("/api/admin/client/remote/authorize", { method: "POST", credentials: "same-origin", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ ...credentials, scope: "remote", page_id: pageID.current }) });
      const data = await response.json(); if (!response.ok || !data.data?.grant) throw Error(data.message || "身份验证失败");
      grant.current = data.data.grant;
    }
    setAuth(false);
    if (operation && operation === queuedPending.current) {
      setPending(operation);
      queuedPending.current = undefined;
    }
  }
  function closeAuth() {
    if (busy) return;
    setAuth(false);
    queuedPending.current = undefined;
  }
  function queueNginx(operation: PendingNginx) {
    setNotice("");
    void run(async () => {
      const authorized = await requestNginxGrant(nginxGrant, pageID.current);
      if (hostID !== currentHost.current) return;
      if (authorized) setPending(operation);
      else {
        queuedPending.current = operation;
        setAuth(true);
      }
    });
  }
  function confirmNginx(nginx: NginxAction | NginxProxyOperation, onSites?: (sites: NginxProxy[]) => void) {
    if (typeof nginx !== "string" && nginx.profile_id !== currentHost.current) return;
    const labels = { "proxy-list": "读取反向代理站点", "proxy-save": "应用反向代理", "proxy-remove": "删除反向代理" };
    const label = typeof nginx === "string" ? nginxActionLabels[nginx] : labels[nginx.action];
    queueNginx({ nginx, label, onSites });
  }
  function confirmConfig(config: NginxConfigOperation, complete: (result: NginxConfigResult) => void) {
    if (config.profile_id !== currentHost.current) return;
    const labels = { sync: "同步现有 Nginx 配置", read: "读取 Nginx 源码", save: "应用 Nginx 配置", schedule: "保存定期同步设置" };
    queueNginx({ config, complete, label: labels[config.action] });
  }
  async function applyPending(operation: PendingOperation) {
    if (!("action" in operation) && !nginxGrantLive(nginxGrant)) {
      setPending(undefined);
      queuedPending.current = operation;
      setAuth(true);
      return;
    }
    if ("config" in operation) {
      setPending(undefined);
      if (operation.config.profile_id !== hostID) throw Error("所选服务器已变化，请重新确认操作");
      const result = await withNginxGrant(nginxGrant, pageID.current, auth =>
        callViaHTTP<unknown, NginxConfigResult>("admin:services.nginx_config", { ...operation.config, ...auth }, { timeout: 100_000 }));
      operation.complete(result);
      if (result.error) throw Error(result.error);
      if (operation.config.action !== "read") setNotice(`${operation.label}成功`);
      return;
    }
    if ("nginx" in operation) {
      setPending(undefined);
      const proxy = typeof operation.nginx !== "string";
      const input = typeof operation.nginx === "string" ? { action: operation.nginx } : operation.nginx;
      if ("profile_id" in input && input.profile_id !== hostID) throw Error("所选服务器已变化，请重新确认操作");
      try {
        const result = await withNginxGrant(nginxGrant, pageID.current, auth =>
          callViaHTTP<unknown, NginxResult>("admin:services.nginx", { ...input, profile_id: hostID, ...auth }, { timeout: proxy ? 70_000 : 40_000 }));
        if (result.error) throw Error(result.error);
        operation.onSites?.(result.sites ?? []);
        if (operation.nginx !== "install") setNotice([`${operation.label}成功`, result.warning].filter(Boolean).join("\n"));
      } finally {
        if (input.action !== "proxy-list") setNginxRefresh(n => n + 1);
      }
      return;
    }
    const r = await operate(operation.action, operation.payload, true);
    const data = r.data as { backup_id?: string; retention_warning?: string };
    setPending(undefined);
    setSelected(undefined);
    setNotice([data?.backup_id ? `操作完成 · 保留项 ID：${data.backup_id}` : "操作完成", data?.retention_warning].filter(Boolean).join("\n"));
    await reload();
  }
  const filtered = rows.filter(c => `${notes[c.id] || ""} ${c.name} ${c.image}`.toLowerCase().includes(query.toLowerCase()));
  const diffText = preview ? sourceDiff(preview.files, files) : "";

  return <Stack spacing={2.5} sx={{ minWidth: 0 }}>
    {!selected ? <>
      <AdminPageTitle description="选择服务器，点击容器卡片查看状态、编辑配置或执行操作。">容器与服务</AdminPageTitle>
      <Box sx={{ display: "grid", gridTemplateColumns: { xs: "minmax(0, 1fr)", md: "280px minmax(0, 1fr)" }, gap: 2.5, alignItems: "start" }}>
        <Paper component="aside" variant="outlined" sx={{ borderRadius: "16px", bgcolor: "background.paper", overflow: "hidden", position: { md: "sticky" }, top: 16 }}>
          <Stack direction="row" spacing={1} sx={{ px: 2, py: 1.5, alignItems: "center", justifyContent: "space-between", borderBottom: "1px solid", borderColor: "divider" }}>
            <Stack direction="row" spacing={1} sx={{ alignItems: "center" }}>
              <DnsIcon sx={{ fontSize: 18, color: "primary.main" }} />
              <Typography variant="subtitle2" sx={{ fontWeight: 700 }}>服务器</Typography>
            </Stack>
            <Chip size="small" color="secondary" className="enb-mono" label={hosts.length} />
          </Stack>
          <List
            ref={serverList}
            aria-label="服务器快速切换"
            disablePadding
            sx={{
              p: 1,
              display: "flex",
              flexDirection: { xs: "row", md: "column" },
              gap: 0.5,
              overflowX: { xs: "auto", md: "visible" },
              maxHeight: { md: "calc(100vh - 180px)" },
              overflowY: { md: "auto" },
            }}
          >
            {hosts.map(h => {
              const isSelected = h.id === hostID;
              const region = getRegionCode(h.region);
              const details = hostAddresses(h);
              return (
                <ListItemButton
                  key={h.id}
                  selected={isSelected}
                  aria-current={isSelected ? "true" : undefined}
                  disabled={blocked}
                  onClick={() => { if (showContainers) setNodeID(h.id); else setSSHID(h.id); }}
                  sx={{
                    borderRadius: "12px",
                    width: { xs: 230, md: "100%" }, minWidth: 0,
                    px: 1.25,
                    py: 1,
                    gap: 1.25,
                    alignItems: "center",
                    flexShrink: 0,
                  }}
                >
                  <Box
                    sx={{
                      width: 34,
                      height: 34,
                      borderRadius: "8px",
                      display: "flex",
                      alignItems: "center",
                      justifyContent: "center",
                      flexShrink: 0,
                      bgcolor: isSelected ? "var(--md-sys-color-primary-container)" : "var(--md-sys-color-surface-container-low)",
                      color: isSelected ? "var(--md-sys-color-on-primary-container)" : "text.secondary",
                      transition: "background-color 150ms cubic-bezier(0.2, 0, 0, 1), color 150ms cubic-bezier(0.2, 0, 0, 1)",
                    }}
                  >
                    {region !== "UN" && region !== "ZZ" ? <Flag flag={region} width={24} height={18} /> : <DnsIcon filled={isSelected} sx={{ fontSize: 18 }} />}
                  </Box>
                  <ListItemText
                    primary={hostTitle(h)}
                    secondary={details || undefined}
                    sx={{ my: 0, minWidth: 0 }}
                    slotProps={{
                      primary: { className: h.name ? undefined : "enb-mono", sx: { fontWeight: isSelected ? 700 : 500, fontSize: 13.5, lineHeight: 1.35, overflowWrap: "anywhere" } },
                      secondary: { className: "enb-mono", sx: { whiteSpace: "pre-line", fontSize: 12, lineHeight: 1.5, overflowWrap: "anywhere" } },
                    }}
                  />
                  {isSelected && <ChevronRightIcon sx={{ fontSize: 18, flexShrink: 0, opacity: 0.72, display: { xs: "none", md: "block" } }} />}
                </ListItemButton>
              );
            })}
          </List>
          {!hosts.length && <Typography variant="body2" color="text.secondary" sx={{ px: 2, py: 2 }}>{showContainers ? "暂无服务器节点" : "暂无 SSH 主机"}</Typography>}
        </Paper>

        <Stack spacing={2} sx={{ minWidth: 0 }}>
          {busy && <LinearProgress sx={{ borderRadius: "9999px" }} />}
          {error && <Alert severity="error">{error}{showContainers && updated && "（保留上次清单，当前状态可能已过期）"}</Alert>}
          {notice && <Alert severity="info" sx={{ whiteSpace: "pre-wrap", overflowWrap: "anywhere" }}>{notice}</Alert>}
          <Stack direction="row" sx={{ alignItems: "center", flexWrap: "wrap", gap: 1 }}>
            <Box sx={{ flex: "1 1 180px", minWidth: 0, overflowWrap: "anywhere" }}>
              <Typography variant="h6" sx={{ fontWeight: 700 }}>{title}</Typography>
              {addresses && <Typography variant="body2" className="enb-mono" color="text.secondary">{addresses.replace("\n", " · ")}</Typography>}
            </Box>
            {showContainers && profileID && <>
              <Chip size="small" color="secondary" className="enb-mono" label={`${rows.length} 个容器`} />
              <Button size="small" variant="outlined" startIcon={<RefreshIcon />} disabled={blocked || !hostID} onClick={() => void reload()}>
                {loading ? "正在读取…" : "刷新"}
              </Button>
            </>}
          </Stack>
          <Box sx={{ borderBottom: "1px solid", borderColor: "divider" }}>
            <Tabs value={tab} variant="scrollable" scrollButtons="auto" onChange={(_, v) => changeTab(v)}>
              <Tab label="容器" disabled={busy} />
              <Tab label="部署与资源" disabled={busy} />
              <Tab label="本机 Nginx" disabled={busy} />
            </Tabs>
          </Box>

          {showContainers && host && !profileID && <Alert severity="info">此节点尚未关联唯一的虚拟内网设备，容器管理不可用。</Alert>}
          {tab === 0 && profileID && <>
            <Stack spacing={1}>
              <TextField
                size="small"
                fullWidth
                placeholder="搜索备注、容器名或镜像"
                aria-label="搜索备注、容器名或镜像"
                value={query}
                onChange={e => setQuery(e.target.value)}
                slotProps={{
                  input: {
                    startAdornment: (
                      <InputAdornment position="start">
                        <SearchIcon sx={{ fontSize: 18, color: "text.secondary" }} />
                      </InputAdornment>
                    ),
                    sx: { borderRadius: "9999px", bgcolor: "background.paper" },
                  },
                }}
              />
              <Typography variant="caption" color="text.secondary">
                通过 Node 读取 · {updated ? <>更新于 <span className="enb-mono">{updated}</span>，每 15 秒刷新</> : "等待容器清单"} · 磁盘仅含容器可写层，不含镜像及数据卷；— 表示未采集。
              </Typography>
            </Stack>

            <Box sx={{ display: "grid", gridTemplateColumns: { xs: "minmax(0, 1fr)", lg: "repeat(2, minmax(0, 1fr))", xl: "repeat(3, minmax(0, 1fr))" }, gap: 2 }}>
              {filtered.map(c => {
                const image = imageParts(c.image);
                return (
                  <Card
                    key={c.id}
                    variant="outlined"
                    sx={{
                      borderRadius: "16px",
                      bgcolor: "background.paper",
                      transition: "border-color 150ms cubic-bezier(0.2, 0, 0, 1), background-color 150ms cubic-bezier(0.2, 0, 0, 1), box-shadow 150ms cubic-bezier(0.2, 0, 0, 1)",
                      "&:hover": {
                        borderColor: "var(--md-sys-color-primary)",
                        boxShadow: "var(--md-sys-elevation-1)",
                      },
                    }}
                  >
                    <CardActionArea onClick={() => open(c)} aria-label={`管理 ${notes[c.id] || c.name}`} sx={{ height: "100%", display: "flex", flexDirection: "column", alignItems: "stretch" }}>
                      <CardContent sx={{ flex: 1, display: "flex", flexDirection: "column", gap: 1.5, p: 2.25 }}>
                        <Stack direction="row" sx={{ gap: 1, alignItems: "flex-start", justifyContent: "space-between" }}>
                          <Typography variant="subtitle1" sx={{ flex: 1, fontWeight: 700, overflowWrap: "anywhere", lineHeight: 1.35 }}>
                            {notes[c.id] || c.name}
                          </Typography>
                          <Chip size="small" color={containerStateColor(c.state)} label={containerStateLabel(c.state)} sx={{ flexShrink: 0 }} />
                        </Stack>

                        <Stack spacing={0.35}>
                          <Typography variant="caption" color="text.secondary" sx={{ overflowWrap: "anywhere" }}>
                            容器名 · <span className="enb-mono">{c.name}</span>
                          </Typography>
                          <Typography variant="caption" color="text.secondary" sx={{ overflowWrap: "anywhere" }}>
                            镜像 · <span className="enb-mono">{image.name}</span>
                          </Typography>
                        </Stack>

                        <Stack direction="row" sx={{ gap: 0.75, flexWrap: "wrap" }}>
                          <Chip size="small" variant="outlined" className="enb-mono" label={`版本 · ${image.tag}`} />
                          {c.protected && <Chip size="small" color="warning" label={c.forced_protected ? "强制保护" : "已保护"} />}
                          {c.project && <Chip size="small" color="secondary" label="Compose" />}
                        </Stack>

                        <Box sx={{ display: "grid", gridTemplateColumns: "repeat(3, minmax(0, 1fr))", gap: 1, p: 1.25, borderRadius: "12px", bgcolor: "var(--md-sys-color-surface-container-low)", border: "1px solid", borderColor: "divider", mt: "auto" }}>
                          {([
                            ["CPU", c.metrics?.cpu != null ? `${c.metrics.cpu.toFixed(1)}%` : "—"],
                            ["内存", bytes(c.metrics?.memory)],
                            ["磁盘", bytes(c.size_rw)],
                          ] as const).map(([label, value]) => (
                            <Box key={label} sx={{ minWidth: 0 }}>
                              <Typography variant="caption" color="text.secondary" sx={{ display: "block", fontSize: 11.5 }}>{label}</Typography>
                              <Typography variant="body2" className="enb-mono" sx={{ fontWeight: 600, fontSize: 13 }}>{value}</Typography>
                            </Box>
                          ))}
                        </Box>

                        <Stack direction="row" sx={{ alignItems: "center", justifyContent: "space-between", gap: 1 }}>
                          <Typography variant="caption" color="text.secondary">
                            {c.health !== "none" && c.health ? <>健康 · <span className="enb-mono">{c.health}</span></> : "配置与操作"}
                          </Typography>
                          <Stack direction="row" spacing={0.5} sx={{ alignItems: "center", color: "primary.main" }}>
                            <Typography variant="caption" sx={{ fontWeight: 600, color: "inherit" }}>查看详情</Typography>
                            <ArrowForwardIcon sx={{ fontSize: 15 }} />
                          </Stack>
                        </Stack>
                      </CardContent>
                    </CardActionArea>
                  </Card>
                );
              })}
            </Box>

            {loading && !filtered.length && (
              <Paper variant="outlined" sx={{ p: 4, textAlign: "center", borderRadius: "16px", bgcolor: "background.paper" }}>
                <Stack spacing={1.25} sx={{ alignItems: "center" }}>
                  <CircularProgress size={24} />
                  <Typography variant="body2" color="text.secondary">正在读取容器清单…</Typography>
                </Stack>
              </Paper>
            )}

            {!filtered.length && !loading && !error && (
              <Paper variant="outlined" sx={{ p: 4, textAlign: "center", borderRadius: "16px", bgcolor: "background.paper" }}>
                <Stack spacing={1} sx={{ alignItems: "center" }}>
                  <LayersIcon sx={{ fontSize: 32, color: "text.secondary" }} />
                  <Typography variant="body2" color="text.secondary">{query.trim() ? "没有匹配的容器，请清空搜索重试。" : hostID ? "此服务器暂无容器。" : "请先选择服务器。"}</Typography>
                  {query.trim() && <Button onClick={() => setQuery("")}>清空搜索</Button>}
                </Stack>
              </Paper>
            )}
          </>}

          {tab === 1 && profileID && (
            <ContainerManager
              resourcesOnly
              key={hostID}
              rows={rows}
              disabled={blocked || !hostID}
              refresh={reload}
              community={
                <CommunityApps
                  unsupportedVersion={unsupportedVersion}
                  host={identity}
                  rows={rows}
                  disabled={blocked || !hostID}
                  authorized={!!grant.current}
                  onAuthorize={() => { setError(""); setAuth(true); }}
                  onDeploy={async payload => {
                    setBusy(true);
                    setNotice("");
                    try {
                      await operate("community-deploy", payload, true);
                      setNotice(`项目 ${payload.project} 部署成功 · ${title} · ${payload.bind}:${payload.port}`);
                      await reload();
                    } finally {
                      setBusy(false);
                    }
                  }}
                />
              }
              headerAction={
                <Button size="small" variant="outlined" startIcon={<VpnKeyIcon />} onClick={() => setAuth(true)}>
                  验证高级操作身份
                </Button>
              }
              operate={async (action, payload, confirmed) => { setBusy(true); try { const result = await operate(action, payload, confirmed); return result.data; } finally { setBusy(false); } }}
            />
          )}
          {tab === 2 && (hostID ? (
            <NginxManager key={hostID} hostID={hostID} busy={busy} refresh={nginxRefresh} onAction={confirmNginx} onConfig={confirmConfig} />
          ) : <Alert severity="info">请先在虚拟内网配置服务器的 SSH 连接。</Alert>)}
        </Stack>
      </Box>
    </> : <Stack component="section" aria-label="容器详情" spacing={2.5} sx={{ minWidth: 0 }}>
      <Button variant="outlined" size="small" startIcon={<ArrowBackIcon />} disabled={busy} onClick={backToServices} sx={{ alignSelf: "flex-start" }}>返回容器与服务</Button>

      <Stack spacing={1}>
        <AdminPageTitle description={`服务器 · ${identity}`}>{notes[selected.id] || selected.name} · 容器详情</AdminPageTitle>
        <Stack direction="row" sx={{ gap: 1, flexWrap: "wrap", alignItems: "center" }}>
          <Chip size="small" variant="outlined" className="enb-mono" label={selected.name} />
          <Chip size="small" variant="outlined" className="enb-mono" label={selected.image} />
          <Chip size="small" color={containerStateColor(selected.state)} label={containerStateLabel(selected.state)} />
          {protectedContainer && <Chip size="small" color="warning" label={selected.forced_protected ? "强制保护 · 不可解除" : "用户保护 · 解除需验证身份"} />}
          {selected.project && <Chip size="small" color="secondary" label={`Compose · ${selected.project}`} />}
        </Stack>
      </Stack>

      {busy && <LinearProgress sx={{ borderRadius: "9999px" }} />}
      {error && <Alert severity="error">{error}</Alert>}
      {notice && <Alert severity="info" sx={{ whiteSpace: "pre-wrap", overflowWrap: "anywhere", fontFamily: notice.includes("\n") ? "var(--font-mono)" : undefined, fontSize: notice.includes("\n") ? 12.5 : undefined }}>{notice}</Alert>}

      <Paper variant="outlined" sx={sectionCardSx}>
        <Stack spacing={2}>
          <Stack direction="row" spacing={1} sx={{ alignItems: "center" }}>
            <LayersIcon sx={{ fontSize: 20, color: "primary.main" }} />
            <Typography variant="h6" sx={{ fontWeight: 700 }}>备注与保护</Typography>
          </Stack>
          {protectedContainer && (
            <Typography variant="body2" color="text.secondary">
              {selected.forced_protected ? "强制保护 · 不可解除" : "用户保护 · 解除需验证身份"} · {selected.protected}
            </Typography>
          )}
          <Stack direction={{ xs: "column", sm: "row" }} spacing={1.25} sx={{ alignItems: { sm: "center" } }}>
            <TextField size="small" fullWidth label="自定义备注名" value={note} onChange={e => setNote(e.target.value)} slotProps={{ inputLabel: { shrink: true } }} />
            <Stack direction="row" spacing={1} sx={{ flexShrink: 0, flexWrap: "wrap" }}>
              <Button variant="contained" startIcon={<SaveIcon />} disabled={blocked} onClick={() => void run(async () => { await operate("metadata", { id: selected.id, note }, true); setNotes(n => ({ ...n, [selected.id]: note })); setNotice("备注已保存"); })}>保存备注</Button>
              <Button variant="outlined" startIcon={<LockIcon />} disabled={blocked || selected.forced_protected} color={protectedContainer ? "warning" : "primary"} onClick={() => { const nextPending = { action: "metadata", payload: { id: selected.id, protected: !protectedContainer }, label: protectedContainer ? "解除用户保护（需验证身份）" : "保护这个容器" }; if (protectedContainer && !grant.current) { setError(""); queuedPending.current = nextPending; setAuth(true); } else { setPending(nextPending); } }}>{protectedContainer ? "解除用户保护" : "开启保护"}</Button>
            </Stack>
          </Stack>
        </Stack>
      </Paper>

      <Paper variant="outlined" sx={sectionCardSx}>
        <Stack spacing={1.75}>
          <Stack direction="row" spacing={1} sx={{ alignItems: "center" }}>
            <HistoryIcon sx={{ fontSize: 20, color: "primary.main" }} />
            <Typography variant="h6" sx={{ fontWeight: 700 }}>版本保留</Typography>
          </Stack>
          <Typography variant="body2" color="text.secondary">保存此容器操作前的配置和镜像。默认 1 份，可设置 0–100；0 表示关闭。数量调整在下次成功变更后清理生效。</Typography>
          <Stack direction={{ xs: "column", sm: "row" }} spacing={1.25} sx={{ alignItems: { sm: "flex-start" } }}>
            <TextField size="small" type="number" label="此容器保留版本数" value={retentionCount} disabled={blocked || protectedContainer} sx={{ width: { xs: "100%", sm: 220 }, ...monoInputSx }} slotProps={{ inputLabel: { shrink: true }, htmlInput: { min: 0, max: 100, step: 1 } }} helperText={`当前策略：保留 ${retention[selected.id] ?? 1} 个版本`} onChange={e => setRetentionCount(e.target.value)} />
            <Button variant="outlined" startIcon={<SaveIcon />} sx={{ mt: { sm: 0.25 } }} disabled={blocked || protectedContainer || !retentionCount.trim() || !Number.isInteger(Number(retentionCount)) || Number(retentionCount) < 0 || Number(retentionCount) > 100} onClick={() => { if (Number(retentionCount) === 0) setDisableBackupOpen(true); else void run(() => saveRetention()); }}>保存版本策略</Button>
          </Stack>
        </Stack>
      </Paper>

      <Paper variant="outlined" sx={sectionCardSx}>
        <Stack spacing={2}>
          <Stack direction="row" spacing={1} sx={{ alignItems: "center", flexWrap: "wrap" }}>
            <TuneIcon sx={{ fontSize: 20, color: "primary.main" }} />
            <Typography variant="h6" sx={{ fontWeight: 700, flex: 1 }}>配置</Typography>
            {selected.project && <Chip size="small" color="secondary" label={`Compose 项目 · ${selected.project}`} />}
          </Stack>
          <Stack direction="row" sx={{ gap: 1, flexWrap: "wrap" }}>
            <Chip size="small" variant="outlined" className="enb-mono" label={`入口命令：${JSON.stringify(selected.entrypoint || [])}`} />
            <Chip size="small" variant="outlined" className="enb-mono" label={`工作目录：${selected.working_dir || "/"}`} />
          </Stack>

          {selected.project ? <>
            <Typography component="pre" variant="body2" sx={codeBlockSx}>
              端口：{JSON.stringify(selected.ports, null, 2)}{"\n"}网络：{Object.keys(selected.networks || {}).join(", ")}{"\n"}启动命令：{JSON.stringify(selected.command || [])}
            </Typography>
            <Button variant="outlined" startIcon={<EditIcon />} sx={{ alignSelf: "flex-start" }} disabled={blocked || protectedContainer} onClick={() => void run(() => loadCompose(selected))}>编辑端口 / 网络 / 启动配置</Button>
            {preview && <Stack spacing={2}>
              <TextField size="small" fullWidth label="镜像 / tag" value={composeImage} sx={monoInputSx} slotProps={{ inputLabel: { shrink: true } }} onChange={e => { setComposeImage(e.target.value); setValidated(false); }} />
              {configurationForm}
              <Button variant="outlined" sx={{ alignSelf: "flex-start" }} disabled={blocked || protectedContainer || files.length !== 1 || !preview.service_fields} onClick={() => void run(() => writeComposeDraft(selected))}>将表单写入配置草稿</Button>
              {files.length > 1 && <Typography variant="body2" color="text.secondary">多文件 Compose 请在下方编辑原始 YAML。</Typography>}
              {files.map((file, i) => (
                <TextField key={file.path} size="small" fullWidth label={file.path} multiline minRows={8} value={file.content} sx={monoInputSx} slotProps={{ inputLabel: { shrink: true }, htmlInput: { spellCheck: false } }} onChange={e => { setFiles(f => f.map((v, n) => n === i ? { ...v, content: e.target.value } : v)); setValidated(false); }} />
              ))}
              <Box sx={{ borderRadius: "12px", border: "1px solid", borderColor: "divider", bgcolor: "var(--md-sys-color-surface-container-low)", overflow: "hidden" }}>
                <Box sx={{ px: 2, py: 0.9, borderBottom: "1px solid", borderColor: "divider", bgcolor: "var(--md-sys-color-surface-container)" }}>
                  <Typography variant="caption" sx={{ fontWeight: 600, color: "text.secondary" }}>配置差异预览</Typography>
                </Box>
                <Box component="pre" sx={{ p: 2, m: 0, whiteSpace: "pre-wrap", overflowWrap: "anywhere", fontFamily: "var(--font-mono)", fontSize: 12.5, lineHeight: 1.65 }}>
                  {diffText}
                </Box>
              </Box>
              <Stack direction="row" spacing={1.25} sx={{ justifyContent: "flex-end", flexWrap: "wrap" }}>
                <Button variant="outlined" startIcon={<CheckCircleIcon />} disabled={blocked || protectedContainer} onClick={() => void run(async () => { await operate("container-compose-validate", { id: selected.id, digest: preview.digest, files }); setValidated(true); })}>校验配置</Button>
                <Button variant="contained" startIcon={<SaveIcon />} disabled={blocked || protectedContainer || !validated} onClick={() => setPending({ action: "container-compose-apply", payload: { id: selected.id, digest: preview.digest, files }, label: "应用 Compose 配置并重建项目" })}>保存并应用</Button>
              </Stack>
            </Stack>}
          </> : <>
            {configurationForm}
            <Stack direction="row" sx={{ justifyContent: "flex-end" }}>
              <Button variant="contained" startIcon={<SaveIcon />} disabled={blocked || protectedContainer} onClick={() => { try { setPending({ action: "container-configure", payload: { id: selected.id, digest: selected.config_digest, config: basicFields() }, label: "保存配置并重建容器" }); } catch (e) { setError(String(e)); } }}>保存并重建</Button>
            </Stack>
          </>}
        </Stack>
      </Paper>

      <Paper variant="outlined" sx={sectionCardSx}>
        <Stack spacing={1.75}>
          <Stack direction="row" spacing={1} sx={{ alignItems: "center" }}>
            <TerminalIcon sx={{ fontSize: 20, color: "primary.main" }} />
            <Typography variant="h6" sx={{ fontWeight: 700 }}>容器操作</Typography>
          </Stack>
          <Stack direction="row" sx={{ gap: 1, flexWrap: "wrap" }}>
            {([
              ["start", "启动", PlayArrowIcon, "primary"],
              ["restart", "重启", RefreshIcon, "primary"],
              ["stop", "停止", StopIcon, "warning"],
              ["remove", "删除容器（保留卷）", DeleteIcon, "error"],
            ] as const).map(([action, label, Icon, color]) => (
              <Button key={action} variant="outlined" color={color} startIcon={<Icon />} disabled={blocked || protectedContainer} onClick={() => setPending({ action: `container-${action}`, payload: { id: selected.id }, label })}>{label}</Button>
            ))}
            <Button variant="outlined" startIcon={<DescriptionIcon />} disabled={blocked || protectedContainer} onClick={() => void run(async () => { const r = await operate("container-logs", { id: selected.id }); setNotice((r.data as { output: string }).output); })}>查看最近日志</Button>
          </Stack>
        </Stack>
      </Paper>
    </Stack>}

    <Dialog open={disableBackupOpen} onClose={() => !busy && setDisableBackupOpen(false)} fullWidth maxWidth="sm">
      <DialogTitle>关闭此容器的版本保存？</DialogTitle>
      <DialogContent sx={{ overflowY: "auto" }}>
        <Stack spacing={2} sx={{ pt: 0.5 }}>
          {error && <Alert severity="error">{error}</Alert>}
          <Chip size="small" variant="outlined" className="enb-mono" label={`${selected?.name} · ${title}`} sx={{ alignSelf: "flex-start", maxWidth: "100%" }} />
          <Typography variant="body2" color="text.secondary">关闭后，后续操作不再保存此容器的操作前版本；操作失败可能无法回滚。数据库和数据卷始终不在备份范围内。已有版本不会因关闭而立即删除。</Typography>
        </Stack>
      </DialogContent>
      <DialogActions>
        <Button disabled={busy} onClick={() => setDisableBackupOpen(false)}>取消</Button>
        <Button variant="contained" color="error" disabled={blocked} startIcon={busy ? <CircularProgress size={16} color="inherit" /> : undefined} onClick={() => void run(() => saveRetention(true))}>确认关闭版本保存</Button>
      </DialogActions>
    </Dialog>

    <Dialog open={!!pending} onClose={() => !busy && setPending(undefined)} fullWidth maxWidth="sm">
      <DialogTitle>确认 · {pending?.label}</DialogTitle>
      <DialogContent sx={{ overflowY: "auto" }}>
        <Stack spacing={2} sx={{ pt: 0.5 }}>
          {error && <Alert severity="error">{error}</Alert>}
          <Box sx={{ p: 1.5, borderRadius: "12px", bgcolor: "background.paper", border: "1px solid", borderColor: "divider" }}>
            <Typography className="enb-mono" variant="body2" sx={{ overflowWrap: "anywhere" }}>{pending && ("nginx" in pending || "config" in pending) ? "nginx.service" : selected?.name} · {identity}</Typography>
          </Box>
          {pending && "nginx" in pending && pending.nginx === "install" && (
            <Typography variant="body2" color="text.secondary">将在此服务器上更新 APT 软件包索引并安装 nginx。安装完成后，系统可能自动启动 nginx.service 并监听 80 端口。</Typography>
          )}
          {pending && "nginx" in pending && typeof pending.nginx !== "string" && "site" in pending.nginx && (
            <Typography variant="body2" color="text.secondary">站点：{pending.nginx.site.domain}。操作将校验并重载所选服务器上的 Nginx。</Typography>
          )}
          {pending && "config" in pending && (
            <Typography variant="body2" sx={{ overflowWrap: "anywhere" }}>{pending.config.action === "sync" ? "通过 nginx -T 读取文件与站点清单" : pending.config.path || "按服务器保存定期同步设置"}{pending.config.action === "save" && " · 校验并重载所选服务器的 Nginx"}</Typography>
          )}
        </Stack>
      </DialogContent>
      <DialogActions>
        <Button disabled={busy} onClick={() => setPending(undefined)}>取消</Button>
        <Button variant="contained" disabled={blocked} startIcon={busy ? <CircularProgress size={16} color="inherit" /> : undefined} onClick={() => { if (pending) void run(() => applyPending(pending)); }}>确认操作</Button>
      </DialogActions>
    </Dialog>

    <Dialog open={auth} onClose={closeAuth} fullWidth maxWidth="sm">
      <DialogTitle>{tab === 2 ? "验证 Nginx 操作身份（30 分钟内有效）" : "验证高级操作身份"}</DialogTitle>
      <Box component="form" onSubmit={e => { e.preventDefault(); if (!busy) void run(() => authorize()); }}>
        <DialogContent sx={{ overflowY: "auto" }}>
          <Stack spacing={2} sx={{ pt: 1 }}>
            {error && <Alert severity="error">{error}</Alert>}
            <TextField size="small" fullWidth label="管理员密码" type="password" autoComplete="current-password" value={password} disabled={busy} onChange={e => setPassword(e.target.value)} />
            <TextField size="small" fullWidth label="两步验证码" autoComplete="one-time-code" value={otp} disabled={busy} onChange={e => setOTP(e.target.value)} />
          </Stack>
        </DialogContent>
        <DialogActions>
          <Button disabled={busy} onClick={closeAuth}>取消</Button>
          <Button variant="outlined" disabled={busy} onClick={() => void run(() => authorize(true))}>通行密钥</Button>
          <Button type="submit" variant="contained" disabled={busy} startIcon={busy ? <CircularProgress size={16} color="inherit" /> : undefined}>验证身份</Button>
        </DialogActions>
      </Box>
    </Dialog>
  </Stack>;
}
