import { useState, type ReactNode } from "react";
import { Accordion, AccordionDetails, AccordionSummary, Box, Button, MenuItem, TextField, Typography } from "@mui/material";
import { useTranslation } from "react-i18next";
import { Trash } from "../../../components/admin/muiIcons";
import { SettingsAlert, settingsFieldSx } from "../../../components/admin/SettingsChrome";
import { MD3_FONT_MONO } from "../../../theme/md3Tokens";
import { materialSymbol } from "../../../theme/MaterialSymbol";
import { parseXHTTPExtra, updateXHTTPField, xhttpFieldValue, xhttpInputValue, XHTTP_FIELD_GROUPS, type XHTTPField } from "./xhttp";

const gridSx = { display: "grid", gap: 2, gridTemplateColumns: { xs: "minmax(0, 1fr)", sm: "repeat(2, minmax(0, 1fr))" } };
const ExpandMore = materialSymbol("ExpandMore");
const AddIcon = materialSymbol("Add");

export default function XHTTPFields({ value, onChange }: { value: string; onChange: (value: string) => void }) {
  const { t } = useTranslation();
  const [headerName, setHeaderName] = useState("");
  const [headerValue, setHeaderValue] = useState("");
  let extra: Record<string, unknown> = {};
  let invalid = false;
  try {
    extra = parseXHTTPExtra(value);
  } catch {
    invalid = true;
  }
  const update = (path: readonly string[], next: unknown) => onChange(updateXHTTPField(value, path, next));
  const headers = extra.headers && typeof extra.headers === "object" && !Array.isArray(extra.headers)
    ? extra.headers as Record<string, unknown> : {};
  const headerConflict = Object.keys(headers).some((name) => name.toLowerCase() === headerName.trim().toLowerCase());
  const renderField = (field: XHTTPField) => {
    const current = xhttpFieldValue(extra, field.path);
    const options = field.kind === "boolean" ? ["true", "false"] : field.options;
    const text = String(current ?? "");
    const numberError = field.kind === "integer" && text !== "" && (typeof current !== "number" || !Number.isSafeInteger(current));
    return (
      <TextField key={field.path.join(".")} label={field.path.join(".")} size="small" fullWidth
        select={Boolean(options)} disabled={invalid} value={text} sx={{ ...settingsFieldSx, minWidth: 0 }}
        placeholder={field.placeholder || t("nodemgt.xhttp_core_default")}
        onChange={(event) => update(field.path, xhttpInputValue(field, event.target.value))}
        error={numberError} helperText={numberError ? t("nodemgt.xhttp_integer_invalid") : undefined}
        slotProps={{ inputLabel: { shrink: true }, htmlInput: { spellCheck: false }, select: { displayEmpty: true } }}>
        {options ? [
          <MenuItem key="default" value="">{t("nodemgt.xhttp_core_default")}</MenuItem>,
          // Preserve imported future enum values rather than silently replacing them.
          ...[...new Set([...options, ...(text ? [text] : [])])].map((option) => (
            <MenuItem key={option} value={option}>
              {field.kind === "boolean" ? t(option === "true" ? "nodemgt.xhttp_on" : "nodemgt.xhttp_off") : option}
            </MenuItem>
          )),
        ] : null}
      </TextField>
    );
  };
  const section = (key: string, children: ReactNode) => (
    <Accordion key={key} disableGutters elevation={0} sx={{ bgcolor: "background.paper", "&:before": { display: "none" }, border: "1px solid", borderColor: "divider", borderRadius: "12px !important", overflow: "hidden" }}>
      <AccordionSummary expandIcon={<ExpandMore sx={{ fontSize: 18 }} />} sx={{ px: 2 }}>
        <Typography variant="subtitle2" sx={{ fontWeight: 600 }}>{t(`nodemgt.xhttp_group_${key}`)}</Typography>
      </AccordionSummary>
      <AccordionDetails sx={{ px: 2, pb: 2 }}>{children}</AccordionDetails>
    </Accordion>
  );
  return (
    <Box sx={{ display: "grid", gap: 2, minWidth: 0 }}>
      <SettingsAlert severity="info">{t("nodemgt.xhttp_form_help")}</SettingsAlert>
      <Box sx={{ display: "grid", gap: 2, p: 2, borderRadius: "12px", border: "1px solid", borderColor: "divider", bgcolor: "background.paper" }}>
        <Typography variant="subtitle2" sx={{ fontWeight: 600 }}>{t("nodemgt.xhttp_group_padding")}</Typography>
        <Box sx={gridSx}>{XHTTP_FIELD_GROUPS[0].fields.map(renderField)}</Box>
      </Box>
      {XHTTP_FIELD_GROUPS.slice(1).map((group) => section(group.key, (
        <>
          {group.key === "xmux" || group.key === "h2" || group.key === "request" ? (
            <Typography variant="body2" color="text.secondary" sx={{ mb: 2 }}>{t(`nodemgt.xhttp_${group.key}_help`)}</Typography>
          ) : null}
          <Box sx={gridSx}>{group.fields.map(renderField)}</Box>
        </>
      )))}
      {section("headers", (
        <Box sx={{ display: "grid", gap: 2 }}>
          <Typography variant="body2" color="text.secondary">{t("nodemgt.xhttp_headers_help")}</Typography>
          {Object.entries(headers).map(([name, content]) => (
            <Box key={name} sx={{ display: "flex", gap: 1, alignItems: "center" }}>
              <TextField size="small" fullWidth label={name} value={String(content)} disabled={invalid} sx={{ ...settingsFieldSx, "& input": { fontFamily: MD3_FONT_MONO, fontSize: 13 } }}
                onChange={(event) => update(["headers", name], event.target.value)} />
              <Button size="small" color="error" aria-label={t("nodemgt.xhttp_remove_header", { name })} disabled={invalid} onClick={() => update(["headers", name], undefined)} sx={{ minWidth: 40, flexShrink: 0 }}><Trash size={18} /></Button>
            </Box>
          ))}
          <Box sx={gridSx}>
            <TextField size="small" label={t("nodemgt.xhttp_header_name")} value={headerName} sx={{ ...settingsFieldSx, "& input": { fontFamily: MD3_FONT_MONO, fontSize: 13 } }} onChange={(event) => setHeaderName(event.target.value)} />
            <TextField size="small" label={t("nodemgt.xhttp_header_value")} value={headerValue} sx={{ ...settingsFieldSx, "& input": { fontFamily: MD3_FONT_MONO, fontSize: 13 } }} onChange={(event) => setHeaderValue(event.target.value)} />
          </Box>
          <Button size="small" variant="outlined" startIcon={<AddIcon />} sx={{ justifySelf: "start" }} disabled={invalid || !headerName.trim() || !headerValue.trim() || /^host$/i.test(headerName.trim()) || headerConflict}
            onClick={() => {
              update(["headers", headerName.trim()], headerValue);
              setHeaderName("");
              setHeaderValue("");
            }}>{t("nodemgt.xhttp_add_header")}</Button>
        </Box>
      ))}
      {section("json", (
        <TextField label={t("nodemgt.xhttp_extra")} size="small" fullWidth multiline minRows={5}
          value={value} onChange={(event) => onChange(event.target.value)} error={invalid}
          helperText={invalid ? t("nodemgt.xhttp_extra_invalid") : t("nodemgt.xhttp_extra_json_help")}
          slotProps={{ htmlInput: { spellCheck: false }, input: { sx: { fontFamily: MD3_FONT_MONO, fontSize: 13, lineHeight: 1.65 } } }} />
      ))}
      {invalid ? <SettingsAlert severity="error">{t("nodemgt.xhttp_extra_invalid")}</SettingsAlert> : null}
    </Box>
  );
}
