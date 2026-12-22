import { useEffect, useState } from "react";
import { Alert, Box, Button, Chip, LinearProgress, Paper, Stack, TextField, Typography } from "@mui/material";
import { useRPC2Call } from "@/contexts/RPC2Context";
import { materialSymbol } from "@/theme/MaterialSymbol";
import { sourceDiff, type NginxConfigFile, type NginxConfigOperation, type NginxConfigResult, type NginxSync } from "./types";

const DescriptionIcon = materialSymbol("Description");
const RefreshIcon = materialSymbol("Refresh");
const EditIcon = materialSymbol("Edit");
const CodeIcon = materialSymbol("Code");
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

type Editor = { file: NginxConfigFile } & (
  { mode: "form"; domain: string; upstream: string } |
  { mode: "source"; original: string; content: string }
);

export default function NginxSyncManager({ hostID, busy, canSync, canApply, onConfig }: {
  hostID: string;
  busy: boolean;
  canSync: boolean;
  canApply: boolean;
  onConfig: (operation: NginxConfigOperation, complete: (result: NginxConfigResult) => void) => void;
}) {
  const { callViaHTTP } = useRPC2Call();
  const [state, setState] = useState<NginxSync>();
  const [minutes, setMinutes] = useState<string>();
  const [editor, setEditor] = useState<Editor>();
  const [reading, setReading] = useState(false);
  const [error, setError] = useState("");
  const [listError, setListError] = useState("");

  useEffect(() => {
    let mounted = true;
    const read = async () => {
      try {
        const result = await callViaHTTP<unknown, NginxConfigResult>("admin:services.nginx_config", { profile_id: hostID, action: "list" }, { timeout: 10_000 });
        if (result.error) throw Error(result.error);
        if (mounted && result.sync) {
          setState(result.sync);
          setListError("");
        }
      } catch (e) {
        if (mounted) setListError(e instanceof Error ? e.message : String(e));
      }
    };
    if (!busy && !reading) void read();
    const timer = window.setInterval(() => {
      if (!busy && !reading && document.visibilityState === "visible") void read();
    }, 15_000);
    return () => { mounted = false; window.clearInterval(timer); };
  }, [callViaHTTP, hostID, busy, reading]);

  async function sync() {
    setReading(true);
    setError("");
    try {
      const result = await callViaHTTP<unknown, NginxConfigResult>("admin:services.nginx_config", { profile_id: hostID, action: "sync" }, { timeout: 100_000 });
      if (result.sync) setState(result.sync);
      if (result.error) setError(result.error);
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    } finally {
      setReading(false);
    }
  }

  function openSource(file: NginxConfigFile) {
    onConfig({ action: "read", profile_id: hostID, path: file.path, digest: file.digest }, result => {
      if (result.content !== undefined) setEditor({ file, mode: "source", original: result.content, content: result.content });
    });
  }

  const locked = busy || reading || !canSync;
  const interval = minutes ?? String(state?.minutes ?? 0);
  const validInterval = /^\d+$/.test(interval) && Number(interval) <= 1440;
  const files = state?.files ?? [];
  const staleDraft = editor && !files.some(file => file.path === editor.file.path && file.digest === editor.file.digest);
  const stale = Boolean(state?.error || listError);
  const https = window.location.protocol === "https:";
  const changed = editor?.mode === "source" ? editor.content !== editor.original : editor && (
    editor.domain !== editor.file.sites[0]?.names[0] || editor.upstream !== editor.file.sites[0]?.upstream
  );

  function apply(draft: Editor) {
    const fields = draft.mode === "source" ? { content: draft.content } : { domain: draft.domain, upstream: draft.upstream };
    onConfig({ action: "save", profile_id: hostID, path: draft.file.path, digest: draft.file.digest, ...fields }, result => {
      if (result.sync) setState(result.sync);
      if (!result.error) setEditor(undefined);
    });
  }

  return (
    <Paper component="section" aria-label="同步现有配置" variant="outlined" sx={{ borderRadius: "16px", p: { xs: 2, md: 3 }, bgcolor: "background.paper" }}>
      <Stack spacing={2}>
        <Stack direction="row" sx={{ gap: 1, alignItems: "center", justifyContent: "space-between", flexWrap: "wrap" }}>
          <Stack direction="row" spacing={1} sx={{ alignItems: "center" }}>
            <DescriptionIcon sx={{ fontSize: 20, color: "primary.main" }} />
            <Typography variant="h6" sx={{ fontWeight: 700 }}>同步现有配置</Typography>
          </Stack>
          <Button variant="outlined" size="small" startIcon={<RefreshIcon />} disabled={locked} onClick={() => void sync()}>立即同步</Button>
        </Stack>
        <Typography variant="body2" color="text.secondary">通过 <span className="enb-mono">nginx -T</span> 读取所选服务器磁盘上的配置，更新文件与站点清单。编辑后点击「校验并应用」生效。</Typography>
        {reading && <LinearProgress sx={{ borderRadius: "9999px" }} />}
        {error && <Alert severity="error">{error}</Alert>}
        {listError && <Alert severity="warning">无法读取最新同步状态：{listError}</Alert>}
        {state?.error && state.error !== error && <Alert severity="warning">保留上次成功结果：{state.error}</Alert>}
        {state?.synced_at && <Typography variant="caption" color="text.secondary">最近成功同步：<span className="enb-mono">{new Date(state.synced_at).toLocaleString()}</span> · <span className="enb-mono">{files.length}</span> 个文件</Typography>}
        <Stack direction="row" sx={{ gap: 1, alignItems: "center", flexWrap: "wrap" }}>
          <TextField label="定期同步（分钟）" size="small" sx={monoInputSx} value={interval} disabled={busy || reading} onChange={e => setMinutes(e.target.value)} />
          <Button variant="outlined" size="small" startIcon={<SaveIcon />} disabled={busy || reading || !validInterval || Number(interval) === (state?.minutes ?? 0) || (Number(interval) > 0 && !state?.synced_at)} onClick={() => onConfig({ action: "schedule", profile_id: hostID, minutes: Number(interval) }, result => {
            if (result.sync) setState(result.sync);
            if (!result.error) setMinutes(undefined);
          })}>保存间隔</Button>
          <Typography variant="caption" color="text.secondary">1–1440 分钟，0 表示关闭。请先完成一次手动同步。</Typography>
        </Stack>
        {!https && <Typography variant="caption" color="text.secondary">配置源码可能含凭据，请通过 HTTPS 控制台读取或编辑源码。</Typography>}
        {!state?.synced_at && <Typography variant="body2" color="text.secondary">点击「立即同步」读取宿主机配置。</Typography>}
        {files.map(file => (
          <Box key={file.path} sx={{ p: 1.5, border: "1px solid", borderColor: "divider", borderRadius: "12px", bgcolor: "var(--md-sys-color-surface-container-low)", minWidth: 0 }}>
            <Stack direction="row" sx={{ gap: 1, alignItems: "center", flexWrap: "wrap" }}>
              <Typography variant="subtitle2" className="enb-mono" sx={{ flex: "1 1 220px", fontWeight: 600, overflowWrap: "anywhere" }}>{file.path}</Typography>
              {file.form && <Button size="small" variant="outlined" startIcon={<EditIcon />} disabled={locked || stale || !canApply} onClick={() => setEditor({ file, mode: "form", domain: file.sites[0].names[0], upstream: file.sites[0].upstream })}>表单编辑</Button>}
              <Button size="small" variant="outlined" startIcon={<CodeIcon />} disabled={locked || stale || !https} onClick={() => openSource(file)}>{file.read_only || !canApply ? "查看源码" : "编辑源码"}</Button>
            </Stack>
            {file.sites.map((site, index) => (
              <Stack key={index} direction="row" sx={{ gap: 1, alignItems: "center", flexWrap: "wrap", mt: 0.75, overflowWrap: "anywhere" }}>
                <Chip size="small" color={site.tls ? "secondary" : "default"} label={site.tls ? "TLS" : "server"} />
                <Typography variant="body2" className="enb-mono" color="text.secondary">{[site.names.join("、") || "未识别域名", site.listen.join("、"), site.upstream].filter(Boolean).join(" · ")}</Typography>
              </Stack>
            ))}
            {file.read_only && <Typography variant="caption" color="text.secondary" sx={{ display: "block", mt: 0.5 }}>{file.read_only}</Typography>}
          </Box>
        ))}
        {editor && (
          <Box sx={subPanelSx}>
            <Stack component="form" spacing={2} onSubmit={e => { e.preventDefault(); if (!locked && !stale && !staleDraft && canApply && !editor.file.read_only && changed) apply(editor); }}>
              <Typography variant="subtitle1" className="enb-mono" sx={{ fontWeight: 700, overflowWrap: "anywhere" }}>{editor.file.path}</Typography>
              {staleDraft && <Alert severity="warning">宿主机文件已变化。当前草稿仍保留，请重新打开最新版本后再应用。</Alert>}
              {editor.mode === "form" ? <>
                <TextField size="small" label="站点域名" required sx={monoInputSx} value={editor.domain} disabled={locked} onChange={e => setEditor({ ...editor, domain: e.target.value })} />
                <TextField size="small" label="上游地址" required sx={monoInputSx} value={editor.upstream} disabled={locked} onChange={e => setEditor({ ...editor, upstream: e.target.value })} />
              </> : <>
                <TextField fullWidth multiline minRows={8} maxRows={22} sx={monoInputSx} value={editor.content} disabled={locked} slotProps={{ htmlInput: { "aria-label": "Nginx 配置源码", readOnly: Boolean(editor.file.read_only) || !canApply, spellCheck: false } }} onChange={e => setEditor({ ...editor, content: e.target.value })} />
                {changed && (
                  <Box sx={{ borderRadius: "12px", border: "1px solid", borderColor: "divider", bgcolor: "background.paper", overflow: "hidden" }}>
                    <Box sx={{ px: 2, py: 0.9, borderBottom: "1px solid", borderColor: "divider", bgcolor: "var(--md-sys-color-surface-container)" }}>
                      <Typography variant="caption" sx={{ fontWeight: 600, color: "text.secondary" }}>配置差异预览</Typography>
                    </Box>
                    <Box component="pre" aria-label="配置差异" sx={{ m: 0, p: 2, overflow: "auto", maxHeight: 220, fontFamily: "var(--font-mono)", fontSize: 12.5, lineHeight: 1.65 }}>{sourceDiff([{ path: editor.file.path, content: editor.original }], [{ path: editor.file.path, content: editor.content }])}</Box>
                  </Box>
                )}
              </>}
              <Stack direction="row" spacing={1} sx={{ flexWrap: "wrap" }}>
                <Button disabled={busy} onClick={() => setEditor(undefined)}>关闭编辑器</Button>
                {!editor.file.read_only && <Button type="submit" variant="contained" startIcon={<SaveIcon />} disabled={locked || stale || staleDraft || !canApply || !changed}>校验并应用</Button>}
              </Stack>
            </Stack>
          </Box>
        )}
      </Stack>
    </Paper>
  );
}
