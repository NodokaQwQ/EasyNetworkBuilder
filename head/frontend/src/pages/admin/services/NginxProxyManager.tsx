import { useEffect, useState } from "react";
import { Alert, Box, Button, Chip, LinearProgress, MenuItem, Paper, Stack, TextField, Typography } from "@mui/material";
import { useRPC2Call } from "@/contexts/RPC2Context";
import { materialSymbol } from "@/theme/MaterialSymbol";
import type { NginxProxy, NginxProxyOperation, NginxResult } from "./types";

const AltRouteIcon = materialSymbol("AltRoute");
const AddIcon = materialSymbol("Add");
const EditIcon = materialSymbol("Edit");
const DeleteIcon = materialSymbol("Delete");
const UploadIcon = materialSymbol("Upload");
const CheckCircleIcon = materialSymbol("CheckCircle");
const SaveIcon = materialSymbol("Save");

const subPanelSx = {
  p: 2,
  borderRadius: "12px",
  bgcolor: "var(--md-sys-color-surface-container-low)",
  border: "1px solid",
  borderColor: "divider",
} as const;

const monoInputSx = {
  "& input, & textarea": { fontFamily: "var(--font-mono)", fontSize: 13, lineHeight: 1.65 },
};

type LibraryCertificate = { id: string; domain: string; not_after?: string; status: string };
type ProxyPreview = { site: NginxProxy; config: string };
const emptySite: NginxProxy = { domain: "", upstream: "", tls: "off" };

