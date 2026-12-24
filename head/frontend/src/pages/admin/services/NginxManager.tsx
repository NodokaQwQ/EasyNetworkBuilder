import { useEffect, useState } from "react";
import { Alert, Button, Chip, LinearProgress, Paper, Stack, Typography } from "@mui/material";
import { useRPC2Call } from "@/contexts/RPC2Context";
import { materialSymbol } from "@/theme/MaterialSymbol";
import { nginxActionLabels } from "./messages";
import NginxProxyManager from "./NginxProxyManager";
import NginxSyncManager from "./NginxSyncManager";
import type { NginxAction, NginxConfigOperation, NginxConfigResult, NginxProxyOperation, NginxResult } from "./types";

const PublicIcon = materialSymbol("Public");
const RefreshIcon = materialSymbol("Refresh");
const DownloadIcon = materialSymbol("Download");
const CheckCircleIcon = materialSymbol("CheckCircle");
const PlayArrowIcon = materialSymbol("PlayArrow");

const serviceStates: Record<string, string> = {
  active: "运行中",
  inactive: "已停止",
  failed: "服务启动失败",
  activating: "正在启动",
  deactivating: "正在停止",
  reloading: "正在重载",
};

function serviceStateColor(state: string): "success" | "warning" | "error" | "default" {
  if (state === "active") return "success";
  if (state === "failed") return "error";
  if (state === "activating" || state === "deactivating" || state === "reloading") return "warning";
  return "default";
}

