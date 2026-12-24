import { useEffect, useRef, useState } from "react";
import { Alert, Box, Button, Checkbox, Chip, CircularProgress, Dialog, DialogActions, DialogContent, DialogTitle, FormControlLabel, LinearProgress, MenuItem, Paper, Stack, Tab, Tabs, TextField, Typography } from "@mui/material";
import { useTranslation } from "react-i18next";
import { useRPC2Call } from "@/contexts/RPC2Context";
import { materialSymbol } from "@/theme/MaterialSymbol";
import { confirmAdminPasskey } from "@/utils/webauthn";
import HostTerminal from "./HostTerminal";
import NodeUpgrade from "./NodeUpgrade";
import { createRandomId } from "@/utils/randomId";

const FolderIcon = materialSymbol("Folder");
const FileIcon = materialSymbol("InsertDriveFile");
const LinkIcon = materialSymbol("Link");
const LockIcon = materialSymbol("Lock");
const VpnKeyIcon = materialSymbol("VpnKey");
const LayersIcon = materialSymbol("Layers");
const TerminalIcon = materialSymbol("Terminal");
const DownloadIcon = materialSymbol("Download");
const UploadIcon = materialSymbol("Upload");
const PlayArrowIcon = materialSymbol("PlayArrow");

type Project = { name: string; directory: string };
type Policy = {
  peer_id: string; revision: number; node_image: string; projects: Project[];
  node_terminal: boolean; node_files: boolean; node_exec: boolean; node_mcp: boolean; node_firewall: boolean; node_protection: boolean; node_containers: boolean;
  host_terminal: boolean; host_files: boolean; host_exec: boolean; node_docker: boolean;
};
type FileEntry = { name: string; size: number; directory: boolean; symlink: boolean };
const nodeKeys = ["node_terminal", "node_files", "node_exec", "node_mcp", "node_firewall", "node_protection", "node_containers"] as const;
const hostKeys = ["host_terminal", "host_files", "host_exec", "node_docker"] as const;

const sectionCardSx = {
  p: 2,
  borderRadius: "16px",
  bgcolor: "background.paper",
} as const;

const monoInputSx = {
  "& input, & textarea": { fontFamily: "var(--font-mono)", fontSize: 13, lineHeight: 1.65 },
};

const checkboxGridSx = {
  display: "grid",
  gridTemplateColumns: { xs: "1fr", sm: "repeat(2, minmax(0, 1fr))" },
  columnGap: 2,
  rowGap: 0.25,
} as const;

type NodeGrant = { grant: string; remaining_ms: number };

async function requestNodeGrant(pageID: string, credentials: object) {
  const response = await fetch("/api/admin/client/remote/authorize", {
    method: "POST", credentials: "same-origin", headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ ...credentials, scope: "virtualnet_node", page_id: pageID }),
    signal: AbortSignal.timeout(15000),
  });
  const result = await response.json();
  if (!response.ok) throw Error(result.message || `HTTP ${response.status}`);
  return result.data?.grant ? result.data as NodeGrant : null;
}

function revokeNodeGrant(grant: string) {
  if (grant) void fetch("/api/admin/client/remote/revoke", { method: "POST", credentials: "same-origin", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ grant }), keepalive: true }).catch(() => {});
}

export type NodePermissionPanel =
  | "node_permissions"
  | "host_permissions"
  | "terminal"
  | "files"
  | "commands"
  | "docker"
  | "upgrade";

