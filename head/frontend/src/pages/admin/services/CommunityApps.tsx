import { useEffect, useState } from "react";
import {
  Alert, Box, Button, CircularProgress, Dialog, DialogActions, DialogContent,
  DialogTitle, Divider, IconButton, InputAdornment, LinearProgress, MenuItem,
  Stack, Tab, Tabs, TextField, Tooltip, Typography,
} from "@mui/material";
import { useRPC2Call } from "@/contexts/RPC2Context";
import { materialSymbol } from "@/theme/MaterialSymbol";
import type { Container } from "./types";

const Refresh = materialSymbol("Refresh");
const Search = materialSymbol("Search");
const Layers = materialSymbol("Layers");
const Play = materialSymbol("PlayArrow");
const Key = materialSymbol("VpnKey");
const Open = materialSymbol("OpenInNew");

type App = {
  id: string; name: string; description: string; port: number;
  images: string[]; compose: string; files?: Record<string, string>;
};
type Catalog = { revision: string; source: "repository" | "bundled" | "cached"; apps: App[] };
type Deployment = {
  id: string; revision: string; project: string; port: number; bind: string; files: Record<string, string>;
};
type Props = {
  unsupportedVersion?: string;
  host: string; rows: Container[]; disabled: boolean; authorized: boolean;
  onAuthorize: () => void; onDeploy: (payload: Deployment) => Promise<void>;
};

export default function CommunityApps(props: Props) {
  const { callViaHTTP } = useRPC2Call();
  const [catalog, setCatalog] = useState<Catalog>();
  const [query, setQuery] = useState("");
  const [attempt, setAttempt] = useState(0);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [app, setApp] = useState<App>();

  useEffect(() => {
    let live = true;
    setLoading(true);
    setError("");
    void callViaHTTP<{ refresh: boolean }, Catalog>("admin:containers.catalog", { refresh: attempt > 0 })
      .then(data => { if (live) setCatalog(data); })
      .catch(e => { if (live) setError(String(e)); })
      .finally(() => { if (live) setLoading(false); });
    return () => { live = false; };
  }, [attempt, callViaHTTP]);

  const results = catalog?.apps.filter(item =>
    [item.name, item.description, ...item.images].join(" ").toLowerCase().includes(query.trim().toLowerCase()),
  );
  return (
    <Stack spacing={2} sx={{ minWidth: 0 }}>
      <Stack direction="row" sx={{ alignItems: "center", flexWrap: "wrap", gap: 1 }}>
        <Box sx={{ flex: 1, minWidth: 160 }}>
          <Typography variant="subtitle1" component="h3">ENB 社区镜像</Typography>
          <Typography variant="caption" color="text.secondary">
            {catalog && `${catalog.apps.length} 个应用 · ${{ repository: "仓库清单", cached: "仓库暂不可用，使用上次缓存", bundled: "仓库暂不可用，使用内置清单" }[catalog.source]}`}
          </Typography>
        </Box>
        <Tooltip title="查看模板仓库">
          <IconButton aria-label="查看模板仓库" href="https://github.com/NodokaQwQ/EasyNetworkBuilder/tree/master/head/backend/pkg/community" target="_blank" rel="noopener noreferrer"><Open /></IconButton>
        </Tooltip>
        <Tooltip title="刷新社区清单">
          <span><IconButton aria-label="刷新社区清单" disabled={loading} onClick={() => setAttempt(n => n + 1)}><Refresh /></IconButton></span>
        </Tooltip>
        <TextField size="small" placeholder="搜索应用或镜像" value={query} onChange={e => setQuery(e.target.value)}
          sx={{ width: { xs: "100%", sm: 220 } }}
          slotProps={{ htmlInput: { "aria-label": "搜索应用或镜像" }, input: { startAdornment: <InputAdornment position="start"><Search fontSize="small" /></InputAdornment> } }} />
      </Stack>
      {loading && <LinearProgress />}
      {error && <Alert severity="error">清单加载失败：{error}</Alert>}
      {results?.length === 0 && <Typography color="text.secondary">没有匹配的社区镜像</Typography>}
      <Stack divider={<Divider />}>
        {results?.map(item => (
          <Stack key={item.id} direction="row" sx={{ alignItems: "center", gap: { xs: 1, sm: 2 }, py: 2 }}>
            <Layers sx={{ color: "primary.main", display: { xs: "none", sm: "block" } }} />
            <Stack spacing={0.5} sx={{ minWidth: 0, flex: 1, overflowWrap: "anywhere" }}>
              <Typography variant="subtitle1">{item.name}</Typography>
              <Typography variant="body2" color="text.secondary">{item.description}</Typography>
              <Typography variant="caption" className="enb-mono" color="text.secondary">{item.images.join(", ")} · :{item.port}</Typography>
            </Stack>
            <Button size="small" variant="outlined" startIcon={<Play />} disabled={loading} onClick={() => setApp(item)}>{props.unsupportedVersion ? "预览" : "部署"}</Button>
          </Stack>
        ))}
      </Stack>
      {app && catalog && <DeployDialog {...props} app={app} revision={catalog.revision} onClose={() => setApp(undefined)} />}
    </Stack>
  );
}