export default function NginxManager({ hostID, busy, refresh, proxySaved, grantVersion, grant, pageID, onGrant, onAction, onConfig }: {
  hostID: string;
  busy: boolean;
  refresh: number;
  proxySaved: number;
  grantVersion: number;
  grant: string;
  pageID: string;
  onGrant: (grant: string) => void;
  onAction: (action: NginxAction | NginxProxyOperation) => void;
  onConfig: (operation: NginxConfigOperation, complete: (result: NginxConfigResult) => void) => void;
}) {
  const { callViaHTTP } = useRPC2Call();
  const [result, setResult] = useState<NginxResult>();
  const [loading, setLoading] = useState(true);
  const [refreshCount, setRefreshCount] = useState(0);
  const installing = result?.task?.status === "running";

  useEffect(() => {
    let live = true;
    let timer: ReturnType<typeof setTimeout> | undefined;
    async function readStatus(retries = 0) {
      let pollAgain = false;
      try {
        const next = await callViaHTTP<unknown, NginxResult>("admin:services.nginx", { profile_id: hostID, action: "status" }, { timeout: 40_000 });
        if (!live) return;
        setResult(next);
        if (next.task?.status === "running") {
          pollAgain = true;
          retries = 3;
        } else {
          pollAgain = !next.status && retries > 0;
        }
      } catch (error) {
        if (!live) return;
        setResult({ error: error instanceof Error ? error.message : String(error) });
        pollAgain = retries > 0;
      } finally {
        if (live) {
          setLoading(false);
          if (pollAgain) timer = setTimeout(() => void readStatus(retries - 1), 3_000);
        }
      }
    }
    setLoading(true);
    void readStatus(1);
    return () => {
      live = false;
      clearTimeout(timer);
    };
  }, [callViaHTTP, hostID, refresh, refreshCount]);

  const status = result?.status;
  const task = result?.task;
  const disabled = busy || loading || installing;
  return (<Stack spacing={2}>
    <Paper component="section" aria-label="本机 Nginx" variant="outlined" sx={{ borderRadius: "16px", p: { xs: 2, md: 3 }, bgcolor: "background.paper" }}>
      <Stack spacing={2}>
        <Stack direction="row" sx={{ gap: 1, alignItems: "center", justifyContent: "space-between", flexWrap: "wrap" }}>
          <Stack direction="row" spacing={1} sx={{ alignItems: "center" }}>
            <PublicIcon sx={{ fontSize: 20, color: "primary.main" }} />
            <Typography variant="h6" sx={{ fontWeight: 700 }}>本机 Nginx</Typography>
          </Stack>
          <Button variant="outlined" size="small" startIcon={<RefreshIcon />} disabled={busy || loading} onClick={() => setRefreshCount(n => n + 1)}>刷新状态</Button>
        </Stack>
        <Typography variant="body2" color="text.secondary">查看所选服务器宿主机上由 APT 安装的 Nginx。</Typography>
        {(loading || installing) && <LinearProgress sx={{ borderRadius: "9999px" }} />}
        {result?.error && <Alert severity="error">{result.error}</Alert>}
        {installing && <Alert severity="info">正在目标服务器上安装 Nginx，安装完成后会自动刷新状态。</Alert>}
        {(task?.status === "failed" || task?.status === "interrupted") && <Alert severity="warning">上次安装未确认完成：{task.message}</Alert>}
        {task?.status === "succeeded" && status?.package === "apt" && <Alert severity="success">APT 安装已完成。</Alert>}
        {status?.package === "missing" && <Alert severity="info">未检测到 Nginx。{status.apt_available ? "可以通过此服务器的 APT 安装。" : "此服务器的 APT 不可用。"}</Alert>}
        {status?.package === "incomplete" && <Alert severity="warning">Nginx 软件包状态异常，请先在宿主机检查 dpkg 状态。</Alert>}
        {status?.package === "other" && <Alert severity="info">检测到非 APT 安装的 Nginx，请在宿主机维护该安装。</Alert>}
        {status?.package === "apt" && (
          <Stack direction="row" sx={{ gap: 1, flexWrap: "wrap" }}>
            <Chip variant="outlined" className="enb-mono" label={`APT · ${status.version}`} size="small" />
            <Chip label={serviceStates[status.service] ?? "systemd 状态未知"} color={serviceStateColor(status.service)} size="small" />
          </Stack>
        )}
        {status && !status.can_manage && (status.package === "apt" || (status.package === "missing" && status.apt_available)) && (
          <Alert severity="info">安装和服务操作需要在虚拟内网为该服务器配置 root SSH 或 sudo。</Alert>
        )}
        {status?.package === "missing" && status.apt_available && (
          <Button variant="contained" startIcon={<DownloadIcon />} sx={{ alignSelf: "flex-start" }} disabled={disabled || !status.can_manage} onClick={() => onAction("install")}>{nginxActionLabels.install}</Button>
        )}
        {status?.package === "apt" && (
          <Stack direction="row" sx={{ gap: 1, flexWrap: "wrap" }}>
            <Button variant="outlined" startIcon={<CheckCircleIcon />} disabled={disabled || !status.can_manage} onClick={() => onAction("test")}>{nginxActionLabels.test}</Button>
            <Button variant="outlined" startIcon={<PlayArrowIcon />} disabled={disabled || !status.can_manage || !["inactive", "failed"].includes(status.service)} onClick={() => onAction("start")}>{nginxActionLabels.start}</Button>
            <Button variant="outlined" startIcon={<RefreshIcon />} disabled={disabled || !status.can_manage || status.service !== "active"} onClick={() => onAction("reload")}>{nginxActionLabels.reload}</Button>
          </Stack>
        )}
      </Stack>
    </Paper>
    {(status?.package === "apt" || result?.error) && (
      <NginxSyncManager hostID={hostID} busy={disabled} canSync={status?.can_manage === true} canApply={status?.service === "active"} onConfig={onConfig} />
    )}
    {status?.package === "apt" && (
      <NginxProxyManager key={proxySaved} hostID={hostID} refresh={refresh} grantVersion={grantVersion} grant={grant} pageID={pageID} onGrant={onGrant} disabled={disabled || !status.can_manage || status.service !== "active"} onAction={onAction} />
    )}
  </Stack>);
}