export default function NodePermissions({
  peer,
  onClose,
  initialTab = 0,
  embedded = false,
  activePanel = null,
  onBusyChange,
}: {
  peer: { id: string; hostname: string };
  onClose?: () => void;
  initialTab?: number;
  embedded?: boolean;
  activePanel?: NodePermissionPanel | null;
  onBusyChange?: (busy: boolean) => void;
}) {
  const { t } = useTranslation(); const { call } = useRPC2Call();
  const [policy, setPolicy] = useState<Policy>(); const [saved, setSaved] = useState<Policy>();
  const [reported, setReported] = useState(""); const [associated, setAssociated] = useState(false);
  const [tab, setTab] = useState(initialTab); const [loading, setLoading] = useState(true); const [busy, setBusy] = useState(false); const [error, setError] = useState(""); const [message, setMessage] = useState("");
  const [confirmed, setConfirmed] = useState(false); const [applyNode, setApplyNode] = useState(false);
  const [projects, setProjects] = useState(""); const [password, setPassword] = useState(""); const [otp, setOTP] = useState("");
  const grant = useRef(""); const pageID = useRef(createRandomId());
  const [expiresAt, setExpiresAt] = useState(0); const [ticket, setTicket] = useState("");
  const [checking, setChecking] = useState(true);
  const [restoreAttempt, setRestoreAttempt] = useState(0);
  const authorized = expiresAt > 0;
  const [command, setCommand] = useState(""); const [output, setOutput] = useState("");
  const [filePath, setFilePath] = useState(""); const [entries, setEntries] = useState<FileEntry[]>([]);
  const [project, setProject] = useState("enb-managed-node");
  const [containerRiskOpen, setContainerRiskOpen] = useState(false);
  const [containerRiskConfirmed, setContainerRiskConfirmed] = useState(false);
  const savedRef = useRef<Policy | undefined>(undefined);
  savedRef.current = saved;
  useEffect(() => {
    onBusyChange?.(busy);
    return () => { onBusyChange?.(false); };
  }, [busy, onBusyChange]);
  useEffect(() => {
    if (!embedded) return;
    setTicket("");
    setError("");
    setMessage("");
    setConfirmed(false);
    setApplyNode(false);
    if (savedRef.current) {
      setPolicy(savedRef.current);
      setProjects((savedRef.current.projects || []).map((p: Project) => `${p.name} ${p.directory}`).join("\n"));
    }
  }, [embedded, activePanel]);
  const load = async () => {
    const result = await call("admin:virtualnet.permissions", { peer_id: peer.id });
    setPolicy(result.policy); setSaved(result.policy); setAssociated(result.node_associated);
    setReported(result.agent ? `${result.agent.remote_control_enabled ? "on" : "off"} · ${result.agent.remote_permissions || t("hostctl.legacy")}` : "—");
    setProjects((result.policy.projects || []).map((p: Project) => `${p.name} ${p.directory}`).join("\n"));
  };
  useEffect(() => {
    let active = true;
    setLoading(true);
    void call("admin:virtualnet.permissions", { peer_id: peer.id }).then(result => {
      if (!active) return; setPolicy(result.policy); setSaved(result.policy); setAssociated(result.node_associated);
      setReported(result.agent ? `${result.agent.remote_control_enabled ? "on" : "off"} · ${result.agent.remote_permissions || t("hostctl.legacy")}` : "—");
      setProjects((result.policy.projects || []).map((p: Project) => `${p.name} ${p.directory}`).join("\n"));
    }).catch(e => active && setError(String(e))).finally(() => { if (active) setLoading(false); });
    return () => { active = false; };
  }, [call, peer.id, t]);
  useEffect(() => {
    let active = true;
    void requestNodeGrant(pageID.current, { resume: true }).then(data => {
      if (!data) return;
      if (!active) return revokeNodeGrant(data.grant);
      grant.current = data.grant;
      setExpiresAt(Date.now() + data.remaining_ms);
    }).catch(e => { if (active) setError(String(e)); }).finally(() => { if (active) setChecking(false); });
    return () => {
      active = false;
      revokeNodeGrant(grant.current);
      grant.current = "";
    };
  }, [restoreAttempt]);
  useEffect(() => {
    if (!expiresAt) return;
    const timer = window.setTimeout(() => {
      grant.current = "";
      setExpiresAt(0); setTicket(""); setConfirmed(false); setContainerRiskOpen(false);
    }, Math.max(0, expiresAt - Date.now()));
    return () => window.clearTimeout(timer);
  }, [expiresAt]);
  async function action(fn: () => Promise<void>) { setBusy(true); setError(""); setMessage(""); try { await fn(); } catch (e) { setError(String(e)); } finally { setBusy(false); } }
  async function authorize(passkey = false) {
    const credentials = passkey ? await confirmAdminPasskey() : { password, otp };
    setPassword(""); setOTP("");
    const data = await requestNodeGrant(pageID.current, credentials);
    if (!data) throw Error(t("hostctl.auth_failed"));
    grant.current = data.grant; setExpiresAt(Date.now() + data.remaining_ms);
  }
  async function authorizedCall(method: string, params: object = {}) {
    // Never automatically replay a mutating SSH operation after WS failure.
    let result;
    try {
      const response = await fetch("/api/rpc2", { method: "POST", credentials: "same-origin", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ jsonrpc: "2.0", id: createRandomId(), method, params: { ...params, peer_id: peer.id, grant: grant.current, page_id: pageID.current } }), signal: AbortSignal.timeout(150000) });
      const payload = await response.json();
      if (!response.ok || payload.error) throw Error(payload.error?.message || `HTTP ${response.status}`);
      result = payload.result;
      if (result.next_grant) grant.current = result.next_grant;
    } catch (e) {
      // The server may have consumed the grant before the response was lost.
      setExpiresAt(0); setTicket(""); setConfirmed(false); setChecking(true);
      setRestoreAttempt(n => n + 1);
      throw e;
    }
    if (result.error) { await load(); setTicket(""); setConfirmed(false); throw Error(result.error); }
    return result;
  }
  async function host(params: object) { const result = await authorizedCall("admin:virtualnet.host", params); return result.result; }
  const dirty = policy && saved && (nodeKeys.some(k => policy[k] !== saved[k]) || policy.node_image !== saved.node_image);
  const toggle = (key: typeof nodeKeys[number] | typeof hostKeys[number], value: boolean) => {
    if (!policy) return;
    if (key === "node_containers" && value && !policy.node_containers) {
      setContainerRiskConfirmed(false); setContainerRiskOpen(true); return;
    }
    setPolicy({ ...policy, [key]: value }); setConfirmed(false);
  };
  const currentPanel = embedded
    ? activePanel
    : (["all_permissions", "terminal", "files", "commands", "docker", "upgrade"] as const)[tab] ?? "all_permissions";
  const showNodePermissions = currentPanel === "all_permissions" || currentPanel === "node_permissions";
  const showHostPermissions = currentPanel === "all_permissions" || currentPanel === "host_permissions";
  const showPermissions = showNodePermissions || showHostPermissions;
  const body = (
    <Stack spacing={2} sx={{ pt: embedded ? 0 : 0.5, "& .MuiInputBase-root:not(.MuiInputBase-multiline)": { minHeight: 40 } }}>
      {(!embedded || showPermissions) && <Typography variant="body2" color="text.secondary">{t("hostctl.boundary")}</Typography>}
      {(busy || checking) && <LinearProgress sx={{ borderRadius: "9999px" }} />}
      {error && <Alert severity="error">{error}</Alert>}{message && <Alert severity="success">{message}</Alert>}
      {checking ? null : !authorized ? (
        <Paper variant="outlined" sx={sectionCardSx}>
          <Stack component="form" spacing={2} onSubmit={e => { e.preventDefault(); if (!busy) void action(() => authorize()); }}>
            <Alert severity="info">{t("hostctl.reauth")}</Alert>
            <TextField size="small" fullWidth label={t("hostctl.password")} type="password" autoComplete="current-password" value={password} disabled={busy} onChange={e => setPassword(e.target.value)} />
            <TextField size="small" fullWidth label={t("hostctl.otp")} autoComplete="one-time-code" value={otp} disabled={busy} onChange={e => setOTP(e.target.value)} />
            <Stack direction="row" spacing={1} sx={{ flexWrap: "wrap" }}>
              <Button type="submit" variant="contained" startIcon={busy ? <CircularProgress size={16} color="inherit" /> : <LockIcon />} disabled={busy}>{t("hostctl.authorize")}</Button>
              <Button variant="outlined" startIcon={<VpnKeyIcon />} disabled={busy} onClick={() => void action(() => authorize(true))}>{t("hostctl.passkey")}</Button>
            </Stack>
          </Stack>
        </Paper>
      ) : <>
        {!embedded && (
          <Box sx={{ borderBottom: "1px solid", borderColor: "divider" }}>
            <Tabs value={tab} onChange={(_, v) => { setTab(v); setTicket(""); }} variant="scrollable" scrollButtons="auto">
              {["permissions", "terminal", "files", "commands", "docker"].map(k => <Tab key={k} label={t(`hostctl.${k}`)} />)}
              <Tab label="Node 版本升级" />
            </Tabs>
          </Box>
        )}
        {showPermissions && loading && !policy && (
          <Paper variant="outlined" sx={sectionCardSx}>
            <Stack direction="row" spacing={1.25} sx={{ alignItems: "center", justifyContent: "center", py: 3 }}>
              <CircularProgress size={18} />
              <Typography variant="body2" color="text.secondary">{t("common.loading")}</Typography>
            </Stack>
          </Paper>
        )}
        {policy && showPermissions && <Stack spacing={2}>
          {showNodePermissions && (
            <Paper variant="outlined" sx={sectionCardSx}>
              <Stack spacing={1.5}>
                <Stack direction="row" spacing={1} sx={{ alignItems: "center", flexWrap: "wrap" }}>
                  <LayersIcon sx={{ fontSize: 19, color: "primary.main" }} />
                  <Typography variant="subtitle1" sx={{ fontWeight: 700, flex: 1 }}>{t("hostctl.node_features")}</Typography>
                  <Chip size="small" variant="outlined" className="enb-mono" label={`${t("hostctl.reported")}: ${reported}`} />
                </Stack>
                <Box sx={checkboxGridSx}>
                  {nodeKeys.map(k => <FormControlLabel key={k} control={<Checkbox size="small" checked={!!policy[k]} disabled={busy || !associated} onChange={(_, v) => toggle(k, v)} />} label={t(`hostctl.${k}`)} />)}
                </Box>
                <TextField size="small" fullWidth label={t("hostctl.image")} value={policy.node_image || ""} disabled={busy || !associated} sx={monoInputSx} onChange={e => { setPolicy({ ...policy, node_image: e.target.value }); setConfirmed(false); }} helperText={t("hostctl.image_hint")} />
                <FormControlLabel control={<Checkbox size="small" checked={applyNode} disabled={busy || !associated} onChange={(_, v) => setApplyNode(v)} />} label={t("hostctl.apply_node")} />
              </Stack>
            </Paper>
          )}

          {showHostPermissions && (
            <Paper variant="outlined" sx={sectionCardSx}>
              <Stack spacing={1.5}>
                <Stack direction="row" spacing={1} sx={{ alignItems: "center" }}>
                  <TerminalIcon sx={{ fontSize: 19, color: "primary.main" }} />
                  <Typography variant="subtitle1" sx={{ fontWeight: 700 }}>{t("hostctl.host_features")}</Typography>
                </Stack>
                <Box sx={checkboxGridSx}>
                  {hostKeys.map(k => <FormControlLabel key={k} control={<Checkbox size="small" checked={!!policy[k]} disabled={busy} onChange={(_, v) => toggle(k, v)} />} label={t(`hostctl.${k}`)} />)}
                </Box>
                <TextField size="small" fullWidth multiline minRows={3} label={t("hostctl.projects")} value={projects} disabled={busy} sx={monoInputSx} onChange={e => { setProjects(e.target.value); setConfirmed(false); }} helperText={t("hostctl.projects_hint")} />
              </Stack>
            </Paper>
          )}

          {applyNode && <Alert severity="warning">{t("hostctl.apply_notice")}</Alert>}
          <Stack direction={{ xs: "column", sm: "row" }} spacing={1.5} sx={{ alignItems: { sm: "center" }, justifyContent: "space-between" }}>
            <FormControlLabel control={<Checkbox checked={confirmed} disabled={busy || (currentPanel === "node_permissions" && !associated)} onChange={(_, v) => setConfirmed(v)} />} label={t("hostctl.confirm")} />
            <Button variant="contained" sx={{ flexShrink: 0 }} disabled={busy || !confirmed || (currentPanel === "node_permissions" && !associated) || (!!dirty && !applyNode)} onClick={() => void action(async () => {
              const parsed = projects.split("\n").filter(s => s.trim()).map(line => { const match = line.trim().match(/^(\S+)\s+(.+)$/); if (!match) throw Error(t("hostctl.projects_hint")); return { name: match[1], directory: match[2] }; });
              await authorizedCall("admin:virtualnet.permissions.save", { ...policy, projects: parsed, confirmed, apply_node: applyNode }); setTicket(""); await load(); setConfirmed(false); setMessage(t(applyNode ? "hostctl.applied" : "hostctl.saved"));
            })}>{t(applyNode ? "hostctl.apply" : "virtualnet.save_settings")}</Button>
          </Stack>
        </Stack>}
        {currentPanel === "terminal" && <Stack spacing={2}>
          <Alert severity="info">{t("hostctl.terminal_notice")}</Alert>
          <Button variant="contained" startIcon={<TerminalIcon />} sx={{ alignSelf: "flex-start" }} disabled={busy || !saved?.host_terminal} onClick={() => void action(async () => { const result = await authorizedCall("admin:virtualnet.host.terminal"); setTicket(result.ticket); })}>{t("hostctl.connect")}</Button>
          {ticket && <HostTerminal key={ticket} ticket={ticket} />}
        </Stack>}
        {currentPanel === "files" && <Paper variant="outlined" sx={sectionCardSx}><Stack spacing={2}>
          <Alert severity="info">{t("hostctl.files_notice")}</Alert>
          <TextField size="small" fullWidth label={t("hostctl.path")} value={filePath} sx={monoInputSx} onChange={e => setFilePath(e.target.value)} />
          <Stack direction="row" spacing={1} sx={{ flexWrap: "wrap" }}>
            <Button variant="contained" startIcon={<FolderIcon />} disabled={busy || !saved?.host_files} onClick={() => void action(async () => { const result = await host({ operation: "list", path: filePath }); setFilePath(result.path); setEntries(result.entries); if (result.truncated) setMessage(t("hostctl.list_truncated")); })}>{t("hostctl.list")}</Button>
            <Button variant="outlined" startIcon={<DownloadIcon />} disabled={busy || !saved?.host_files} onClick={() => void action(async () => { const result = await host({ operation: "download", path: filePath }); const b = Uint8Array.from(atob(result.data), c => c.charCodeAt(0)); const url = URL.createObjectURL(new Blob([b])); const a = document.createElement("a"); a.href = url; a.download = result.name; a.click(); window.setTimeout(() => URL.revokeObjectURL(url), 1000); })}>{t("hostctl.download")}</Button>
            <Button variant="outlined" startIcon={<UploadIcon />} component="label" disabled={busy || !saved?.host_files}>{t("hostctl.upload")}<input hidden disabled={busy || !saved?.host_files} type="file" onChange={e => { const file = e.target.files?.[0]; e.target.value = ""; if (!file) return; void action(async () => { if (file.size > 8 * 1024 * 1024) throw Error(t("hostctl.files_notice")); const bytes = new Uint8Array(await file.arrayBuffer()); let binary = ""; for (let i = 0; i < bytes.length; i += 8192) binary += String.fromCharCode(...bytes.subarray(i, i + 8192)); await host({ operation: "upload", path: filePath, data: btoa(binary) }); setMessage(t("hostctl.uploaded")); }); }} /></Button>
          </Stack>
          <Box sx={{ maxHeight: 300, overflow: "auto", borderRadius: "12px", border: entries.length ? "1px solid" : 0, borderColor: "divider", bgcolor: entries.length ? "var(--md-sys-color-surface-container-low)" : "transparent", p: entries.length ? 0.75 : 0 }}>{entries.map(entry => <Button key={entry.name} fullWidth startIcon={entry.directory ? <FolderIcon fontSize="small" /> : entry.symlink ? <LinkIcon fontSize="small" /> : <FileIcon fontSize="small" />} sx={{ justifyContent: "flex-start", textTransform: "none", borderRadius: "8px" }} onClick={() => setFilePath(`${filePath.replace(/\/$/, "")}/${entry.name}`)}><Box component="span" className="enb-mono" sx={{ overflowWrap: "anywhere" }}>{entry.name} · {entry.size}</Box></Button>)}</Box>
        </Stack></Paper>}
        {currentPanel === "commands" && <Paper variant="outlined" sx={sectionCardSx}><Stack spacing={2}>
          <TextField size="small" fullWidth multiline minRows={3} label={t("hostctl.command")} value={command} onChange={e => setCommand(e.target.value)} sx={monoInputSx} />
          <Button variant="contained" color="warning" startIcon={<PlayArrowIcon />} sx={{ alignSelf: "flex-start" }} disabled={busy || !saved?.host_exec || !command.trim()} onClick={() => void action(async () => { const result = await host({ operation: "exec", command }); setOutput(`${result.output}\nexit=${result.exit_code}${result.truncated ? " (truncated)" : ""}`); setCommand(""); })}>{t("hostctl.execute")}</Button>
        </Stack></Paper>}
        {currentPanel === "docker" && <Paper variant="outlined" sx={sectionCardSx}><Stack spacing={2}>
          <Typography variant="body2" color="text.secondary">日常容器操作请打开「服务管理 → 容器」，新建 Compose 和管理资源请打开「部署与资源」。此处可查看和启停已授权的其他 Compose 项目。</Typography>
          <TextField size="small" fullWidth select label={t("hostctl.project")} value={project} onChange={e => setProject(e.target.value)}><MenuItem value="enb-managed-node">enb-managed-node</MenuItem>{saved?.projects?.map(p => <MenuItem key={p.name} value={p.name}>{p.name} · {p.directory}</MenuItem>)}</TextField>
          <Stack direction="row" sx={{ flexWrap: "wrap", gap: 1 }}>{["status", "logs", "start", "restart", "stop"].map(kind => <Button size="small" variant="outlined" key={kind} color={kind === "stop" ? "warning" : "primary"} disabled={busy || !saved?.node_containers || project === "enb-managed-node" || !saved?.projects.some(p => p.name === project)} onClick={() => void action(async () => { const result = await host({ operation: "docker", project, action: kind }); setOutput(`${result.output}\nexit=${result.exit_code}`); })}>{t(`hostctl.${kind}`)}</Button>)}</Stack>
        </Stack></Paper>}
        {currentPanel === "upgrade" && <NodeUpgrade peerID={peer.id} enabled={!!saved?.node_docker} busy={busy} submit={async (version, image) => {
          await action(async () => { const result = await authorizedCall("admin:virtualnet.node.update", { version, image, confirmed: true }); setMessage(`Node 更新任务已提交：${result.job.id}。任务在后台运行，请查看进度，不要重复提交。`); });
        }} />}
        {output && (currentPanel === "commands" || currentPanel === "docker") && <Box component="pre" sx={{ maxHeight: 320, overflow: "auto", whiteSpace: "pre-wrap", overflowWrap: "anywhere", fontFamily: "var(--font-mono)", fontSize: 12.5, lineHeight: 1.6, p: 2, m: 0, borderRadius: "12px", border: "1px solid", borderColor: "divider", bgcolor: "background.paper" }}>{output}</Box>}
      </>}
    </Stack>
  );
  const riskDialog = (
    <Dialog open={containerRiskOpen} onClose={() => setContainerRiskOpen(false)} maxWidth="sm" fullWidth>
      <DialogTitle>{t("hostctl.node_containers_risk_title")}</DialogTitle>
      <DialogContent sx={{ overflowY: "auto" }}><Stack spacing={2} sx={{ pt: 0.5 }}>
        <Chip size="small" color="secondary" className="enb-mono" label={peer.hostname || peer.id} sx={{ alignSelf: "flex-start" }} />
        <Typography variant="body2" sx={{ whiteSpace: "pre-line", color: "text.secondary" }}>{t("hostctl.node_containers_warning")}</Typography>
        <FormControlLabel control={<Checkbox checked={containerRiskConfirmed} onChange={(_, value) => setContainerRiskConfirmed(value)} />} label={t("hostctl.node_containers_risk_confirm")} />
      </Stack></DialogContent>
      <DialogActions><Button onClick={() => setContainerRiskOpen(false)}>{t("virtualnet.cancel")}</Button><Button variant="contained" disabled={!containerRiskConfirmed || !policy} onClick={() => { if (policy) setPolicy({ ...policy, node_containers: true }); setConfirmed(false); setContainerRiskOpen(false); }}>{t("common.confirm")}</Button></DialogActions>
    </Dialog>
  );
  if (embedded) {
    if (!activePanel) return null;
    return <>{body}{riskDialog}</>;
  }
  return <Dialog open onClose={() => !busy && onClose?.()} maxWidth="md" fullWidth>
    <DialogTitle sx={{ display: "flex", alignItems: "center", gap: 1, flexWrap: "wrap" }}>
      <LockIcon sx={{ fontSize: 20, color: "primary.main" }} />
      <Box component="span">{t("hostctl.title")}</Box>
      <Chip size="small" color="secondary" className="enb-mono" label={peer.hostname || peer.id} />
    </DialogTitle>
    <DialogContent sx={{ overflowY: "auto" }}>{body}</DialogContent>
    <DialogActions><Button variant="outlined" disabled={busy} onClick={onClose}>{t("virtualnet.cancel")}</Button></DialogActions>
    {riskDialog}
  </Dialog>;
}
