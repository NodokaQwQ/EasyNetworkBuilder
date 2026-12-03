import { useCallback, useEffect, useRef, useState } from "react";
import { Alert, Box, Button, Checkbox, Chip, CircularProgress, Dialog, DialogActions, DialogContent, DialogTitle, FormControlLabel, LinearProgress, MenuItem, Paper, Stack, Switch, TextField, Typography } from "@mui/material";
import { useTranslation } from "react-i18next";
import { useRPC2Call } from "@/contexts/RPC2Context";
import { useNodeDetails } from "@/contexts/NodeDetailsContext";
import { useAccount } from "@/contexts/AccountContext";
import { confirmAdminPasskey } from "@/utils/webauthn";
import { createRandomId } from "@/utils/randomId";
import { materialSymbol } from "@/theme/MaterialSymbol";

const RefreshIcon = materialSymbol("Refresh");
const MemoryIcon = materialSymbol("Memory");

type Core = "xray" | "sing-box";
type Selection = { mode: "embedded" | "upstream"; version: string; auto_upgrade: boolean };
type Report = Selection & { latest_version?: string; checked_at?: string; running: boolean; warnings: string[]; error?: string; check_error?: string; desired_mode: string; desired_version: string };
type Profile = Selection & { node_uuid: string; core: Core; reported?: Report; reported_at?: string; delivery?: { status: string; last_error?: string } };
type Release = { tag_name: string; prerelease: boolean; published_at: string };
const defaultSelection: Selection = { mode: "embedded", version: "", auto_upgrade: false };

