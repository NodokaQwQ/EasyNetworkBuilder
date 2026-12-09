import { useEffect, useState } from "react";
import { Alert, Box, Button, LinearProgress, Stack, TextField, Typography } from "@mui/material";
import { useTranslation } from "react-i18next";
import { materialSymbol } from "@/theme/MaterialSymbol";
import type { HostCall } from "./workspaceTarget";

const FolderIcon = materialSymbol("Folder");
const FileIcon = materialSymbol("InsertDriveFile");
const LinkIcon = materialSymbol("Link");

type Entry = { name: string; size: number; directory: boolean; symlink: boolean };

// This intentionally uses the existing bounded SFTP API, never the Agent file
// websocket. No delete, overwrite, automatic sudo or protocol emulation.
export default function HostFiles({ uuid, callHost, enabled }: { uuid: string; callHost: HostCall; enabled: boolean }) {
  const { t } = useTranslation();
  const [path, setPath] = useState("");
  const [directory, setDirectory] = useState("");
  const [entries, setEntries] = useState<Entry[]>([]);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  useEffect(() => { if (!enabled) { setEntries([]); setNotice(""); } }, [enabled]);
  async function run(action: () => Promise<void>) {
    setBusy(true); setError(""); setNotice("");
    try { await action(); } catch (e) { setError(String(e instanceof Error ? e.message : e)); } finally { setBusy(false); }
  }
  async function list(next: string) {
    const result = await callHost(uuid, "list", { path: next });
    setPath(result.path); setDirectory(result.path); setEntries(result.entries);
    if (result.truncated) setNotice(t("hostctl.list_truncated"));
  }
  return <Stack spacing={1.5} sx={{ p: 2, height: "100%", overflow: "auto" }}>
    <Alert severity="info">{t("hostctl.files_notice")}</Alert>
    {!enabled && <Alert severity="warning">{t("workspace_target.files_unavailable")}</Alert>}
    {error && <Alert severity="error">{error}</Alert>}{notice && <Alert severity="info">{notice}</Alert>}
    <TextField
      size="small"
      label={t("hostctl.path")}
      value={path}
      disabled={busy || !enabled}
      onChange={e => setPath(e.target.value)}
      onKeyDown={e => {
        if (e.key === "Enter" && !busy && enabled) {
          e.preventDefault();
          void run(() => list(path));
        }
      }}
    />
    <Stack direction="row" sx={{ flexWrap: "wrap", gap: 1 }}>
      <Button size="small" variant="contained" disabled={busy || !enabled} onClick={() => void run(() => list(path))}>{t("hostctl.list")}</Button>
      <Button size="small" variant="outlined" disabled={busy || !enabled} onClick={() => void run(async () => {
        const result = await callHost(uuid, "download", { path });
        const bytes = Uint8Array.from(atob(result.data), c => c.charCodeAt(0));
        const url = URL.createObjectURL(new Blob([bytes]));
        const a = document.createElement("a"); a.href = url; a.download = result.name; a.click();
        window.setTimeout(() => URL.revokeObjectURL(url), 1000);
      })}>{t("hostctl.download")}</Button>
      <Button size="small" variant="outlined" component="label" disabled={busy || !enabled}>{t("hostctl.upload")}<input hidden type="file" disabled={busy || !enabled} onChange={e => {
        const file = e.target.files?.[0]; e.target.value = ""; if (!file) return;
        void run(async () => {
          if (file.size > 8 * 1024 * 1024) throw Error(t("hostctl.files_notice"));
          if (!path.startsWith("/")) throw Error(t("workspace_target.upload_path"));
          const bytes = new Uint8Array(await file.arrayBuffer()); let binary = "";
          for (let i = 0; i < bytes.length; i += 8192) binary += String.fromCharCode(...bytes.subarray(i, i + 8192));
          await callHost(uuid, "upload", { path, data: btoa(binary) });
          setNotice(t("hostctl.uploaded"));
        });
      }} /></Button>
    </Stack>
    {busy && <LinearProgress sx={{ borderRadius: 9999 }} />}
    <Typography variant="caption" color="text.secondary">{t("workspace_target.upload_path")}</Typography>
    <Box sx={{ borderRadius: "12px", border: entries.length ? "1px solid" : 0, borderColor: "divider", bgcolor: entries.length ? "var(--md-sys-color-surface-container-low)" : "transparent", p: entries.length ? 0.5 : 0 }}>{entries.map(entry => <Button key={entry.name} fullWidth disabled={busy || !enabled} startIcon={entry.directory ? <FolderIcon fontSize="small" /> : entry.symlink ? <LinkIcon fontSize="small" /> : <FileIcon fontSize="small" />} sx={{ justifyContent: "flex-start", textTransform: "none", borderRadius: "8px", overflowWrap: "anywhere" }} onClick={() => {
      const next = `${directory.replace(/\/$/, "")}/${entry.name}`;
      if (entry.directory) void run(() => list(next)); else setPath(next);
    }}><Box component="span" className="enb-mono">{entry.name} · {entry.size}</Box></Button>)}</Box>
  </Stack>;
}
