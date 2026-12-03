import { useCallback, useEffect, useRef, useState } from "react";
import { Alert, Box, Button, Checkbox, Chip, CircularProgress, Dialog, DialogActions, DialogContent, DialogTitle, FormControlLabel, LinearProgress, Paper, Stack, TextField, Typography } from "@mui/material";
import { useRPC2Call } from "@/contexts/RPC2Context";
import { confirmAdminPasskey } from "@/utils/webauthn";
import { createRandomId } from "@/utils/randomId";
import { materialSymbol } from "@/theme/MaterialSymbol";
import EasyTierTopology from "./EasyTierTopology";
import type { MeshTopology } from "./easyTierTopologyLayout";

const HubIcon = materialSymbol("Hub");
const RefreshIcon = materialSymbol("Refresh");
const DescriptionIcon = materialSymbol("Description");
const EditIcon = materialSymbol("Edit");

type Host = { id: string; hostname: string; ipv4: string; state: string; container_id?: string; listen_port?: number; ws_port?: number; wss_port?: number; quic_port?: number; faketcp_port?: number };
type Network = { revision: number; name: string; cidr: string; has_secret: boolean; needs_recovery?: boolean; template_review_required?: boolean };
type Plan = { cidr: string; next: string; reserved: Record<string, string>; observed: Record<string, string>; conflicts: string[]; discovery_error: boolean };
type Draft = { kind: "config" | "adopt" | "environment" | "identity" | "recover" | "template"; host?: Host; config: string; digest: string; container_id: string; config_path: string; install_docker: boolean; open_firewall: boolean; name: string; secret: string; all_members_managed: boolean };

// Never put mutations on the websocket reconnect/replay path.
async function request(method: string, params: object) {
  const response = await fetch("/api/rpc2", { method: "POST", credentials: "same-origin", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ jsonrpc: "2.0", id: createRandomId(), method, params }), signal: AbortSignal.timeout(60000) });
  const payload = await response.json();
  if (!response.ok || payload.error) throw Error(payload.error?.message || `HTTP ${response.status}`);
  return payload.result;
}