export default function CoreManager() {
  const { t } = useTranslation();
  const { call } = useRPC2Call();
  const { nodeDetail } = useNodeDetails();
  const { account } = useAccount();
  const [node, setNode] = useState("");
  const [core, setCore] = useState<Core>("xray");
  const [profiles, setProfiles] = useState<Profile[]>([]);
  const [draft, setDraft] = useState<Selection>(defaultSelection);
  const [releases, setReleases] = useState<Release[]>([]);
  const [page, setPage] = useState(1);
  const [more, setMore] = useState(false);
  const [checked, setChecked] = useState("");
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [authOpen, setAuthOpen] = useState(false);
  const [confirmed, setConfirmed] = useState(false);
  const [password, setPassword] = useState("");
  const [otp, setOtp] = useState("");
  const pageID = useRef(createRandomId());
  const generation = useRef(0);
  const hydrated = useRef("");
  const profile = profiles.find((p) => p.node_uuid === node && p.core === core);
  const report = profile?.reported;
  const pending = ["pending", "sent", "saved"].includes(profile?.delivery?.status || "");
  const tr = (key: string) => t(`proxyCores.${key}`);

  const load = useCallback(async () => {
    const rows = await call("admin:nodemgt.core.list", {});
    setProfiles(Array.isArray(rows) ? rows : []);
  }, [call]);
  useEffect(() => {
    let active = true;
    void load()
      .catch((e) => { if (active) setError(String(e)); })
      .finally(() => { if (active) setLoading(false); });
    const timer = window.setInterval(() => void load().catch(() => undefined), 5000);
    return () => { active = false; window.clearInterval(timer); };
  }, [load]);
  useEffect(() => { if (!node && nodeDetail.length) setNode(nodeDetail[0].uuid); }, [node, nodeDetail]);
  useEffect(() => {
    // Only change editing intent on target selection. Status polling must not
    // overwrite the version/auto-upgrade controls while the user is editing.
    hydrated.current = "";
    const p = profiles.find((p) => p.node_uuid === node && p.core === core);
    setDraft(p?.reported ? { mode: p.reported.desired_mode === "upstream" ? "upstream" : "embedded", version: p.reported.desired_version || "", auto_upgrade: p.reported.auto_upgrade } : p || defaultSelection);
    setReleases([]); setPage(1); setMore(false); setChecked(""); setError(""); setNotice(""); generation.current += 1;
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [node, core]);
  useEffect(() => {
    const key = `${node}:${core}`;
    if (!profile || hydrated.current === key) return;
    hydrated.current = key;
    setDraft(profile.reported ? { mode: profile.reported.desired_mode === "upstream" ? "upstream" : "embedded", version: profile.reported.desired_version || "", auto_upgrade: profile.reported.auto_upgrade } : profile);
  }, [node, core, profile]);

  const fetchReleases = async (nextPage = 1) => {
    const current = generation.current;
    setBusy(true); setError(""); setNotice("");
    try {
      const result = await call("admin:nodemgt.core.releases", { core, page: nextPage, force: nextPage === 1 });
      if (current !== generation.current) return;
      const rows: Release[] = result.releases || [];
      setReleases((old) => nextPage === 1 ? rows : [...old, ...rows]); setPage(nextPage); setMore(Boolean(result.has_more)); setChecked(result.checked_at);
      if (nextPage === 1 && node) await call("admin:nodemgt.core.check", { node_uuid: node });
    } catch (e) { if (current === generation.current) setError(String(e)); } finally { setBusy(false); }
  };

  const save = async (passkey: boolean) => {
    setBusy(true); setError(""); setNotice("");
    try {
      const assertion = passkey ? await confirmAdminPasskey() : undefined;
      const response = await fetch("/api/admin/client/remote/authorize", { method: "POST", credentials: "same-origin", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ scope: "exec", page_id: pageID.current, password: password || undefined, otp: otp || undefined, ceremony_id: assertion?.ceremony_id, credential: assertion?.credential }) });
      const body = await response.json();
      if (!response.ok || !body?.data?.grant) throw new Error(body?.message || tr("auth_failed"));
      // Mutations must not be replayed by the reconnecting WebSocket client.
      const applied = await fetch("/api/rpc2", { method: "POST", credentials: "same-origin", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ jsonrpc: "2.0", id: createRandomId(), method: "admin:nodemgt.core.configure", params: { node_uuid: node, core, mode: draft.mode, version: draft.version, auto_upgrade: draft.auto_upgrade, confirmed, grant: body.data.grant, page_id: pageID.current } }) });
      const reply = await applied.json();
      if (!applied.ok || reply.error) throw new Error(reply.error?.message || tr("auth_failed"));
      const result = reply.result;
      if (result.error) throw new Error(result.error);
      setAuthOpen(false); setPassword(""); setOtp(""); hydrated.current = ""; await load();
      setNotice(t("common.updated_successfully"));
    } catch (e) { setError(String(e)); } finally { setBusy(false); }
  };

  return <Paper variant="outlined" sx={{ p: { xs: 2, md: 3 }, borderRadius: "16px", bgcolor: "background.paper" }}><Stack spacing={2}>
    <Stack direction="row" spacing={1} sx={{ alignItems: "center" }}>
      <MemoryIcon sx={{ fontSize: 22, color: "primary.main" }} />
      <Typography variant="h6" sx={{ fontWeight: 700 }}>{tr("title")}</Typography>
    </Stack>
    <Typography variant="body2" color="text.secondary">{tr("help")}</Typography>
    {busy && !authOpen && <LinearProgress sx={{ borderRadius: "9999px" }} />}
    {error && !authOpen && <Alert severity="error">{error}</Alert>}
    {notice && <Alert severity="success">{notice}</Alert>}
    <Stack direction={{ xs: "column", sm: "row" }} spacing={2}>
      <TextField size="small" select fullWidth label={tr("node")} value={node} disabled={busy || authOpen} onChange={(e) => setNode(e.target.value)}>{nodeDetail.map((n) => <MenuItem key={n.uuid} value={n.uuid}>{n.name || n.uuid}</MenuItem>)}</TextField>
      <TextField size="small" select fullWidth label={tr("core")} value={core} disabled={busy || authOpen} onChange={(e) => setCore(e.target.value as Core)}><MenuItem value="xray">Xray</MenuItem><MenuItem value="sing-box">sing-box</MenuItem></TextField>
      <TextField size="small" select fullWidth label={tr("mode")} value={draft.mode} disabled={busy || authOpen} onChange={(e) => setDraft({ ...draft, mode: e.target.value as Selection["mode"], auto_upgrade: false })}><MenuItem value="embedded">{tr("embedded")}</MenuItem><MenuItem value="upstream">{tr("upstream")}</MenuItem></TextField>
    </Stack>
    {loading ? (
      <Box sx={{ p: 1.5, borderRadius: "12px", bgcolor: "var(--md-sys-color-surface-container-low)", border: "1px solid", borderColor: "divider" }}>
        <Stack direction="row" spacing={1.25} sx={{ alignItems: "center" }}>
          <CircularProgress size={16} />
          <Typography variant="body2" color="text.secondary">{t("common.loading")}</Typography>
        </Stack>
      </Box>
    ) : report ? <Box sx={{ p: 1.5, borderRadius: "12px", bgcolor: "var(--md-sys-color-surface-container-low)", border: "1px solid", borderColor: "divider" }}><Stack direction="row" sx={{ gap: 1, flexWrap: "wrap", mb: 0.75 }}><Chip size="small" variant="outlined" className="enb-mono" label={`${tr("actual")}: ${report.mode} / ${report.version}`} /><Chip size="small" color={report.running ? "success" : "default"} label={report.running ? tr("running") : tr("stopped")} /><Chip size="small" variant="outlined" className="enb-mono" label={`${tr("latest")}: ${report.latest_version || "—"}`} />{profile?.delivery && <Chip size="small" color="secondary" label={`${tr("delivery")}: ${profile.delivery.status}`} />}</Stack><Typography variant="caption" color="text.secondary">{tr("reported")}: <span className="enb-mono">{profile?.reported_at ? new Date(profile.reported_at).toLocaleString() : "—"}</span></Typography></Box> : <Alert severity="info">{tr("unsupported")}</Alert>}
    {(report?.error || profile?.delivery?.last_error) && <Alert severity="error">{report?.error || profile?.delivery?.last_error}</Alert>}
    {report?.check_error && <Alert severity="warning">{report.check_error}</Alert>}
    {draft.mode === "upstream" && <>
      <Alert severity="warning">{tr("degradation")}</Alert>
      <Stack direction={{ xs: "column", sm: "row" }} spacing={2} sx={{ alignItems: { sm: "flex-start" } }}>
        <TextField size="small" fullWidth label={tr("version")} value={draft.version} disabled={busy || authOpen} sx={{ "& input": { fontFamily: "var(--font-mono)", fontSize: 13 } }} onChange={(e) => setDraft({ ...draft, version: e.target.value, auto_upgrade: false })} helperText={tr("version_help")} />
        <Button variant="outlined" startIcon={busy ? <CircularProgress size={16} color="inherit" /> : <RefreshIcon />} sx={{ flexShrink: 0 }} disabled={busy || authOpen || !node} onClick={() => void fetchReleases()}>{tr("check")}</Button>
      </Stack>
      {releases.length > 0 && <TextField size="small" select label={tr("official_versions")} value="" disabled={busy || authOpen} onChange={(e) => setDraft({ ...draft, version: e.target.value, auto_upgrade: false })}>{releases.map((r) => <MenuItem key={r.tag_name} value={r.tag_name} className="enb-mono">{r.tag_name}{r.prerelease ? ` (${tr("prerelease")})` : ""}</MenuItem>)}</TextField>}
      {more && <Button variant="outlined" sx={{ alignSelf: "flex-start" }} disabled={busy || authOpen} onClick={() => void fetchReleases(page + 1)}>{tr("older")}</Button>}
      {checked && <Typography variant="caption" color="text.secondary">{tr("checked")}: <span className="enb-mono">{new Date(checked).toLocaleString()}</span></Typography>}
      <FormControlLabel control={<Switch checked={draft.auto_upgrade} disabled={busy || authOpen} onChange={(_, checked) => setDraft({ ...draft, auto_upgrade: checked })} />} label={tr("auto")} />
      <Typography variant="body2" color="text.secondary">{tr("auto_help")}</Typography>
    </>}
    {!!report?.warnings?.length && <Alert severity="warning"><Typography sx={{ fontWeight: 600 }}>{tr("inactive")}</Typography><ul>{report.warnings.map((w, i) => <li key={i}>{w}</li>)}</ul></Alert>}
    <Button variant="contained" sx={{ alignSelf: "flex-end" }} disabled={busy || !node || !report || pending || (draft.mode === "upstream" && !draft.version.trim())} onClick={() => { setError(""); setConfirmed(false); setAuthOpen(true); }}>{tr("apply")}</Button>
    <Dialog open={authOpen} onClose={() => { if (!busy) { setAuthOpen(false); setPassword(""); setOtp(""); } }} fullWidth maxWidth="sm">
      <DialogTitle>{tr("confirm_title")}</DialogTitle>
      <Box component="form" onSubmit={(e) => { e.preventDefault(); if (!busy && confirmed && (password || otp)) void save(false); }}>
        <DialogContent sx={{ overflowY: "auto" }}><Stack spacing={2} sx={{ pt: 1 }}>
          {busy && <LinearProgress sx={{ borderRadius: "9999px" }} />}
          <Alert severity="warning">{tr("confirm_help")}</Alert>
          <Typography className="enb-mono">{core}: {draft.mode} / {draft.version || tr("bundled")}</Typography>
          <FormControlLabel control={<Checkbox checked={confirmed} disabled={busy} onChange={(_, v) => setConfirmed(v)} />} label={tr("confirm")} />
          {account?.["2fa_enabled"] ? <TextField size="small" label={tr("otp")} value={otp} disabled={busy} onChange={(e) => setOtp(e.target.value)} autoComplete="one-time-code" /> : <TextField size="small" type="password" label={tr("password")} value={password} disabled={busy} onChange={(e) => setPassword(e.target.value)} autoComplete="current-password" />}
          {error && <Alert severity="error">{error}</Alert>}
        </Stack></DialogContent>
        <DialogActions>
          <Button disabled={busy} onClick={() => { setAuthOpen(false); setPassword(""); setOtp(""); }}>{tr("cancel")}</Button>
          <Button variant="outlined" disabled={busy || !confirmed} onClick={() => void save(true)}>{tr("passkey")}</Button>
          <Button type="submit" variant="contained" disabled={busy || !confirmed || (!password && !otp)} startIcon={busy ? <CircularProgress size={16} color="inherit" /> : undefined}>{tr("apply")}</Button>
        </DialogActions>
      </Box>
    </Dialog>
  </Stack></Paper>;
}
