import { useState } from "react";
import { Alert, Box, Button, CircularProgress, Dialog, DialogActions, DialogContent, DialogTitle, Stack, Typography } from "@mui/material";
import { materialSymbol } from "@/theme/MaterialSymbol";
import { createRandomId } from "@/utils/randomId";

const DeleteIcon = materialSymbol("Delete");

type Host = { id: string; updated_at: string; hostname: string; ipv4: string; state: string };

export default function RemoveVirtualNetworkHost({ host, disabled, onRemoved }: {
  host: Host; disabled: boolean; onRemoved: () => Promise<void>;
}) {
  const [target, setTarget] = useState<Host>();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  async function remove() {
    if (!target) return;
    setBusy(true);
    setError("");
    try {
      const response = await fetch("/api/rpc2", {
        method: "POST", credentials: "same-origin", headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ jsonrpc: "2.0", id: createRandomId(), method: "admin:virtualnet.network.host.remove", params: { host_id: target.id, updated_at: target.updated_at, confirmed: true } }),
        signal: AbortSignal.timeout(30000),
      });
      const data = await response.json();
      if (!response.ok || !data.result?.id) throw Error(data.error?.message || `HTTP ${response.status}`);
      setTarget(undefined);
      await onRemoved();
    } catch (e) { setError(String(e)); }
    finally { setBusy(false); }
  }
  return <>
    <Button size="small" color="error" variant="outlined" startIcon={<DeleteIcon />} disabled={disabled || busy} onClick={() => { setTarget(host); setError(""); }}>从虚拟内网移除</Button>
    <Dialog open={!!target} onClose={() => !busy && setTarget(undefined)} maxWidth="sm" fullWidth>
      <DialogTitle>从虚拟内网移除服务器</DialogTitle>
      <DialogContent sx={{ overflowY: "auto" }}><Stack spacing={2} sx={{ pt: 0.5 }}>
        <Box sx={{ p: 1.5, borderRadius: "12px", bgcolor: "background.paper", border: "1px solid", borderColor: "divider" }}>
          <Typography variant="body2" className="enb-mono" sx={{ overflowWrap: "anywhere" }}>{target?.hostname} · {target?.ipv4}</Typography>
        </Box>
        <Alert severity="error">这是最高级别删除。将先停止并删除这台服务器关联的 ENB Node，再删除 Head 中的服务器记录，清理其他受管 EasyTier 配置中的 peer，最后停止目标服务器上的 EasyTier。</Alert>
        <Alert severity="warning">删除后不保留恢复入口；目标服务器上的 EasyTier 文件和其他非 ENB 数据不处理。其他服务器的配置若无法连接或提交失败，需要根据任务结果手动检查。</Alert>
        {error && <Alert severity="error">{error}</Alert>}
      </Stack></DialogContent>
      <DialogActions>
        <Button disabled={busy} onClick={() => setTarget(undefined)}>取消</Button>
        <Button color="error" variant="contained" disabled={disabled || busy} startIcon={busy ? <CircularProgress size={16} color="inherit" /> : <DeleteIcon />} onClick={() => void remove()}>确认永久移除</Button>
      </DialogActions>
    </Dialog>
  </>;
}