function DeployDialog({ app, revision, onClose, host, rows, disabled, authorized, onAuthorize, onDeploy, unsupportedVersion }: Props & {
  app: App; revision: string; onClose: () => void;
}) {
  const [project, setProject] = useState(app.id);
  const [port, setPort] = useState(String(app.port));
  const [bind, setBind] = useState("0.0.0.0");
  const [files, setFiles] = useState(app.files ?? {});
  const [file, setFile] = useState("compose.yaml");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const conflict = rows.some(c => c.project === project);
  const validName = /^[a-z0-9][a-z0-9_-]{0,62}$/.test(project);
  const validPort = /^[1-9]\d{0,4}$/.test(port) && Number(port) <= 65535;
  const compose = app.compose.replace(/\{\{PORT\}\}/g, validPort ? port : "{{PORT}}").replace(/\{\{BIND\}\}/g, bind);
  const canDeploy = !unsupportedVersion && validName && !conflict && validPort && Object.values(files).every(Boolean) && !disabled && !busy;

  async function deploy() {
    if (!canDeploy || !authorized) return;
    setBusy(true);
    setError("");
    try {
      await onDeploy({ id: app.id, revision, project, port: Number(port), bind, files });
      onClose();
    } catch (e) {
      setError(String(e));
      setBusy(false);
    }
  }

  return (
    <Dialog open fullWidth maxWidth="md" onClose={() => !busy && onClose()}
      slotProps={{ paper: { sx: { m: { xs: 1.5, sm: 4 }, width: { xs: "calc(100% - 24px)", sm: "calc(100% - 64px)" }, maxHeight: "calc(100dvh - 32px)" } } }}>
      <DialogTitle>{unsupportedVersion ? "预览" : "部署"} {app.name}</DialogTitle>
      <DialogContent sx={{ overflowY: "auto", px: { xs: 2, sm: 3 } }}>
        <Stack spacing={2} sx={{ pt: 0.5 }}>
          <Typography variant="body2" sx={{ overflowWrap: "anywhere" }}>目标服务器：{host || "未选择"}</Typography>
          {unsupportedVersion && <Alert severity="info">Node {unsupportedVersion} 不支持社区镜像一键部署，当前仅可预览配置。</Alert>}
          <Box sx={{ display: "grid", gridTemplateColumns: { xs: "1fr", sm: "2fr 1.5fr 1fr" }, gap: 1.5 }}>
            <TextField size="small" label="项目名" value={project} disabled={busy} onChange={e => setProject(e.target.value)}
              error={!validName || conflict} helperText={conflict ? "项目已存在，请更换名称" : !validName ? "使用小写字母、数字、下划线或连字符，以字母或数字开头，最长 63 位" : undefined} />
            <TextField select size="small" label="监听地址" value={bind} disabled={busy} onChange={e => setBind(e.target.value)}>
              <MenuItem value="0.0.0.0">全部网卡</MenuItem><MenuItem value="127.0.0.1">仅本机</MenuItem>
            </TextField>
            <TextField size="small" label="宿主机端口" value={port} disabled={busy} onChange={e => setPort(e.target.value)}
              error={!validPort} helperText={!validPort ? "1 至 65535" : undefined} slotProps={{ htmlInput: { inputMode: "numeric" } }} />
          </Box>
          <Typography color="text.secondary" variant="body2" sx={{ overflowWrap: "anywhere" }}>新建目录：<span className="enb-mono">/srv/compose-apps/{project}</span></Typography>
          <Tabs value={file} onChange={(_, value) => setFile(value)} variant="scrollable" scrollButtons="auto">
            {["compose.yaml", ...Object.keys(files)].map(name => (
              <Tab key={name} value={name} label={name} sx={{ textTransform: "none", minWidth: 0, px: { xs: 1, sm: 2 }, fontSize: { xs: 13, sm: 14 } }} />
            ))}
          </Tabs>
          <TextField key={file} fullWidth multiline rows={9} disabled={busy}
            label={file === "compose.yaml" ? "Compose 预览" : file}
            value={file === "compose.yaml" ? compose : files[file]}
            onChange={e => setFiles({ ...files, [file]: e.target.value })}
            error={file !== "compose.yaml" && !files[file]}
            slotProps={{ input: { readOnly: file === "compose.yaml" }, htmlInput: { spellCheck: false, wrap: "off" } }}
            sx={{ "& textarea": { fontFamily: "var(--font-mono)", fontSize: 13, lineHeight: 1.6, whiteSpace: "pre" } }} />
          {error && <Alert severity="error">{error}</Alert>}
        </Stack>
      </DialogContent>
      <DialogActions sx={{ flexWrap: "wrap", rowGap: 1 }}>
        <Button disabled={busy} onClick={onClose}>取消</Button>
        {!unsupportedVersion && (!authorized || error) && <Button variant={authorized ? "text" : "contained"} startIcon={<Key />} disabled={busy || !host} onClick={onAuthorize}>{authorized ? "重新验证" : "验证高级操作身份"}</Button>}
        {!unsupportedVersion && authorized && <Button variant="contained" startIcon={busy ? <CircularProgress size={16} color="inherit" /> : <Play />} disabled={!canDeploy} onClick={() => void deploy()}>{busy ? "正在部署" : "一键部署"}</Button>}
      </DialogActions>
    </Dialog>
  );
}
