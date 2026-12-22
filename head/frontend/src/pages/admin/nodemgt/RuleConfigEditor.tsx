import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { Alert, Autocomplete, Box, Button, Chip, FormControlLabel, Checkbox, IconButton, LinearProgress, MenuItem, Pagination, Paper, Stack, Tab, Tabs, TextField, Typography } from "@mui/material";
import { useRPC2Call } from "@/contexts/RPC2Context";
import { ArrowDown, ArrowUp, Pencil, Trash } from "@/components/admin/muiIcons";
import { useRuleMessages } from "./ruleMessages";
import { appendBeforeFinal, buildFormRule, GEO_REGIONS, ONLINE_RULE_PRESETS, parseFormRule, RULE_TYPES, SITE_CATEGORIES, type ClientRuleSet, type RuleChange, type RuleConfig, type RuleDraft, type RuleProvider } from "./ruleForms";

const emptyRule: RuleDraft = { type: "DOMAIN-SUFFIX", value: "", policy: "PROXY", noResolve: false };
const emptyProvider: RuleProvider = { name: "", type: "http", behavior: "domain", format: "yaml", url: "", interval: 86400, rule_set_id: "" };
const sectionSx = { p: { xs: 1.5, sm: 2 }, borderRadius: "16px", bgcolor: "background.paper", minWidth: 0 } as const;
const itemCardSx = { p: { xs: 1.25, sm: 1.5 }, borderRadius: "12px", bgcolor: "background.paper", minWidth: 0 } as const;
const monoInputSx = { "& input, & textarea": { fontFamily: "var(--font-mono)", fontSize: 13, lineHeight: 1.6 } };

