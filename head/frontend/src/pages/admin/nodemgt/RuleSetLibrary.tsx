import { useCallback, useEffect, useState } from "react";
import { Alert, Autocomplete, Box, Button, Chip, Checkbox, FormControlLabel, IconButton, LinearProgress, MenuItem, Paper, Stack, TextField, Typography } from "@mui/material";
import { useRPC2Call } from "@/contexts/RPC2Context";
import SettingsSheetDialog, { SettingsSheetActions } from "@/components/admin/SettingsSheetDialog";
import { Pencil, Plus, Trash, Download } from "@/components/admin/muiIcons";
import { mergeRuleEntries, ONLINE_RULE_PRESETS, type ClientRuleSet } from "./ruleForms";
import { useRuleMessages } from "./ruleMessages";

type Library = { rule_sets: ClientRuleSet[]; references: Record<string, { id: string; name: string }[]> };
type Draft = { id: string; name: string; behavior: string; source_url: string; content: string };
const emptyDraft: Draft = { id: "", name: "", behavior: "domain", source_url: "", content: "" };

export default function RuleSetLibrary() {
  const tr = useRuleMessages();
  const { call } = useRPC2Call();
  const [data, setData] = useState<Library>({ rule_sets: [], references: {} });
  const [search, setSearch] = useState("");
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [draft, setDraft] = useState<Draft | null>(null);
  const [baseline, setBaseline] = useState("");
  const [discard, setDiscard] = useState(false);
  const [remove, setRemove] = useState<ClientRuleSet | null>(null);
  const [merge, setMerge] = useState(true);
  const [notice, setNotice] = useState("");
  const reload = useCallback(async () => { const next = await call("admin:nodemgt.ruleset.list", {}) as Library; setData(next); }, [call]);
  useEffect(() => { let live = true; void reload().catch(e => { if (live) setError(String(e)); }).finally(() => { if (live) setLoading(false); }); return () => { live = false; }; }, [reload]);
  const run = async (fn: () => Promise<void>) => { setBusy(true); setError(""); setNotice(""); try { await fn(); } catch (e) { const message = String(e); setError(/private or reserved|reserved DNS/i.test(message) ? tr.fetchBlocked : /public rule set fetch/i.test(message) ? tr.fetchFailed : message); } finally { setBusy(false); } };
  const open = (row?: ClientRuleSet) => { const next = row ? { id: row.id, name: row.name, behavior: row.behavior, source_url: row.source_url || "", content: row.entries.join("\n") } : { ...emptyDraft }; setDraft(next); setBaseline(JSON.stringify(next)); setError(""); setNotice(""); };
  const close = () => { if (busy) return; if (draft && JSON.stringify(draft) !== baseline) setDiscard(true); else { setDraft(null); setError(""); } };
  const refs = draft?.id ? data.references[draft.id] || [] : [];
  return <Stack spacing={2}>
    <Typography color="text.secondary" variant="body2">{tr.libraryHelp}</Typography>
    <Stack direction={{ xs: "column", sm: "row" }} spacing={1.5}><TextField size="small" label={tr.name} value={search} onChange={e => setSearch(e.target.value)} sx={{ flex: 1 }} /><Button variant="contained" startIcon={<Plus size={16} />} onClick={() => open()} disabled={busy || loading}>{tr.newSet}</Button></Stack>
    {loading && <LinearProgress />}{error && !draft && !remove && <Alert severity="error">{error}</Alert>}
    {data.rule_sets.filter(row => row.name.toLowerCase().includes(search.toLowerCase())).map(row => <Paper key={row.id} variant="outlined" sx={{ p: 2, borderRadius: "12px" }}>
      <Stack direction="row" spacing={1} sx={{ alignItems: "center", flexWrap: "wrap" }}><Typography sx={{ fontWeight: 600, flex: "1 1 160px", overflowWrap: "anywhere" }}>{row.name}</Typography><Chip label={row.behavior} size="small" /><Chip label={`${row.entries.length} ${tr.count}`} size="small" />
        <IconButton aria-label={tr.editSet} size="small" disabled={busy} onClick={() => open(row)}><Pencil size={16} /></IconButton><IconButton aria-label={tr.delete} size="small" disabled={busy || Boolean(data.references[row.id]?.length)} onClick={() => { setRemove(row); setError(""); }}><Trash size={16} /></IconButton>
      </Stack>
      {data.references[row.id]?.length > 0 && <Typography variant="caption" color="text.secondary">{tr.referenced}: {data.references[row.id].map(ref => ref.name).join(", ")}</Typography>}
    </Paper>)}
    <SettingsSheetDialog open={Boolean(draft)} onClose={close} disableClose={busy} maxWidth={900} title={draft?.id ? tr.editSet : tr.newSet} actions={<SettingsSheetActions onCancel={close} cancelLabel={tr.cancel} confirmLabel={tr.save} confirmDisabled={busy || !draft?.name.trim() || !draft?.content.trim()} onConfirm={() => draft && void run(async () => {
      await call("admin:nodemgt.ruleset.upsert", { id: draft.id || undefined, name: draft.name, behavior: draft.behavior, entries: draft.content.split(/\r?\n/), source_url: draft.source_url }); await reload(); setDraft(null);
    })} />}>
      {draft && <Stack spacing={2}>
        {busy && <LinearProgress />}{error && <Alert severity="error" sx={{ overflowWrap: "anywhere" }}>{error}</Alert>}{notice && <Alert severity="success">{notice}</Alert>}
        <Stack direction={{ xs: "column", sm: "row" }} spacing={1.5}><TextField label={tr.name} size="small" fullWidth value={draft.name} disabled={busy} onChange={e => setDraft({ ...draft, name: e.target.value })} /><TextField select size="small" label={tr.behavior} value={draft.behavior} disabled={busy || refs.length > 0} onChange={e => setDraft({ ...draft, behavior: e.target.value })} sx={{ minWidth: 180 }}>{["domain", "ipcidr", "classical"].map(value => <MenuItem value={value} key={value}>{value}</MenuItem>)}</TextField></Stack>
        <Typography color="text.secondary" variant="body2">{tr.importHelp}</Typography>
        <Autocomplete options={ONLINE_RULE_PRESETS} getOptionLabel={p => p.name} disabled={busy} onChange={(_, preset) => { if (preset) setDraft({ ...draft, source_url: preset.url, behavior: refs.length ? draft.behavior : preset.behavior, name: draft.name || preset.name }); }} renderInput={params => <TextField {...params} size="small" label={tr.preset} />} />
        <TextField label={tr.url} size="small" value={draft.source_url} disabled={busy} onChange={e => setDraft({ ...draft, source_url: e.target.value })} fullWidth />
        <Stack direction={{ xs: "column", sm: "row" }} spacing={1} sx={{ alignItems: { sm: "center" } }}><Button variant="outlined" startIcon={<Download size={16} />} disabled={busy || !draft.source_url.trim()} onClick={() => void run(async () => {
          const result = await call("admin:nodemgt.ruleset.import", { url: draft.source_url, behavior: draft.behavior }) as { entries: string[]; count: number };
          setDraft({ ...draft, content: merge ? mergeRuleEntries(draft.content, result.entries) : result.entries.join("\n") }); setNotice(`${tr.importSuccess} · ${result.count} ${tr.count}`);
        })}>{tr.import}</Button><FormControlLabel label={tr.merge} control={<Checkbox size="small" checked={merge} disabled={busy} onChange={(_, value) => setMerge(value)} />} /></Stack>
        <TextField label={tr.entries} multiline minRows={10} maxRows={16} value={draft.content} disabled={busy} fullWidth onChange={e => setDraft({ ...draft, content: e.target.value })} slotProps={{ htmlInput: { spellCheck: false, style: { fontFamily: "var(--font-mono, monospace)", fontSize: 12 } } }} />
      </Stack>}
    </SettingsSheetDialog>
    <SettingsSheetDialog open={Boolean(remove)} onClose={() => { if (!busy) setRemove(null); }} disableClose={busy} title={tr.delete} actions={<SettingsSheetActions onCancel={() => setRemove(null)} cancelLabel={tr.cancel} confirmLabel={tr.delete} confirmColor="error" confirmDisabled={busy} onConfirm={() => remove && void run(async () => { await call("admin:nodemgt.ruleset.delete", { id: remove.id }); await reload(); setRemove(null); })} />}>
      <Typography>{tr.deleteHelp} {remove?.name}</Typography>{error && <Alert severity="error">{error}</Alert>}
    </SettingsSheetDialog>
    <SettingsSheetDialog open={discard} onClose={() => setDiscard(false)} title={tr.pending} actions={<SettingsSheetActions onCancel={() => setDiscard(false)} cancelLabel={tr.cancel} onConfirm={() => { setDiscard(false); setDraft(null); }} confirmLabel={tr.reset} />}><Box>{tr.pending}</Box></SettingsSheetDialog>
  </Stack>;
}
