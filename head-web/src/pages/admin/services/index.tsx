import { useCallback, useEffect, useRef, useState } from "react";
import { Alert, Box, Button, Checkbox, Chip, Dialog, DialogActions, DialogContent, DialogTitle, FormControlLabel, MenuItem, Paper, Stack, Tab, Tabs, TextField, Typography } from "@mui/material";
import { useTranslation } from "react-i18next";
import AdminPageTitle from "@/components/admin/AdminPageTitle";
import { useRPC2Call } from "@/contexts/RPC2Context";
import { materialSymbol } from "@/theme/MaterialSymbol";
import { confirmAdminPasskey } from "@/utils/webauthn";
import { createRandomId } from "@/utils/randomId";
import { sourceDiff, type ConfigFile, type Container, type Policy, type Preview, type Snapshot, type Target } from "./types";
import ContainerManager from "./ContainerManager";

const RefreshIcon = materialSymbol("Refresh");
const SearchIcon = materialSymbol("Search");
const AddIcon = materialSymbol("Add");
const EditIcon = materialSymbol("Edit");

const codePreviewSx = {
  fontFamily: "var(--font-mono)",
  fontSize: 12.5,
  lineHeight: 1.6,
  p: 2,
  m: 0,
  borderRadius: "12px",
  border: "1px solid",
  borderColor: "divider",
  bgcolor: "var(--md-sys-color-surface-container)",
  whiteSpace: "pre-wrap",
  overflowWrap: "anywhere",
} as const;

type Host = { id: string; name: string; address: string; sudo: boolean };
const emptyTarget: Target = { id: "", profile_id: "", kind: "compose", name: "", directory: "", files: [], env_files: [], container_id: "", revision: 0, health_url: "" };

