import { useCallback, useEffect, useRef, useState } from "react";
import { useLocation } from "react-router-dom";
import { Alert, Box, Button, Checkbox, Chip, CircularProgress, Dialog, DialogActions, DialogContent, DialogTitle, FormControlLabel, LinearProgress, MenuItem, Paper, Stack, TextField, Typography } from "@mui/material";
import { useRPC2Call } from "@/contexts/RPC2Context";
import { materialSymbol } from "@/theme/MaterialSymbol";
import { createRandomId } from "@/utils/randomId";
import { confirmAdminPasskey } from "@/utils/webauthn";
import EasyTierAdvanced from "./EasyTierAdvanced";
import RemoveVirtualNetworkHost from "./RemoveVirtualNetworkHost";
import RemoveVirtualDevice from "./RemoveVirtualDevice";
import { taskStageLabel, taskStatusLabel } from "@/utils/operationLabels";

const HubIcon = materialSymbol("Hub");
const AddIcon = materialSymbol("Add");
const RefreshIcon = materialSymbol("Refresh");
const SettingsIcon = materialSymbol("Settings");

type Network = { revision: number; mode: string; name: string; cidr: string; peers: string[] | null; has_secret: boolean; observer_host_id: string; needs_recovery?: boolean; template_review_required?: boolean };
type SSH = { address: string; port: number; username: string; fingerprint: string; auth_type: string; sudo: boolean; has_credentials?: boolean };
type Host = { id: string; updated_at: string; hostname: string; ipv4: string; listen_port: number; ws_port: number; wss_port: number; quic_port: number; faketcp_port: number; rpc_port: number; peer_id: string; state: string; ssh: SSH };
type HostForm = Omit<Host, "state" | "peer_id" | "updated_at"> & { ssh: SSH & { password: string; private_key: string; passphrase: string; sudo_password: string } };
type NetworkForm = { revision: number; mode: string; name: string; cidr: string; peers: string; secret: string; read_only: boolean; config: string; advanced_template: boolean };
type DetectedNetwork = { source_revision: string; rpc: string; instance: string; peer_count: number; name: string; cidr: string; peers: string[]; has_secret: boolean; missing: string[]; warnings: string[]; can_deploy: boolean };
type Check = { confirmation_token: string; directory: string; image: string; ipv4: string; listen_port: number; listeners: string[]; rpc_port: number; seed: boolean };
type Job = { id: string; peer_id: string; status: string; stage: string; error: string };

// Mutations use HTTP directly: the websocket client's reconnect fallback must
// never replay deployment, credential changes or a one-time confirmation.
async function mutate(method: string, params: object) {
  const response = await fetch("/api/rpc2", { method: "POST", credentials: "same-origin", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ jsonrpc: "2.0", id: createRandomId(), method, params }), signal: AbortSignal.timeout(60000) });
  const payload = await response.json();
  if (!response.ok || payload.error) throw Error(payload.error?.message || `HTTP ${response.status}`);
  return payload.result;
}