export default function RuleConfigEditor({ kind, content, disabled = false, onChange, onPendingChange, onWorkingChange }: {
  kind: string; content: string; disabled?: boolean; onChange: (value: string) => void; onPendingChange: (pending: boolean) => void; onWorkingChange: (working: boolean) => void;
}) {
  const tr = useRuleMessages();
  const { i18n } = useTranslation();
  const { call } = useRPC2Call();
  const [cfg, setCfg] = useState<RuleConfig | null>(null);
  const [sets, setSets] = useState<ClientRuleSet[]>([]);
  const [section, setSection] = useState("basic");
  const [settings, setSettings] = useState<Record<string, unknown>>({});
  const [rule, setRule] = useState<RuleDraft>(emptyRule);
  const [editIndex, setEditIndex] = useState<number | null>(null);
  const [provider, setProvider] = useState<RuleProvider>(emptyProvider);
  const [providerPolicy, setProviderPolicy] = useState("PROXY");
  const [providerEditing, setProviderEditing] = useState(false);
  const [customProvider, setCustomProvider] = useState(false);
  const [pending, setPending] = useState(false);
  const [loading, setLoading] = useState(true);
  const [applying, setWorking] = useState(false);
  const working = applying || disabled;
  const [error, setError] = useState("");
  const [page, setPage] = useState(1);
  const rulePage = Math.min(page, Math.max(1, Math.ceil((cfg?.rules.length || 0) / 20)));
  const providerHasRule = cfg?.rules.some(raw => { const parts = raw.split(","); return parts[0]?.trim() === "RULE-SET" && parts[1]?.trim() === provider.name; }) || false;
  const shadow = kind === "shadowrocket";
  const dirty = (value: boolean) => { setPending(value); onPendingChange(value); };
  const reset = () => { setSettings({}); setRule(emptyRule); setEditIndex(null); setProvider(emptyProvider); setCustomProvider(false); setProviderEditing(false); dirty(false); setError(""); };

  useEffect(() => {
    let live = true;
    setLoading(true); setError("");
    void call("admin:nodemgt.rules.inspect", { kind, content }).then((data: { config: RuleConfig; rule_sets: ClientRuleSet[] }) => {
      if (!live) return;
      setCfg(data.config); setSets(data.rule_sets); setSettings({}); setRule(emptyRule); setEditIndex(null); setProvider(emptyProvider); setProviderEditing(false); setCustomProvider(false); setPending(false); onPendingChange(false);
    }).catch((err: unknown) => { if (live) { setCfg(null); setError(String(err)); } }).finally(() => { if (live) setLoading(false); });
    return () => { live = false; };
  }, [call, kind, content, onPendingChange]);
  useEffect(() => () => { onPendingChange(false); onWorkingChange(false); }, [onPendingChange, onWorkingChange]);

  const apply = async (change: RuleChange) => {
    setWorking(true); onWorkingChange(true); setError("");
    try {
      const result = await call("admin:nodemgt.rules.apply", { kind, content, change }) as { content: string; config: RuleConfig };
      onChange(result.content); setCfg(result.config); reset();
    } catch (err) { setError(String(err)); }
    finally { setWorking(false); onWorkingChange(false); }
  };
  const changeSetting = (key: string, value: unknown) => { setSettings(prev => ({ ...prev, [key]: value })); dirty(true); };
  const settingValue = (key: string) => Object.hasOwn(settings, key) ? settings[key] : cfg?.settings[key];
  const boolField = (key: string, label: string) => <TextField key={key} select size="small" label={label} value={settingValue(key) == null ? "" : String(settingValue(key))} onChange={e => changeSetting(key, e.target.value === "" ? null : e.target.value === "true")} disabled={working} fullWidth>
    <MenuItem value="">{tr.unchanged}</MenuItem><MenuItem value="true">{tr.yes}</MenuItem><MenuItem value="false">{tr.no}</MenuItem>
  </TextField>;
  const enumField = (key: string, label: string, values: string[]) => <TextField key={key} select size="small" label={label} value={String(settingValue(key) ?? "")} onChange={e => changeSetting(key, e.target.value || null)} disabled={working} fullWidth>
    <MenuItem value="">{tr.unchanged}</MenuItem>{values.map(v => <MenuItem value={v} key={v}>{v}</MenuItem>)}
  </TextField>;
  const textField = (key: string, label: string, list = false) => {
    const value = settingValue(key);
    return <TextField key={key} size="small" label={label} multiline minRows={list ? 2 : 1} sx={monoInputSx} value={Array.isArray(value) ? value.join("\n") : String(value ?? "")} fullWidth disabled={working} onChange={e => changeSetting(key, e.target.value ? list ? e.target.value.split(/\r?\n/).map(s => s.trim()).filter(Boolean) : e.target.value : null)} />;
  };
  const shadowDnsField = (key: string, label: string) => <TextField key={key} size="small" label={label} multiline minRows={2} fullWidth disabled={working} sx={monoInputSx} value={String(settingValue(key) ?? "").split(",").map(s => s.trim()).join("\n")} onChange={e => changeSetting(key, e.target.value.trim() ? e.target.value.split(/\r?\n/).map(s => s.trim()).filter(Boolean).join(", ") : null)} />;
  const updateRule = (patch: Partial<RuleDraft>) => { setRule(prev => ({ ...prev, ...patch })); dirty(true); };
  const updateProvider = (patch: Partial<RuleProvider>) => { setProvider(prev => ({ ...prev, ...patch })); dirty(true); };
  const options = rule.type === "GEOIP" ? GEO_REGIONS : rule.type === "GEOSITE" ? SITE_CATEGORIES : rule.type === "RULE-SET" ? shadow ? [...sets.map(s => `enb:${s.id}`), ...ONLINE_RULE_PRESETS.filter(p => p.kind === kind).map(p => p.url)] : cfg?.providers.map(p => p.name) || [] : [];
  const valueLabel = (value: string) => {
    if (rule.type === "GEOIP" && /^[A-Z]{2}$/.test(value)) { const name = new Intl.DisplayNames([(i18n.resolvedLanguage || i18n.language).replace("_", "-")], { type: "region" }).of(value); return name ? `${value} · ${name}` : value; }
    return sets.find(s => `enb:${s.id}` === value)?.name || ONLINE_RULE_PRESETS.find(p => p.url === value)?.name || value;
  };
  const moveRule = (index: number, offset: number) => { if (!cfg) return; const rules = [...cfg.rules]; [rules[index], rules[index + offset]] = [rules[index + offset], rules[index]]; void apply({ rules }); };

  if (loading) return <Stack spacing={1.25}><LinearProgress sx={{ borderRadius: "9999px" }} /><Typography variant="body2" color="text.secondary">{tr.loading}</Typography></Stack>;
  if (!cfg) return <Alert severity="info">{tr.notSupported}{error && <Box component="pre" sx={{ mt: 1, mb: 0, fontFamily: "var(--font-mono)", fontSize: 12, whiteSpace: "pre-wrap", overflowWrap: "anywhere" }}>{error}</Box>}</Alert>;
  return <Stack spacing={2} sx={{ minWidth: 0 }}>
    <Box sx={{ borderBottom: "1px solid", borderColor: "divider" }}>
      <Tabs value={section} onChange={(_, value: string) => setSection(value)} variant="scrollable" scrollButtons="auto">
        <Tab value="basic" label={tr.basic} disabled={pending || working} /><Tab value="rules" label={`${tr.rules} (${cfg.rules.length})`} disabled={pending || working} />{!shadow && <Tab value="providers" label={tr.providers} disabled={pending || working} />}
      </Tabs>
    </Box>
    {working && <LinearProgress sx={{ borderRadius: "9999px" }} />}{error && <Alert severity="error" sx={{ overflowWrap: "anywhere" }}>{error}</Alert>}
    {pending && <Alert severity="info" action={<Button color="inherit" size="small" onClick={reset} disabled={working}>{tr.reset}</Button>}>{tr.pending}</Alert>}
    {section === "basic" && <Paper variant="outlined" sx={sectionSx}><Stack spacing={2}>
      <Box sx={{ display: "grid", gridTemplateColumns: { xs: "minmax(0,1fr)", sm: "repeat(2,minmax(0,1fr))" }, gap: 2 }}>
        {!shadow && <>{enumField("mode", tr.mode, ["rule", "global", "direct"])}{enumField("log-level", tr.log, ["silent", "error", "warning", "info", "debug"])}
          <TextField size="small" type="number" label={tr.port} sx={monoInputSx} value={String(settingValue("mixed-port") ?? "")} slotProps={{ htmlInput: { min: 1, max: 65535 } }} disabled={working} onChange={e => changeSetting("mixed-port", e.target.value ? Number(e.target.value) : null)} />{boolField("allow-lan", tr.lan)}</>}
        {boolField("ipv6", tr.ipv6)}
        {shadow ? <>{boolField("bypass-system", tr.bypass)}{shadowDnsField("dns-server", tr.nameservers)}{shadowDnsField("fallback-dns-server", tr.fallback)}{textField("skip-proxy", tr.skip)}</> : <>{boolField("dns.enable", tr.dns)}{enumField("dns.enhanced-mode", tr.dnsMode, ["fake-ip", "redir-host"])}{textField("dns.nameserver", tr.nameservers, true)}{textField("dns.fallback", tr.fallback, true)}</>}
      </Box>
      <Button variant="contained" disabled={working || !Object.keys(settings).length} sx={{ alignSelf: "flex-start" }} onClick={() => void apply({ settings })}>{tr.apply}</Button>
    </Stack></Paper>}
    {section === "rules" && <Stack spacing={2}>
      <Typography color="text.secondary" variant="body2">{tr.advanced}</Typography>
      <Paper variant="outlined" sx={sectionSx}><Stack spacing={2}>
        <Typography variant="subtitle2" sx={{ fontWeight: 700 }}>{editIndex == null ? tr.add : tr.edit}</Typography>
        <Box sx={{ display: "grid", gridTemplateColumns: { xs: "minmax(0,1fr)", sm: "repeat(3,minmax(0,1fr))" }, gap: 1.5 }}>
          <TextField select size="small" label={tr.type} value={rule.type} disabled={working} onChange={e => updateRule({ type: e.target.value, value: "", noResolve: false })}>
            {RULE_TYPES.filter(type => !shadow || type !== "GEOSITE").map(type => <MenuItem value={type} key={type}>{tr.matchLabels[type] || type} · {type === "MATCH" && shadow ? "FINAL" : type}</MenuItem>)}
          </TextField>
          {rule.type !== "MATCH" ? <Autocomplete freeSolo options={options} inputValue={valueLabel(rule.value)} getOptionLabel={valueLabel} onChange={(_, value) => updateRule({ value: value || "" })} onInputChange={(_, value, reason) => { if (reason === "input" || reason === "clear") updateRule({ value }); }} disabled={working} renderInput={params => <TextField {...params} size="small" label={rule.type === "GEOIP" ? tr.region : rule.type === "GEOSITE" ? tr.site : tr.value} />} /> : <Box />}
          <Autocomplete freeSolo options={[...new Set(cfg.policies)]} inputValue={rule.policy} onChange={(_, value) => updateRule({ policy: value || "" })} onInputChange={(_, value, reason) => { if (reason === "input" || reason === "clear") updateRule({ policy: value }); }} disabled={working} renderInput={params => <TextField {...params} size="small" label={tr.policy} />} />
        </Box>
        {rule.type === "GEOSITE" && <Typography variant="caption" color="text.secondary">{tr.geosite}</Typography>}
        {rule.type === "RULE-SET" && <Typography variant="caption" color="text.secondary">{shadow ? tr.customHelp : tr.onlineHelp}</Typography>}
        {/^(IP-|SRC-IP-|GEOIP$)/.test(rule.type) && <FormControlLabel label={tr.noResolve} control={<Checkbox size="small" checked={rule.noResolve} onChange={(_, checked) => updateRule({ noResolve: checked })} disabled={working} />} />}
        <Stack direction="row" spacing={1}>
          <Button variant="contained" disabled={working || !rule.policy.trim() || (rule.type !== "MATCH" && !rule.value.trim())} onClick={() => {
            try { const raw = buildFormRule(rule, kind); const rules = editIndex == null ? appendBeforeFinal(cfg.rules, raw) : cfg.rules.map((s, i) => i === editIndex ? raw : s); void apply({ rules }); } catch { setError(tr.invalid); }
          }}>{editIndex == null ? tr.add : tr.apply}</Button>
          {editIndex != null && <Button disabled={working} onClick={reset}>{tr.cancel}</Button>}
        </Stack>
      </Stack></Paper>
      <Stack spacing={1}>
        {cfg.rules.slice((rulePage - 1) * 20, rulePage * 20).map((raw, offset) => {
          const index = (rulePage - 1) * 20 + offset, parsed = parseFormRule(raw, kind);
          return <Paper variant="outlined" key={`${index}:${raw}`} sx={{ ...itemCardSx, display: "flex", gap: 1, flexWrap: { xs: "wrap", sm: "nowrap" }, alignItems: "center" }}>
            <Typography variant="caption" className="enb-mono" color="text.secondary" sx={{ minWidth: 24 }}>{index + 1}</Typography>
            <Typography component="code" className="enb-mono" sx={{ flex: "1 1 180px", fontSize: 12.5, overflowWrap: "anywhere", minWidth: 0 }}>{raw}</Typography>
            {!parsed && <Chip size="small" variant="outlined" label={tr.raw} />}
            <Stack direction="row" spacing={0.25}>
              <IconButton size="small" aria-label={tr.up} disabled={working || pending || index === 0} onClick={() => moveRule(index, -1)}><ArrowUp size={16} /></IconButton>
              <IconButton size="small" aria-label={tr.down} disabled={working || pending || index === cfg.rules.length - 1} onClick={() => moveRule(index, 1)}><ArrowDown size={16} /></IconButton>
              <IconButton size="small" aria-label={tr.edit} disabled={working || pending || !parsed} onClick={() => { setRule(parsed!); setEditIndex(index); dirty(true); }}><Pencil size={16} /></IconButton>
              <IconButton size="small" color="error" aria-label={tr.remove} disabled={working || pending} onClick={() => void apply({ rules: cfg.rules.filter((_, i) => i !== index) })}><Trash size={16} /></IconButton>
            </Stack>
          </Paper>;
        })}
        {!cfg.rules.length && <Typography variant="body2" color="text.secondary">{tr.empty}</Typography>}
        {cfg.rules.length > 20 && <Pagination size="small" count={Math.ceil(cfg.rules.length / 20)} page={rulePage} onChange={(_, value) => setPage(value)} />}
      </Stack>
    </Stack>}
    {section === "providers" && !shadow && <Stack spacing={2}>
      <Typography color="text.secondary" variant="body2">{tr.onlineHelp}</Typography>
      <Paper variant="outlined" sx={sectionSx}><Stack spacing={2}>
        <TextField select size="small" label={tr.type} value={customProvider ? "custom" : "online"} disabled={working || providerEditing} onChange={e => { setCustomProvider(e.target.value === "custom"); setProvider(emptyProvider); dirty(true); }}><MenuItem value="online">{tr.online}</MenuItem><MenuItem value="custom">{tr.custom}</MenuItem></TextField>
        {customProvider ? <><Typography variant="caption" color="text.secondary">{tr.customHelp}</Typography><TextField select size="small" label={tr.custom} value={provider.rule_set_id} disabled={working} onChange={e => { const set = sets.find(s => s.id === e.target.value); updateProvider({ rule_set_id: e.target.value, type: "inline", behavior: set?.behavior || "domain", name: provider.name || `enb-${e.target.value.slice(0, 8)}` }); }}><MenuItem value="">{tr.select}</MenuItem>{sets.map(set => <MenuItem value={set.id} key={set.id}>{set.name} · {set.behavior}</MenuItem>)}</TextField></> : <>
          <Autocomplete options={ONLINE_RULE_PRESETS.filter(p => p.kind === "clash")} getOptionLabel={p => p.name} onChange={(_, p) => { if (p) updateProvider({ name: provider.name || p.name.split(" · ").at(-1)!, url: p.url, behavior: p.behavior, format: p.format }); }} disabled={working} renderInput={params => <TextField {...params} size="small" label={tr.preset} />} />
          <TextField size="small" label={tr.url} sx={monoInputSx} value={provider.url} onChange={e => updateProvider({ url: e.target.value })} disabled={working} fullWidth />
        </>}
        <Box sx={{ display: "grid", gridTemplateColumns: { xs: "minmax(0,1fr)", sm: "repeat(2,minmax(0,1fr))" }, gap: 1.5 }}>
          <TextField size="small" label={tr.name} sx={monoInputSx} value={provider.name} disabled={working || providerEditing} onChange={e => updateProvider({ name: e.target.value })} />
          {!customProvider && <><TextField select size="small" label={tr.behavior} value={provider.behavior} disabled={working} onChange={e => updateProvider({ behavior: e.target.value })}>{["domain", "ipcidr", "classical"].map(value => <MenuItem value={value} key={value}>{value}</MenuItem>)}</TextField><TextField select size="small" label={tr.format} value={provider.format} disabled={working} onChange={e => updateProvider({ format: e.target.value })}>{["yaml", "text", "mrs"].map(value => <MenuItem value={value} key={value}>{value}</MenuItem>)}</TextField><TextField size="small" type="number" label={tr.interval} sx={monoInputSx} value={provider.interval} disabled={working} onChange={e => updateProvider({ interval: Number(e.target.value) })} /></>}
          <Autocomplete freeSolo options={[...new Set(cfg.policies)]} inputValue={providerPolicy} onChange={(_, value) => setProviderPolicy(value || "")} onInputChange={(_, value, reason) => { if (reason === "input" || reason === "clear") setProviderPolicy(value); }} disabled={working || providerHasRule} renderInput={params => <TextField {...params} size="small" label={tr.policy} />} />
        </Box>
        <Stack direction="row" spacing={1}><Button variant="contained" disabled={working || !provider.name || !providerPolicy || (customProvider ? !provider.rule_set_id : !provider.url)} onClick={() => {
          const p = { ...provider, type: customProvider ? "inline" : "http", rule_set_id: customProvider ? provider.rule_set_id : "" };
          try { const raw = buildFormRule({ type: "RULE-SET", value: p.name, policy: providerPolicy, noResolve: false }, kind); void apply({ provider: p, ...(!providerHasRule ? { rules: appendBeforeFinal(cfg.rules, raw) } : {}) }); } catch { setError(tr.invalid); }
        }}>{tr.saveProvider}</Button>{providerEditing && <Button disabled={working} onClick={reset}>{tr.cancel}</Button>}</Stack>
      </Stack></Paper>
      {cfg.providers.map(p => <Paper key={p.name} variant="outlined" sx={{ ...itemCardSx, display: "flex", alignItems: "center", gap: 1, flexWrap: "wrap" }}>
        <Box sx={{ flex: "1 1 160px", minWidth: 0 }}>
          <Typography className="enb-mono" sx={{ fontWeight: 600, fontSize: 13.5 }}>{p.name}</Typography>
          <Typography variant="caption" className="enb-mono" color="text.secondary" sx={{ overflowWrap: "anywhere", display: "block" }}>{p.rule_set_id ? sets.find(s => s.id === p.rule_set_id)?.name || p.rule_set_id : p.url || p.type}</Typography>
        </Box>
        <Chip size="small" color="secondary" label={p.behavior} />
        <IconButton size="small" aria-label={tr.edit} disabled={working || pending || (p.type !== "http" && !p.rule_set_id)} onClick={() => { setProvider(p); setProviderPolicy(cfg.rules.find(raw => { const parts = raw.split(","); return parts[0]?.trim() === "RULE-SET" && parts[1]?.trim() === p.name; })?.split(",")[2]?.trim() || "PROXY"); setProviderEditing(true); setCustomProvider(Boolean(p.rule_set_id)); dirty(true); }}><Pencil size={16} /></IconButton>
        <IconButton size="small" color="error" aria-label={tr.remove} disabled={working || pending} onClick={() => void apply({ delete_provider: p.name, rules: cfg.rules.filter(raw => { const parts = raw.split(","); return parts[0]?.trim() !== "RULE-SET" || parts[1]?.trim() !== p.name; }) })}><Trash size={16} /></IconButton>
      </Paper>)}
    </Stack>}
  </Stack>;
}