export default function ServiceManagement() {
  const { t } = useTranslation(); const { call } = useRPC2Call();
  const [hosts, setHosts] = useState<Host[]>([]); const [hostID, setHostID] = useState("");
  const [snapshot, setSnapshot] = useState<Snapshot>(); const [policy, setPolicy] = useState<Policy>();
  const [tab, setTab] = useState(0); const [busy, setBusy] = useState(false); const [error, setError] = useState(""); const [notice, setNotice] = useState("");
  const [authorized, setAuthorized] = useState(false); const [password, setPassword] = useState(""); const [otp, setOTP] = useState("");
  const grant = useRef(""); const pageID = useRef(createRandomId());
  const [adopt, setAdopt] = useState<Target>(); const [confirmed, setConfirmed] = useState(false);
  const [editor, setEditor] = useState<Target>(); const [original, setOriginal] = useState<Preview>(); const [files, setFiles] = useState<ConfigFile[]>([]); const [token, setToken] = useState(""); const [warnings, setWarnings] = useState<string[]>([]);
  const [pending, setPending] = useState<{ target: Target; action: string }>(); const [backup, setBackup] = useState("");
  const [details, setDetails] = useState<Container>();
  const [formFile, setFormFile] = useState(""); const [formService, setFormService] = useState(""); const [formFields, setFormFields] = useState<Record<string, string>>({});
  const selectedHost = hosts.find(h => h.id === hostID);
  const reload = useCallback(async () => {
    if (!hostID) return;
    const data: Snapshot = await call("admin:services.list", { profile_id: hostID });
    setSnapshot(data); setPolicy(data.policy);
  }, [call, hostID]);
  useEffect(() => { let live = true; void call("admin:services.list", {}).then(data => { if (live) { setHosts(data.hosts || []); setHostID(data.hosts?.[0]?.id || ""); } }).catch(e => live && setError(String(e))); return () => { live = false; }; }, [call]);
  useEffect(() => { setSnapshot(undefined); setPolicy(undefined); void reload().catch(e => setError(String(e))); }, [reload]);
  useEffect(() => {
    if (!hostID) return;
    let live = true;
    const timer = window.setInterval(() => {
      if (document.visibilityState !== "visible" || busy || tab === 2) return;
      // Refresh stored results only. Viewing the page never authorizes a new
      // remote scan and must not overwrite an edited authorization form.
      void call("admin:services.list", { profile_id: hostID }).then((data: Snapshot) => { if (live) setSnapshot(data); }).catch(e => live && setError(String(e)));
    }, 30000);
    return () => { live = false; window.clearInterval(timer); };
  }, [call, hostID, busy, tab]);
  useEffect(() => () => { if (grant.current) void fetch("/api/admin/client/remote/revoke", { method: "POST", credentials: "same-origin", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ grant: grant.current }), keepalive: true }); }, []);
  async function action(fn: () => Promise<void>) { setBusy(true); setError(""); setNotice(""); try { await fn(); } catch (e) { setError(String(e instanceof Error ? e.message : e)); } finally { setBusy(false); } }
  async function authorize(passkey = false) {
    const credentials = passkey ? await confirmAdminPasskey() : { password, otp }; setPassword(""); setOTP("");
    const response = await fetch("/api/admin/client/remote/authorize", { method: "POST", credentials: "same-origin", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ ...credentials, scope: "remote", page_id: pageID.current }) });
    const result = await response.json(); if (!response.ok || !result.data?.grant) throw Error(result.message || t("hostctl.auth_failed"));
    grant.current = result.data.grant; setAuthorized(true);
  }
  async function operate(kind: string, params: Record<string, unknown> = {}) {
    // Exactly one HTTP attempt. Never retry a mutation through WebSocket.
    let payload;
    try {
      const response = await fetch("/api/rpc2", { method: "POST", credentials: "same-origin", headers: { "Content-Type": "application/json" }, signal: AbortSignal.timeout(250000), body: JSON.stringify({ jsonrpc: "2.0", id: createRandomId(), method: "admin:services.operation", params: { ...params, profile_id: hostID, action: kind, grant: grant.current, page_id: pageID.current } }) });
      payload = await response.json(); if (!response.ok) throw Error(payload.error?.message || `HTTP ${response.status}`);
    } catch (e) { setAuthorized(false); throw e; }
    const result = payload.result;
    if (result?.next_grant) grant.current = result.next_grant;
    if (payload.error || !result) { setAuthorized(false); throw Error(payload.error?.message || t("hostctl.auth_failed")); }
    if (result.error) throw Error(result.error);
    return result;
  }
  async function openEditor(target: Target) {
    setEditor(undefined); setOriginal(undefined); setFiles([]); setToken(""); setWarnings([]); setConfirmed(false); setBackup("");
    const result = await operate("read", { target_id: target.id });
    setOriginal(result.preview); setFiles(result.preview.files); setEditor(target);
    setFormFile(result.preview.files[0]?.path || ""); setFormService(""); setFormFields({});
  }
  function discover(c: Container) {
    setConfirmed(false); setAdopt({ ...emptyTarget, kind: c.project ? "compose" : "container", name: c.project || c.name, directory: c.directory || "", files: c.config_files ? c.config_files.split(",") : [], env_files: c.environment_file ? c.environment_file.split(",") : [], container_id: c.project ? "" : c.id });
  }
  const rows = snapshot?.policy.containers || [];
  const stale = snapshot && (!snapshot.policy.last_success || Date.now() - new Date(snapshot.policy.last_success).getTime() > Math.max(120, snapshot.policy.interval_seconds * 2) * 1000);
  return <Stack spacing={2.5} sx={{ minWidth: 0 }}>
    <AdminPageTitle description={t("services.boundary")}>{t("services.title")}</AdminPageTitle>
    {error && <Alert severity="error">{error}</Alert>}{notice && <Alert severity="info" sx={{ whiteSpace: "pre-wrap", overflowWrap: "anywhere" }}>{notice}</Alert>}
    {!hosts.length && <Alert severity="info">{t("services.no_hosts")}</Alert>}
    <TextField size="small" select label={t("services.host")} value={hostID} disabled={busy || !!editor || !!adopt} onChange={e => { setHostID(e.target.value); setPending(undefined); setToken(""); }}>
      {hosts.map(h => <MenuItem key={h.id} value={h.id}>{h.name} · {h.address}</MenuItem>)}
    </TextField>
    {!authorized ? <Paper variant="outlined" sx={{ p: { xs: 2, md: 2.5 }, borderRadius: "16px", bgcolor: "var(--md-sys-color-surface-container-low)" }}><Stack spacing={2}>
      <Typography sx={{ fontWeight: 600 }}>{t("hostctl.reauth")}</Typography>
      <TextField size="small" label={t("hostctl.password")} type="password" autoComplete="current-password" value={password} onChange={e => setPassword(e.target.value)} />
      <TextField size="small" label={t("hostctl.otp")} value={otp} onChange={e => setOTP(e.target.value)} />
      <Stack direction="row" spacing={1}><Button variant="contained" disabled={busy} onClick={() => void action(() => authorize())}>{t("hostctl.authorize")}</Button><Button variant="outlined" disabled={busy} onClick={() => void action(() => authorize(true))}>{t("hostctl.passkey")}</Button></Stack>
    </Stack></Paper> : <Alert severity="success">{t("services.authorized")}</Alert>}
    <Alert severity="info">Docker / Compose 使用 Node 控制连接。请在「虚拟内网 → 权限与宿主机管理」启用宿主机容器管理，并应用新版 Node 镜像。SSH 设置仅用于宿主机 Nginx、安装与救援。</Alert>
    <Tabs value={tab} onChange={(_, v) => setTab(v)} variant="scrollable" scrollButtons="auto">{["inventory", "managed", "policy", "history"].map(k => <Tab key={k} label={t(`services.${k}`)} />)}<Tab label="容器与资源" /></Tabs>
    {tab === 4 && <ContainerManager key={hostID} rows={rows} disabled={busy || !authorized || !hostID} refresh={reload} operate={async (kind, payload = {}, confirmed = false) => {
      setBusy(true);
      try {
      const response = await fetch("/api/rpc2", { method: "POST", credentials: "same-origin", headers: { "Content-Type": "application/json" }, signal: AbortSignal.timeout(200000), body: JSON.stringify({ jsonrpc: "2.0", id: createRandomId(), method: "admin:containers.operation", params: { profile_id: hostID, action: kind, payload, confirmed, grant: grant.current, page_id: pageID.current } }) });
      const data = await response.json(); if (data.result?.next_grant) grant.current = data.result.next_grant;
      if (kind === "compose-create" && data.result?.data?.failed) throw Error(data.result.data.warnings?.join("\n") || "Compose deployment failed; inspect host state");
      if (!response.ok || data.error || data.result?.error) throw Error(data.error?.message || data.result?.error || `HTTP ${response.status}`);
      return data.result.data;
      } finally { setBusy(false); }
    }} />}
    {tab === 0 && <>
      <Stack direction="row" sx={{ flexWrap: "wrap", gap: 1, alignItems: "center" }}><Button variant="contained" startIcon={<SearchIcon />} disabled={busy || !authorized || !policy?.enabled} onClick={() => void action(async () => { await operate("scan"); await reload(); })}>{t("services.scan")}</Button><Button variant="outlined" startIcon={<RefreshIcon />} disabled={busy || !hostID} onClick={() => void action(reload)}>{t("services.refresh")}</Button></Stack>
      <Stack direction="row" sx={{ flexWrap: "wrap", gap: 1 }}>
        <Chip size="small" variant="outlined" label={`${t("services.last_scan")}: ${snapshot?.policy.last_success ? new Date(snapshot.policy.last_success).toLocaleString() : "—"}`} />
        <Chip size="small" variant="outlined" label={`Nginx: ${snapshot?.policy.nginx_status || "—"}`} />
      </Stack>
      {(stale || snapshot?.policy.scan_error) && <Alert severity="warning">{snapshot?.policy.scan_error || t("services.stale")}</Alert>}
      {!rows.length && <Typography color="text.secondary">{t("services.empty")}</Typography>}
      {rows.map(c => <Paper variant="outlined" key={c.id} sx={{ p: 2, borderRadius: "16px", bgcolor: "var(--md-sys-color-surface-container-low)", overflowWrap: "anywhere" }}><Stack spacing={1}>
        <Stack direction="row" sx={{ flexWrap: "wrap", gap: 1, alignItems: "center" }}><Typography variant="h6" sx={{ fontWeight: 600 }}>{c.name}</Typography><Chip size="small" color={c.state === "running" ? "success" : "default"} label={`${c.state} · ${c.health}`} />{c.protected && <Chip color="warning" size="small" label={t("services.protected")} />}</Stack>
        <Typography className="enb-mono" variant="body2" color="text.secondary">{c.image}</Typography>
        <Typography variant="body2" color="text.secondary">{c.project ? `${c.project} / ${c.service} · ${c.directory}` : t("services.standalone")}</Typography>
        {c.protected && <Typography variant="caption" color="warning.main">{c.protected}</Typography>}
        <Stack direction="row" spacing={1}><Button size="small" variant="outlined" onClick={() => setDetails(c)}>{t("services.details")}</Button><Button size="small" variant="contained" disabled={busy || !authorized || !policy?.enabled || !!c.protected || !!snapshot?.targets?.some(x => c.project ? x.kind === "compose" && x.name === c.project : x.container_id === c.id)} onClick={() => discover(c)}>{t("services.adopt")}</Button></Stack>
      </Stack></Paper>)}
    </>}
    {tab === 1 && <>
      <Button variant="contained" startIcon={<AddIcon />} sx={{ alignSelf: "flex-start" }} disabled={busy || !authorized || !policy?.enabled} onClick={() => { setAdopt({ ...emptyTarget, kind: "nginx", name: "nginx-site", directory: "/etc/nginx", files: ["/etc/nginx/conf.d/site.conf"] }); setConfirmed(false); }}>{t("services.add_nginx")}</Button>
      <Alert severity="info">{t("services.nginx_hint")}</Alert>
      {snapshot?.targets?.map(target => <Paper variant="outlined" key={target.id} sx={{ p: 2, borderRadius: "16px", bgcolor: "var(--md-sys-color-surface-container-low)" }}><Stack spacing={1}>
        <Stack direction="row" spacing={1} sx={{ alignItems: "center", flexWrap: "wrap" }}><Typography variant="h6" sx={{ fontWeight: 600 }}>{target.name}</Typography><Chip size="small" variant="outlined" label={target.kind} /></Stack><Typography variant="body2" className="enb-mono" color="text.secondary" sx={{ overflowWrap: "anywhere" }}>{target.directory}</Typography>
        <Stack direction="row" sx={{ flexWrap: "wrap", gap: 0.75 }}>
          {target.kind !== "container" && <Button size="small" variant="contained" startIcon={<EditIcon />} disabled={busy || !authorized || !policy?.enabled} onClick={() => void action(() => openEditor(target))}>{t("services.edit")}</Button>}
          {(target.kind === "compose" || target.kind === "container") && ["start", "restart", "stop", "logs"].map(kind => <Button size="small" variant="outlined" key={kind} color={kind === "stop" ? "warning" : "primary"} disabled={busy || !authorized || !policy?.enabled} onClick={() => { setPending({ target, action: kind }); setConfirmed(false); }}>{t(`hostctl.${kind}`)}</Button>)}
          <Button size="small" variant="text" color="warning" disabled={busy || !authorized} onClick={() => { setPending({ target, action: "release" }); setConfirmed(false); }}>{t("services.release")}</Button>
        </Stack>
      </Stack></Paper>)}
    </>}
    {tab === 2 && policy && <Paper variant="outlined" sx={{ p: { xs: 2, md: 2.5 }, borderRadius: "16px", bgcolor: "var(--md-sys-color-surface-container-low)" }}><Stack spacing={2}>
      <Alert severity="warning">{t("services.policy_hint")}</Alert>
      <FormControlLabel control={<Checkbox checked={policy.enabled} disabled={busy} onChange={(_, v) => setPolicy({ ...policy, enabled: v })} />} label={t("services.enable")} />
      <FormControlLabel control={<Checkbox checked={policy.scan_enabled} disabled={busy} onChange={(_, v) => setPolicy({ ...policy, scan_enabled: v })} />} label={t("services.auto_scan")} />
      <FormControlLabel control={<Checkbox checked={policy.use_sudo} disabled={busy || !selectedHost?.sudo} onChange={(_, v) => setPolicy({ ...policy, use_sudo: v })} />} label={t("services.sudo")} />
      <TextField size="small" select label={t("services.transport")} value={policy.transport} onChange={e => setPolicy({ ...policy, transport: e.target.value })}><MenuItem value="virtual">EasyTier SSH</MenuItem><MenuItem value="management">{t("services.management_address")}</MenuItem></TextField>
      <TextField size="small" type="number" label={t("services.interval")} value={policy.interval_seconds} onChange={e => setPolicy({ ...policy, interval_seconds: Number(e.target.value) })} />
      <TextField size="small" multiline minRows={2} label={t("services.protected_ids")} value={(policy.protected_ids || []).join("\n")} onChange={e => setPolicy({ ...policy, protected_ids: e.target.value.split("\n").filter(Boolean) })} />
      <TextField size="small" multiline minRows={2} label={t("services.protected_domains")} value={(policy.protected_domains || []).join("\n")} onChange={e => setPolicy({ ...policy, protected_domains: e.target.value.split("\n").filter(Boolean) })} />
      <Button variant="contained" sx={{ alignSelf: "flex-start" }} disabled={busy || !authorized} onClick={() => { setPending({ target: emptyTarget, action: "policy" }); setConfirmed(false); }}>{t("services.save_policy")}</Button>
    </Stack></Paper>}
    {tab === 3 && snapshot?.tasks?.map(task => <Paper key={task.id} variant="outlined" sx={{ p: 2, borderRadius: "16px", bgcolor: "var(--md-sys-color-surface-container-low)", overflowWrap: "anywhere" }}><Stack spacing={0.75}><Stack direction="row" spacing={1} sx={{ alignItems: "center", flexWrap: "wrap" }}><Typography sx={{ fontWeight: 600 }}>{task.action}</Typography><Chip size="small" color={task.status === "succeeded" ? "success" : task.status === "failed" ? "error" : "default"} label={task.status} /><Typography variant="caption" color="text.secondary">{new Date(task.created_at).toLocaleString()}</Typography></Stack><Typography variant="body2" color="text.secondary">{task.message}</Typography>{task.backup_id && <Typography variant="caption" className="enb-mono" color="text.secondary">{t("services.backup")}: {task.backup_id}</Typography>}</Stack></Paper>)}
    <Dialog open={!!details} onClose={() => setDetails(undefined)} maxWidth="md" fullWidth><DialogTitle>{details?.name}</DialogTitle><DialogContent><Box component="pre" sx={codePreviewSx}>{JSON.stringify(details, null, 2)}</Box></DialogContent></Dialog>
    <Dialog open={!!adopt} onClose={() => !busy && setAdopt(undefined)} maxWidth="md" fullWidth><DialogTitle>{t("services.adopt")}</DialogTitle><DialogContent>{adopt && <Stack spacing={2} sx={{ pt: 1 }}>
      {error && <Alert severity="error">{error}</Alert>}
      <Alert severity="warning">{t("services.adopt_hint")}</Alert>
      <TextField size="small" label={t("services.name")} value={adopt.name} onChange={e => { setAdopt({ ...adopt, name: e.target.value }); setConfirmed(false); }} />
      {adopt.kind !== "container" && <>
        <TextField size="small" label={t("services.directory")} value={adopt.directory} onChange={e => { setAdopt({ ...adopt, directory: e.target.value }); setConfirmed(false); }} />
        <TextField size="small" multiline label={t("services.config_paths")} value={adopt.files.join("\n")} onChange={e => { setAdopt({ ...adopt, files: e.target.value.split("\n") }); setConfirmed(false); }} />
        {adopt.kind === "compose" && <TextField size="small" multiline label={t("services.env_paths")} value={adopt.env_files.join("\n")} onChange={e => { setAdopt({ ...adopt, env_files: e.target.value.split("\n").filter(Boolean) }); setConfirmed(false); }} />}
        <TextField size="small" label={t("services.health_url")} value={adopt.health_url} onChange={e => { setAdopt({ ...adopt, health_url: e.target.value }); setConfirmed(false); }} />
      </>}
      <FormControlLabel control={<Checkbox checked={confirmed} onChange={(_, v) => setConfirmed(v)} />} label={t("services.confirm")} />
    </Stack>}</DialogContent><DialogActions><Button disabled={busy} onClick={() => setAdopt(undefined)}>{t("virtualnet.cancel")}</Button><Button variant="contained" disabled={busy || !confirmed} onClick={() => void action(async () => { await operate("adopt", { target: adopt, confirmed }); setAdopt(undefined); await reload(); })}>{t("services.adopt")}</Button></DialogActions></Dialog>
    <Dialog open={!!editor} onClose={() => !busy && setEditor(undefined)} maxWidth="lg" fullWidth><DialogTitle>{t("services.edit")} — {editor?.name}</DialogTitle><DialogContent><Box component="fieldset" disabled={busy} sx={{ border: 0, p: 0, m: 0, minWidth: 0 }}><Stack spacing={2} sx={{ pt: 1 }}>
      <Alert severity="warning">{t("services.edit_hint")}</Alert>
      {error && <Alert severity="error">{error}</Alert>}
      {editor?.kind === "compose" && <Paper variant="outlined" sx={{ p: 2, borderRadius: "12px", bgcolor: "var(--md-sys-color-surface-container-low)" }}><Stack spacing={1.5}>
        <Typography variant="subtitle1">{t("services.form_title")}</Typography>
        <TextField size="small" select label={t("services.config_paths")} value={formFile} onChange={e => setFormFile(e.target.value)}>{files.map(f => <MenuItem key={f.path} value={f.path}>{f.path}</MenuItem>)}</TextField>
        <TextField size="small" label={t("services.service_key")} value={formService} onChange={e => setFormService(e.target.value)} />
        {["image", "command", "ports", "volumes", "networks"].map(key => <TextField key={key} size="small" multiline={key !== "image"} label={t(`services.field_${key}`)} value={formFields[key] || ""} onChange={e => setFormFields({ ...formFields, [key]: e.target.value })} />)}
        <Button variant="outlined" sx={{ alignSelf: "flex-start" }} disabled={busy || !formService || !Object.values(formFields).some(Boolean)} onClick={() => void action(async () => { const result = await operate("fields", { target_id: editor.id, files, form_file: formFile, form_service: formService, form_fields: Object.fromEntries(Object.entries(formFields).filter(([, v]) => v.trim())) }); setFiles(result.files); setToken(""); setConfirmed(false); })}>{t("services.form_draft")}</Button>
      </Stack></Paper>}
      {files.map((file, i) => <TextField key={file.path} size="small" multiline minRows={10} label={file.path} value={file.content} slotProps={{ input: { sx: { fontFamily: "var(--font-mono)", fontSize: 13 } } }} onChange={e => { setFiles(files.map((f, n) => n === i ? { ...f, content: e.target.value } : f)); setToken(""); setConfirmed(false); }} />)}
      <Typography variant="subtitle2">{t("services.diff")}</Typography><Box component="pre" sx={{ ...codePreviewSx, maxHeight: 280, overflow: "auto" }}>{sourceDiff(original?.files || [], files)}</Box>
      <Stack direction="row" spacing={1}><TextField size="small" label={t("services.backup")} value={backup} onChange={e => setBackup(e.target.value)} /><Button variant="outlined" disabled={busy || !backup} onClick={() => void action(async () => { const result = await operate("backup-read", { target_id: editor?.id, backup_id: backup }); setFiles(result.preview.files); setToken(""); setConfirmed(false); })}>{t("services.load_backup")}</Button></Stack>
      {warnings.map((w, i) => <Alert severity="warning" key={i}>{w}</Alert>)}
      <FormControlLabel control={<Checkbox checked={confirmed} disabled={!token} onChange={(_, v) => setConfirmed(v)} />} label={t("services.confirm_apply")} />
    </Stack></Box></DialogContent><DialogActions><Button disabled={busy} onClick={() => setEditor(undefined)}>{t("virtualnet.cancel")}</Button><Button variant="outlined" disabled={busy || !authorized} onClick={() => void action(async () => { setToken(""); const result = await operate("validate", { target_id: editor?.id, digest: original?.digest, files }); setFiles(result.preview.files); setToken(result.token); setWarnings(result.preview.warnings); setConfirmed(false); })}>{t("services.validate")}</Button><Button color="warning" variant="contained" disabled={busy || !authorized || !token || !confirmed} onClick={() => void action(async () => { const applyToken = token; setToken(""); setConfirmed(false); const result = await operate("apply", { target_id: editor?.id, token: applyToken, confirmed }); setNotice(result.preview?.warnings?.join("\n") || t("services.completed")); setEditor(undefined); await reload(); })}>{t("services.apply")}</Button></DialogActions></Dialog>
    <Dialog open={!!pending} onClose={() => !busy && setPending(undefined)} maxWidth="sm" fullWidth><DialogTitle>{t("services.confirm_title")}</DialogTitle><DialogContent><Stack spacing={2}>{error && <Alert severity="error">{error}</Alert>}<Typography>{pending?.action === "policy" ? `${selectedHost?.name || hostID} · ${t("services.save_policy")}` : `${pending?.target.name} · ${pending?.action}`}</Typography><Alert severity="warning">{pending?.action === "policy" ? t("services.policy_hint") : t("services.operation_hint")}</Alert><FormControlLabel control={<Checkbox checked={confirmed} onChange={(_, v) => setConfirmed(v)} />} label={t("services.confirm")} /></Stack></DialogContent><DialogActions><Button disabled={busy} onClick={() => setPending(undefined)}>{t("virtualnet.cancel")}</Button><Button variant="contained" disabled={busy || !confirmed || !authorized} onClick={() => void action(async () => {
      if (!pending) return;
      let digest = ""; if (pending.target.kind === "compose" && pending.action !== "policy" && pending.action !== "release") digest = (await operate("read", { target_id: pending.target.id })).preview.digest;
      const result = await operate(pending.action, { target_id: pending.target.id, confirmed, digest, policy });
      setNotice(result.output || result.preview?.warnings?.join("\n") || t("services.completed")); setPending(undefined); await reload();
    })}>{t("services.execute")}</Button></DialogActions></Dialog>
  </Stack>;
}