export default function EasyTierAdvanced({ network, hosts, onChanged }: { network: Network; hosts: Host[]; onChanged: () => Promise<void> }) {
  const { call } = useRPC2Call();
  const [topology, setTopology] = useState<MeshTopology>();
  const [plan, setPlan] = useState<Plan>();
  const [draft, setDraft] = useState<Draft | null>(null);
  const [token, setToken] = useState("");
  const [preview, setPreview] = useState("");
  const [confirmed, setConfirmed] = useState(false);
  const [templateLoading, setTemplateLoading] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [message, setMessage] = useState("");
  const [password, setPassword] = useState("");
  const [otp, setOTP] = useState("");
  const [authorized, setAuthorized] = useState(false);
  const grant = useRef("");
  const pageID = useRef(createRandomId());
  const refresh = useCallback(async () => {
    const [t, p] = await Promise.allSettled([call("admin:virtualnet.network.topology", {}), call("admin:virtualnet.network.addresses", {})]);
    if (t.status === "fulfilled") setTopology(t.value); else setTopology({ nodes: [], links: [], partial: true, warning: String(t.reason) });
    if (p.status === "fulfilled") setPlan(p.value);
  }, [call]);
  useEffect(() => {
    void refresh();
    return () => { if (grant.current) void fetch("/api/admin/client/remote/revoke", { method: "POST", credentials: "same-origin", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ grant: grant.current }), keepalive: true }); };
  }, [refresh]);
  async function action(fn: () => Promise<void>) { setBusy(true); setError(""); setMessage(""); try { await fn(); } catch (e) { setError(String(e)); } finally { setBusy(false); } }
  async function authorize(passkey = false) {
    const credentials = passkey ? await confirmAdminPasskey() : { password, otp };
    setPassword(""); setOTP("");
    const response = await fetch("/api/admin/client/remote/authorize", { method: "POST", credentials: "same-origin", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ ...credentials, scope: "remote", page_id: pageID.current }) });
    const result = await response.json();
    if (!response.ok || !result.data?.grant) throw Error(result.message || "二次认证失败");
    grant.current = result.data.grant; setAuthorized(true);
  }
  async function authorizedRequest(method: string, params: object) {
    try {
      const result = await request(method, { ...params, grant: grant.current, page_id: pageID.current });
      grant.current = result.next_grant || ""; setAuthorized(!!grant.current);
      if (result.error) throw Error(result.error);
      return result;
    } catch (e) { setAuthorized(false); throw e; }
  }
  function open(kind: Draft["kind"], host?: Host) {
    setDraft({ kind, host, config: "", digest: "", container_id: "", config_path: "", install_docker: false, open_firewall: false, name: network.name, secret: "", all_members_managed: false });
    setToken(""); setPreview(""); setConfirmed(false); setError(""); setMessage("");
  }
  function update(change: Partial<Draft>) { if (draft) setDraft({ ...draft, ...change }); setToken(""); setPreview(""); setConfirmed(false); }
  const title = draft?.kind === "config" ? "编辑节点 TOML 并更新" : draft?.kind === "adopt" ? "检查并接管已有 Docker 实例" : draft?.kind === "environment" ? "安装依赖 / 放行防火墙端口" : draft?.kind === "identity" ? "网络身份替换 / 密钥轮换" : draft?.kind === "recover" ? "恢复身份变更前的网络" : "TOML 配置模板";
  const editorSx = { "& textarea": { fontFamily: "var(--font-mono)", fontSize: 13, lineHeight: 1.65 }, "& .MuiInputBase-root": { alignItems: "flex-start" } };

  return <Stack spacing={2}>
    <Paper variant="outlined" sx={{ p: { xs: 2, md: 3 }, borderRadius: "16px", bgcolor: "background.paper" }}>
      <Stack spacing={2}>
        <Stack direction="row" sx={{ gap: 1, flexWrap: "wrap", alignItems: "center" }}><HubIcon /><Typography variant="h6" sx={{ flexGrow: 1, fontWeight: 700 }}>Mesh 拓扑与虚拟 IP 规划</Typography><Button variant="outlined" startIcon={<RefreshIcon />} disabled={busy} onClick={() => void action(refresh)}>刷新观测</Button></Stack>
        <Typography variant="body2" color="text.secondary">只绘制 peer-center 报告的直连边，不把路由可达误画为全网直连。数据为快照，缺少连线不等于离线。</Typography>
        {topology?.warning && <Alert severity="warning">{topology.warning}</Alert>}
        <EasyTierTopology topology={topology || { nodes: [], links: [], partial: true }} />
        <Stack direction="row" sx={{ gap: 1, flexWrap: "wrap" }}><Chip size="small" className="enb-mono" label={`地址段 ${network.cidr}`} variant="outlined" /><Chip size="small" className="enb-mono" label={`已预留 ${Object.keys(plan?.reserved || {}).length}`} /><Chip size="small" className="enb-mono" label={`已观测 ${Object.keys(plan?.observed || {}).length}`} /><Chip size="small" className="enb-mono" label={`下一个建议地址 ${plan?.next || "无"}`} color="primary" variant="outlined" /></Stack>
        {plan?.discovery_error && <Alert severity="warning">设备发现不可用，建议地址只排除了面板预留地址，不保证与离线或未发现成员无冲突。</Alert>}
        {!!plan?.conflicts.length && <Alert severity="error">检测到地址冲突：{plan.conflicts.join("、")}</Alert>}
        {!!Object.keys(plan?.reserved || {}).length && <Box sx={{ display: "grid", gridTemplateColumns: { xs: "1fr", sm: "repeat(2, minmax(0, 1fr))" }, gap: 1, p: 1.5, borderRadius: "12px", border: "1px solid", borderColor: "divider", bgcolor: "var(--md-sys-color-surface-container-low)" }}>{Object.entries(plan?.reserved || {}).map(([ip, name]) => <Typography key={ip} variant="body2" sx={{ fontFamily: "var(--font-mono)", fontSize: 13, overflowWrap: "anywhere" }}>{ip} · {name}</Typography>)}</Box>}
        <Typography variant="caption" color="text.secondary">静态 IPv4 规划；保存服务器会预留地址。建议不是全网 DHCP 租约，也无法保证未被发现的设备不占用该地址。</Typography>
      </Stack>
    </Paper>

    <Paper variant="outlined" sx={{ p: { xs: 2, md: 3 }, borderRadius: "16px", bgcolor: "background.paper" }}><Stack spacing={2}>
      <Typography variant="h6" sx={{ fontWeight: 700 }}>高级配置与网络维护</Typography>
      {busy && !draft && <LinearProgress sx={{ borderRadius: "9999px" }} />}
      {network.template_review_required && <Alert severity="warning">当前网络包含未审核模板：请先点击下方“TOML 模板导入 / 编辑”核对并保存受支持的模板（需包含当前网络名称的 [network_identity] 段落），完成后即可返回上方补充密钥并启用部署。</Alert>}
      <Stack direction="row" sx={{ gap: 1, flexWrap: "wrap" }}><Button variant={network.template_review_required ? "contained" : "outlined"} color={network.template_review_required ? "warning" : "primary"} startIcon={<DescriptionIcon />} disabled={busy} onClick={() => { open("template"); setTemplateLoading(true); void action(async () => { try { const r = await request("admin:virtualnet.network.template", {}); setDraft(d => d ? { ...d, config: r.config } : null); } finally { setTemplateLoading(false); } }); }}>TOML 模板导入 / 编辑</Button><Button variant="outlined" color="warning" disabled={busy || !network.has_secret || network.needs_recovery} onClick={() => open("identity")}>身份替换 / 密钥轮换</Button>{network.needs_recovery && <Button variant="contained" color="warning" disabled={busy} onClick={() => open("recover")}>恢复未完成的身份变更</Button>}</Stack>
      <Typography variant="body2" color="text.secondary">模板影响之后的新部署，不覆盖已有节点。已有节点 TOML 应用会短暂重启容器，并校验成员连通；失败请求回退。身份轮换不是无中断操作。</Typography>
      {hosts.map(host => <Stack key={host.id} direction={{ xs: "column", md: "row" }} sx={{ gap: 1, p: 2, bgcolor: "var(--md-sys-color-surface-container-low)", border: "1px solid", borderColor: "divider", borderRadius: "12px", alignItems: { md: "center" } }}><Typography sx={{ flexGrow: 1, overflowWrap: "anywhere", fontWeight: 600 }}>{host.hostname} <Typography component="span" variant="body2" className="enb-mono" sx={{ color: "text.secondary" }}>{host.ipv4}</Typography></Typography><Stack direction="row" sx={{ flexWrap: "wrap", gap: 0.75 }}><Button size="small" variant="outlined" disabled={busy || network.needs_recovery} onClick={() => open("environment", host)}>准备 Docker / 防火墙</Button>{host.state === "configured" ? <Button size="small" variant="outlined" disabled={busy || network.needs_recovery} onClick={() => open("adopt", host)}>接管已有实例</Button> : <Button size="small" variant="outlined" startIcon={<EditIcon />} disabled={busy || network.needs_recovery} onClick={() => open("config", host)}>编辑 TOML</Button>}</Stack></Stack>)}
      {message && <Alert severity="success">{message}</Alert>}{error && !draft && <Alert severity="error">{error}</Alert>}
    </Stack></Paper>

    <Dialog open={!!draft} onClose={() => !busy && setDraft(null)} maxWidth={draft?.kind === "config" || draft?.kind === "template" ? "md" : "sm"} fullWidth>
      <DialogTitle>{title}{draft?.host && ` · ${draft.host.hostname}`}</DialogTitle>
      <DialogContent sx={{ overflowY: "auto" }}><Stack spacing={2} sx={{ pt: 1, "& .MuiTextField-root": { flexShrink: 0 } }}>
        {busy && <LinearProgress sx={{ borderRadius: "9999px" }} />}
        <Alert severity="warning">配置、路由或密钥错误可能导致虚拟网络失联。必须保留独立 SSH 管理链路。不要在共享屏幕或日志中公开 TOML；网络密钥用保留占位符显示。</Alert>
        {draft?.kind === "template" && templateLoading && (
          <Stack direction="row" spacing={1} sx={{ alignItems: "center" }}>
            <CircularProgress size={16} />
            <Typography variant="body2" color="text.secondary">正在加载当前 TOML 模板…</Typography>
          </Stack>
        )}
        {draft?.kind !== "template" && !authorized && (
          <Stack component="form" spacing={2} onSubmit={e => { e.preventDefault(); if (!busy) void action(() => authorize()); }}>
            <TextField size="small" label="管理员密码" type="password" autoComplete="current-password" value={password} disabled={busy} onChange={e => setPassword(e.target.value)} />
            <TextField size="small" label="两步验证码（如启用）" autoComplete="one-time-code" value={otp} disabled={busy} onChange={e => setOTP(e.target.value)} />
            <Stack direction="row" sx={{ flexWrap: "wrap", gap: 1 }}>
              <Button type="submit" variant="contained" disabled={busy} startIcon={busy ? <CircularProgress size={16} color="inherit" /> : undefined}>二次认证</Button>
              <Button variant="outlined" disabled={busy} onClick={() => void action(() => authorize(true))}>使用通行密钥</Button>
            </Stack>
          </Stack>
        )}
        {draft?.kind === "config" && <><Button variant="outlined" disabled={busy || !authorized} onClick={() => void action(async () => { const result = await authorizedRequest("admin:virtualnet.network.config", { host_id: draft.host?.id }); update({ config: result.config, digest: result.digest }); })}>读取当前 TOML（密钥已隐藏）</Button><Alert severity="info">保留实例 ID／名称、TUN、共享网络身份及主机监听计划。支持 IPv6 公网地址、routes、acl_v1、VPN、SOCKS5、端口转发、安全模式与全部 41 项 flags；未知字段和错误类型会拒绝。私钥／ACL 组密钥用占位符保留，重命名组需填写新密钥。全网身份变更使用专门流程。</Alert></>}
        {(draft?.kind === "config" || draft?.kind === "template") && <>
          {draft.kind === "template" && <Alert severity="info">导入保留受支持的高级段落及 ipv6_public_addr_auto（true / false），不静默丢弃 ACL；peer 支持 TCP、UDP、WS、WSS、QUIC、FakeTCP。每台服务器的 UUID、名称、IPv4、监听和共享网络身份由规划覆盖；监听协议和端口须在服务器表单配置，TUN 固定 enb-et0。安全模式节点私钥／公钥不会复制到新成员，由内核生成新身份；peer 公钥保留。保存时严格检查 schema，部署前再运行 --check-config。</Alert>}
          <Alert severity="warning">SOCKS5／VPN／转发可暴露额外服务，exit_nodes／routes／DNS 设置可能改变宿主机流量。额外服务端口不会自动放行；请逐机核对绑定地址、端口及地址段。netns、credential_file、日志路径与 RPC 仍由容器布局限制，不开放编辑。手工路由的 TOML 名为 routes，不是 manual_routes；ACL 使用 acl.acl_v1，而非 default_policy。</Alert>
          <TextField multiline minRows={12} maxRows={22} size="small" label="TOML 配置" disabled={busy} placeholder={draft.kind === "template" ? `[network_identity]\nnetwork_name = "${network.name}"\nnetwork_secret = "__ENB_NETWORK_SECRET__"\n` : undefined} value={draft.config} onChange={e => update({ config: e.target.value })} sx={editorSx} />
          <Button variant="outlined" component="label" disabled={busy}>导入 TOML 文件<input type="file" hidden disabled={busy} accept=".toml,text/plain" onChange={e => { const file = e.target.files?.[0]; e.target.value = ""; if (!file) return; void action(async () => { if (file.size > 65536) throw Error("TOML 不能超过 64 KiB"); update({ config: await file.text() }); }); }} /></Button>
        </>}
        {draft?.kind === "adopt" && <><Alert severity="warning">接管保留现有 TOML 和容器，不自动重建或迁移。仅支持匹配固定镜像、host 网络、关闭容器日志、私有 RPC 和 /config/network.toml 单文件挂载的 Docker 实例。systemd、自定义启动参数或未知挂载将拒绝，不强行改写。</Alert><TextField size="small" label="完整 Docker 容器 ID（64 位）" disabled={busy} value={draft.container_id} onChange={e => update({ container_id: e.target.value.trim() })} /><TextField size="small" label="宿主机 TOML 绝对挂载路径" disabled={busy} value={draft.config_path} onChange={e => update({ config_path: e.target.value })} /></>}
        {draft?.kind === "environment" && <><Alert severity="warning">需要 root／sudo。Docker 仅通过受支持 Debian／Ubuntu／Fedora 的发行版签名包仓库安装，已有 Docker 不覆盖。仅对已启用的 UFW／firewalld 添加该服务器显式监听计划：TCP/UDP {draft.host?.listen_port}，WS/TCP {draft.host?.ws_port || 0}，WSS/TCP {draft.host?.wss_port || 0}，QUIC/UDP {draft.host?.quic_port || 0}，FakeTCP/TCP {draft.host?.faketcp_port || 0}（0 关闭）。不包含 SOCKS5、VPN 和端口转发；不开启停用的防火墙、不改 SSH／默认策略、不开放 RPC。云安全组仍需手工处理；失败可能留下部分包或规则。</Alert><FormControlLabel control={<Checkbox checked={draft.install_docker} disabled={busy} onChange={(_, v) => update({ install_docker: v })} />} label="允许安装缺少的 Docker Compose 与工具" /><FormControlLabel control={<Checkbox checked={draft.open_firewall} disabled={busy} onChange={(_, v) => update({ open_firewall: v })} />} label="允许放行上述 EasyTier 监听计划端口" /></>}
        {draft?.kind === "identity" && <><Alert severity="warning">对所有受管成员协调重启；最多 16 台，需要每台独立 SSH。未知／未接管成员存在时拒绝执行。无法保证分布式原子提交；部分提交失败会保留加密恢复记录，必须先恢复再继续操作。离线未发现成员也必须自行核实。</Alert><TextField size="small" label="新的网络名称（仅轮换密钥时保持不变）" disabled={busy} value={draft.name} onChange={e => update({ name: e.target.value })} /><TextField size="small" type="password" autoComplete="new-password" label="新的网络密钥（至少 16 字节）" disabled={busy} value={draft.secret} onChange={e => update({ secret: e.target.value })} /><FormControlLabel control={<Checkbox checked={draft.all_members_managed} disabled={busy} onChange={(_, v) => update({ all_members_managed: v })} />} label="我已核实全部网络成员均受管，没有遗漏的离线成员，SSH 不依赖此虚拟网络" /></>}
        {draft?.kind === "recover" && <Alert severity="warning">将按加密恢复记录逐台恢复旧 TOML 并重启，验证旧网络后才清除恢复状态。不会删除备份。</Alert>}
        {draft?.kind === "adopt" && <Typography variant="body2">容器 ID 与路径都留空时，自动识别唯一符合条件的 Docker 实例；仍须确认预检结果后才接管。</Typography>}
        {preview && <Alert severity="info" sx={{ overflowWrap: "anywhere" }}>{preview}</Alert>}
        {token && <Alert severity="success">预检通过，一次性确认有效 5 分钟。应用前会再次核验配置与凭据；内核校验失败不会更新服务。节点更新后有 15 分钟回退看门狗。</Alert>}
        {error && <Alert severity="error">{error}</Alert>}
        {draft && <FormControlLabel control={<Checkbox checked={confirmed} disabled={busy} onChange={(_, v) => setConfirmed(v)} />} label={draft.kind === "template" ? "我理解模板将影响后续新部署并确认保存" : "我理解断网、重启及宿主机变更风险，确认执行上述操作"} />}
      </Stack></DialogContent>
      <DialogActions sx={{ flexWrap: "wrap" }}><Button disabled={busy} onClick={() => setDraft(null)}>取消</Button>
        {draft?.kind === "template" ? <Button variant="contained" disabled={busy || !confirmed || !draft.config} startIcon={busy ? <CircularProgress size={16} color="inherit" /> : undefined} onClick={() => void action(async () => { await request("admin:virtualnet.network.template.save", { config: draft.config, revision: network.revision, confirmed: true }); setDraft(null); await onChanged(); setMessage("模板已保存，仅影响后续部署。"); })}>保存模板</Button> : <>
          <Button variant="outlined" disabled={busy || !draft || !authorized || (draft.kind === "config" && !draft.digest)} startIcon={busy ? <CircularProgress size={16} color="inherit" /> : undefined} onClick={() => draft && void action(async () => { setToken(""); setConfirmed(false); const result = await request("admin:virtualnet.network.change.inspect", { ...draft, host: undefined, host_id: draft.host?.id || "", revision: network.revision }); setToken(result.confirmation_token); setPreview(result.container_id ? `将接管容器 ${result.container_id}，TOML 路径 ${result.config_path}` : result.listeners?.length ? `将放行监听：${result.listeners.join(" · ")}` : ""); })}>预检变更</Button>
          <Button variant="contained" color="warning" disabled={busy || !token || !confirmed || !authorized} startIcon={busy ? <CircularProgress size={16} color="inherit" /> : undefined} onClick={() => void action(async () => { const current = token; setToken(""); setConfirmed(false); await authorizedRequest("admin:virtualnet.network.change.apply", { confirmation_token: current, confirmed: true }); setDraft(null); await onChanged(); setMessage("维护任务已提交，请查看上方 EasyTier 任务结果；不要重复提交。"); })}>确认执行</Button>
        </>}
      </DialogActions>
    </Dialog>
  </Stack>;
}