export default function NginxProxyManager({ hostID, refresh, grantVersion, grant, pageID, onGrant, disabled, onAction }: {
  hostID: string;
  grantVersion: number;
  grant: string;
  pageID: string;
  onGrant: (grant: string) => void;
  refresh: number;
  disabled: boolean;
  onAction: (action: NginxProxyOperation) => void;
}) {
  const { callViaHTTP } = useRPC2Call();
  const [sites, setSites] = useState<NginxProxy[]>([]);
  const [certificates, setCertificates] = useState<LibraryCertificate[]>([]);
  const [site, setSite] = useState<NginxProxy>(emptySite);
  const [chain, setChain] = useState<File>();
  const [key, setKey] = useState<File>();
  const [preview, setPreview] = useState<ProxyPreview>();
  const [error, setError] = useState("");
  const [certError, setCertError] = useState("");
  const [loading, setLoading] = useState(true);
  const [preparing, setPreparing] = useState(false);
  const [listReady, setListReady] = useState(false);

  useEffect(() => {
    let live = true;
    setLoading(true);
    setListReady(false);
    setError("");
    if (!grant) {
      setError("请先完成远程管理授权");
      setLoading(false);
      return () => { live = false; };
    }
    void callViaHTTP<unknown, NginxResult>("admin:services.nginx", { profile_id: hostID, action: "proxy-list", confirmed: true, grant, page_id: pageID }, { timeout: 70_000 }).then(result => {
      if (result.error) throw Error(result.error);
      if (result.next_grant) onGrant(result.next_grant);
      if (live) {
        setSites(result.sites ?? []);
        setListReady(true);
      }
    }).catch(e => { if (live) setError(String(e)); }).finally(() => { if (live) setLoading(false); });
    return () => { live = false; };
  }, [callViaHTTP, hostID, refresh, grantVersion, grant, pageID, onGrant]);

  useEffect(() => {
    if (site.tls !== "library") return;
    let live = true;
    setCertError("");
    void callViaHTTP<unknown, LibraryCertificate[]>("admin:nodemgt.root_cert.list", {}).then(rows => {
      if (live) setCertificates(rows.filter(row => row.status === "issued" && (!row.not_after || Date.parse(row.not_after) > Date.now())));
    }).catch(e => { if (live) setCertError(String(e)); });
    return () => { live = false; };
  }, [callViaHTTP, site.tls]);

  function update(fields: Partial<NginxProxy>) {
    setSite(current => ({ ...current, ...fields }));
    setPreview(undefined);
    setError("");
  }

  function select(site: NginxProxy) {
    setSite(site);
    setPreview(undefined);
    setChain(undefined);
    setKey(undefined);
    setError("");
  }

  const locked = disabled || loading || preparing || !listReady;
  const upload = site.tls === "upload";
  const https = window.location.protocol === "https:";
  async function prepare(apply: boolean) {
    setPreparing(true);
    setError("");
    try {
      if (!apply) {
        setPreview(await callViaHTTP<unknown, ProxyPreview>("admin:services.nginx", { profile_id: hostID, action: "proxy-preview", site }, { timeout: 15_000 }));
      } else if (preview) {
        let pem: NginxProxyOperation["pem"];
        if (upload) {
          if (!https || !chain || !key) throw Error("请通过 HTTPS 选择证书链和私钥文件");
          if (chain.size > 128 * 1024 || key.size > 16 * 1024) throw Error("证书链不能超过 128 KiB，私钥不能超过 16 KiB");
          pem = { chain: await chain.text(), key: await key.text() };
        }
        onAction({ action: "proxy-save", profile_id: hostID, site: preview.site, pem });
      }
    } catch (e) {
      setError(String(e));
    } finally {
      setPreparing(false);
    }
  }

  return (
    <Paper component="section" aria-label="反向代理" variant="outlined" sx={{ borderRadius: "16px", p: { xs: 2, md: 3 }, bgcolor: "background.paper" }}>
      <Stack spacing={2}>
        <Stack direction="row" spacing={1} sx={{ alignItems: "center" }}>
          <AltRouteIcon sx={{ fontSize: 20, color: "primary.main" }} />
          <Typography variant="h6" sx={{ fontWeight: 700 }}>反向代理</Typography>
        </Stack>
        <Typography variant="body2" color="text.secondary">按域名配置反向代理。此处列出 ENB 创建的站点；已有站点请在「同步现有配置」中查看和编辑。</Typography>
        {loading && <LinearProgress sx={{ borderRadius: "9999px" }} />}
        {error && <Alert severity="error">{error}</Alert>}
        {sites.map(row => (
          <Box key={row.domain} sx={{ p: 1.5, borderRadius: "12px", bgcolor: "var(--md-sys-color-surface-container-low)", border: "1px solid", borderColor: "divider" }}>
            <Stack direction="row" sx={{ gap: 1, alignItems: "center", flexWrap: "wrap" }}>
              <Box sx={{ flex: "1 1 180px", minWidth: 0, overflowWrap: "anywhere" }}>
                <Typography variant="subtitle2" className="enb-mono" sx={{ fontWeight: 600 }}>{row.domain}</Typography>
                <Typography variant="caption" className="enb-mono" color="text.secondary">{row.upstream}</Typography>
              </Box>
              <Chip size="small" color={row.tls === "off" ? "default" : "secondary"} label={row.tls === "off" ? "HTTP" : "HTTPS"} />
              <Button disabled={locked} size="small" variant="outlined" startIcon={<EditIcon />} onClick={() => select(row)}>编辑</Button>
              <Button disabled={locked} size="small" color="error" startIcon={<DeleteIcon />} onClick={() => onAction({ action: "proxy-remove", profile_id: hostID, site: row })}>删除</Button>
            </Stack>
          </Box>
        ))}
        {!loading && !sites.length && !error && <Typography variant="body2" color="text.secondary">暂无 ENB 创建的站点，填写下方表单添加。</Typography>}
        {disabled && !loading && <Typography variant="body2" color="text.secondary">需要运行中的 nginx.service 和 root SSH 或 sudo 权限才能应用配置。</Typography>}
        <Box sx={subPanelSx}>
          <Stack component="form" spacing={2} onSubmit={event => { event.preventDefault(); if (!locked) void prepare(false); }}>
            <Stack direction="row" sx={{ justifyContent: "space-between", alignItems: "center", gap: 1, flexWrap: "wrap" }}>
              <Typography variant="subtitle1" sx={{ fontWeight: 700 }}>{site.digest ? "编辑站点" : "新增站点"}</Typography>
              {site.digest && <Button size="small" variant="outlined" startIcon={<AddIcon />} disabled={locked} onClick={() => select(emptySite)}>新增站点</Button>}
            </Stack>
            <TextField label="站点域名" placeholder="app.example.com" size="small" required disabled={locked || !!site.digest} sx={monoInputSx} value={site.domain} onChange={e => update({ domain: e.target.value })} />
            <TextField label="上游地址" placeholder="http://127.0.0.1:8080" size="small" required disabled={locked} sx={monoInputSx} value={site.upstream} onChange={e => update({ upstream: e.target.value })} helperText="从所选服务器访问的 HTTP(S) 地址，包含端口（如需要）。" />
            <TextField select label="站点 TLS" size="small" value={site.tls} disabled={locked} onChange={e => {
              update({ tls: e.target.value as NginxProxy["tls"], cert_id: undefined });
              setChain(undefined);
              setKey(undefined);
            }}>
              <MenuItem value="off">HTTP · 不启用 TLS</MenuItem>
              <MenuItem value="library">HTTPS · 使用节点管理证书</MenuItem>
              <MenuItem value="upload">HTTPS · 上传 PEM 证书</MenuItem>
            </TextField>
            {site.tls === "library" && <>
              {certError && <Alert severity="error">{certError}</Alert>}
              <TextField select label="节点管理证书" size="small" value={site.cert_id ?? ""} disabled={locked} onChange={e => update({ cert_id: e.target.value })} helperText="证书续期后，重新选择或应用此证书可更新 Nginx。">
                <MenuItem value="" disabled>{certificates.length ? "请选择证书" : "暂无可选证书"}</MenuItem>
                {site.cert_id && !certificates.some(cert => cert.id === site.cert_id) && <MenuItem value={site.cert_id} disabled>原证书不可用</MenuItem>}
                {certificates.map(cert => <MenuItem key={cert.id} value={cert.id}>{cert.domain}{cert.not_after && ` · ${cert.not_after.slice(0, 10)} 到期`}</MenuItem>)}
              </TextField>
            </>}
            {upload && (https ? (
              <Stack direction={{ xs: "column", sm: "row" }} spacing={1}>
                <Button component="label" variant="outlined" startIcon={<UploadIcon />} disabled={locked} sx={{ overflowWrap: "anywhere" }}>
                  {chain?.name || "选择 PEM 证书链"}
                  <input hidden type="file" disabled={locked} accept=".pem,.crt,.cer" aria-label="PEM 证书链" onChange={e => { setChain(e.target.files?.[0]); e.target.value = ""; }} />
                </Button>
                <Button component="label" variant="outlined" startIcon={<UploadIcon />} disabled={locked} sx={{ overflowWrap: "anywhere" }}>
                  {key?.name || "选择 PEM 私钥"}
                  <input hidden type="file" disabled={locked} accept=".pem,.key" aria-label="PEM 私钥" onChange={e => { setKey(e.target.files?.[0]); e.target.value = ""; }} />
                </Button>
              </Stack>
            ) : <Alert severity="info">请通过 HTTPS 打开控制台后再上传私钥。</Alert>)}
            {upload && site.digest && <Typography variant="caption" color="text.secondary">重新应用上传证书的站点时，请再次选择证书链和私钥。</Typography>}
            {preview && (
              <Box sx={{ borderRadius: "12px", border: "1px solid", borderColor: "divider", bgcolor: "background.paper", overflow: "hidden" }}>
                <Box sx={{ px: 2, py: 0.9, borderBottom: "1px solid", borderColor: "divider", bgcolor: "var(--md-sys-color-surface-container)" }}>
                  <Typography variant="caption" sx={{ fontWeight: 600, color: "text.secondary" }}>Nginx 配置预览</Typography>
                </Box>
                <Box component="pre" aria-label="Nginx 配置预览" sx={{ m: 0, p: 2, overflow: "auto", maxHeight: 320, fontFamily: "var(--font-mono)", fontSize: 12.5, lineHeight: 1.65 }}>{preview.config}</Box>
              </Box>
            )}
            <Stack direction="row" sx={{ gap: 1, flexWrap: "wrap" }}>
              <Button type="submit" variant="outlined" startIcon={<CheckCircleIcon />} disabled={locked}>预览配置</Button>
              <Button variant="contained" startIcon={<SaveIcon />} disabled={locked || !preview || (upload && (!chain || !key || !https))} onClick={() => void prepare(true)}>应用配置</Button>
            </Stack>
          </Stack>
        </Box>
      </Stack>
    </Paper>
  );
}
