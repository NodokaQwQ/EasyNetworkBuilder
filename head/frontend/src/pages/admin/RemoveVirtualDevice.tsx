import { useState } from "react";
import { Alert, Box, Button, CircularProgress, Dialog, DialogActions, DialogContent, DialogTitle, Stack, Typography } from "@mui/material";
import { useTranslation } from "react-i18next";
import { materialSymbol } from "@/theme/MaterialSymbol";
import { createRandomId } from "@/utils/randomId";

const DeleteIcon = materialSymbol("Delete");

type Device = { peer_id: string; updated_at: string; address: string; node_uuid?: string; host_id?: string };

export default function RemoveVirtualDevice({ device, disabled, onRemoved }: {
  device: Device; disabled: boolean; onRemoved: () => Promise<void>;
}) {
  const { t } = useTranslation();
  const [target, setTarget] = useState<Device>();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const isHost = device.peer_id.startsWith("host:");
  const label = t(isHost ? "virtualnet.remove_local_records" : device.host_id ? "virtualnet.unlink_device" : "virtualnet.remove_device");
  async function remove() {
    if (!target || disabled || busy) return;
    setBusy(true);
    setError("");
    try {
      const params = { peer_id: target.peer_id, updated_at: target.updated_at, confirmed: true };
      const response = await fetch("/api/rpc2", {
        method: "POST", credentials: "same-origin", headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ jsonrpc: "2.0", id: createRandomId(), method: "admin:virtualnet.device.remove", params }),
        signal: AbortSignal.timeout(30000),
      });
      const data = await response.json();
      if (!response.ok || !data.result?.deleted) throw Error(data.error?.message || `HTTP ${response.status}`);
      setTarget(undefined);
      await onRemoved();
    } catch (e) { setError(String(e)); }
    finally { setBusy(false); }
  }
  return <>
    <Button size="small" color="error" startIcon={<DeleteIcon />} disabled={disabled || busy} onClick={() => { setTarget(device); setError(""); }}>{label}</Button>
    <Dialog open={!!target} onClose={() => !busy && setTarget(undefined)} maxWidth="sm" fullWidth>
      <DialogTitle>{label}</DialogTitle>
      <DialogContent sx={{ overflowY: "auto" }}><Stack spacing={2} sx={{ pt: 0.5 }}>
        <Box sx={{ p: 1.5, borderRadius: "12px", bgcolor: "background.paper", border: "1px solid", borderColor: "divider" }}>
          <Typography variant="body2" className="enb-mono" sx={{ overflowWrap: "anywhere" }}>{target?.address} · {target?.peer_id}{target?.node_uuid && <><br />Node: {target.node_uuid}</>}</Typography>
        </Box>
        <Alert severity="warning">{t(target?.host_id ? "virtualnet.unlink_notice" : target?.peer_id.startsWith("host:") ? "virtualnet.remove_host_notice" : "virtualnet.remove_device_notice")}</Alert>
        <Typography variant="body2" color="text.secondary">{t(isHost ? "virtualnet.remove_host_local_only" : "virtualnet.remove_local_only")}</Typography>
        {isHost && <Alert severity="warning">{t("virtualnet.remove_host_local_warning")}</Alert>}
        {error && <Alert severity="error">{error}</Alert>}
      </Stack></DialogContent>
      <DialogActions>
        <Button disabled={busy} onClick={() => setTarget(undefined)}>{t("virtualnet.cancel")}</Button>
        <Button color="error" variant="contained" disabled={disabled || busy} startIcon={busy ? <CircularProgress size={16} color="inherit" /> : <DeleteIcon />} onClick={() => void remove()}>{label}</Button>
      </DialogActions>
    </Dialog>
  </>;
}
