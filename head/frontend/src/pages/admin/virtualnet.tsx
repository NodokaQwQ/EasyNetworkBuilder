import { useCallback, useEffect, useRef, useState } from "react";
import { useLocation } from "react-router-dom";
import { Alert, Box, Button, Checkbox, Chip, CircularProgress, Dialog, DialogActions, DialogContent, DialogTitle, Divider, FormControlLabel, MenuItem, Paper, Stack, Tab, Table, TableBody, TableCell, TableHead, TableRow, Tabs, TextField as MuiTextField, Typography } from "@mui/material";
import type { TextFieldProps } from "@mui/material/TextField";
import { useTranslation } from "react-i18next";
import AdminPageTitle, { AdminSectionTitle } from "@/components/admin/AdminPageTitle";
import { useRPC2Call } from "@/contexts/RPC2Context";
import { materialSymbol } from "@/theme/MaterialSymbol";
import { orderVirtualnetTableRows, virtualnetErrorKey } from "@/utils/virtualnet";
import NodePermissions, { type NodePermissionPanel } from "./NodePermissions";
import { taskStageLabel, taskStatusLabel } from "@/utils/operationLabels";
import EasyTierNetwork from "./EasyTierNetwork";
import RemoveVirtualDevice from "./RemoveVirtualDevice";
import { confirmAdminPasskey } from "@/utils/webauthn";
import { createRandomId } from "@/utils/randomId";

const SettingsIcon = materialSymbol("Settings");
const ManageIcon = materialSymbol("Tune");
const RefreshIcon = materialSymbol("Refresh");
const ServerIcon = materialSymbol("Dns");
const NodeIcon = materialSymbol("Hub");
const TestIcon = materialSymbol("CheckCircle");
const KeyIcon = materialSymbol("VpnKey");
const RocketIcon = materialSymbol("PlayArrow");
const PauseIcon = materialSymbol("Stop");

// The global medium input theme uses border-box with a content-only height.
// Use the supported compact size and reserve label/helper space in this dialog.
function TextField(props: TextFieldProps) {
  return <MuiTextField {...props} size="small" fullWidth slotProps={{ inputLabel: { shrink: true } }} />;
}

type Peer = { id: string; hostname: string; ipv4: string; ipv6: string; version: string; local: boolean; hops: number; latency_ms: number };
type Profile = { peer_id: string; updated_at: string; host_id?: string; virtual_ipv4?: string; address: string; port: number; username: string; fingerprint: string; auth_type: string; sudo: boolean; node_uuid: string; node_order?: number; has_credentials: boolean; paused: boolean };
type Job = { id: string; peer_id: string; status: string; stage: string; error: string };
type Form = Omit<Profile, "node_uuid" | "node_order" | "has_credentials" | "paused" | "updated_at"> & { password: string; private_key: string; passphrase: string; sudo_password: string };
type ExistingHostForm = { peer_id: string; hostname: string; ipv4: string; listen_port: number; ws_port: number; wss_port: number; quic_port: number; faketcp_port: number; rpc_port: number };
type DeploymentSettings = { control_url: string; control_ip: string; easytier_rpc?: string; easytier_instance?: string };
type InstallationCheck = { confirmation_token: string; requires_overwrite: boolean; stale_devices?: Pick<Profile, "peer_id" | "node_uuid" | "updated_at">[]; directory: string; node_uuid: string; installation: { directory: boolean; compose: boolean; running: boolean } };
type ManagerGroup = "node" | "server";
type NodeSubTab = "deploy" | "upgrade" | "permissions";
type ServerSubTab = "ssh" | "host_permissions" | "terminal" | "files" | "commands" | "docker" | "danger";

const headHostID = "head:self";
const headHostPeer: Peer = { id: headHostID, hostname: "Head 宿主机", ipv4: "", ipv6: "", version: "—", local: false, hops: 0, latency_ms: 0 };

const cardSx = {
  p: 2,
  borderRadius: "16px",
  bgcolor: "background.paper",
} as const;

const subTabsBarSx = {
  bgcolor: "var(--md-sys-color-surface-container-low)",
  border: "1px solid",
  borderColor: "divider",
  borderRadius: "12px",
  p: 0.5,
  "& .MuiTabs-root": { minHeight: 36 },
  "& .MuiTabs-indicator": { display: "none" },
  "& .MuiTabs-flexContainer": { gap: 0.5 },
  "& .MuiTab-root": {
    minHeight: 36,
    minWidth: "auto",
    px: 1.5,
    py: 0.5,
    borderRadius: "8px",
    fontSize: 13,
    fontWeight: 600,
    color: "text.secondary",
    "&.Mui-selected": {
      bgcolor: "var(--md-sys-color-secondary-container)",
      color: "var(--md-sys-color-on-secondary-container)",
    },
  },
} as const;

function profilePeer(profile: Profile): Peer {
  return { id: profile.peer_id, hostname: profile.address, ipv4: profile.virtual_ipv4 || "", ipv6: "", version: "—", local: false, hops: 0, latency_ms: 0 };
}

