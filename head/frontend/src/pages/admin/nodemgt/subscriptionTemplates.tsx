import { useCallback, useEffect, useMemo, useState, type ChangeEvent, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import Box from "@mui/material/Box";
import Button from "@mui/material/Button";
import Checkbox from "@mui/material/Checkbox";
import FormControlLabel from "@mui/material/FormControlLabel";
import IconButton from "@mui/material/IconButton";
import MenuItem from "@mui/material/MenuItem";
import Skeleton from "@mui/material/Skeleton";
import Stack from "@mui/material/Stack";
import TextField from "@mui/material/TextField";
import ToggleButton from "@mui/material/ToggleButton";
import ToggleButtonGroup from "@mui/material/ToggleButtonGroup";
import Tooltip from "@mui/material/Tooltip";
import Typography from "@mui/material/Typography";
import Accordion from "@mui/material/Accordion";
import AccordionSummary from "@mui/material/AccordionSummary";
import AccordionDetails from "@mui/material/AccordionDetails";
import { toast } from "sonner";
import {
  AdminListFiltersBar,
  AdminListSearch,
  AdminListSelect,
  AdminListShell,
} from "@/components/admin/AdminListShell";
import { AdminMobileCardStack, AdminMobileListCard } from "@/components/admin/AdminMobileListCard";
import SettingsSheetDialog, { SettingsSheetActions } from "@/components/admin/SettingsSheetDialog";
import { SettingsAlert, settingsFieldSx } from "@/components/admin/SettingsChrome";
import { ArrowDown, Copy, Download, Eye, LinkIcon, Pencil, Plus, Trash, Upload } from "@/components/admin/muiIcons";
import { useRPC2Call } from "@/contexts/RPC2Context";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { nodemgtErrorMessage, nodemgtWarningMessage } from "./inboundToOutbound";
import { emptyNodemgtTemplates, hasNodemgtTemplates, type NodemgtTemplateList } from "./prefetch";
import { TEMPLATE_CLIENTS, templateKindForClient as kindOf, subscriptionTargetURL } from "./subscriptionClients";
import { materialSymbol } from "@/theme/MaterialSymbol";
import RuleConfigEditor from "./RuleConfigEditor";
import { useRuleMessages } from "./ruleMessages";

const StarOutline = materialSymbol("StarBorder");
const Star = materialSymbol("Star");

type Template = { id: string; name: string; kind: string; content: string; revision?: number };
type Row = { id: string; name?: string; username?: string; user_id?: string; url?: string; path?: string };
type TemplateList = NodemgtTemplateList;
type Preview = { body: string; warnings: string[] };

const allKinds = ["clash", "surge", "loon", "sing-box", "shadowrocket"];
const kindLabel = (kind: string) => ({ clash: "Mihomo / Clash", loon: "Loon", surge: "Surge", "sing-box": "sing-box", shadowrocket: "Shadowrocket" })[kind] || kind;
const extension = (kind: string) => ({ clash: "yaml", loon: "lcf", surge: "conf", "sing-box": "json", shadowrocket: "conf" })[kind] || "txt";
const rowLabel = (row: Row) => row.name || row.username || row.user_id || row.id;
const clientLabel = (client: string) => ({ mihomo: "Mihomo / Clash Meta", clash: "Clash", stash: "Stash", loon: "Loon", surge: "Surge iOS", "surge-mac": "Surge macOS", "sing-box": "sing-box", "shadowrocket-config": "Shadowrocket .conf" })[client] || client;
const draftKey = (value: Template) => JSON.stringify([value.name, value.kind, value.content]);
const codeSx = {
  m: 0,
  p: 1.5,
  minHeight: 220,
  maxHeight: "40vh",
  overflow: "auto",
  bgcolor: "var(--md-sys-color-surface-container-low, #F3F2F8)",
  borderRadius: "12px",
  fontFamily: "var(--font-mono)",
  fontSize: 12,
  lineHeight: 1.7,
  whiteSpace: "pre-wrap",
  overflowWrap: "anywhere",
} as const;

function filename(template: Template) {
  return /\.(yaml|yml|lcf|conf|json)$/i.test(template.name) ? template.name : `${template.name || "template"}.${extension(template.kind)}`;
}

function download(content: string, name: string) {
  const url = URL.createObjectURL(new Blob([content], { type: "text/plain;charset=utf-8" }));
  const a = document.createElement("a");
  a.href = url;
  a.download = name.replace(/[\\/:*?"<>|]/g, "_");
  a.click();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}

function RowActions({ children }: { children: ReactNode }) {
  return (
    <Stack
      direction="row"
      spacing={0.25}
      useFlexGap
      sx={{
        alignItems: "center",
        flexWrap: { xs: "wrap", md: "nowrap" },
        flexShrink: 0,
        whiteSpace: "nowrap",
      }}
      onClick={(event) => event.stopPropagation()}
    >
      {children}
    </Stack>
  );
}

export default function SubscriptionTemplates({
  subs,
  plans,
  initial,
  onChange,
  allowedKinds = allKinds,
}: {
  subs: Row[];
  plans: Row[];
  initial?: TemplateList;
  onChange?: (next: TemplateList) => void;
  allowedKinds?: string[];
}) {
  const kinds = allowedKinds;
  const { t } = useTranslation();
  const ruleTr = useRuleMessages();
  const { call } = useRPC2Call();
  const [data, setData] = useState<TemplateList>(() => initial ?? emptyNodemgtTemplates());
  const [filter, setFilter] = useState("all");
  const [search, setSearch] = useState("");
  const [draft, setDraft] = useState<Template>({ id: "", name: "", kind: "clash", content: "" });
  const [dialog, setDialog] = useState<"create" | "edit" | "preview" | "bindings" | null>(null);
  const [createKind, setCreateKind] = useState("clash");
  const [draftBaseline, setDraftBaseline] = useState("");
  const [discardAction, setDiscardAction] = useState<(() => void) | null>(null);
  const [defaultTarget, setDefaultTarget] = useState<Template | null>(null);
  const [deleteTarget, setDeleteTarget] = useState<Template | null>(null);
  const [loading, setLoading] = useState(() => !hasNodemgtTemplates(initial));
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [scope, setScope] = useState("plan");
  const [scopeID, setScopeID] = useState("");
  const [assignmentTemplate, setAssignmentTemplate] = useState<Template | null>(null);
  const [assignmentClients, setAssignmentClients] = useState<string[]>([]);
  const [subscriptionID, setSubscriptionID] = useState("");
  const [previewClient, setPreviewClient] = useState("mihomo");
  const [preview, setPreview] = useState<Preview | null>(null);
  const [editorMode, setEditorMode] = useState<"form" | "source">("form");
  const [formPending, setFormPending] = useState(false);
  const [formWorking, setFormWorking] = useState(false);
  const formSupported = draft.kind === "clash" || draft.kind === "shadowrocket";

  const applyList = useCallback((next: TemplateList) => {
    setData(next);
    onChange?.(next);
    return next;
  }, [onChange]);
  const reload = useCallback(async () => {
    try {
      const next = await call("admin:nodemgt.template.list", {}) as TemplateList;
      return applyList(next);
    } finally {
      setLoading(false);
    }
  }, [applyList, call]);
  useEffect(() => {
    if (hasNodemgtTemplates(initial)) {
      setData(initial!);
      setLoading(false);
      return;
    }
    setLoading(true);
    void reload().catch((err: unknown) => setError(nodemgtErrorMessage(err, t)));
  }, [initial, reload, t]);

  const run = async (action: () => Promise<void>) => {
    setBusy(true);
    setError("");
    try {
      await action();
    } catch (err) {
      setError(nodemgtErrorMessage(err, t));
    } finally {
      setBusy(false);
    }
  };
  const fetchPreview = async (template: Template, subID: string, target: string) => {
    setPreview(null);
    const result = await call("admin:nodemgt.template.preview", { subscription_id: subID, target, template }) as Preview;
    setPreview(result);
  };
  const openTemplate = (value: Template, mode: "edit" | "preview", copy = false) => {
    const next = { ...value, id: copy ? "" : value.id };
    const target = value.kind === "clash" ? "mihomo" : value.kind === "shadowrocket" ? "shadowrocket-config" : value.kind;
    const subID = subs.some((row) => row.id === subscriptionID) ? subscriptionID : subs[0]?.id || "";
    setDraft(next);
    setDraftBaseline(draftKey(next));
    setPreviewClient(target);
    setSubscriptionID(subID);
    setPreview(null);
    setFormPending(false);
    setEditorMode(value.kind === "clash" || value.kind === "shadowrocket" ? "form" : "source");
    setError("");
    setDialog(mode);
    if (mode === "preview" && subID) void run(() => fetchPreview(next, subID, target));
  };
  const updateDraft = (next: Template) => {
    setDraft(next);
    setPreview(null);
  };
  const importFile = (event: ChangeEvent<HTMLInputElement>) => {
    const file = event.target.files?.[0];
    event.target.value = "";
    if (!file) return;
    if (file.size > 1024 * 1024) {
      setError(t("nodemgt.tpl_file_limit"));
      return;
    }
    void run(async () => {
      const ext = file.name.split(".").pop()?.toLowerCase();
      const kind = ext === "conf" && ((dialog === "create" ? createKind === "shadowrocket" : filter === "shadowrocket") || !kinds.includes("surge"))
        ? "shadowrocket" : ext === "lcf" ? "loon" : ext === "conf" ? "surge" : ext === "json" ? "sing-box" : "clash";
      if (!kinds.includes(kind)) {
        setError(t("nodemgt.rules_choose_kind"));
        return;
      }
      openTemplate({ id: "", name: file.name, kind, content: await file.text() }, "edit");
    });
  };
  const bindingsByTemplateId = useMemo(() => {
    const map = new Map<string, any[]>();
    for (const binding of data.bindings) {
      const tid = String(binding.template_id || "");
      if (!tid) continue;
      const list = map.get(tid);
      if (list) list.push(binding);
      else map.set(tid, [binding]);
    }
    return map;
  }, [data.bindings]);
  const planById = useMemo(() => new Map(plans.map((item) => [item.id, item])), [plans]);
  const subById = useMemo(() => new Map(subs.map((item) => [item.id, item])), [subs]);
  const isDefault = useCallback(
    (template: Template) => {
      const bound = bindingsByTemplateId.get(template.id) || [];
      return TEMPLATE_CLIENTS.filter((value) => kindOf(value) === template.kind).every((value) =>
        bound.some((b) => b.scope === "global" && !b.scope_id && b.client === value),
      );
    },
    [bindingsByTemplateId],
  );
  const setDefault = (template: Template) => void run(async () => {
    const templateID = isDefault(template) ? "" : template.id;
    try {
      for (const target of TEMPLATE_CLIENTS.filter((value) => kindOf(value) === template.kind)) {
        await call("admin:nodemgt.template.bind", { scope: "global", scope_id: "", client: target, template_id: templateID });
      }
    } finally {
      await reload();
    }
    toast.success(t("nodemgt.saved"));
    setDefaultTarget(null);
  });
  const currentBinding = (client: string) => data.bindings.find((b) => b.scope === scope && b.scope_id === scopeID && b.client === client)?.template_id || "";
  const scopes = scope === "plan" ? plans : subs;
  const bindingReady = Boolean(scopeID) && assignmentClients.length > 0;
  const rows = useMemo(() => {
    const query = search.trim().toLowerCase();
    return data.templates.filter((row) => {
      if (!kinds.includes(row.kind)) return false;
      if (filter !== "all" && row.kind !== filter) return false;
      if (query && !row.name.toLowerCase().includes(query)) return false;
      return true;
    });
  }, [data.templates, filter, search, kinds]);
  const confirmDiscard = (action: () => void) => {
    if (dialog === "edit" && (formPending || draftKey(draft) !== draftBaseline)) setDiscardAction(() => action);
    else action();
  };
  const closeDialog = () => {
    if (!busy && !formWorking) confirmDiscard(() => {
      setDialog(null);
      setError("");
      setPreview(null);
    });
  };
  const openBindings = (template: Template, nextScope = "plan", nextID = "", clients?: string[]) => {
    setAssignmentTemplate(template);
    setScope(nextScope);
    setScopeID(nextID);
    setAssignmentClients(clients || TEMPLATE_CLIENTS.filter((client) => kindOf(client) === template.kind));
    setError("");
    setDialog("bindings");
  };
  const inheritedTemplate = (client: string) => {
    if (scope === "subscription") return t("nodemgt.tpl_follow_plan");
    const global = data.bindings.find((b) => b.scope === "global" && !b.scope_id && b.client === client);
    const name = data.templates.find((row) => row.id === global?.template_id)?.name || t("nodemgt.tpl_base_config");
    return t("nodemgt.tpl_follow_global", { name });
  };
  const applyAssignment = (templateID: string) => void run(async () => {
    try {
      for (const client of assignmentClients) {
        await call("admin:nodemgt.template.bind", { scope, scope_id: scopeID, client, template_id: templateID });
      }
    } finally {
      await reload();
    }
    setDialog(null);
    toast.success(t("nodemgt.saved"));
  });

  const startCreate = (kind: string) => {
    setCreateKind(kind);
    setError("");
    setDialog("create");
  };

  const rowActions = (row: Template) => {
    const bound = (bindingsByTemplateId.get(row.id)?.length ?? 0) > 0;
    const active = isDefault(row);
    return (
      <RowActions>
        <Tooltip title={t(active ? "nodemgt.tpl_unset_default" : "nodemgt.tpl_set_default")}>
          <span>
            <IconButton size="small" aria-label={t(active ? "nodemgt.tpl_unset_default" : "nodemgt.tpl_set_default")} disabled={busy} onClick={() => { setError(""); setDefaultTarget(row); }} color={active ? "primary" : "default"}>
              {active ? <Star fontSize="small" /> : <StarOutline fontSize="small" />}
            </IconButton>
          </span>
        </Tooltip>
        <IconButton size="small" aria-label={t("nodemgt.edit")} disabled={busy} onClick={() => openTemplate(row, "edit")}>
          <Pencil size={16} />
        </IconButton>
        <IconButton size="small" aria-label={t("nodemgt.tpl_preview")} disabled={busy} onClick={() => openTemplate(row, "preview")}>
          <Eye size={16} />
        </IconButton>
        <IconButton size="small" aria-label={t("nodemgt.tpl_apply_to")} disabled={busy} onClick={() => openBindings(row)}>
          <LinkIcon size={16} />
        </IconButton>
        <Tooltip title={t(bound ? "nodemgt.tpl_bound_delete" : "nodemgt.delete")}>
          <span>
            <IconButton size="small" color="error" aria-label={t("nodemgt.delete")} disabled={busy || bound} onClick={() => { setError(""); setDeleteTarget(row); }}>
              <Trash size={16} />
            </IconButton>
          </span>
        </Tooltip>
      </RowActions>
    );
  };

  const previewControls = (
    <Stack direction={{ xs: "column", sm: "row" }} spacing={1.5}>
      <TextField select size="small" label={t("nodemgt.tpl_preview_user")} value={subscriptionID} sx={settingsFieldSx} disabled={busy} onChange={(e) => { setSubscriptionID(e.target.value); setPreview(null); }}>
        <MenuItem value="">{t("nodemgt.tpl_choose")}</MenuItem>
        {subs.map((row) => <MenuItem key={row.id} value={row.id}>{rowLabel(row)}</MenuItem>)}
      </TextField>
      <TextField select size="small" label={t("nodemgt.tpl_client")} value={previewClient} sx={settingsFieldSx} disabled={busy} onChange={(e) => { setPreviewClient(e.target.value); setPreview(null); }}>
        {TEMPLATE_CLIENTS.filter((value) => kindOf(value) === draft.kind).map((value) => <MenuItem key={value} value={value}>{clientLabel(value)}</MenuItem>)}
      </TextField>
    </Stack>
  );
  const previewResult = (
    <Stack spacing={1.5} sx={{ minWidth: 0 }}>
      <Typography sx={{ fontWeight: 600, fontSize: 13.5 }}>{t("nodemgt.tpl_preview_result")}</Typography>
      {previewControls}
      {draft.kind === "shadowrocket" ? <Typography color="text.secondary" sx={{ fontSize: 13 }}>{t("nodemgt.rules_shadowrocket_help")}</Typography> : null}
      {draft.kind === "shadowrocket" && subscriptionID ? <TextField
        label={t("nodemgt.rules_config_url")}
        value={subscriptionTargetURL(subs.find((row) => row.id === subscriptionID)?.url || subs.find((row) => row.id === subscriptionID)?.path || "", "shadowrocket-config")}
        helperText={t("nodemgt.rules_config_url_help")}
        slotProps={{ input: { readOnly: true } }}
        onFocus={(event) => event.target.select()}
        fullWidth
      /> : null}
      <Box>
        <Button variant="outlined" disabled={busy || formWorking || formPending || !subscriptionID || !draft.content} onClick={() => void run(() => fetchPreview(draft, subscriptionID, previewClient))}>
          {t(preview ? "nodemgt.tpl_refresh_preview" : "nodemgt.tpl_generate_preview")}
        </Button>
      </Box>
      {preview?.warnings?.map((warning, i) => <SettingsAlert key={i} severity="warning">{nodemgtWarningMessage(warning, t)}</SettingsAlert>)}
      {preview ? (
        <Box component="pre" sx={codeSx}>{preview.body}</Box>
      ) : (
        <Box sx={{ ...codeSx, display: "grid", placeItems: "center", color: "text.secondary", textAlign: "center", fontFamily: "inherit" }}>
          {busy ? t("nodemgt.tpl_generating") : t(subs.length ? "nodemgt.tpl_preview_hint" : "nodemgt.tpl_no_subscriptions")}
        </Box>
      )}
    </Stack>
  );

  return (
    <>
      <AdminListShell>
        <AdminListFiltersBar>
          <Stack direction="row" spacing={1.5} useFlexGap sx={{ flexWrap: { xs: "wrap", md: "nowrap" }, alignItems: "center" }}>
            <AdminListSelect label={t("nodemgt.tpl_kind")} value={filter} onChange={setFilter}>
              <MenuItem value="all">{t("nodemgt.tpl_all")}</MenuItem>
              {kinds.map((kind) => <MenuItem key={kind} value={kind}>{kindLabel(kind)}</MenuItem>)}
            </AdminListSelect>
            <AdminListSearch value={search} onChange={setSearch} placeholder={t("nodemgt.search")} />
            <Stack direction="row" spacing={1} sx={{ ml: { md: "auto" } }}>
              <Button component="label" variant="outlined" disabled={busy || loading} startIcon={<Upload size={16} />}>
                {t("nodemgt.tpl_upload")}
                <input hidden type="file" accept=".yaml,.yml,.lcf,.conf,.json" onChange={importFile} />
              </Button>
              <Button variant="contained" disabled={busy || loading || !data.builtins.length} startIcon={<Plus size={16} />} onClick={() => startCreate(filter === "all" ? kinds[0] : filter)}>
                {t("nodemgt.tpl_new")}
              </Button>
            </Stack>
          </Stack>
        </AdminListFiltersBar>

        {error && !dialog && !deleteTarget && !defaultTarget ? (
          <SettingsAlert severity="error">{error}</SettingsAlert>
        ) : null}

        {loading && !rows.length ? (
          <Stack spacing={1.25} sx={{ p: { xs: 1.25, md: 0 } }}>
            {Array.from({ length: 3 }, (_, index) => <Skeleton key={index} variant="rounded" height={52} />)}
          </Stack>
        ) : !rows.length ? (
          <Box className="km-admin-list-empty">{t("nodemgt.tpl_empty")}</Box>
        ) : (
          <>
            <Box className="admin-responsive-table-wrap overflow-x-auto" sx={{ display: { xs: "none", md: "block" } }}>
              <Table container={false} className="admin-responsive-table w-full">
                <TableHeader>
                  <TableRow>
                    <TableHead>{t("nodemgt.tpl_name")}</TableHead>
                    <TableHead>{t("nodemgt.tpl_kind")}</TableHead>
                    <TableHead>{t("nodemgt.col_actions")}</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {rows.map((row) => {
                    const active = isDefault(row);
                    const templateBindings = bindingsByTemplateId.get(row.id) || [];
                    const defaults = templateBindings.filter((b) => b.scope === "global" && !b.scope_id).map((b) => b.client);
                    const locations = templateBindings.filter((b) => b.scope !== "global")
                      .filter((b, i, all) => all.findIndex((item) => item.scope === b.scope && item.scope_id === b.scope_id) === i);
                    return (
                      <TableRow key={row.id}>
                        <TableCell className="whitespace-normal">
                          <Stack spacing={0.75} sx={{ py: 0.5 }}>
                            <Typography sx={{ fontSize: 13.5, fontWeight: 500, overflowWrap: "anywhere" }}>{row.name}</Typography>
                            {defaults.length ? (
                              <Typography color="text.secondary" sx={{ fontSize: 12 }}>
                                {t(active ? "nodemgt.tpl_is_default" : "nodemgt.tpl_partial_default")} · {defaults.map(clientLabel).join(", ")}
                              </Typography>
                            ) : null}
                            {locations.length ? (
                              <Stack direction="row" useFlexGap sx={{ gap: 0.75, flexWrap: "wrap" }}>
                                {locations.map((binding) => {
                                  const source = (binding.scope === "plan" ? planById : subById).get(binding.scope_id);
                                  const clients = templateBindings.filter((b) => b.scope === binding.scope && b.scope_id === binding.scope_id).map((b) => b.client);
                                  return (
                                    <Button key={`${binding.scope}/${binding.scope_id}`} size="small" onClick={() => openBindings(row, binding.scope, binding.scope_id, clients)}>
                                      {t(binding.scope === "plan" ? "nodemgt.tpl_to_plan" : "nodemgt.tpl_to_user")} · {source ? rowLabel(source) : binding.scope_id}
                                    </Button>
                                  );
                                })}
                              </Stack>
                            ) : null}
                          </Stack>
                        </TableCell>
                        <TableCell>{kindLabel(row.kind)}</TableCell>
                        <TableCell>{rowActions(row)}</TableCell>
                      </TableRow>
                    );
                  })}
                </TableBody>
              </Table>
            </Box>
            <Box sx={{ display: { xs: "block", md: "none" } }}>
              <AdminMobileCardStack>
                {rows.map((row) => (
                  <AdminMobileListCard
                    key={row.id}
                    dense
                    title={row.name}
                    cells={[[t("nodemgt.tpl_kind"), kindLabel(row.kind)]]}
                    actions={rowActions(row)}
                  />
                ))}
              </AdminMobileCardStack>
            </Box>
          </>
        )}
      </AdminListShell>

      <SettingsSheetDialog
        open={dialog === "create"}
        onClose={closeDialog}
        disableClose={busy}
        maxWidth={560}
        title={t("nodemgt.tpl_new")}
        actions={<SettingsSheetActions onCancel={closeDialog} cancelLabel={t("cancel")} />}
      >
        <Typography color="text.secondary" sx={{ fontSize: 13 }}>{t("nodemgt.tpl_create_help")}</Typography>
        {error ? <SettingsAlert severity="error">{error}</SettingsAlert> : null}
        <TextField select size="small" label={t("nodemgt.tpl_kind")} value={createKind} disabled={busy} onChange={(e) => setCreateKind(e.target.value)} sx={settingsFieldSx}>
          {kinds.map((kind) => <MenuItem key={kind} value={kind}>{kindLabel(kind)}</MenuItem>)}
        </TextField>
        <Stack spacing={1.25} sx={{ pb: 1 }}>
          <Button variant="outlined" disabled={busy} sx={{ justifyContent: "flex-start", px: 1.75, py: 1.5, textAlign: "left" }} onClick={() => {
            const starter = data.builtins.find((row) => row.kind === createKind);
            if (starter) openTemplate({ ...starter, name: "" }, "edit", true);
          }}>
            <Box>
              <Typography sx={{ fontWeight: 600, fontSize: 13.5 }}>{t("nodemgt.tpl_start_base")}</Typography>
              <Typography color="text.secondary" sx={{ fontSize: 12 }}>{t("nodemgt.tpl_start_base_help")}</Typography>
            </Box>
          </Button>
          <Button component="label" variant="outlined" disabled={busy} sx={{ justifyContent: "flex-start", px: 1.75, py: 1.5, textAlign: "left" }}>
            <Box>
              <Typography sx={{ fontWeight: 600, fontSize: 13.5 }}>{t("nodemgt.tpl_upload")}</Typography>
              <Typography color="text.secondary" sx={{ fontSize: 12 }}>{t("nodemgt.tpl_import_help")}</Typography>
            </Box>
            <input hidden type="file" accept=".yaml,.yml,.lcf,.conf,.json" onChange={importFile} />
          </Button>
          <Button variant="outlined" disabled={busy} sx={{ justifyContent: "flex-start", px: 1.75, py: 1.5, textAlign: "left" }} onClick={() => openTemplate({ id: "", kind: createKind, name: "", content: "" }, "edit")}>
            <Box>
              <Typography sx={{ fontWeight: 600, fontSize: 13.5 }}>{t("nodemgt.tpl_paste")}</Typography>
              <Typography color="text.secondary" sx={{ fontSize: 12 }}>{t("nodemgt.tpl_paste_help")}</Typography>
            </Box>
          </Button>
        </Stack>
      </SettingsSheetDialog>

      <SettingsSheetDialog
        open={dialog === "edit" || dialog === "preview"}
        onClose={closeDialog}
        disableClose={busy || formWorking}
        maxWidth={1240}
        title={dialog === "preview" ? `${t("nodemgt.tpl_preview")} · ${draft.name}` : draft.id ? `${t("nodemgt.edit")} · ${draft.name}` : t("nodemgt.tpl_new")}
        headerAction={dialog === "edit" ? (
          <Stack direction="row" spacing={0.5}>
            <IconButton size="small" aria-label={t("nodemgt.tpl_download")} disabled={!draft.content || busy || formWorking || formPending} onClick={() => download(draft.content, filename(draft))}><Download size={18} /></IconButton>
            <IconButton size="small" aria-label={t("nodemgt.tpl_copy")} disabled={!draft.id || busy || formWorking || formPending} onClick={() => updateDraft({ ...draft, id: "", name: t("nodemgt.tpl_copy_name", { name: draft.name }) })}><Copy size={18} /></IconButton>
          </Stack>
        ) : undefined}
        actions={
          <SettingsSheetActions
            onCancel={closeDialog}
            cancelLabel={t(dialog === "edit" ? "cancel" : "common.close")}
            onConfirm={dialog === "preview"
              ? (preview && !busy ? () => download(preview.body, `preview.${extension(draft.kind)}`) : undefined)
              : () => void run(async () => {
                await call("admin:nodemgt.template.upsert", { ...draft, id: draft.id || undefined });
                await reload();
                if (filter !== "all") setFilter(draft.kind);
                setDialog(null);
                setPreview(null);
                toast.success(t("nodemgt.saved"));
              })}
            confirmLabel={dialog === "preview" ? t("nodemgt.tpl_download_config") : t("nodemgt.tpl_save_template")}
            confirmDisabled={dialog === "preview" ? !preview || busy : busy || formWorking || formPending || !draft.name.trim() || !draft.content.trim()}
          />
        }
      >
        {error ? <SettingsAlert severity="error">{error}</SettingsAlert> : null}
        {dialog === "edit" ? (
          <Stack direction={{ xs: "column", sm: "row" }} spacing={1.5} sx={{ alignItems: { sm: "center" } }}>
            <TextField size="small" label={t("nodemgt.tpl_name")} placeholder={t("nodemgt.tpl_name_hint")} value={draft.name} disabled={busy} fullWidth sx={settingsFieldSx} onChange={(e) => updateDraft({ ...draft, name: e.target.value })} />
            {draft.id ? <Typography color="text.secondary" sx={{ fontSize: 13, flexShrink: 0 }}>{kindLabel(draft.kind)}</Typography> : (
              <TextField select size="small" label={t("nodemgt.tpl_kind")} value={draft.kind} disabled={busy || formWorking || formPending} sx={{ ...settingsFieldSx, minWidth: 200 }} onChange={(event) => {
                const kind = event.target.value;
                updateDraft({ ...draft, kind });
                setPreviewClient(kind === "clash" ? "mihomo" : kind === "shadowrocket" ? "shadowrocket-config" : kind);
              }}>
                {kinds.map((kind) => <MenuItem key={kind} value={kind}>{kindLabel(kind)}</MenuItem>)}
              </TextField>
            )}
          </Stack>
        ) : (
          <Typography color="text.secondary" sx={{ fontSize: 13 }}>{t("nodemgt.tpl_compare_help")}</Typography>
        )}
        {dialog === "edit" && formSupported && (
          <ToggleButtonGroup
            exclusive
            size="small"
            value={editorMode}
            disabled={busy || formWorking || formPending}
            onChange={(_, value: "form" | "source" | null) => { if (value) setEditorMode(value); }}
            sx={{ alignSelf: "flex-start" }}
          >
            <ToggleButton value="form">{ruleTr.form}</ToggleButton>
            <ToggleButton value="source">{ruleTr.source}</ToggleButton>
          </ToggleButtonGroup>
        )}
        <Box sx={{ display: "grid", gridTemplateColumns: { xs: "minmax(0, 1fr)", md: dialog === "edit" && formSupported && editorMode === "form" ? "minmax(0, 1fr)" : "repeat(2, minmax(0, 1fr))" }, gap: 2.5, pb: 1 }}>
          <Stack spacing={1.5} sx={{ minWidth: 0 }}>
            <Typography sx={{ fontWeight: 600, fontSize: 13.5 }}>{t("nodemgt.tpl_content")}</Typography>
            {dialog === "edit" && formSupported && editorMode === "form" ? <RuleConfigEditor kind={draft.kind} content={draft.content} disabled={busy} onChange={content => updateDraft({ ...draft, content })} onPendingChange={setFormPending} onWorkingChange={setFormWorking} /> : dialog === "edit" ? (
              <TextField
                multiline
                minRows={15}
                maxRows={19}
                fullWidth
                value={draft.content}
                disabled={busy}
                onChange={(e) => updateDraft({ ...draft, content: e.target.value })}
                slotProps={{ htmlInput: { "aria-label": t("nodemgt.tpl_content"), spellCheck: false, style: { fontFamily: "var(--font-mono)", fontSize: 12.5, lineHeight: 1.7 } } }}
              />
            ) : (
              <Box component="pre" sx={codeSx}>{draft.content}</Box>
            )}
            {draft.kind === "sing-box" ? <Typography color="text.secondary" sx={{ fontSize: 12 }}>{t("nodemgt.tpl_marker_help")}</Typography> : null}
          </Stack>
          {dialog === "edit" && formSupported && editorMode === "form" ? (
            <Accordion
              disableGutters
              elevation={0}
              sx={{
                border: "1px solid",
                borderColor: "divider",
                borderRadius: "12px",
                bgcolor: "background.paper",
                overflow: "hidden",
                "&:before": { display: "none" },
              }}
            >
              <AccordionSummary expandIcon={<ArrowDown size={16} />}>{t("nodemgt.tpl_preview_result")}</AccordionSummary>
              <AccordionDetails>{previewResult}</AccordionDetails>
            </Accordion>
          ) : previewResult}
        </Box>
      </SettingsSheetDialog>

      <SettingsSheetDialog
        open={dialog === "bindings"}
        onClose={closeDialog}
        disableClose={busy}
        maxWidth={720}
        title={t("nodemgt.tpl_apply_title", { name: assignmentTemplate?.name })}
        actions={
          <SettingsSheetActions
            onCancel={closeDialog}
            left={
              <Button disabled={busy || !bindingReady || !assignmentClients.some((client) => Boolean(currentBinding(client)))} onClick={() => applyAssignment("")}>
                {t("nodemgt.tpl_restore_default")}
              </Button>
            }
            onConfirm={() => assignmentTemplate && applyAssignment(assignmentTemplate.id)}
            confirmLabel={t("nodemgt.tpl_apply_template")}
            confirmDisabled={busy || !bindingReady || assignmentClients.every((client) => currentBinding(client) === assignmentTemplate?.id)}
          />
        }
      >
        <Typography color="text.secondary" sx={{ fontSize: 13 }}>{t("nodemgt.tpl_apply_help")}</Typography>
        {error ? <SettingsAlert severity="error">{error}</SettingsAlert> : null}
        <TextField select size="small" label={t("nodemgt.tpl_scope")} value={scope} disabled={busy} onChange={(e) => { setScope(e.target.value); setScopeID(""); setError(""); }} sx={settingsFieldSx}>
          <MenuItem value="plan">{t("nodemgt.tpl_to_plan")}</MenuItem>
          <MenuItem value="subscription">{t("nodemgt.tpl_to_user")}</MenuItem>
        </TextField>
        <TextField select size="small" label={t(scope === "plan" ? "nodemgt.tpl_choose_plan" : "nodemgt.tpl_choose_user")} value={scopeID} disabled={busy} onChange={(e) => { setScopeID(e.target.value); setError(""); }} sx={settingsFieldSx}>
          <MenuItem value="">{t("nodemgt.tpl_choose")}</MenuItem>
          {scopes.map((row) => <MenuItem key={row.id} value={row.id}>{rowLabel(row)}</MenuItem>)}
        </TextField>
        {!scopes.length ? <SettingsAlert>{t(scope === "plan" ? "nodemgt.tpl_no_plans" : "nodemgt.tpl_no_users")}</SettingsAlert> : null}
        <Box>
          <Typography sx={{ fontWeight: 600, fontSize: 13.5, mb: 0.5 }}>{t("nodemgt.tpl_affected_clients")}</Typography>
          <Stack direction="row" useFlexGap sx={{ flexWrap: "wrap", gap: 0.5 }}>
            {TEMPLATE_CLIENTS.filter((client) => kindOf(client) === assignmentTemplate?.kind).map((client) => (
              <FormControlLabel
                key={client}
                label={clientLabel(client)}
                control={<Checkbox size="small" disabled={busy} checked={assignmentClients.includes(client)} onChange={(_, checked) => setAssignmentClients(checked ? [...assignmentClients, client] : assignmentClients.filter((value) => value !== client))} />}
              />
            ))}
          </Stack>
        </Box>
        {scopeID ? (
          <Stack spacing={1} sx={{ pb: 1 }}>
            <Typography sx={{ fontWeight: 600, fontSize: 13.5 }}>{t("nodemgt.tpl_current_settings")}</Typography>
            {assignmentClients.map((client) => {
              const current = data.templates.find((row) => row.id === currentBinding(client));
              return (
                <Stack key={client} direction={{ xs: "column", sm: "row" }} spacing={1} sx={{ p: 1.5, bgcolor: "var(--md-sys-color-surface-container-low, #F3F2F8)", borderRadius: "12px", justifyContent: "space-between" }}>
                  <Typography sx={{ fontSize: 13.5 }}>{clientLabel(client)}</Typography>
                  <Typography color="text.secondary" sx={{ fontSize: 13.5 }}>{current?.name || inheritedTemplate(client)}</Typography>
                </Stack>
              );
            })}
            {bindingReady ? (
              <SettingsAlert severity={assignmentClients.every((client) => currentBinding(client) === assignmentTemplate?.id) ? "success" : undefined}>
                {t(assignmentClients.every((client) => currentBinding(client) === assignmentTemplate?.id) ? "nodemgt.tpl_already_applied" : "nodemgt.tpl_apply_summary", {
                  name: assignmentTemplate?.name,
                  target: rowLabel(scopes.find((row) => row.id === scopeID) || { id: scopeID }),
                  clients: assignmentClients.map(clientLabel).join(", "),
                })}
              </SettingsAlert>
            ) : null}
          </Stack>
        ) : null}
      </SettingsSheetDialog>

      <SettingsSheetDialog
        open={Boolean(defaultTarget)}
        onClose={() => { if (!busy) { setDefaultTarget(null); setError(""); } }}
        disableClose={busy}
        title={t(defaultTarget && isDefault(defaultTarget) ? "nodemgt.tpl_unset_default" : "nodemgt.tpl_set_default")}
        actions={
          <SettingsSheetActions
            onCancel={() => { setDefaultTarget(null); setError(""); }}
            onConfirm={() => defaultTarget && setDefault(defaultTarget)}
            confirmLabel={t(defaultTarget && isDefault(defaultTarget) ? "nodemgt.tpl_confirm_unset" : "nodemgt.tpl_confirm_default")}
            confirmDisabled={busy}
          />
        }
      >
        <Typography>{t(defaultTarget && isDefault(defaultTarget) ? "nodemgt.tpl_unset_summary" : "nodemgt.tpl_default_summary", { name: defaultTarget?.name, clients: TEMPLATE_CLIENTS.filter((client) => kindOf(client) === defaultTarget?.kind).map(clientLabel).join(", ") })}</Typography>
        <Typography color="text.secondary" sx={{ fontSize: 13, pb: 1 }}>{t(defaultTarget && isDefault(defaultTarget) ? "nodemgt.tpl_unset_help" : "nodemgt.tpl_default_help")}</Typography>
        {error ? <SettingsAlert severity="error">{error}</SettingsAlert> : null}
      </SettingsSheetDialog>

      <SettingsSheetDialog
        open={Boolean(discardAction)}
        onClose={() => setDiscardAction(null)}
        title={t("nodemgt.tpl_unsaved_title")}
        actions={
          <SettingsSheetActions
            onCancel={() => setDiscardAction(null)}
            cancelLabel={t("nodemgt.tpl_keep_editing")}
            onConfirm={() => { discardAction?.(); setDiscardAction(null); }}
            confirmLabel={t("nodemgt.tpl_discard")}
            confirmColor="error"
          />
        }
      >
        <Typography sx={{ pb: 1 }}>{t("nodemgt.tpl_unsaved_help")}</Typography>
      </SettingsSheetDialog>

      <SettingsSheetDialog
        open={Boolean(deleteTarget)}
        onClose={() => { if (!busy) { setDeleteTarget(null); setError(""); } }}
        disableClose={busy}
        title={t("nodemgt.delete")}
        actions={
          <SettingsSheetActions
            onCancel={() => { setDeleteTarget(null); setError(""); }}
            onConfirm={() => deleteTarget && void run(async () => {
              await call("admin:nodemgt.template.delete", { id: deleteTarget.id });
              await reload();
              setDeleteTarget(null);
            })}
            confirmLabel={t("nodemgt.delete")}
            confirmColor="error"
            confirmDisabled={busy}
          />
        }
      >
        <Typography sx={{ pb: 1 }}>{t("nodemgt.tpl_delete_confirm", { name: deleteTarget?.name })}</Typography>
        {error ? <SettingsAlert severity="error">{error}</SettingsAlert> : null}
      </SettingsSheetDialog>
    </>
  );
}