export default function EasyTierNetwork({ onChanged, hasDiscoveredNetwork = false }: { onChanged: () => Promise<void>; hasDiscoveredNetwork?: boolean }) {
  const { call } = useRPC2Call();
  const { pathname } = useLocation();
  const wasActiveRoute = useRef(pathname.startsWith("/admin/virtualnet"));
  const [network, setNetwork] = useState<Network>();
  const [hosts, setHosts] = useState<Host[]>([]);
  const [jobs, setJobs] = useState<Job[]>([]);
  const [networkForm, setNetworkForm] = useState<NetworkForm | null>(null);
  const [detected, setDetected] = useState<DetectedNetwork>();
  const [reuseSecret, setReuseSecret] = useState(false);
  const [enrollmentConfirmed, setEnrollmentConfirmed] = useState(false);
  const [hostForm, setHostForm] = useState<HostForm | null>(null);
  const [authorizedTarget, setAuthorizedTarget] = useState(false);
  const [verified, setVerified] = useState(false);
  const [probe, setProbe] = useState("");
  const [probedAddress, setProbedAddress] = useState("");
  const [confirmation, setConfirmation] = useState<{ host: Host; check: Check } | null>(null);
  const [confirmed, setConfirmed] = useState(false);
  const [selection, setSelection] = useState<Host | "rpc" | null>(null);
  const [adoptHostID, setAdoptHostID] = useState<string | null>(null);
  const [forgetHost, setForgetHost] = useState<Host | null>(null);
  const [password, setPassword] = useState("");
  const [otp, setOTP] = useState("");
  const grant = useRef("");
  const pageID = useRef(createRandomId());
  const [reauthorized, setReauthorized] = useState(false);
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [message, setMessage] = useState("");
  const refresh = useCallback(async () => {
    const [n, h, j] = await Promise.all([call("admin:virtualnet.network", {}), call("admin:virtualnet.network.hosts", {}), call("admin:virtualnet.jobs", {})]);
    setNetwork(n); setHosts(h || []); setJobs((j || []).filter((job: Job) => job.stage.startsWith("easytier_")));
  }, [call]);
  useEffect(() => {
    let active = true;
    let refreshing = false;
    const run = async () => { if (refreshing) return; refreshing = true; try { await refresh(); } catch (e) { if (active) setError(String(e)); } finally { refreshing = false; if (active) setLoading(false); } };
    void run();
    const timer = window.setInterval(() => { if (document.visibilityState === "visible") void run(); }, 5000);
    return () => { active = false; window.clearInterval(timer); const token = grant.current; if (token) void fetch("/api/admin/client/remote/revoke", { method: "POST", credentials: "same-origin", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ grant: token }), keepalive: true }); };
  }, [refresh]);
  useEffect(() => {
    const isActive = pathname.startsWith("/admin/virtualnet");
    if (isActive && !wasActiveRoute.current) {
      void refresh().catch(e => setError(String(e)));
    }
    wasActiveRoute.current = isActive;
  }, [pathname, refresh]);
  async function action(fn: () => Promise<void>) { setBusy(true); setError(""); setMessage(""); try { await fn(); } catch (e) { setError(String(e)); } finally { setBusy(false); } }
  function editNetwork() {
    if (!network) return;
    setDetected(undefined); setReuseSecret(false); setEnrollmentConfirmed(false);
    setNetworkForm({ revision: network.revision, mode: network.mode || "create", name: network.name || "", cidr: network.cidr || "10.144.144.0/24", peers: (network.peers || []).join("\n"), secret: "", read_only: !!network.name && !network.has_secret, config: "", advanced_template: false });
    setError("");
  }
  async function enrollDiscovered() {
    const d: DetectedNetwork = await call("admin:virtualnet.network.detect", {});
    setDetected(d); setReuseSecret(d.has_secret && d.can_deploy); setEnrollmentConfirmed(false);
    setNetworkForm({ revision: network?.revision || 0, mode: "import", name: d.name, cidr: d.cidr, peers: d.peers.join("\n"), secret: "", read_only: !d.can_deploy, config: "", advanced_template: false });
  }
  function editHost(h?: Host) {
    setHostForm({ id: h?.id || "", hostname: h?.hostname || "", ipv4: h?.ipv4 || "", listen_port: h?.listen_port || 11010, ws_port: h?.ws_port || 0, wss_port: h?.wss_port || 0, quic_port: h?.quic_port || 0, faketcp_port: h?.faketcp_port || 0, rpc_port: h?.rpc_port || 15888, ssh: { address: h?.ssh.address || "", port: h?.ssh.port || 22, username: h?.ssh.username || "root", fingerprint: h?.ssh.fingerprint || "", auth_type: h?.ssh.auth_type || "key", sudo: h?.ssh.sudo || false, password: "", private_key: "", passphrase: "", sudo_password: "" } });
    setAuthorizedTarget(false); setVerified(false); setProbe(""); setProbedAddress(""); setError("");
    if (!h) void mutate("admin:virtualnet.network.addresses", {}).then(plan => setHostForm(current => current && !current.id && !current.ipv4 ? { ...current, ipv4: plan.next || "" } : current)).catch(e => setError(String(e)));
  }
  function sshField(key: keyof HostForm["ssh"], value: string | number | boolean) {
    if (!hostForm) return;
    setHostForm({ ...hostForm, ssh: { ...hostForm.ssh, [key]: value } });
    if (["address", "port", "fingerprint"].includes(key)) setVerified(false);
    if (["address", "port"].includes(key)) { setProbe(""); setProbedAddress(""); setAuthorizedTarget(false); }
  }
  async function authorize(passkey = false) {
    const credentials = passkey ? await confirmAdminPasskey() : { password, otp };
    setPassword(""); setOTP("");
    const response = await fetch("/api/admin/client/remote/authorize", { method: "POST", credentials: "same-origin", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ ...credentials, scope: "remote", page_id: pageID.current }) });
    const result = await response.json();
    if (!response.ok || !result.data?.grant) throw Error(result.message || "管理员二次认证失败");
    grant.current = result.data.grant; setReauthorized(true);
  }
  const running = jobs.some(j => j.status === "running");
  const blocked = busy || running;
  const dialogStyles = { pt: 1, "& .MuiTextField-root": { flexShrink: 0 }, "& .MuiInputBase-root:not(.MuiInputBase-multiline)": { minHeight: 40 }, "& .MuiFormControlLabel-root": { mx: 0 } };
  return <Paper variant="outlined" sx={{ p: { xs: 2, md: 3 }, borderRadius: "16px", bgcolor: "background.paper" }}><Stack spacing={2}>
    <Stack direction="row" sx={{ flexWrap: "wrap", gap: 1, alignItems: "center" }}>
      <HubIcon />
      <Typography variant="h6" sx={{ flexGrow: 1, fontWeight: 700 }}>EasyTier 网络</Typography>
      {!network?.name && hasDiscoveredNetwork && <Button variant="contained" startIcon={<HubIcon />} disabled={blocked || !network} onClick={() => void action(enrollDiscovered)}>托管已发现网络</Button>}
      <Button variant="outlined" startIcon={<SettingsIcon />} disabled={blocked || !network} onClick={editNetwork}>{network?.name ? "网络配置 / 连接入口" : "手动创建 / 导入其他配置"}</Button>
      <Button variant="contained" startIcon={<AddIcon />} disabled={blocked || !network?.has_secret} onClick={() => editHost()}>添加服务器</Button>
    </Stack>
    {blocked && <LinearProgress sx={{ borderRadius: "9999px" }} />}
    <Typography variant="body2" color="text.secondary">每个 Head 管理一个 EasyTier 网络。创建或导入网络，规划地址并部署成员；已有网络可直接登记管理。ENB Node 在设备列表中单独部署。</Typography>
    {loading && !network ? (
      <Stack direction="row" spacing={1} sx={{ alignItems: "center", py: 0.5 }}>
        <CircularProgress size={16} />
        <Typography variant="body2" color="text.secondary">正在加载 EasyTier 网络配置…</Typography>
      </Stack>
    ) : network?.name ? <>
      <Stack direction="row" sx={{ gap: 1, flexWrap: "wrap", alignItems: "center" }}>
        <Typography sx={{ fontWeight: 600 }}>{network.name}</Typography>
        <Chip size="small" variant="outlined" className="enb-mono" label={network.cidr} />
        <Chip size="small" color={network.has_secret ? "success" : "warning"} label={network.has_secret ? "可部署新成员" : "只读导入"} />
      </Stack>
      <Typography variant="body2" color="text.secondary" sx={{ overflowWrap: "anywhere" }}>连接入口：<span className="enb-mono">{network.peers?.join(" · ") || "尚未配置（仅可部署首个种子实例）"}</span></Typography>
      <Stack direction="row" sx={{ gap: 1, alignItems: "center", flexWrap: "wrap" }}>
        <Typography variant="body2" color="text.secondary">发现来源：{network.observer_host_id ? hosts.find(h => h.id === network.observer_host_id)?.hostname || network.observer_host_id : "原有 Head RPC"}</Typography>
        {network.observer_host_id && <Button size="small" variant="outlined" disabled={blocked} onClick={() => setSelection("rpc")}>切回原有 Head RPC</Button>}
      </Stack>
      {!network.has_secret && <Alert severity="info">只读模式通过原 RPC 发现设备。要添加成员，请在网络设置中填写共享密钥。</Alert>}
      {network.template_review_required && <Alert severity="warning">发现配置包含不支持的字段；请先在高级维护中核对并保存受支持模板，再补充密钥以启用部署。</Alert>}
    </> : <Typography color="text.secondary">{hasDiscoveredNetwork ? "已发现网络。可在下方管理设备和 Node，或点击「托管已发现网络」补全配置并添加成员。" : "创建或导入网络后可部署成员。已有 RPC 发现的设备可在下方管理。"}</Typography>}
    {error && <Alert severity="error">{error}</Alert>}{message && <Alert severity="success">{message}</Alert>}
    {hosts.map(h => <Paper key={h.id} variant="outlined" sx={{ p: 2, borderRadius: "12px", bgcolor: "var(--md-sys-color-surface-container-low)" }}><Stack spacing={1.25}>
      <Stack direction="row" sx={{ gap: 1, flexWrap: "wrap", alignItems: "center" }}>
        <Typography sx={{ fontWeight: 600 }}>{h.hostname}</Typography>
        <Chip size="small" variant="outlined" className="enb-mono" label={h.ipv4} />
        <Chip
          size="small"
          color={h.state === "joined" ? "success" : h.state === "seed_ready" ? "primary" : h.state === "attempted" ? "warning" : "default"}
          label={h.state === "seed_ready" ? "种子就绪" : h.state === "joined" ? "入网与连通已验证" : h.state === "attempted" ? "已尝试部署，请重新验证" : "待部署"}
        />
      </Stack>
      <Typography variant="body2" color="text.secondary" className="enb-mono" sx={{ overflowWrap: "anywhere" }}>SSH：{h.ssh.username}@{h.ssh.address}:{h.ssh.port} · EasyTier TCP/UDP {h.listen_port} · RPC 127.0.0.1:{h.rpc_port}</Typography>
      <Typography variant="body2" color="text.secondary" className="enb-mono">可选监听：WS {h.ws_port || "关闭"} · WSS {h.wss_port || "关闭"} · QUIC {h.quic_port || "关闭"} · FakeTCP {h.faketcp_port || "关闭"}</Typography>
      <Stack direction="row" sx={{ flexWrap: "wrap", gap: 0.75 }}>
        {h.state !== "configured" && <Button size="small" variant="outlined" disabled={blocked} onClick={() => editHost(h)}>更新 SSH 凭据（不修改实例）</Button>}
        {h.state === "configured" ? <><Button size="small" variant="outlined" disabled={blocked} onClick={() => editHost(h)}>编辑 SSH / 实例配置</Button><Button size="small" variant="outlined" color="primary" disabled={blocked || !h.ssh.has_credentials} onClick={() => setAdoptHostID(h.id)}>接管已有实例</Button><Button size="small" variant="contained" color="inherit" disabled={blocked || !h.ssh.has_credentials} onClick={() => void action(async () => { const check = await mutate("admin:virtualnet.network.inspect", { host_id: h.id }); setConfirmation({ host: h, check }); setConfirmed(false); })}>检查并部署 EasyTier</Button></> : <Button size="small" variant="outlined" disabled={blocked} onClick={() => void action(async () => { await mutate("admin:virtualnet.network.verify", { host_id: h.id }); await refresh(); })}>重新验证（不重装）</Button>}
        {h.state === "attempted" && <Button size="small" variant="contained" color="inherit" disabled={blocked} onClick={() => void action(async () => { const check = await mutate("admin:virtualnet.network.inspect", { host_id: h.id }); setConfirmation({ host: h, check }); setConfirmed(false); })}>安全重试（仅目标无安装时）</Button>}
        {(h.state === "joined" || h.state === "seed_ready") && <>
          <Button size="small" variant="outlined" disabled={blocked || network?.observer_host_id === h.id} onClick={() => setSelection(h)}>用此服务器发现设备</Button>
          <Button size="small" variant="contained" color="inherit" disabled={blocked} onClick={() => void action(async () => { await mutate("admin:virtualnet.network.link", { host_id: h.id }); await onChanged(); setMessage("已关联原 SSH 管理地址。可在下方设备列表单独部署 ENB Node。"); })}>关联到下方 Node 管理</Button>
        </>}
        <Button size="small" variant="text" color="warning" disabled={blocked || !h.ssh.has_credentials || network?.observer_host_id === h.id || network?.needs_recovery} onClick={() => { setError(""); setForgetHost(h); }}>忘记 SSH 凭据</Button>
        {(h.state === "joined" || h.state === "seed_ready") && <RemoveVirtualNetworkHost host={h} disabled={blocked || network?.observer_host_id === h.id || !!network?.needs_recovery} onRemoved={() => action(async () => { await refresh(); await onChanged(); })} />}
        <RemoveVirtualDevice device={{ peer_id: `host:${h.id}`, updated_at: h.updated_at, address: h.ssh.address }} disabled={blocked || network?.observer_host_id === h.id || !!network?.needs_recovery} onRemoved={() => action(async () => { await refresh(); await onChanged(); })} />
        {network?.observer_host_id === h.id && <Typography variant="caption" color="text.secondary">删除前请先切换发现来源。</Typography>}
      </Stack>
    </Stack></Paper>)}
    {jobs.map(j => <Alert key={j.id} severity={j.status === "succeeded" ? "success" : j.status === "running" ? "info" : "warning"}>{hosts.find(h => `host:${h.id}` === j.peer_id)?.hostname || j.peer_id} · {taskStatusLabel(j.status)} · {taskStageLabel(j.stage)}{j.error && ` · ${j.error}`}<Box component="details" sx={{ mt: 0.5, fontSize: 12.5, "& summary": { cursor: "pointer", userSelect: "none", fontWeight: 500 } }}><summary>任务详情</summary><Box component="span" className="enb-mono" sx={{ display: "block", pt: 0.25 }}>{j.id} · {j.status} / {j.stage}</Box></Box></Alert>)}

     {network?.name && <EasyTierAdvanced network={network} hosts={hosts} adoptHostID={adoptHostID} onAdoptHandled={() => setAdoptHostID(null)} onChanged={async () => { await refresh(); await onChanged(); }} />}

    <Dialog open={!!networkForm} onClose={() => !busy && setNetworkForm(null)} maxWidth="sm" fullWidth>
      <DialogTitle>{detected ? "托管已发现网络 · 补全配置" : network?.name ? "单一网络配置" : "创建 / 导入 EasyTier 网络"}</DialogTitle>
      <DialogContent sx={{ overflowY: "auto" }}><Stack spacing={2.5} sx={dialogStyles}>
        <Typography variant="body2" color="text.secondary">使用共享密钥组网。网络身份与地址范围保存后固定；连接入口和模板用于后续部署。修改已有成员或轮换密钥，请使用高级维护。</Typography>
        {error && <Alert severity="error">{error}</Alert>}
        {detected && <>
          <Alert severity="info" action={<Button color="inherit" size="small" startIcon={<RefreshIcon />} disabled={busy} onClick={() => void action(enrollDiscovered)}>重新探测</Button>}>发现来源：{detected.rpc} · {detected.instance || "默认实例"} · {detected.peer_count} 台设备。核对已识别信息，并补全下方缺失字段后保存。</Alert>
          <Typography variant="body2">待补全：{detected.missing.filter(key => detected.can_deploy || key !== "secret").map(key => ({ name: "共享网络名称", cidr: "IPv4 网段", peers: "可达连接入口", secret: "网络密钥（可选择只读）" })[key]).join("、") || "无；请核对已识别信息"}</Typography>
          {detected.warnings.map(w => <Alert key={w} severity="warning">{w}</Alert>)}
          {detected.has_secret && detected.can_deploy && <FormControlLabel control={<Checkbox checked={reuseSecret} disabled={networkForm?.read_only} onChange={(_, v) => { setReuseSecret(v); if (v) setNetworkForm(current => current ? { ...current, secret: "" } : null); }} />} label="复用发现来源中的现有网络密钥（不显示明文，不生成新密钥）" />}
        </>}
        {networkForm && <>
          {!detected && <TextField size="small" select label="方式" value={networkForm.mode} disabled={!!network?.name} onChange={e => setNetworkForm({ ...networkForm, mode: e.target.value, config: "" })}><MenuItem value="create">创建新网络</MenuItem><MenuItem value="import">导入已有网络</MenuItem></TextField>}
          <TextField size="small" label="网络名称" value={networkForm.name} disabled={!!network?.name || !!detected?.name} onChange={e => setNetworkForm({ ...networkForm, name: e.target.value })} helperText={detected?.name ? "已从当前实例配置读取" : networkForm.mode === "import" ? "填写已有网络的共享名称。" : "为新网络设置共享名称。"} />
          <TextField size="small" label="虚拟 IPv4 地址段" value={networkForm.cidr} disabled={!!network?.name || !!detected?.cidr} onChange={e => setNetworkForm({ ...networkForm, cidr: e.target.value })} helperText={detected?.cidr ? "已从当前实例配置读取" : "填写私有 IPv4 或 100.64.0.0/10 范围内的 CIDR，例如 10.144.144.0/24。导入时请核对原网络网段。"} />
          {!network?.has_secret && !reuseSecret && detected?.can_deploy !== false && !network?.template_review_required && !networkForm.read_only && <TextField size="small" type="password" autoComplete="new-password" label={networkForm.mode === "create" ? "网络密钥（留空随机生成并加密保存）" : "已有网络密钥"} value={networkForm.secret} onChange={e => setNetworkForm({ ...networkForm, secret: e.target.value })} />}
          <TextField size="small" multiline minRows={3} label="连接入口（每行一个 协议://host:port）" value={networkForm.peers} onChange={e => setNetworkForm({ ...networkForm, peers: e.target.value })} helperText="支持 TCP、UDP、WS、WSS、QUIC、FakeTCP，例如 tcp://host.example.com:11010。使用主机和端口，可带末尾 /。新网络可先部署首台，再填写其可达入口。" />
          {!network?.has_secret && networkForm.mode === "import" && <>
            <FormControlLabel control={<Checkbox checked={networkForm.read_only} disabled={detected?.can_deploy === false || network?.template_review_required} onChange={(_, v) => { setNetworkForm({ ...networkForm, read_only: v, secret: v ? "" : networkForm.secret }); if (v) setReuseSecret(false); }} />} label="仅登记为只读（不保存密钥，不允许部署新成员）" />
            {!detected && !network?.name && <>
            <TextField size="small" multiline minRows={4} label="EasyTier TOML（可选）" value={networkForm.config} onChange={e => setNetworkForm({ ...networkForm, config: e.target.value })} helperText={networkForm.advanced_template ? "保留受支持的高级配置作为部署模板；新成员的身份、地址和监听使用服务器规划，节点密钥由内核生成。" : "提取网络身份和连接入口。包含 ACL、路由或安全模式时，请勾选高级模板导入。"} />
            <FormControlLabel control={<Checkbox checked={networkForm.advanced_template} onChange={(_,v) => setNetworkForm({ ...networkForm, advanced_template: v })} />} label="高级模板导入：我理解 ACL／路由配置可能导致断网，并确认保留支持的高级段落" />
            <Button variant="outlined" component="label" disabled={busy}>导入 TOML 文件<input hidden disabled={busy} type="file" accept=".toml,text/plain" onChange={e => { const file = e.target.files?.[0]; e.target.value = ""; if (!file) return; if (file.size > 65536) { setError("配置文件不能超过 64 KiB"); return; } void file.text().then(config => setNetworkForm(current => current ? { ...current, config } : null)).catch(e => setError(String(e))); }} /></Button>
            </>}
          </>}
          {detected && <FormControlLabel control={<Checkbox checked={enrollmentConfirmed} onChange={(_, v) => setEnrollmentConfirmed(v)} />} label="我已核对当前网络身份、地址范围及入口，确认登记托管；不改动现有实例" />}
        </>}
      </Stack></DialogContent>
      <DialogActions><Button disabled={busy} onClick={() => setNetworkForm(null)}>取消</Button><Button variant="contained" disabled={busy || !!detected && (!enrollmentConfirmed || !networkForm?.name.trim() || !networkForm?.cidr.trim() || !networkForm.read_only && (!networkForm.peers.trim() || !reuseSecret && !networkForm.secret))} onClick={() => networkForm && void action(async () => { await mutate("admin:virtualnet.network.save", { ...networkForm, name: networkForm.name.trim(), cidr: networkForm.cidr.trim(), secret: networkForm.read_only ? "" : networkForm.secret, reuse_discovery: !!detected, discovery_revision: detected?.source_revision, confirmed_discovery: enrollmentConfirmed, use_discovered_secret: !!detected && reuseSecret && !networkForm.read_only, peers: networkForm.peers.split("\n").map(p => p.trim()).filter(Boolean) }); setNetworkForm(null); await refresh(); await onChanged(); })}>{detected ? "确认托管网络" : "保存网络"}</Button></DialogActions>
    </Dialog>

    <Dialog open={!!hostForm} onClose={() => !busy && setHostForm(null)} maxWidth="sm" fullWidth>
      <DialogTitle>添加 / 配置服务器</DialogTitle>
      <DialogContent sx={{ overflowY: "auto" }}><Stack spacing={2.5} sx={dialogStyles}>
        <Alert severity="warning">目标必须是你拥有或获授权的服务器，Head 必须可直接 SSH 访问。独立核实主机指纹后才保存凭据；密码、私钥与 sudo 凭据加密保存且不回显。</Alert>
        {error && <Alert severity="error">{error}</Alert>}
        {hostForm && <>
          <TextField size="small" label="设备名称" disabled={!!hostForm.id && hosts.find(h => h.id === hostForm.id)?.state !== "configured"} value={hostForm.hostname} onChange={e => setHostForm({ ...hostForm, hostname: e.target.value })} helperText="英文字母、数字、点或连字符，最长 32 字符（EasyTier 限制）。" />
          <TextField size="small" label={`虚拟 IPv4（${network?.cidr} 内未使用的地址）`} disabled={!!hostForm.id && hosts.find(h => h.id === hostForm.id)?.state !== "configured"} value={hostForm.ipv4} onChange={e => setHostForm({ ...hostForm, ipv4: e.target.value })} />
           <TextField size="small" type="number" label="EasyTier TCP / UDP 监听端口" disabled={!!hostForm.id && hosts.find(h => h.id === hostForm.id)?.state !== "configured"} value={hostForm.listen_port} onChange={e => setHostForm({ ...hostForm, listen_port: Number(e.target.value) })} placeholder="11010" helperText="默认 11010。" />
           {([['ws_port', 'WS', '11011'], ['wss_port', 'WSS', '11012'], ['quic_port', 'QUIC', '11012'], ['faketcp_port', 'FakeTCP', '11013']] as const).map(([key, label, defaultPort]) => <TextField key={key} size="small" type="number" label={`EasyTier ${label} 监听端口（0 关闭）`} disabled={!!hostForm.id && hosts.find(h => h.id === hostForm.id)?.state !== "configured"} value={hostForm[key]} onChange={e => setHostForm({ ...hostForm, [key]: Number(e.target.value) })} placeholder={defaultPort} helperText={`${label} 默认 ${defaultPort}，填 0 关闭。${key === 'quic_port' ? " UDP 传输，可与 WSS 共用端口号。" : key === 'wss_port' ? " TCP 传输，可与 QUIC 共用端口号。" : ""}`} />)}
           <TextField size="small" type="number" label="EasyTier 本机 RPC 端口" disabled={!!hostForm.id && hosts.find(h => h.id === hostForm.id)?.state !== "configured"} value={hostForm.rpc_port} onChange={e => setHostForm({ ...hostForm, rpc_port: Number(e.target.value) })} placeholder="15888" helperText="默认 15888，供 Head 通过 SSH 管理。" />
          <TextField size="small" label="SSH 管理 IP / 域名（入网后不自动切换）" value={hostForm.ssh.address} onChange={e => sshField("address", e.target.value)} />
          <TextField size="small" type="number" label="SSH 端口" value={hostForm.ssh.port} onChange={e => sshField("port", Number(e.target.value))} />
          <TextField size="small" label="SSH 用户名" autoComplete="off" value={hostForm.ssh.username} onChange={e => sshField("username", e.target.value)} />
          <FormControlLabel control={<Checkbox checked={authorizedTarget} onChange={(_, v) => setAuthorizedTarget(v)} />} label="我拥有或获授权访问此 SSH 目标" />
          <Button variant="outlined" disabled={busy || !authorizedTarget} onClick={() => void action(async () => { const result = await mutate("admin:virtualnet.network.fingerprint", { address: hostForm.ssh.address, port: hostForm.ssh.port, authorized: authorizedTarget }); setProbe(`${result.address} · ${result.fingerprint}`); setProbedAddress(result.address); })}>探测主机指纹（不发送凭据）</Button>
          {probe && <Alert severity="info" sx={{ overflowWrap: "anywhere" }}>请与服务器控制台显示的 SSH 指纹核对：{probe}</Alert>}
          <TextField size="small" label="已核实的 SHA256 主机指纹" value={hostForm.ssh.fingerprint} onChange={e => sshField("fingerprint", e.target.value.trim())} />
          <FormControlLabel control={<Checkbox checked={verified} onChange={(_, v) => setVerified(v)} />} label="我已通过独立可信渠道核实此指纹" />
          <TextField size="small" select label="认证方式" value={hostForm.ssh.auth_type} onChange={e => sshField("auth_type", e.target.value)}><MenuItem value="key">私钥</MenuItem><MenuItem value="password">密码</MenuItem></TextField>
          {hostForm.ssh.auth_type === "key" ? <>
            <TextField size="small" type="password" autoComplete="new-password" label="SSH 私钥（编辑时留空保留）" value={hostForm.ssh.private_key} onChange={e => sshField("private_key", e.target.value)} />
            <Button variant="outlined" component="label" disabled={busy}>从文件导入私钥<input hidden disabled={busy} type="file" onChange={e => { const file = e.target.files?.[0]; e.target.value = ""; if (!file) return; if (file.size > 65536) { setError("私钥不能超过 64 KiB"); return; } void file.text().then(v => sshField("private_key", v)).catch(e => setError(String(e))); }} /></Button>
            <TextField size="small" type="password" autoComplete="new-password" label="私钥口令" value={hostForm.ssh.passphrase} onChange={e => sshField("passphrase", e.target.value)} />
          </> : <TextField size="small" type="password" autoComplete="new-password" label="SSH 密码（编辑时留空保留）" value={hostForm.ssh.password} onChange={e => sshField("password", e.target.value)} />}
          <FormControlLabel control={<Checkbox checked={hostForm.ssh.sudo} onChange={(_, v) => sshField("sudo", v)} />} label="通过 sudo 部署" />
          {hostForm.ssh.sudo && <TextField size="small" type="password" autoComplete="new-password" label="sudo 密码（免密 sudo 留空）" value={hostForm.ssh.sudo_password} onChange={e => sshField("sudo_password", e.target.value)} />}
        </>}
      </Stack></DialogContent>
      <DialogActions><Button disabled={busy} onClick={() => setHostForm(null)}>取消</Button><Button variant="contained" disabled={busy || !verified || !authorizedTarget} onClick={() => hostForm && void action(async () => { await mutate("admin:virtualnet.network.host.save", { ...hostForm, ssh: { ...hostForm.ssh, address: probedAddress || hostForm.ssh.address }, authorized: authorizedTarget, verified }); setHostForm(null); await refresh(); })}>保存并返回</Button></DialogActions>
    </Dialog>

    <Dialog open={!!confirmation} onClose={() => !busy && setConfirmation(null)} maxWidth="sm" fullWidth>
      <DialogTitle>确认部署 EasyTier — {confirmation?.host.hostname}</DialogTitle>
      <DialogContent sx={{ overflowY: "auto" }}><Stack spacing={2} sx={dialogStyles}>
        <Alert severity="warning">将在目标服务器的 {confirmation?.check.directory} 部署 EasyTier，使用 host 网络并授予 NET_ADMIN 和 TUN 访问。请保留独立 SSH 连接，并放行下方监听端口。安装失败后请先检查任务结果和目标状态。</Alert>
        <Typography className="enb-mono">虚拟 IPv4：{confirmation?.check.ipv4} · TCP/UDP {confirmation?.check.listen_port} · 本机 RPC {confirmation?.check.rpc_port}</Typography>
        <Typography className="enb-mono" sx={{ overflowWrap: "anywhere" }}>全部监听：{confirmation?.check.listeners?.join(" · ")}</Typography>
        <Typography variant="caption" className="enb-mono" sx={{ overflowWrap: "anywhere", color: "text.secondary" }}>{confirmation?.check.image}</Typography>
        {confirmation?.check.seed && <Alert severity="info">首台服务器将作为种子。部署第二台设备前，请在网络设置中保存种子的可达连接入口。</Alert>}
        {!reauthorized ? (
          <Stack component="form" spacing={2} onSubmit={e => { e.preventDefault(); if (!busy) void action(() => authorize()); }}>
            <TextField size="small" type="password" autoComplete="current-password" label="面板管理员密码（二次认证）" value={password} disabled={busy} onChange={e => setPassword(e.target.value)} />
            <TextField size="small" autoComplete="one-time-code" label="两步验证码（如已启用）" value={otp} disabled={busy} onChange={e => setOTP(e.target.value)} />
            <Stack direction="row" spacing={1}>
              <Button type="submit" variant="contained" disabled={busy} startIcon={busy ? <CircularProgress size={16} color="inherit" /> : undefined}>验证管理员身份</Button>
              <Button variant="outlined" disabled={busy} onClick={() => void action(() => authorize(true))}>使用通行密钥</Button>
            </Stack>
          </Stack>
        ) : <Alert severity="success">已完成管理员二次认证；站点需启用远程管理。</Alert>}
        <FormControlLabel control={<Checkbox checked={confirmed} disabled={busy} onChange={(_, v) => setConfirmed(v)} />} label="我确认目标、权限和网络变更风险，允许部署 EasyTier" />
        {error && <Alert severity="error">{error}</Alert>}
      </Stack></DialogContent>
      <DialogActions><Button disabled={busy} onClick={() => setConfirmation(null)}>取消</Button><Button variant="contained" disabled={busy || !confirmed || !reauthorized} startIcon={busy ? <CircularProgress size={16} color="inherit" /> : undefined} onClick={() => confirmation && void action(async () => {
        const check = confirmation; setConfirmed(false);
        try { const result = await mutate("admin:virtualnet.network.deploy", { host_id: check.host.id, confirmation_token: check.check.confirmation_token, confirmed: true, grant: grant.current, page_id: pageID.current }); grant.current = result.next_grant || ""; setReauthorized(!!grant.current); setConfirmation(null); await refresh(); setMessage("EasyTier 部署任务已提交，请等待验证结果，不要重复安装。"); }
        catch (e) { setReauthorized(false); setConfirmation(null); await refresh(); throw e; }
      })}>部署 EasyTier</Button></DialogActions>
    </Dialog>

    <Dialog open={!!selection} onClose={() => !busy && setSelection(null)} maxWidth="sm" fullWidth>
      <DialogTitle>切换当前单一网络的发现来源</DialogTitle>
      <DialogContent sx={{ overflowY: "auto" }}><Stack spacing={2} sx={{ pt: 0.5 }}>
        <Typography variant="body2" color="text.secondary">设备列表将从以下来源读取。请确认它属于当前网络。</Typography>
        <Box sx={{ p: 1.5, borderRadius: "12px", bgcolor: "background.paper", border: "1px solid", borderColor: "divider" }}>
          <Typography variant="body2" className={selection === "rpc" ? undefined : "enb-mono"} sx={{ overflowWrap: "anywhere" }}>{selection === "rpc" ? "原有 Head RPC" : selection?.hostname}</Typography>
        </Box>
        {error && <Alert severity="error">{error}</Alert>}
      </Stack></DialogContent>
      <DialogActions><Button disabled={busy} onClick={() => setSelection(null)}>取消</Button><Button variant="contained" disabled={busy} startIcon={busy ? <CircularProgress size={16} color="inherit" /> : undefined} onClick={() => network && selection && void action(async () => { await mutate("admin:virtualnet.network.observe", { host_id: selection === "rpc" ? "" : selection.id, revision: network.revision, confirmed: true }); setSelection(null); await refresh(); await onChanged(); })}>确认切换</Button></DialogActions>
    </Dialog>
    <Dialog open={!!forgetHost} onClose={() => !busy && setForgetHost(null)} maxWidth="sm" fullWidth>
      <DialogTitle>忘记 SSH 凭据 — {forgetHost?.hostname}</DialogTitle>
      <DialogContent sx={{ overflowY: "auto" }}><Stack spacing={2} sx={{ pt: 0.5 }}><Alert severity="warning">清除这台服务器及已关联设备的 SSH 和 sudo 凭据，撤销宿主机授权，保留远端程序和数据。</Alert>{error && <Alert severity="error">{error}</Alert>}</Stack></DialogContent>
      <DialogActions><Button disabled={busy} onClick={() => setForgetHost(null)}>取消</Button><Button variant="contained" color="warning" disabled={busy} startIcon={busy ? <CircularProgress size={16} color="inherit" /> : undefined} onClick={() => forgetHost && void action(async () => { await mutate("admin:virtualnet.network.host.forget", { host_id: forgetHost.id, confirmed: true }); setForgetHost(null); await refresh(); await onChanged(); })}>确认忘记凭据</Button></DialogActions>
    </Dialog>
  </Stack></Paper>;
}
