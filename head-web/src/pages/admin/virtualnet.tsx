import { useCallback, useEffect, useState } from "react";
import { Alert, Box, Button, Checkbox, Chip, CircularProgress, Dialog, DialogActions, DialogContent, DialogTitle, FormControlLabel, MenuItem, Paper, Stack, Table, TableBody, TableCell, TableHead, TableRow, TextField as MuiTextField, Typography } from "@mui/material";
import type { TextFieldProps } from "@mui/material/TextField";
import { useTranslation } from "react-i18next";
import AdminPageTitle, { AdminSectionTitle } from "@/components/admin/AdminPageTitle";
import { useRPC2Call } from "@/contexts/RPC2Context";
import { materialSymbol } from "@/theme/MaterialSymbol";
import { virtualnetErrorKey } from "@/utils/virtualnet";
import NodePermissions from "./NodePermissions";
import EasyTierNetwork from "./EasyTierNetwork";

const SettingsIcon = materialSymbol("Settings");
const RefreshIcon = materialSymbol("Refresh");

// The global medium input theme uses border-box with a content-only height.
// Use the supported compact size and reserve label/helper space in this dialog.
function TextField(props: TextFieldProps) {
  return <MuiTextField {...props} size="small" fullWidth slotProps={{ inputLabel: { shrink: true } }} />;
}

type Peer = { id: string; hostname: string; ipv4: string; ipv6: string; version: string; local: boolean; hops: number; latency_ms: number };
type Profile = { peer_id: string; host_id?: string; address: string; port: number; username: string; fingerprint: string; auth_type: string; sudo: boolean; node_uuid: string; has_credentials: boolean; paused: boolean };
type Job = { id: string; peer_id: string; status: string; stage: string; error: string };
type Form = Omit<Profile, "node_uuid" | "has_credentials" | "paused"> & { password: string; private_key: string; passphrase: string; sudo_password: string };
type DeploymentSettings = { control_url: string; control_ip: string; easytier_rpc?: string; easytier_instance?: string };
type InstallationCheck = { confirmation_token: string; requires_overwrite: boolean; directory: string; node_uuid: string; installation: { directory: boolean; compose: boolean; running: boolean } };

