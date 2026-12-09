import { useState } from "react";
import { Box, Button, MenuItem, TextField, Typography } from "@mui/material";
import { useTranslation } from "react-i18next";
import { Trash } from "../../../components/admin/muiIcons";
import { SettingsAlert, settingsFieldSx } from "../../../components/admin/SettingsChrome";
import { MD3_FONT_MONO } from "../../../theme/md3Tokens";
import { materialSymbol } from "../../../theme/MaterialSymbol";
import { fallbackDirections, fallbackLimitKeys, parseWSHeaders } from "./protocolOptions";

type Props = { form: Record<string, string>; onChange: (patch: Record<string, string>) => void; outbound?: boolean; section: "protocol" | "ws" | "security" };
const grid = { display: "grid", gap: 2, gridTemplateColumns: { xs: "minmax(0,1fr)", sm: "repeat(2,minmax(0,1fr))" } };
const sectionSurfaceSx = {
  display: "grid",
  gap: 1.5,
  p: 2,
  borderRadius: "12px",
  border: "1px solid",
  borderColor: "divider",
  bgcolor: "background.paper",
} as const;
const AddIcon = materialSymbol("Add");

export default function ProtocolOptionFields({ form, onChange, outbound = false, section }: Props) {
  const { t } = useTranslation();
  const [name, setName] = useState("");
  const [content, setContent] = useState("");
  const field = (key: string, label = key, options?: string[], multiline = false) => (
    <TextField key={key} size="small" fullWidth label={label} value={form[key] || ""} select={Boolean(options)}
      onChange={(event) => onChange({ [key]: event.target.value })} multiline={multiline} minRows={multiline ? 5 : undefined}
      placeholder={t("nodemgt.xhttp_core_default")} sx={{ ...settingsFieldSx, minWidth: 0, ...(multiline ? { "& textarea": { fontFamily: MD3_FONT_MONO, fontSize: 13, lineHeight: 1.65 } } : undefined) }}
      slotProps={{ inputLabel: { shrink: true }, select: { displayEmpty: true }, ...(multiline ? { htmlInput: { spellCheck: false } } : undefined) }}>
      {options ? [<MenuItem key="default" value="">{t("nodemgt.xhttp_core_default")}</MenuItem>, ...options.map((v) => <MenuItem key={v} value={v}>{v}</MenuItem>)] : null}
    </TextField>
  );
  const tri = (key: string, label: string) => field(key, label, ["true", "false"]);
  const help = (key: string) => <SettingsAlert severity="info">{t(`nodemgt.${key}`)}</SettingsAlert>;
  if (section === "protocol") {
    if (form.protocol === "anytls") return <Box sx={sectionSurfaceSx}>
      {help(outbound ? "advanced_anytls_client_help" : "advanced_anytls_padding_help")}
      {outbound ? <Box sx={grid}>
        {field("idle_session_check_interval", t("nodemgt.advanced_session_check"))}
        {field("idle_session_timeout", t("nodemgt.advanced_session_timeout"))}
        {field("min_idle_session", t("nodemgt.advanced_min_sessions"))}
      </Box> : field("padding_scheme", "padding_scheme", undefined, true)}
    </Box>;
    if (form.protocol === "tuic") return <Box sx={sectionSurfaceSx}>
      {help("advanced_tuic_help")}
      <Box sx={grid}>
        {field("congestion_control", "congestion_control", ["cubic", "new_reno", "bbr"])}
        {field("heartbeat", t("nodemgt.advanced_heartbeat"))}
        {outbound ? <>{field("udp_relay_mode", "udp_relay_mode", ["native", "quic"])}{tri("udp_over_stream", "udp_over_stream")}</> : field("auth_timeout", t("nodemgt.advanced_auth_timeout"))}
      </Box>
    </Box>;
    return null;
  }
  if (section === "ws") {
    let headers: Record<string, string> = {};
    try { headers = parseWSHeaders(form.ws_headers || "{}"); } catch { /* Save validation reports malformed imports. */ }
    const updateHeaders = (next: Record<string, string>) => onChange({ ws_headers: Object.keys(next).length ? JSON.stringify(next) : "" });
    const conflict = Object.keys(headers).some((key) => key.toLowerCase() === name.trim().toLowerCase());
    const validName = /^[!#$%&'*+.^_`|~0-9A-Za-z-]+$/.test(name.trim()) && !/^host$/i.test(name.trim());
    return <Box sx={{ display: "grid", gap: 2 }}>
      {help("advanced_ws_help")}
      <Box sx={sectionSurfaceSx}>
        <Box sx={grid}>
          {field("ws_max_early_data", t("nodemgt.advanced_early_data"))}
          {form.core === "sing-box" ? field("ws_early_data_header_name", "early_data_header_name") : field("ws_heartbeat_period", t("nodemgt.advanced_ws_heartbeat"))}
        </Box>
      </Box>
      <Box sx={sectionSurfaceSx}>
        <Typography variant="subtitle2" sx={{ fontWeight: 600 }}>{t("nodemgt.advanced_ws_headers")}</Typography>
        {Object.entries(headers).map(([key, value]) => <Box key={key} sx={{ display: "flex", gap: 1, alignItems: "center" }}>
          <TextField size="small" fullWidth label={key} value={value} sx={{ ...settingsFieldSx, "& input": { fontFamily: MD3_FONT_MONO, fontSize: 13 } }} onChange={(e) => updateHeaders({ ...headers, [key]: e.target.value })} />
          <Button size="small" color="error" aria-label={t("nodemgt.advanced_remove")} onClick={() => { const next = { ...headers }; delete next[key]; updateHeaders(next); }} sx={{ minWidth: 40, flexShrink: 0 }}><Trash size={18} /></Button>
        </Box>)}
        <Box sx={grid}>
          <TextField label={t("nodemgt.xhttp_header_name")} size="small" value={name} onChange={(e) => setName(e.target.value)} sx={{ ...settingsFieldSx, "& input": { fontFamily: MD3_FONT_MONO, fontSize: 13 } }} />
          <TextField label={t("nodemgt.xhttp_header_value")} size="small" value={content} onChange={(e) => setContent(e.target.value)} sx={{ ...settingsFieldSx, "& input": { fontFamily: MD3_FONT_MONO, fontSize: 13 } }} />
        </Box>
        <Button size="small" variant="outlined" startIcon={<AddIcon />} sx={{ justifySelf: "start" }} disabled={!validName || conflict || /[\r\n\0]/.test(content)} onClick={() => { updateHeaders({ ...headers, [name.trim()]: content }); setName(""); setContent(""); }}>{t("nodemgt.xhttp_add_header")}</Button>
      </Box>
    </Box>;
  }
  if (form.security === "tls") return <Box sx={sectionSurfaceSx}>
    {help("advanced_tls_help")}
    <Box sx={grid}>
      {field("tls_min_version", t("nodemgt.advanced_tls_min"), ["1.0", "1.1", "1.2", "1.3"])}
      {field("tls_max_version", t("nodemgt.advanced_tls_max"), ["1.0", "1.1", "1.2", "1.3"])}
      {form.core === "xray" ? <>{!outbound ? tri("tls_reject_unknown_sni", "rejectUnknownSni") : null}{tri("tls_session_resumption", "enableSessionResumption")}</> : null}
    </Box>
  </Box>;
  if (form.security === "reality" && !outbound) return <Box sx={{ display: "grid", gap: 2 }}>
    {help("advanced_reality_help")}
    <Box sx={sectionSurfaceSx}>
      {field("reality_max_time_diff", t("nodemgt.advanced_reality_time"))}
    </Box>
    {form.core === "xray" ? fallbackDirections.map((direction) => <Box key={direction} sx={sectionSurfaceSx}>
      <Typography variant="subtitle2" sx={{ fontWeight: 600 }}>{t(`nodemgt.advanced_fallback_${direction}`)}</Typography>
      <Box sx={grid}>{fallbackLimitKeys.map((key) => field(`reality_limit_fallback_${direction}_${key}`, key === "afterBytes" ? `${key} (bytes)` : `${key} (bytes/s)`))}</Box>
    </Box>) : null}
  </Box>;
  return null;
}
