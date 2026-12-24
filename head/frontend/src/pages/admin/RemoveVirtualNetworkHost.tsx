import { useState } from "react";
import { Alert, Box, Button, CircularProgress, Dialog, DialogActions, DialogContent, DialogTitle, Stack, TextField, Typography } from "@mui/material";
import { materialSymbol } from "@/theme/MaterialSymbol";
import { confirmAdminPasskey } from "@/utils/webauthn";
import { removeVirtualNetworkHost } from "@/utils/virtualnetRemoval";

const DeleteIcon = materialSymbol("Delete");

type Host = { id: string; updated_at: string; hostname: string; ipv4: string; state: string };

export default function RemoveVirtualNetworkHost({ host, disabled, onRemoved }: {
  host: Host; disabled: boolean; onRemoved: () => Promise<void>;
}) {
  const [target, setTarget] = useState<Host>();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [password, setPassword] = useState("");
  const [otp, setOTP] = useState("");
  function close() { setTarget(undefined); setPassword(""); setOTP(""); setError(""); }
  async function remove(passkey = false) {
    if (!target || disabled || busy) return;
    setBusy(true);
    setError("");
    try {
      const credentials = passkey ? await confirmAdminPasskey() : { password, otp };
      setPassword(""); setOTP("");
      await removeVirtualNetworkHost(target, credentials);
      close();
      await onRemoved();
    } catch (e) { setError(String(e)); }
    finally { setBusy(false); }
  }
  return <>
    <Button size="small" color="error" variant="outlined" startIcon={<DeleteIcon />} disabled={disabled || busy} onClick={() => { close(); setTarget(host); }}>从虚拟内网移除</Button>
    <Dialog open={!!target} onClose={() => !busy && close()} maxWidth="sm" fullWidth>
      <DialogTitle>从虚拟内网移除服务器</DialogTitle>
      <DialogContent sx={{ overflowY: "auto" }}><Stack spacing={2} sx={{ pt: 0.5 }}>
        <Box sx={{ p: 1.5, borderRadius: "12px", bgcolor: "background.paper", border: "1px solid", borderColor: "divider" }}>
          <Typography variant="body2" className="enb-mono" sx={{ overflowWrap: "anywhere" }}>{target?.hostname} · {target?.ipv4}</Typography>
        </Box>
        <Alert severity="error">将提交后台移除任务：先停止关联 ENB Node，清理其他受管 EasyTier 配置中的 peer，再停止目标 EasyTier，最后删除 Head 中的管理记录和关联服务器。删除后不保留恢复入口。</Alert>
        <Alert severity="warning">任务提交不代表移除完成，请查看任务结果。远端操作失败时保留管理记录以便重试；如决定放弃远端清理，可关闭此窗口并选择「仅删除本地管理记录」。目标服务器上的文件和其他数据不处理。</Alert>
        <TextField size="small" fullWidth label="面板管理员密码（二次认证）" type="password" autoComplete="current-password" value={password} disabled={busy} onChange={e => setPassword(e.target.value)} />
        <TextField size="small" fullWidth label="2FA 验证码（如已启用）" autoComplete="one-time-code" value={otp} disabled={busy} onChange={e => setOTP(e.target.value)} />
        {error && <Alert severity="error">{error}</Alert>}
      </Stack></DialogContent>
      <DialogActions>
        <Button disabled={busy} onClick={close}>取消</Button>
        <Button color="inherit" variant="outlined" disabled={disabled || busy} onClick={() => void remove(true)}>通行密钥确认</Button>
        <Button color="error" variant="contained" disabled={disabled || busy || !password.trim()} startIcon={busy ? <CircularProgress size={16} color="inherit" /> : <DeleteIcon />} onClick={() => void remove()}>确认永久移除</Button>
      </DialogActions>
    </Dialog>
  </>;
}