export default function VirtualNetwork() {
  const { t } = useTranslation();
  const { call } = useRPC2Call();
  const { pathname } = useLocation();
  const wasActiveRoute = useRef(pathname.startsWith("/admin/virtualnet"));
  const [discovery, setDiscovery] = useState<{ rpc: string; instance: string; peers: Peer[] }>();
  const [profiles, setProfiles] = useState<Profile[]>([]);
  const [jobs, setJobs] = useState<Job[]>([]);
  const [error, setError] = useState("");
  const [message, setMessage] = useState("");
  const [loading, setLoading] = useState(true);
  const [loaded, setLoaded] = useState(false);
  const [busy, setBusy] = useState(false);
  const [permissionsBusy, setPermissionsBusy] = useState(false);
  const [form, setForm] = useState<Form | null>(null);
  const [existingHostForm, setExistingHostForm] = useState<ExistingHostForm | null>(null);
  const [verified, setVerified] = useState(false);
  const [confirm, setConfirm] = useState<Peer | null>(null);
  const [forgetConfirm, setForgetConfirm] = useState<Peer | null>(null);
  const [installationCheck, setInstallationCheck] = useState<InstallationCheck | null>(null);
  const [overwriteConfirmed, setOverwriteConfirmed] = useState(false);
  const [lifecycleConfirm, setLifecycleConfirm] = useState<{ peer: Peer; action: "pause" | "resume"; check: InstallationCheck } | null>(null);
  const [probe, setProbe] = useState("");
  const [discoverError, setDiscoverError] = useState("");
  const [settings, setSettings] = useState<DeploymentSettings>();
  const [settingsForm, setSettingsForm] = useState<DeploymentSettings | null>(null);
  const [managedPeer, setManagedPeer] = useState<Peer | null>(null);
  const [managerGroup, setManagerGroup] = useState<ManagerGroup>("node");
  const [nodeTab, setNodeTab] = useState<NodeSubTab>("deploy");
  const [serverTab, setServerTab] = useState<ServerSubTab>("ssh");
  const [permissionsMounted, setPermissionsMounted] = useState(false);
  const headGrant = useRef("");
  const headPageID = useRef(createRandomId());
  const [headAuthorized, setHeadAuthorized] = useState(false);
  const [headConfirmed, setHeadConfirmed] = useState(false);
  const [headPassword, setHeadPassword] = useState("");
  const [headOTP, setHeadOTP] = useState("");
  const isHeadForm = form?.peer_id === headHostID;
  const dialogBusy = busy || permissionsBusy;

  useEffect(() => () => {
    const grant = headGrant.current;
    headGrant.current = "";
    if (grant) void fetch("/api/admin/client/remote/revoke", { method: "POST", credentials: "same-origin", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ grant }), keepalive: true });
  }, [form?.peer_id]);

  async function authorizeHead(passkey = false) {
    const credentials = passkey ? await confirmAdminPasskey() : { password: headPassword, otp: headOTP };
    setHeadPassword(""); setHeadOTP("");
    const response = await fetch("/api/admin/client/remote/authorize", { method: "POST", credentials: "same-origin", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ ...credentials, scope: "remote", page_id: headPageID.current }) });
    const payload = await response.json();
    if (!response.ok || !payload.data?.grant) throw Error(payload.message || t("hostctl.auth_failed"));
    headGrant.current = payload.data.grant; setHeadAuthorized(true);
  }

  async function sshProfileCall(method: string, params: object) {
    if (!isHeadForm) return call(method, params);
    // Local-target mutations are sent once; never replay over the WS channel.
    const response = await fetch("/api/rpc2", { method: "POST", credentials: "same-origin", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ jsonrpc: "2.0", id: createRandomId(), method, params: { ...params, head_host_confirmed: headConfirmed, grant: headGrant.current, page_id: headPageID.current } }), signal: AbortSignal.timeout(30000) });
    const payload = await response.json();
    if (!response.ok || payload.error) { setHeadAuthorized(false); throw Error(payload.error?.message || `HTTP ${response.status}`); }
    if (payload.result.next_grant) headGrant.current = payload.result.next_grant;
    if (payload.result.error) throw Error(payload.result.error);
    return payload.result;
  }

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
    const isActive = pathname.startsWith("/admin/virtualnet");
    if (isActive && !wasActiveRoute.current) {
      void refreshAssociations().catch(e => setError(String(e)));
    }
    wasActiveRoute.current = isActive;
  }, [pathname, refreshAssociations]);

  useEffect(() => {
    if (!jobs.some(j => j.status === "running")) return;
    const timer = window.setInterval(() => { void refreshAssociations().catch(e => setError(String(e))); }, 3000);
    return () => window.clearInterval(timer);
  }, [refreshAssociations, jobs]);

  async function action(fn: () => Promise<void>) {
    setBusy(true); setError(""); setMessage("");
    try { await fn(); } catch (e) { const key = virtualnetErrorKey(e); setError(key ? t(key) : String(e)); } finally { setBusy(false); }
  }

  async function inspectDeployment(peer: Peer, force = false) {
    const retained = profiles.find(p => p.peer_id === peer.id);
    if (retained?.node_uuid && retained.paused && !force) { await inspectLifecycle(peer, "resume"); return; }
    setInstallationCheck(null); setOverwriteConfirmed(false);
    const result = await call("admin:virtualnet.inspect", { peer_id: peer.id });
    setInstallationCheck(result); setConfirm(peer);
  }

  async function inspectLifecycle(peer: Peer, lifecycleAction: "pause" | "resume") {
    const check = await call("admin:virtualnet.inspect", { peer_id: peer.id, action: lifecycleAction });
    setLifecycleConfirm({ peer, action: lifecycleAction, check });
  }

  function initSSHForm(peer: Peer) {
    const p = profiles.find(item => item.peer_id === peer.id);
    setForm({
      peer_id: peer.id,
      address: p?.address || peer.ipv4 || peer.ipv6,
      port: p?.port || 22,
      username: p?.username || "root",
      fingerprint: p?.fingerprint || "",
      auth_type: p?.auth_type || "key",
      sudo: p?.sudo || false,
      password: "", private_key: "", passphrase: "", sudo_password: "",
    });
    setVerified(false); setProbe("");
    setHeadConfirmed(false); setHeadAuthorized(false); setHeadPassword(""); setHeadOTP("");
  }

  const field = (key: keyof Form, value: string | boolean | number) => {
    if (!form) return;
    if (["fingerprint", "address", "port"].includes(key)) setVerified(false);
    if (["address", "port"].includes(key)) setProbe("");
    setForm({ ...form, [key]: value });
  };

  const visible = [headHostPeer, ...(discovery?.peers || [])];
  const visibleIDs = new Set(visible.map(peer => peer.id));
  const missing = profiles.filter(p => !visibleIDs.has(p.peer_id));
  const tableRows = orderVirtualnetTableRows(visible, missing, profiles);
  const managedProfile = managedPeer && profiles.find(p => p.peer_id === managedPeer.id);

  const activePermissionPanel: NodePermissionPanel | null = !managedPeer
    ? null
    : managerGroup === "node"
      ? (nodeTab === "upgrade" ? "upgrade" : nodeTab === "permissions" ? "node_permissions" : null)
      : (serverTab === "host_permissions" || serverTab === "terminal" || serverTab === "files" || serverTab === "commands" || serverTab === "docker" ? serverTab : null);

  useEffect(() => {
    if (managedPeer && managedProfile?.has_credentials && activePermissionPanel) {
      setPermissionsMounted(true);
    }
  }, [managedPeer, managedProfile?.has_credentials, activePermissionPanel]);

  const openDeviceManager = (peer: Peer) => {
    const profile = profiles.find(p => p.peer_id === peer.id);
    setError("");
    setMessage("");
    setPermissionsMounted(false);
    setPermissionsBusy(false);
    setManagedPeer(peer);
    setManagerGroup(profile?.has_credentials ? "node" : "server");
    setNodeTab("deploy");
    setServerTab("ssh");
    initSSHForm(peer);
  };

  const closeDeviceManager = () => {
    if (dialogBusy) return;
    setManagedPeer(null);
    setForm(null);
    setPermissionsMounted(false);
    setPermissionsBusy(false);
    setError("");
    setMessage("");
  };

  const goConfigureSSH = () => {
    setError("");
    setMessage("");
    setManagerGroup("server");
    setServerTab("ssh");
  };

  const openExistingHostRegistration = (peer: Peer, profile: Profile) => {
    setError("");
    setMessage("");
    setExistingHostForm({
      peer_id: peer.id,
      hostname: peer.hostname || profile.address,
      ipv4: peer.ipv4 || profile.virtual_ipv4 || "",
      listen_port: 11010,
      ws_port: 0,
      wss_port: 0,
      quic_port: 0,
      faketcp_port: 0,
      rpc_port: 15888,
    });
  };

  const sshRequiredNotice = (
    <Alert
      severity="info"
      action={<Button size="small" color="inherit" disabled={dialogBusy} onClick={goConfigureSSH}>{t("virtualnet.go_configure_ssh")}</Button>}
    >
      {t("virtualnet.ssh_required_hint")}
    </Alert>
  );

  const removeButton = (profile: Profile) => (
    <RemoveVirtualDevice
      device={profile}
      disabled={dialogBusy || jobs.some(j => j.status === "running")}
      onRemoved={async () => {
        await action(refresh);
        if (managedPeer && !visibleIDs.has(managedPeer.id)) {
          setManagedPeer(null);
          setForm(null);
          setPermissionsMounted(false);
        }
      }}
    />
  );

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
    <Alert severity="info">选择已发现设备或 Head 宿主机，配置 SSH 后即可部署 Node。要向已有 EasyTier 网络添加成员，请先点击「托管已发现网络」。</Alert>
    {loaded && !settings && <Alert severity="warning">{t("virtualnet.load_failed")}</Alert>}
    {settings && !settings.control_url && <Alert severity="warning" action={<Button color="inherit" onClick={() => setSettingsForm({ ...settings })}>{t("virtualnet.deployment_settings")}</Button>}>{t("virtualnet.control_missing")}</Alert>}
    {!managedPeer && error && <Alert severity="error">{error}</Alert>}
    {!managedPeer && message && <Alert severity="success">{message}</Alert>}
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
      ) : null}{tableRows.map(row => {
        if (row.kind === "visible") {
          const { peer, profile } = row;
          return <TableRow key={peer.id} hover>
            <TableCell>{peer.hostname || peer.id}{peer.local && ` (${t("virtualnet.local")})`}<Typography variant="caption" className="enb-mono" sx={{ display: "block", color: "text.secondary" }}>{peer.id}</Typography></TableCell>
            <TableCell className="enb-mono">{peer.id === headHostID ? profile?.address || "SSH 待配置" : peer.ipv4 || "—"}<br />{peer.ipv6 || "—"}</TableCell>
            <TableCell className="enb-mono">{peer.local || peer.id === headHostID ? "—" : `${peer.hops} hop · ${peer.latency_ms} ms`}</TableCell>
            <TableCell className="enb-mono">{peer.version}</TableCell>
            <TableCell><span className={profile?.has_credentials ? "enb-mono" : undefined}>{profile?.has_credentials ? `${profile.username}@${profile.address}:${profile.port}` : t("virtualnet.not_configured")}</span>{profile?.node_uuid && <Typography variant="caption" className="enb-mono" sx={{ display: "block", color: "text.secondary" }}>Node: {profile.node_uuid}</Typography>}{profile?.paused && <Typography variant="caption" color="warning.main">{t("virtualnet.paused")}</Typography>}</TableCell>
            <TableCell>{!peer.local && (
              <Button size="small" variant="outlined" startIcon={<ManageIcon />} disabled={busy} onClick={() => openDeviceManager(peer)}>{t("common.manage")}</Button>
            )}</TableCell>
          </TableRow>;
        }
        const p = row.profile;
        return <TableRow key={p.peer_id} hover>
          <TableCell><Chip size="small" variant="outlined" label={t("virtualnet.not_discovered")} /><Typography variant="caption" className="enb-mono" sx={{ display: "block", color: "text.secondary" }}>{p.peer_id}</Typography></TableCell>
          <TableCell className="enb-mono">{p.virtual_ipv4 || p.address}</TableCell>
          <TableCell>—</TableCell><TableCell>—</TableCell>
          <TableCell><span className={p.has_credentials ? "enb-mono" : undefined}>{p.has_credentials ? `${p.username}@${p.address}:${p.port}` : t("virtualnet.not_configured")}</span>{p.node_uuid && <Typography variant="caption" className="enb-mono" sx={{ display: "block", color: "text.secondary" }}>Node: {p.node_uuid}</Typography>}</TableCell>
          <TableCell>
            <Button size="small" variant="outlined" startIcon={<ManageIcon />} disabled={busy} onClick={() => openDeviceManager(profilePeer(p))}>{t("common.manage")}</Button>
          </TableCell>
        </TableRow>;
      })}</TableBody>
    </Table></Paper>
    <AdminSectionTitle>{t("virtualnet.jobs")}</AdminSectionTitle>
    {jobs.filter(job => !job.stage.startsWith("easytier_")).map(job => <Paper key={job.id} variant="outlined" sx={{ p: 2, borderRadius: "16px", bgcolor: "background.paper" }}><Stack spacing={1}><Stack direction="row" spacing={1} sx={{ alignItems: "center", flexWrap: "wrap" }}><Typography className="enb-mono" variant="body2" sx={{ fontWeight: 600 }}>{job.peer_id}</Typography><Chip size="small" color={job.status === "succeeded" ? "success" : job.status === "running" ? "primary" : "warning"} label={taskStatusLabel(job.status)} /><Typography variant="body2" color="text.secondary">{taskStageLabel(job.stage)}</Typography></Stack>{job.stage !== "node_update_complete" && job.error && <Alert severity="warning">{job.error}</Alert>}<Box component="details" sx={{ fontSize: 12.5, color: "text.secondary", "& summary": { cursor: "pointer", userSelect: "none", fontWeight: 500, py: 0.25 } }}><summary>任务详情</summary><Box component="span" className="enb-mono" sx={{ display: "block", pt: 0.5 }}>{job.id} · {job.status} / {job.stage}</Box></Box></Stack></Paper>)}

    <Dialog open={!!managedPeer} onClose={closeDeviceManager} maxWidth="md" fullWidth>
      <DialogTitle sx={{ display: "flex", alignItems: "center", gap: 1, flexWrap: "wrap" }}>
        <ManageIcon sx={{ fontSize: 20, color: "primary.main" }} />
        <Box component="span">{t("common.manage")}</Box>
        <Chip size="small" color="secondary" className="enb-mono" label={managedPeer?.hostname || managedPeer?.id || ""} />
      </DialogTitle>
      <DialogContent sx={{ overflowY: "auto" }}>
        <Stack spacing={2} sx={{ pt: 0.5 }}>
          <Box sx={{ p: 1.5, borderRadius: "12px", bgcolor: "var(--md-sys-color-surface-container-low)", border: "1px solid", borderColor: "divider" }}>
            <Stack direction={{ xs: "column", sm: "row" }} spacing={1.5} sx={{ justifyContent: "space-between", alignItems: { sm: "center" } }}>
              <Box sx={{ minWidth: 0 }}>
                <Typography variant="caption" color="text.secondary" sx={{ display: "block" }}>{t("virtualnet.ssh")}</Typography>
                <Typography variant="body2" className={managedProfile?.has_credentials ? "enb-mono" : undefined} color={managedProfile?.has_credentials ? "text.primary" : "text.secondary"} sx={{ overflowWrap: "anywhere" }}>
                  {managedProfile?.has_credentials ? `${managedProfile.username}@${managedProfile.address}:${managedProfile.port}` : t("virtualnet.not_configured")}
                </Typography>
              </Box>
              <Stack direction="row" spacing={1} sx={{ alignItems: "center", flexWrap: "wrap" }}>
                <Typography variant="body2" className={managedProfile?.node_uuid ? "enb-mono" : undefined} color={managedProfile?.node_uuid ? "text.primary" : "text.secondary"} sx={{ overflowWrap: "anywhere" }}>
                  {managedProfile?.node_uuid ? `Node: ${managedProfile.node_uuid}` : t("virtualnet.not_configured")}
                </Typography>
                {managedProfile?.paused && <Chip size="small" color="warning" label={t("virtualnet.paused")} />}
              </Stack>
            </Stack>
          </Box>

          <Box sx={{ borderBottom: "1px solid", borderColor: "divider" }}>
            <Tabs
              value={managerGroup}
              onChange={(_, v: ManagerGroup) => { setManagerGroup(v); setError(""); setMessage(""); }}
            >
              <Tab value="node" icon={<NodeIcon sx={{ fontSize: 18 }} />} iconPosition="start" label={t("virtualnet.tab_node")} />
              <Tab value="server" icon={<ServerIcon sx={{ fontSize: 18 }} />} iconPosition="start" label={t("virtualnet.tab_server")} />
            </Tabs>
          </Box>

          {managerGroup === "node" ? (
            <Box sx={subTabsBarSx}>
              <Tabs
                value={nodeTab}
                onChange={(_, v: NodeSubTab) => { setNodeTab(v); setError(""); setMessage(""); }}
                variant="scrollable"
                scrollButtons="auto"
              >
                <Tab value="deploy" label={t("virtualnet.tab_node_deploy")} />
                <Tab value="upgrade" label={t("virtualnet.tab_node_upgrade")} />
                <Tab value="permissions" label={t("virtualnet.tab_node_permissions")} />
              </Tabs>
            </Box>
          ) : (
            <Box sx={subTabsBarSx}>
              <Tabs
                value={serverTab}
                onChange={(_, v: ServerSubTab) => { setServerTab(v); setError(""); setMessage(""); }}
                variant="scrollable"
                scrollButtons="auto"
              >
                <Tab value="ssh" label={t("virtualnet.tab_server_ssh")} />
                <Tab value="host_permissions" label={t("virtualnet.tab_server_permissions")} />
                <Tab value="terminal" label={t("hostctl.terminal")} />
                <Tab value="files" label={t("hostctl.files")} />
                <Tab value="commands" label={t("hostctl.commands")} />
                <Tab value="docker" label={t("hostctl.docker")} />
                <Tab value="danger" label={t("virtualnet.tab_server_danger")} />
              </Tabs>
            </Box>
          )}

          {error && !activePermissionPanel && <Alert severity="error">{error}</Alert>}
          {message && !activePermissionPanel && <Alert severity="success">{message}</Alert>}

          {managerGroup === "node" && nodeTab === "deploy" && (
            <Stack spacing={2}>
              {!managedProfile?.has_credentials && sshRequiredNotice}
              {settings && !settings.control_url && (
                <Alert
                  severity="warning"
                  action={<Button size="small" color="inherit" disabled={dialogBusy} onClick={() => setSettingsForm({ ...settings })}>{t("virtualnet.deployment_settings")}</Button>}
                >
                  {t("virtualnet.control_missing")}
                </Alert>
              )}
              <Paper variant="outlined" sx={cardSx}>
                <Stack spacing={1.5}>
                  <Stack direction="row" spacing={1} sx={{ alignItems: "center", flexWrap: "wrap", justifyContent: "space-between" }}>
                    <Typography variant="subtitle1" sx={{ fontWeight: 700 }}>{t("virtualnet.deploy")}</Typography>
                    {settings?.control_url && (
                      <Chip size="small" variant="outlined" className="enb-mono" label={`${settings.control_url}${settings.control_ip ? ` → ${settings.control_ip}` : ""}`} />
                    )}
                  </Stack>
                  <Alert severity="info" sx={{ whiteSpace: "pre-line" }}>{t("virtualnet.deploy_notice")}</Alert>
                  <Stack direction="row" spacing={1} sx={{ flexWrap: "wrap" }}>
                    <Button variant="contained" startIcon={<RocketIcon />} disabled={busy || !managedPeer || !managedProfile?.has_credentials || !settings?.control_url || !!managedProfile.paused} onClick={() => managedPeer && void action(() => inspectDeployment(managedPeer))}>{t("virtualnet.deploy")}</Button>
                    <Button variant="outlined" startIcon={<RocketIcon />} disabled={busy || !managedPeer || !managedProfile?.has_credentials || !managedProfile.node_uuid || !managedProfile.paused} onClick={() => managedPeer && void action(() => inspectLifecycle(managedPeer, "resume"))}>{t("virtualnet.resume")}</Button>
                  </Stack>
                </Stack>
              </Paper>

              <Paper variant="outlined" sx={cardSx}>
                <Stack spacing={1.5}>
                  <Typography variant="subtitle1" sx={{ fontWeight: 700 }}>{t("virtualnet.tab_node_deploy")}</Typography>
                  <Stack direction={{ xs: "column", sm: "row" }} spacing={1.5} sx={{ justifyContent: "space-between", alignItems: { sm: "center" } }}>
                    <Typography variant="body2" color="text.secondary">{t("virtualnet.pause_notice")}</Typography>
                    <Button variant="outlined" color="warning" startIcon={<PauseIcon />} sx={{ flexShrink: 0 }} disabled={busy || !managedPeer || !managedProfile?.has_credentials || !managedProfile.node_uuid || !!managedProfile.paused} onClick={() => managedPeer && void action(() => inspectLifecycle(managedPeer, "pause"))}>{t("virtualnet.pause")}</Button>
                  </Stack>
                  <Divider />
                  <Stack direction={{ xs: "column", sm: "row" }} spacing={1.5} sx={{ justifyContent: "space-between", alignItems: { sm: "center" } }}>
                    <Typography variant="body2" color="text.secondary">{t("virtualnet.overwrite_warning")}</Typography>
                    <Button variant="outlined" color="error" startIcon={<RefreshIcon />} sx={{ flexShrink: 0 }} disabled={busy || !managedPeer || !managedProfile?.has_credentials || !managedProfile.node_uuid || !settings?.control_url} onClick={() => managedPeer && void action(() => inspectDeployment(managedPeer, true))}>{t("virtualnet.force_deploy")}</Button>
                  </Stack>
                </Stack>
              </Paper>
            </Stack>
          )}

          {managerGroup === "server" && serverTab === "ssh" && (
            managedProfile?.host_id ? (
              <Paper variant="outlined" sx={cardSx}>
                <Stack spacing={2}>
                  <Alert severity="info">此设备保留入网前的 SSH 管理地址，请在上方对应服务器更新 SSH 凭据。</Alert>
                  <Stack direction="row" spacing={1} sx={{ flexWrap: "wrap" }}>
                    <Button variant="outlined" startIcon={<TestIcon />} disabled={busy || !managedPeer || !managedProfile?.has_credentials} onClick={() => managedPeer && void action(async () => { await call("admin:virtualnet.test", { peer_id: managedPeer.id }); setMessage(t("virtualnet.test_ok")); })}>{t("virtualnet.test")}</Button>
                  </Stack>
                </Stack>
              </Paper>
            ) : (
              <Paper variant="outlined" className="enb-virtualnet-ssh-dialog" sx={cardSx}>
                <Stack spacing={2.5} sx={{ "& .MuiTextField-root": { flexShrink: 0 }, "& .MuiInputBase-root:not(.MuiInputBase-multiline)": { height: 40, minHeight: 40 }, "& .MuiFormHelperText-root": { mx: 0, mt: 0.75 }, "& .MuiFormControlLabel-root": { mx: 0, alignItems: "flex-start" }, "& .MuiFormControlLabel-label": { pt: 1, overflowWrap: "anywhere" } }}>
                  <Stack direction="row" spacing={1} sx={{ alignItems: "center", justifyContent: "space-between", flexWrap: "wrap" }}>
                    <Typography variant="subtitle1" sx={{ fontWeight: 700 }}>{isHeadForm ? "Head 宿主机 SSH 配置" : t("virtualnet.configure")}</Typography>
                    <Button size="small" variant="outlined" startIcon={<TestIcon />} disabled={busy || !managedPeer || !managedProfile?.has_credentials} onClick={() => managedPeer && void action(async () => { await call("admin:virtualnet.test", { peer_id: managedPeer.id }); setMessage(t("virtualnet.test_ok")); })}>{t("virtualnet.test")}</Button>
                  </Stack>
                  <Alert severity="info">{t("virtualnet.credentials_notice")}</Alert>
                  {form && <>
                    {isHeadForm ? <>
                      <Alert severity="info">填写 Head 所在宿主机的 SSH 地址，并独立核实主机指纹。host 网络可用 127.0.0.1；bridge 网络请使用宿主机网关或已配置的 host.docker.internal。</Alert>
                      <FormControlLabel control={<Checkbox checked={headConfirmed} disabled={busy} onChange={(_, v) => setHeadConfirmed(v)} />} label="我确认这是 Head 宿主机，并授权通过 SSH 部署和维护独立 Node" />
                      {!headAuthorized ? <>
                        <TextField size="small" fullWidth label={t("hostctl.password")} type="password" autoComplete="current-password" value={headPassword} onChange={e => setHeadPassword(e.target.value)} />
                        <TextField size="small" fullWidth label={t("hostctl.otp")} autoComplete="one-time-code" value={headOTP} onChange={e => setHeadOTP(e.target.value)} />
                        <Stack direction="row" spacing={1} sx={{ flexWrap: "wrap" }}><Button variant="contained" size="small" disabled={busy || !headConfirmed} onClick={() => void action(() => authorizeHead())}>{t("hostctl.authorize")}</Button><Button variant="outlined" size="small" disabled={busy || !headConfirmed} onClick={() => void action(() => authorizeHead(true))}>{t("hostctl.passkey")}</Button></Stack>
                      </> : <Alert severity="success">已完成管理员二次认证</Alert>}
                      <TextField size="small" fullWidth label="宿主机 SSH 地址" value={form.address} onChange={e => field("address", e.target.value.trim())} placeholder="127.0.0.1 / host.docker.internal" helperText="域名保存为核实后的数值地址；地址或指纹变化需重新确认并提供凭据。" sx={{ "& input": { fontFamily: "var(--font-mono)" } }} />
                    </> : <TextField select label={t("virtualnet.addresses")} value={form.address} onChange={e => field("address", e.target.value)}>{[discovery?.peers.find(p => p.id === form.peer_id)?.ipv4, discovery?.peers.find(p => p.id === form.peer_id)?.ipv6, form.address].filter((ip, idx, list): ip is string => Boolean(ip) && list.indexOf(ip) === idx).map(ip => <MenuItem key={ip} value={ip}>{ip}</MenuItem>)}</TextField>}
                    <TextField label={t("virtualnet.port")} type="number" value={form.port} onChange={e => field("port", Number(e.target.value))} />
                    <TextField label={t("virtualnet.username")} value={form.username} onChange={e => field("username", e.target.value)} autoComplete="off" />
                    <Alert severity="info">{t("virtualnet.connection_hint")}</Alert>
                    <Button variant="outlined" sx={{ alignSelf: "flex-start" }} disabled={busy || (isHeadForm && (!headAuthorized || !headConfirmed))} onClick={() => void action(async () => { const v = await sshProfileCall("admin:virtualnet.fingerprint", { peer_id: form.peer_id, address: form.address, port: form.port }); setProbe(v.fingerprint); if (isHeadForm && v.address) setForm({ ...form, address: v.address }); })}>{t("virtualnet.probe")}</Button>
                    {probe && <Alert severity="warning" sx={{ overflowWrap: "anywhere" }}>{t("virtualnet.probe_warning")}<br />{probe}</Alert>}
                    <TextField label={t("virtualnet.fingerprint")} value={form.fingerprint} onChange={e => field("fingerprint", e.target.value.trim())} placeholder="SHA256:…" />
                    <FormControlLabel control={<Checkbox checked={verified} onChange={(_, v) => setVerified(v)} />} label={t("virtualnet.verified")} />
                    <TextField select label={t("virtualnet.auth")} value={form.auth_type} onChange={e => field("auth_type", e.target.value)}><MenuItem value="key">{t("virtualnet.key")}</MenuItem><MenuItem value="password">{t("virtualnet.password")}</MenuItem></TextField>
                    {form.auth_type === "key" ? <>
                      <TextField label={t("virtualnet.key")} type="password" value={form.private_key} onChange={e => field("private_key", e.target.value)} autoComplete="new-password" helperText={t("virtualnet.key_hint")} />
                      <Button variant="outlined" component="label" sx={{ alignSelf: "flex-start" }} disabled={busy}>{t("virtualnet.import_key")}<input hidden disabled={busy} type="file" onChange={e => { const file = e.target.files?.[0]; e.target.value = ""; if (!file) return; if (file.size > 65536) { setError(t("virtualnet.key_too_large")); return; } void file.text().then(v => field("private_key", v)).catch(err => setError(String(err))); }} /></Button>
                      <TextField label={t("virtualnet.passphrase")} type="password" value={form.passphrase} onChange={e => field("passphrase", e.target.value)} autoComplete="new-password" />
                    </> : <TextField label={t("virtualnet.password")} type="password" value={form.password} onChange={e => field("password", e.target.value)} autoComplete="new-password" />}
                    <FormControlLabel control={<Checkbox checked={form.sudo} onChange={(_, v) => field("sudo", v)} />} label={t("virtualnet.sudo")} />
                    {form.sudo && <TextField label={t("virtualnet.sudo_password")} type="password" value={form.sudo_password} onChange={e => field("sudo_password", e.target.value)} autoComplete="new-password" helperText={t("virtualnet.sudo_hint")} />}
                    <Stack direction="row" spacing={1} sx={{ justifyContent: "flex-end", flexWrap: "wrap" }}>
                      <Button variant="contained" disabled={busy || !verified || (isHeadForm && (!headAuthorized || !headConfirmed))} onClick={() => form && void action(async () => {
                        await sshProfileCall("admin:virtualnet.save", form);
                        setForm(current => current ? { ...current, password: "", private_key: "", passphrase: "", sudo_password: "" } : null);
                        setVerified(false);
                        await refresh();
                        setMessage(t("virtualnet.ssh_saved"));
                      })}>{t("virtualnet.save")}</Button>
                    </Stack>
                  </>}
                </Stack>
              </Paper>
            )
          )}

          {managerGroup === "server" && serverTab === "danger" && (
            <Stack spacing={2}>
              {managedPeer && managedProfile && !managedProfile.host_id && managedProfile.has_credentials && managedPeer.ipv4 && (
                <Paper variant="outlined" sx={cardSx}>
                  <Stack spacing={1.5}>
                    <Typography variant="subtitle1" sx={{ fontWeight: 700 }}>登记已有 EasyTier 成员</Typography>
                    <Typography variant="body2" color="text.secondary">复用当前发现设备的 SSH 凭据和 Node 关联，只创建 Head 管理记录，不重装或修改远端。登记后可在上方 EasyTier 网络卡片中接管已有实例。</Typography>
                    <Box><Button variant="outlined" color="primary" disabled={dialogBusy} onClick={() => openExistingHostRegistration(managedPeer, managedProfile)}>登记为 EasyTier 服务器</Button></Box>
                  </Stack>
                </Paper>
              )}
              <Paper variant="outlined" sx={cardSx}>
                <Stack spacing={1.5}>
                  <Typography variant="subtitle1" sx={{ fontWeight: 700 }}>{t("virtualnet.forget")}</Typography>
                  <Typography variant="body2" color="text.secondary">{t("virtualnet.forget_notice")}</Typography>
                  <Box>
                    <Button variant="outlined" color="warning" startIcon={<KeyIcon />} disabled={busy || !managedPeer || !managedProfile?.has_credentials} onClick={() => { if (!managedPeer) return; setError(""); setForgetConfirm(managedPeer); }}>{t("virtualnet.forget")}</Button>
                  </Box>
                </Stack>
              </Paper>
              {managedProfile && (
                <Paper variant="outlined" sx={cardSx}>
                  <Stack spacing={1.5}>
                    <Typography variant="subtitle1" sx={{ fontWeight: 700 }}>{t(managedProfile.host_id ? "virtualnet.unlink_device" : "virtualnet.remove_device")}</Typography>
                    <Typography variant="body2" color="text.secondary">{t("virtualnet.deletion_notice")}</Typography>
                    <Box>{removeButton(managedProfile)}</Box>
                  </Stack>
                </Paper>
              )}
            </Stack>
          )}

          {activePermissionPanel && !managedProfile?.has_credentials && sshRequiredNotice}
          {managedPeer && managedProfile?.has_credentials && (permissionsMounted || activePermissionPanel) && (
            <NodePermissions
              key={managedPeer.id}
              peer={managedPeer}
              embedded
              activePanel={activePermissionPanel}
              onBusyChange={setPermissionsBusy}
            />
          )}
        </Stack>
      </DialogContent>
      <DialogActions><Button variant="outlined" disabled={dialogBusy} onClick={closeDeviceManager}>{t("virtualnet.cancel")}</Button></DialogActions>
    </Dialog>

    <Dialog open={!!lifecycleConfirm} onClose={() => !busy && setLifecycleConfirm(null)} maxWidth="sm" fullWidth>
      <DialogTitle>{t(lifecycleConfirm?.action === "pause" ? "virtualnet.pause" : "virtualnet.resume")} — {lifecycleConfirm?.peer.hostname}</DialogTitle>
      <DialogContent sx={{ overflowY: "auto" }}><Stack spacing={2} sx={{ pt: 0.5 }}>
        <Alert severity="warning">{t(lifecycleConfirm?.action === "pause" ? "virtualnet.pause_notice" : "virtualnet.resume_notice")}</Alert>
        <Typography>{t("virtualnet.installation_detected", { directory: lifecycleConfirm?.check.installation.directory ? t("virtualnet.detected_yes") : t("virtualnet.detected_no"), compose: lifecycleConfirm?.check.installation.compose ? t("virtualnet.detected_yes") : t("virtualnet.detected_no"), running: lifecycleConfirm?.check.installation.running ? t("virtualnet.detected_yes") : t("virtualnet.detected_no") })}</Typography>
        {error && <Alert severity="error">{error}</Alert>}
      </Stack></DialogContent>
      <DialogActions><Button disabled={busy} onClick={() => setLifecycleConfirm(null)}>{t("virtualnet.cancel")}</Button><Button variant="contained" disabled={busy} onClick={() => lifecycleConfirm && void action(async () => { await call(`admin:virtualnet.${lifecycleConfirm.action}`, { peer_id: lifecycleConfirm.peer.id, confirmation_token: lifecycleConfirm.check.confirmation_token }); setLifecycleConfirm(null); await refresh(); })}>{t("virtualnet.confirm_lifecycle")}</Button></DialogActions>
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

    <Dialog open={existingHostForm !== null} onClose={() => !dialogBusy && setExistingHostForm(null)} maxWidth="sm" fullWidth>
      <DialogTitle>登记已有 EasyTier 成员</DialogTitle>
      <DialogContent sx={{ overflowY: "auto" }}><Stack spacing={2} sx={{ pt: 1 }}>
        <Alert severity="info">只创建本地 EasyTier Host 管理记录并复用已有 SSH 凭据，不会重装、停止或修改远端实例。保存后请在 EasyTier 网络卡片中点击「接管已有实例」完成校验。</Alert>
        {existingHostForm && <>
          <TextField label="服务器名称" value={existingHostForm.hostname} disabled={dialogBusy} onChange={e => setExistingHostForm({ ...existingHostForm, hostname: e.target.value })} />
          <TextField label="EasyTier 虚拟 IPv4" value={existingHostForm.ipv4} disabled={dialogBusy} onChange={e => setExistingHostForm({ ...existingHostForm, ipv4: e.target.value })} />
          <TextField type="number" label="TCP / UDP 主监听端口" value={existingHostForm.listen_port} disabled={dialogBusy} onChange={e => setExistingHostForm({ ...existingHostForm, listen_port: Number(e.target.value) })} placeholder="11010" helperText="默认 11010。" />
          {([['ws_port', 'WS 监听端口', '11011'], ['wss_port', 'WSS 监听端口', '11012'], ['quic_port', 'QUIC 监听端口', '11012'], ['faketcp_port', 'FakeTCP 监听端口', '11013']] as const).map(([key, label, defaultPort]) => <TextField key={key} type="number" label={`${label}（0 表示关闭）`} value={existingHostForm[key]} disabled={dialogBusy} onChange={e => setExistingHostForm({ ...existingHostForm, [key]: Number(e.target.value) })} placeholder={defaultPort} helperText={`${label.replace(" 监听端口", "")} 默认 ${defaultPort}，填 0 关闭。`} />)}
          <TextField type="number" label="EasyTier RPC 端口" value={existingHostForm.rpc_port} disabled={dialogBusy} onChange={e => setExistingHostForm({ ...existingHostForm, rpc_port: Number(e.target.value) })} placeholder="15888" helperText="默认 15888，供 Head 通过 SSH 管理。" />
        </>}
      </Stack></DialogContent>
      <DialogActions>
        <Button disabled={dialogBusy} onClick={() => setExistingHostForm(null)}>{t("virtualnet.cancel")}</Button>
        <Button variant="contained" disabled={dialogBusy || !existingHostForm?.hostname.trim() || !existingHostForm?.ipv4.trim()} onClick={() => existingHostForm && void action(async () => { await call("admin:virtualnet.network.host.adopt_existing", existingHostForm); setExistingHostForm(null); await refresh(); setMessage("已登记 EasyTier 成员，请在 EasyTier 网络卡片中接管已有实例"); })}>登记</Button>
      </DialogActions>
    </Dialog>

    <Dialog open={!!confirm} onClose={() => !busy && setConfirm(null)} maxWidth="sm" fullWidth>
      <DialogTitle>{t("virtualnet.deploy")} — {confirm?.hostname}</DialogTitle>
      <DialogContent sx={{ overflowY: "auto" }}><Stack spacing={2} sx={{ pt: 0.5 }}>
        <Alert severity="info" sx={{ whiteSpace: "pre-line" }}>{t("virtualnet.deploy_notice")}</Alert>
        <Typography sx={{ overflowWrap: "anywhere" }}>{t("virtualnet.control_url")}: <span className="enb-mono">{settings?.control_url}{settings?.control_ip && ` → ${settings.control_ip}`}</span></Typography>
        <Typography>{t("virtualnet.installation_detected", { directory: installationCheck?.installation.directory ? t("virtualnet.detected_yes") : t("virtualnet.detected_no"), compose: installationCheck?.installation.compose ? t("virtualnet.detected_yes") : t("virtualnet.detected_no"), running: installationCheck?.installation.running ? t("virtualnet.detected_yes") : t("virtualnet.detected_no") })}</Typography>
        {installationCheck?.requires_overwrite && <>
          <Alert severity="error">{t("virtualnet.overwrite_warning")}</Alert>
          {!!installationCheck.stale_devices?.length && <Alert severity="warning" sx={{ overflowWrap: "anywhere" }}>
            {t("virtualnet.retire_stale")}
            {installationCheck.stale_devices.map(p => <Typography key={p.peer_id} className="enb-mono" variant="body2">Peer {p.peer_id}{p.node_uuid && ` · Node: ${p.node_uuid}`}</Typography>)}
          </Alert>}
          <FormControlLabel control={<Checkbox checked={overwriteConfirmed} onChange={(_, v) => setOverwriteConfirmed(v)} />} label={t("virtualnet.overwrite_confirm")} />
        </>}
        {error && <Alert severity="error">{error}</Alert>}
      </Stack></DialogContent>
      <DialogActions><Button disabled={busy} onClick={() => setConfirm(null)}>{t("virtualnet.cancel")}</Button><Button variant="contained" color={installationCheck?.requires_overwrite ? "error" : "primary"} disabled={busy || !installationCheck || (!!installationCheck.requires_overwrite && !overwriteConfirmed)} onClick={() => confirm && installationCheck && void action(async () => {
        await call("admin:virtualnet.deploy", { peer_id: confirm.id, confirmation_token: installationCheck.confirmation_token, overwrite_confirmed: overwriteConfirmed, retire_stale: !!installationCheck.stale_devices?.length });
        setConfirm(null); await refresh();
      })}>{installationCheck?.requires_overwrite ? t("virtualnet.force_deploy") : t("virtualnet.confirm_deploy")}</Button></DialogActions>
    </Dialog>

    <Dialog open={!!forgetConfirm} onClose={() => !busy && setForgetConfirm(null)} maxWidth="sm" fullWidth>
      <DialogTitle>{t("virtualnet.forget")} — {forgetConfirm?.hostname || forgetConfirm?.id}</DialogTitle>
      <DialogContent sx={{ overflowY: "auto" }}><Stack spacing={2} sx={{ pt: 0.5 }}>
        <Alert severity="warning">{t("virtualnet.forget_notice")}</Alert>
        {error && <Alert severity="error">{error}</Alert>}
      </Stack></DialogContent>
      <DialogActions>
        <Button disabled={busy} onClick={() => setForgetConfirm(null)}>{t("virtualnet.cancel")}</Button>
        <Button variant="contained" color="warning" disabled={busy} startIcon={busy ? <CircularProgress size={16} color="inherit" /> : undefined} onClick={() => forgetConfirm && void action(async () => { const profile = profiles.find(item => item.peer_id === forgetConfirm.id); if (!profile) throw Error("设备记录已变化，请刷新后重试"); await call("admin:virtualnet.delete", { peer_id: forgetConfirm.id, updated_at: profile.updated_at, confirmed: true }); setForgetConfirm(null); setPermissionsMounted(false); await refresh(); })}>{t("virtualnet.forget")}</Button>
      </DialogActions>
    </Dialog>
  </Stack>;
}