export default function VirtualNetwork() {
  const { t } = useTranslation();
  const { call } = useRPC2Call();
  const [discovery, setDiscovery] = useState<{ rpc: string; instance: string; peers: Peer[] }>();
  const [profiles, setProfiles] = useState<Profile[]>([]);
  const [jobs, setJobs] = useState<Job[]>([]);
  const [error, setError] = useState("");
  const [message, setMessage] = useState("");
  const [loading, setLoading] = useState(true);
  const [loaded, setLoaded] = useState(false);
  const [busy, setBusy] = useState(false);
  const [form, setForm] = useState<Form | null>(null);
  const [verified, setVerified] = useState(false);
  const [confirm, setConfirm] = useState<Peer | null>(null);
  const [forgetConfirm, setForgetConfirm] = useState<Peer | null>(null);
  const [installationCheck, setInstallationCheck] = useState<InstallationCheck | null>(null);
  const [overwriteConfirmed, setOverwriteConfirmed] = useState(false);
  const [lifecycleConfirm,setLifecycleConfirm] = useState<{peer:Peer;action:"pause"|"resume";check:InstallationCheck}|null>(null);
  const [probe, setProbe] = useState("");
  const [discoverError, setDiscoverError] = useState("");
  const [settings, setSettings] = useState<DeploymentSettings>();
  const [settingsForm, setSettingsForm] = useState<DeploymentSettings | null>(null);
  const [permissionsPeer, setPermissionsPeer] = useState<Peer | null>(null);
  const [permissionsTab, setPermissionsTab] = useState(0);
  const refresh = useCallback(async () => {
    const [d, p, j, s] = await Promise.allSettled([
      call("admin:virtualnet.discover", {}), call("admin:virtualnet.profiles", {}), call("admin:virtualnet.jobs", {}),
      call("admin:virtualnet.settings", {}),
    ]);
    if (d.status === "fulfilled") { setDiscovery(d.value); setDiscoverError(""); }
    else { setDiscovery(undefined); setDiscoverError(String(d.reason)); }
    if (p.status === "fulfilled") setProfiles(p.value || []);
    if (j.status === "fulfilled") setJobs(j.value || []);
    if (s.status === "fulfilled") setSettings(s.value);
    else setSettings(undefined);
    if (p.status === "rejected" || j.status === "rejected" || s.status === "rejected") throw Error(t("virtualnet.load_failed"));
  }, [call, t]);
  useEffect(() => {
    let active = true;
    setLoading(true);
    void refresh()
      .catch(e => { if (active) setError(String(e)); })
      .finally(() => { if (active) { setLoading(false); setLoaded(true); } });
    return () => { active = false; };
  }, [refresh]);
  // Admin routes can stay mounted while visiting Servers. Refresh lightweight
  // associations on return, not the EasyTier CLI on every focus/poll.
  const refreshAssociations = useCallback(async () => {
    const [p, j] = await Promise.all([call("admin:virtualnet.profiles", {}), call("admin:virtualnet.jobs", {})]);
    setProfiles(p || []); setJobs(j || []);
  }, [call]);
  useEffect(() => {
    const onReturn = () => { if (document.visibilityState === "visible") void refreshAssociations().catch(e => setError(String(e))); };
    window.addEventListener("focus", onReturn);
    document.addEventListener("visibilitychange", onReturn);
    const timer = window.setInterval(onReturn, 5000);
    return () => { window.removeEventListener("focus", onReturn); document.removeEventListener("visibilitychange", onReturn); window.clearInterval(timer); };
  }, [refreshAssociations]);
  useEffect(() => {
    if (!jobs.some(j => j.status === "running")) return;
    const timer = window.setInterval(() => { void refreshAssociations().catch(e => setError(String(e))); }, 3000);
    return () => window.clearInterval(timer);
  }, [refreshAssociations, jobs]);
  async function action(fn: () => Promise<void>) {
    setBusy(true); setError(""); setMessage("");
    try { await fn(); } catch (e) { const key = virtualnetErrorKey(e); setError(key ? t(key) : String(e)); } finally { setBusy(false); }
  }
  async function inspectDeployment(peer: Peer,force=false) {
    if (profiles.find(p=>p.peer_id===peer.id)?.paused && !force) { await inspectLifecycle(peer,"resume"); return; }
    setInstallationCheck(null); setOverwriteConfirmed(false);
    const result = await call("admin:virtualnet.inspect", { peer_id: peer.id });
    setInstallationCheck(result); setConfirm(peer);
  }
  async function inspectLifecycle(peer:Peer,action:"pause"|"resume") {
    const check = await call("admin:virtualnet.inspect", {peer_id:peer.id,action});
    setLifecycleConfirm({peer,action,check});
  }
  function edit(peer: Peer) {
    const p = profiles.find(p => p.peer_id === peer.id);
    setForm({ peer_id: peer.id, address: p?.address || peer.ipv4 || peer.ipv6, port: p?.port || 22,
      username: p?.username || "root", fingerprint: p?.fingerprint || "", auth_type: p?.auth_type || "key", sudo: p?.sudo || false,
      password: "", private_key: "", passphrase: "", sudo_password: "" });
    setVerified(false); setProbe(""); setError(""); setMessage("");
  }
  const field = (key: keyof Form, value: string | boolean | number) => {
    if (!form) return;
    if (["fingerprint", "address", "port"].includes(key)) setVerified(false);
    if (["address", "port"].includes(key)) setProbe("");
    setForm({ ...form, [key]: value });
  };
  return <Stack spacing={2.5}>
    <Stack direction={{ xs: "column", sm: "row" }} spacing={1.5} sx={{ justifyContent: "space-between", alignItems: { sm: "center" } }}>
      <AdminPageTitle description="管理 EasyTier 单一虚拟网络、设备发现及受管 ENB Node 节点部署。">
        {t("virtualnet.title")}
      </AdminPageTitle>
      <Stack direction="row" spacing={1} sx={{ flexWrap: "wrap" }}>
        <Button variant="outlined" startIcon={<SettingsIcon />} disabled={busy || !settings} onClick={() => { setError(""); setSettingsForm({ ...settings, control_url: settings?.control_url || "", control_ip: settings?.control_ip || "" }); }}>{t("virtualnet.deployment_settings")}</Button>
        <Button variant="outlined" startIcon={<RefreshIcon />} disabled={busy} onClick={() => void action(refresh)}>{t("virtualnet.refresh")}</Button>
      </Stack>
    </Stack>
    <EasyTierNetwork onChanged={refresh} hasDiscoveredNetwork={!!discovery?.peers.length} />
    <Alert severity="info">已发现设备可直接配置 SSH 和部署 Node，无需导入网络。需要托管组网时，可在上方复用当前发现配置并补全缺失信息；不会自动接管或修改已有 EasyTier。</Alert>
    <Alert severity="info">{t("virtualnet.deletion_notice")}</Alert>
    {loaded && !settings && <Alert severity="warning">{t("virtualnet.load_failed")}</Alert>}
    {settings && !settings.control_url && <Alert severity="warning" action={<Button color="inherit" onClick={() => setSettingsForm({ ...settings })}>{t("virtualnet.deployment_settings")}</Button>}>{t("virtualnet.control_missing")}</Alert>}
    {error && <Alert severity="error">{error}</Alert>}
    {message && <Alert severity="success">{message}</Alert>}
    {discoverError && <Alert severity="warning">{discoverError}</Alert>}
    {(settings?.control_url || discovery) && (
      <Stack direction="row" sx={{ gap: 1, flexWrap: "wrap" }}>
        {settings?.control_url && <Chip size="small" variant="outlined" className="enb-mono" label={`${t("virtualnet.control_url")}: ${settings.control_url}${settings.control_ip ? ` → ${settings.control_ip}` : ""}`} />}
        {discovery && <Chip size="small" variant="outlined" className="enb-mono" label={`RPC: ${discovery.rpc} · ${t("virtualnet.instance")}: ${discovery.instance || t("virtualnet.default_instance")}`} />}
      </Stack>
    )}
    <Paper variant="outlined" sx={{ overflowX: "auto", borderRadius: "16px", bgcolor: "background.paper" }}><Table size="small">
      <TableHead sx={{ bgcolor: "var(--md-sys-color-surface-container-low)" }}><TableRow>{["device", "addresses", "route", "version", "ssh", "actions"].map(k => <TableCell key={k} sx={{ fontWeight: 600 }}>{t(`virtualnet.${k}`)}</TableCell>)}</TableRow></TableHead>
      <TableBody>{loading && !discovery?.peers.length ? (
        <TableRow>
          <TableCell colSpan={6} align="center" sx={{ py: 3 }}>
            <Stack direction="row" spacing={1} sx={{ alignItems: "center", justifyContent: "center" }}>
              <CircularProgress size={16} />
              <Typography variant="body2" color="text.secondary">{t("common.loading")}</Typography>
            </Stack>
          </TableCell>
        </TableRow>
      ) : !discovery?.peers.length ? (
        <TableRow>
          <TableCell colSpan={6} align="center" sx={{ py: 3 }}>
            <Typography variant="body2" color="text.secondary">
              {discoverError ? t("virtualnet.load_failed") : "暂未发现虚拟网络设备。"}
            </Typography>
          </TableCell>
        </TableRow>
      ) : discovery.peers.map(peer => {
        const profile = profiles.find(p => p.peer_id === peer.id);
        return <TableRow key={peer.id} hover>
          <TableCell>{peer.hostname || peer.id}{peer.local && ` (${t("virtualnet.local")})`}<Typography variant="caption" className="enb-mono" sx={{ display: "block", color: "text.secondary" }}>{peer.id}</Typography></TableCell>
          <TableCell className="enb-mono">{peer.ipv4 || "—"}<br />{peer.ipv6 || "—"}</TableCell>
          <TableCell className="enb-mono">{peer.local ? "—" : `${peer.hops} hop · ${peer.latency_ms} ms`}</TableCell>
          <TableCell className="enb-mono">{peer.version}</TableCell>
           <TableCell><span className={profile?.has_credentials ? "enb-mono" : undefined}>{profile?.has_credentials ? `${profile.username}@${profile.address}:${profile.port}` : t("virtualnet.not_configured")}</span>{profile?.node_uuid && <Typography variant="caption" className="enb-mono" sx={{ display: "block", color: "text.secondary" }}>Node: {profile.node_uuid}</Typography>}{profile?.paused && <Typography variant="caption" color="warning.main">{t("virtualnet.paused")}</Typography>}</TableCell>
          <TableCell>{!peer.local && <Stack direction="row" sx={{ flexWrap: "wrap", gap: 0.75 }}>
            <Button size="small" variant="outlined" disabled={busy} onClick={() => profile?.host_id ? setMessage("此设备保留入网前的 SSH 管理地址，请在上方对应服务器更新 SSH 凭据。") : edit(peer)}>{profile?.host_id ? "上方管理 SSH" : t("virtualnet.configure")}</Button>
            <Button size="small" variant="outlined" disabled={busy || !profile?.has_credentials} onClick={() => { setPermissionsTab(0); setPermissionsPeer(peer); }}>{t("hostctl.title")}</Button>
            <Button size="small" variant="outlined" disabled={busy || !profile?.has_credentials || !profile.node_uuid || profile.paused} onClick={() => { setPermissionsTab(5); setPermissionsPeer(peer); }}>升级 Node</Button>
            <Button size="small" variant="text" disabled={busy || !profile?.has_credentials} onClick={() => void action(async () => { await call("admin:virtualnet.test", { peer_id: peer.id }); setMessage(t("virtualnet.test_ok")); })}>{t("virtualnet.test")}</Button>
            <Button size="small" variant="contained" disabled={busy || !profile?.has_credentials || !settings?.control_url} onClick={() => void action(() => inspectDeployment(peer))}>{t("virtualnet.deploy")}</Button>
            <Button size="small" variant="text" color="warning" disabled={busy || !profile?.has_credentials} onClick={() => void action(() => inspectLifecycle(peer,"pause"))}>{t("virtualnet.pause")}</Button>
            <Button size="small" variant="text" disabled={busy || !profile?.has_credentials || !profile.node_uuid} onClick={() => void action(() => inspectLifecycle(peer,"resume"))}>{t("virtualnet.resume")}</Button>
            {profile?.paused && <Button size="small" variant="outlined" color="error" disabled={busy || !profile.has_credentials || !settings?.control_url} onClick={()=>void action(()=>inspectDeployment(peer,true))}>{t("virtualnet.force_deploy")}</Button>}
            <Button size="small" variant="text" color="warning" disabled={busy || !profile?.has_credentials} onClick={() => { setError(""); setForgetConfirm(peer); }}>{t("virtualnet.forget")}</Button>
          </Stack>}</TableCell>
        </TableRow>;
      })}</TableBody>
    </Table></Paper>
    <AdminSectionTitle>{t("virtualnet.jobs")}</AdminSectionTitle>
    {jobs.filter(job => !job.stage.startsWith("easytier_")).map(job => <Paper key={job.id} variant="outlined" sx={{ p: 2, borderRadius: "16px", bgcolor: "background.paper" }}><Stack spacing={1}><Stack direction="row" spacing={1} sx={{ alignItems: "center", flexWrap: "wrap" }}><Typography className="enb-mono" variant="body2" sx={{ fontWeight: 600 }}>{job.peer_id}</Typography><Chip size="small" color={job.status === "succeeded" ? "success" : job.status === "running" ? "primary" : "warning"} label={job.status} /><Typography variant="body2" color="text.secondary">{job.stage}</Typography></Stack>{job.error && <Alert severity="warning">{job.error}</Alert>}</Stack></Paper>)}
    <Dialog className="enb-virtualnet-ssh-dialog" open={!!form} onClose={() => !busy && setForm(null)} maxWidth="sm" fullWidth>
      <DialogTitle>{t("virtualnet.configure")}</DialogTitle>
      <DialogContent sx={{ overflowY: "auto" }}><Stack spacing={2.5} sx={{ pt: 1, "& .MuiTextField-root": { flexShrink: 0 }, "& .MuiInputBase-root:not(.MuiInputBase-multiline)": { height: 40, minHeight: 40 }, "& .MuiFormHelperText-root": { mx: 0, mt: 0.75 }, "& .MuiFormControlLabel-root": { mx: 0, alignItems: "flex-start" }, "& .MuiFormControlLabel-label": { pt: 1, overflowWrap: "anywhere" } }}>
        <Alert severity="info">{t("virtualnet.credentials_notice")}</Alert>
        {error && <Alert severity="error">{error}</Alert>}
        {form && <>
          <TextField select label={t("virtualnet.addresses")} value={form.address} onChange={e => field("address", e.target.value)}>{[discovery?.peers.find(p => p.id === form.peer_id)?.ipv4, discovery?.peers.find(p => p.id === form.peer_id)?.ipv6].filter(Boolean).map(ip => <MenuItem key={ip} value={ip}>{ip}</MenuItem>)}</TextField>
          <TextField label={t("virtualnet.port")} type="number" value={form.port} onChange={e => field("port", Number(e.target.value))} />
          <TextField label={t("virtualnet.username")} value={form.username} onChange={e => field("username", e.target.value)} autoComplete="off" />
          <Alert severity="info">{t("virtualnet.connection_hint")}</Alert>
          <Button variant="outlined" disabled={busy} onClick={() => void action(async () => { const v = await call("admin:virtualnet.fingerprint", { peer_id: form.peer_id, address: form.address, port: form.port }); setProbe(v.fingerprint); })}>{t("virtualnet.probe")}</Button>
          {probe && <Alert severity="warning" sx={{ overflowWrap: "anywhere" }}>{t("virtualnet.probe_warning")}<br />{probe}</Alert>}
          <TextField label={t("virtualnet.fingerprint")} value={form.fingerprint} onChange={e => field("fingerprint", e.target.value.trim())} placeholder="SHA256:…" />
          <FormControlLabel control={<Checkbox checked={verified} onChange={(_, v) => setVerified(v)} />} label={t("virtualnet.verified")} />
          <TextField select label={t("virtualnet.auth")} value={form.auth_type} onChange={e => field("auth_type", e.target.value)}><MenuItem value="key">{t("virtualnet.key")}</MenuItem><MenuItem value="password">{t("virtualnet.password")}</MenuItem></TextField>
          {form.auth_type === "key" ? <>
            <TextField label={t("virtualnet.key")} type="password" value={form.private_key} onChange={e => field("private_key", e.target.value)} autoComplete="new-password" helperText={t("virtualnet.key_hint")} />
            <Button variant="outlined" component="label" disabled={busy}>{t("virtualnet.import_key")}<input hidden disabled={busy} type="file" onChange={e => { const file = e.target.files?.[0]; e.target.value = ""; if (!file) return; if (file.size > 65536) { setError(t("virtualnet.key_too_large")); return; } void file.text().then(v => field("private_key", v)).catch(err => setError(String(err))); }} /></Button>
            <TextField label={t("virtualnet.passphrase")} type="password" value={form.passphrase} onChange={e => field("passphrase", e.target.value)} autoComplete="new-password" />
          </> : <TextField label={t("virtualnet.password")} type="password" value={form.password} onChange={e => field("password", e.target.value)} autoComplete="new-password" />}
          <FormControlLabel control={<Checkbox checked={form.sudo} onChange={(_, v) => field("sudo", v)} />} label={t("virtualnet.sudo")} />
          {form.sudo && <TextField label={t("virtualnet.sudo_password")} type="password" value={form.sudo_password} onChange={e => field("sudo_password", e.target.value)} autoComplete="new-password" helperText={t("virtualnet.sudo_hint")} />}
        </>}
      </Stack></DialogContent>
      <DialogActions><Button disabled={busy} onClick={() => setForm(null)}>{t("virtualnet.cancel")}</Button><Button variant="contained" disabled={busy || !verified} onClick={() => form && void action(async () => { await call("admin:virtualnet.save", form); setForm(null); await refresh(); })}>{t("virtualnet.save")}</Button></DialogActions>
    </Dialog>
    <Dialog open={!!lifecycleConfirm} onClose={()=>!busy&&setLifecycleConfirm(null)} maxWidth="sm" fullWidth>
      <DialogTitle>{t(lifecycleConfirm?.action==="pause"?"virtualnet.pause":"virtualnet.resume")} — {lifecycleConfirm?.peer.hostname}</DialogTitle>
      <DialogContent><Stack spacing={2}>
        <Alert severity="warning">{t(lifecycleConfirm?.action==="pause"?"virtualnet.pause_notice":"virtualnet.resume_notice")}</Alert>
        <Typography>{t("virtualnet.installation_detected",{directory:lifecycleConfirm?.check.installation.directory?t("virtualnet.detected_yes"):t("virtualnet.detected_no"),compose:lifecycleConfirm?.check.installation.compose?t("virtualnet.detected_yes"):t("virtualnet.detected_no"),running:lifecycleConfirm?.check.installation.running?t("virtualnet.detected_yes"):t("virtualnet.detected_no")})}</Typography>
        {error&&<Alert severity="error">{error}</Alert>}
      </Stack></DialogContent>
      <DialogActions><Button disabled={busy} onClick={()=>setLifecycleConfirm(null)}>{t("virtualnet.cancel")}</Button><Button variant="contained" disabled={busy} onClick={()=>lifecycleConfirm&&void action(async()=>{await call(`admin:virtualnet.${lifecycleConfirm.action}`,{peer_id:lifecycleConfirm.peer.id,confirmation_token:lifecycleConfirm.check.confirmation_token});setLifecycleConfirm(null);await refresh();})}>{t("virtualnet.confirm_lifecycle")}</Button></DialogActions>
    </Dialog>
    <Dialog open={settingsForm !== null} onClose={() => !busy && setSettingsForm(null)} maxWidth="sm" fullWidth>
      <DialogTitle>{t("virtualnet.deployment_settings")}</DialogTitle>
      <DialogContent sx={{ overflowY: "auto" }}><Stack spacing={2.5} sx={{ pt: 1, "& .MuiInputBase-root": { minHeight: 40 }, "& .MuiFormHelperText-root": { mx: 0 } }}>
        <Alert severity="info">{t("virtualnet.control_hint")}</Alert>
        {error && <Alert severity="error">{error}</Alert>}
        {settingsForm && <>
		  <TextField label="EasyTier RPC 地址" value={settingsForm.easytier_rpc || ""} onChange={e => setSettingsForm({ ...settingsForm, easytier_rpc: e.target.value })} placeholder="127.0.0.1:15888" helperText="留空使用宿主机环境配置；这里只选择现有 EasyTier RPC，不修改组网配置。" />
		  <TextField label="EasyTier 实例名（可选）" value={settingsForm.easytier_instance || ""} onChange={e => setSettingsForm({ ...settingsForm, easytier_instance: e.target.value })} />
          <TextField label={t("virtualnet.control_url")} value={settingsForm.control_url} onChange={e => setSettingsForm({ ...settingsForm, control_url: e.target.value })} placeholder="https://head.example.com" helperText={t("virtualnet.control_url_hint")} />
          <TextField label={t("virtualnet.control_ip")} value={settingsForm.control_ip} onChange={e => setSettingsForm({ ...settingsForm, control_ip: e.target.value })} helperText={t("virtualnet.control_ip_hint")} />
        </>}
      </Stack></DialogContent>
      <DialogActions><Button disabled={busy} onClick={() => setSettingsForm(null)}>{t("virtualnet.cancel")}</Button><Button variant="contained" disabled={busy} onClick={() => settingsForm && void action(async () => { await call("admin:virtualnet.settings.save", settingsForm); setSettingsForm(null); await refresh(); setMessage(t("virtualnet.settings_saved")); })}>{t("virtualnet.save_settings")}</Button></DialogActions>
    </Dialog>
    <Dialog open={!!confirm} onClose={() => !busy && setConfirm(null)}>
      <DialogTitle>{t("virtualnet.deploy")} — {confirm?.hostname}</DialogTitle>
      <DialogContent><Stack spacing={2}>
        <Alert severity="warning">{t("virtualnet.deploy_notice")}</Alert>
        <Typography sx={{ overflowWrap: "anywhere" }}>{t("virtualnet.control_url")}: {settings?.control_url}{settings?.control_ip && ` → ${settings.control_ip}`}</Typography>
        <Typography>{t("virtualnet.installation_detected", { directory: installationCheck?.installation.directory ? t("virtualnet.detected_yes") : t("virtualnet.detected_no"), compose: installationCheck?.installation.compose ? t("virtualnet.detected_yes") : t("virtualnet.detected_no"), running: installationCheck?.installation.running ? t("virtualnet.detected_yes") : t("virtualnet.detected_no") })}</Typography>
        {installationCheck?.requires_overwrite && <>
          <Alert severity="error">{t("virtualnet.overwrite_warning")}</Alert>
          <FormControlLabel control={<Checkbox checked={overwriteConfirmed} onChange={(_,v) => setOverwriteConfirmed(v)} />} label={t("virtualnet.overwrite_confirm")} />
        </>}
        {error && <Alert severity="error">{error}</Alert>}
      </Stack></DialogContent>
      <DialogActions><Button disabled={busy} onClick={() => setConfirm(null)}>{t("virtualnet.cancel")}</Button><Button variant="contained" color={installationCheck?.requires_overwrite ? "error" : "primary"} disabled={busy || !installationCheck || (!!installationCheck.requires_overwrite && !overwriteConfirmed)} onClick={() => confirm && installationCheck && void action(async () => { await call("admin:virtualnet.deploy", { peer_id: confirm.id, confirmation_token: installationCheck.confirmation_token, overwrite_confirmed: overwriteConfirmed }); setConfirm(null); await refresh(); })}>{installationCheck?.requires_overwrite ? t("virtualnet.force_deploy") : t("virtualnet.confirm_deploy")}</Button></DialogActions>
    </Dialog>
    <Dialog open={!!forgetConfirm} onClose={() => !busy && setForgetConfirm(null)} maxWidth="sm" fullWidth>
      <DialogTitle>{t("virtualnet.forget")} — {forgetConfirm?.hostname || forgetConfirm?.id}</DialogTitle>
      <DialogContent><Stack spacing={2}>
        <Alert severity="warning">{t("virtualnet.credentials_notice")}</Alert>
        {error && <Alert severity="error">{error}</Alert>}
      </Stack></DialogContent>
      <DialogActions>
        <Button disabled={busy} onClick={() => setForgetConfirm(null)}>{t("virtualnet.cancel")}</Button>
        <Button variant="contained" color="warning" disabled={busy} startIcon={busy ? <CircularProgress size={16} color="inherit" /> : undefined} onClick={() => forgetConfirm && void action(async () => { await call("admin:virtualnet.delete", { peer_id: forgetConfirm.id }); setForgetConfirm(null); await refresh(); })}>{t("virtualnet.forget")}</Button>
      </DialogActions>
    </Dialog>
    <Box />
    {permissionsPeer && <NodePermissions peer={permissionsPeer} initialTab={permissionsTab} onClose={() => setPermissionsPeer(null)} />}
  </Stack>;
}
