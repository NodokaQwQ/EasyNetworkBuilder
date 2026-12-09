export const protocolOptionKeys = [
  "padding_scheme", "idle_session_check_interval", "idle_session_timeout", "min_idle_session",
  "congestion_control", "heartbeat", "auth_timeout", "udp_relay_mode", "udp_over_stream",
  "ws_headers", "ws_max_early_data", "ws_early_data_header_name", "ws_heartbeat_period",
  "tls_min_version", "tls_max_version", "tls_reject_unknown_sni", "tls_session_resumption", "reality_max_time_diff",
] as const;
export const fallbackDirections = ["upload", "download"] as const;
export const fallbackLimitKeys = ["afterBytes", "bytesPerSec", "burstBytesPerSec"] as const;
const boolKeys = new Set(["udp_over_stream", "tls_reject_unknown_sni", "tls_session_resumption"]);
const intKeys = new Set(["min_idle_session", "ws_max_early_data", "ws_heartbeat_period", "reality_max_time_diff"]);

export function protocolOptionsForm(row?: Record<string, unknown>): Record<string, string> {
  const form: Record<string, string> = {};
  for (const key of protocolOptionKeys) {
    const value = row?.[key];
    form[key] = value == null ? "" : key === "ws_headers" ? JSON.stringify(value) : String(value);
  }
  for (const direction of fallbackDirections) {
    const limit = row?.[`reality_limit_fallback_${direction}`] as Record<string, unknown> | undefined;
    for (const key of fallbackLimitKeys) form[`reality_limit_fallback_${direction}_${key}`] = String(limit?.[key] ?? "");
  }
  return form;
}

function integer(key: string, value: string) {
  if (!/^\d+$/.test(value) || !Number.isSafeInteger(Number(value))) throw new Error(`Invalid ${key}: non-negative integer required`);
  return Number(value);
}

export function parseWSHeaders(raw: string): Record<string, string> {
  const value: unknown = JSON.parse(raw.trim() || "{}");
  if (!value || typeof value !== "object" || Array.isArray(value)) throw new Error("Invalid ws_headers");
  const seen = new Set<string>();
  for (const [name, content] of Object.entries(value)) {
    const lower = name.toLowerCase();
    if (!/^[!#$%&'*+.^_`|~0-9A-Za-z-]+$/.test(name) || lower === "host" || seen.has(lower) || typeof content !== "string" || /[\r\n\0]/.test(content)) throw new Error("Invalid or duplicate WebSocket header; set Host in the Host field");
    seen.add(lower);
  }
  return value as Record<string, string>;
}

// Direction and core filtering also clears stale options after changing protocol.
export function protocolOptionsBody(form: Record<string, string>, outbound: boolean): Record<string, unknown> {
  const body: Record<string, unknown> = {};
  const put = (key: string) => {
    const value = form[key]?.trim();
    if (!value) return;
    body[key] = boolKeys.has(key) ? value === "true" : intKeys.has(key) ? integer(key, value) : value;
  };
  if (form.protocol === "anytls") {
    if (outbound) ["idle_session_check_interval", "idle_session_timeout", "min_idle_session"].forEach(put);
    else put("padding_scheme");
  }
  if (form.protocol === "tuic") {
    ["congestion_control", "heartbeat", ...(outbound ? ["udp_relay_mode", "udp_over_stream"] : ["auth_timeout"])].forEach(put);
  }
  if (form.transport === "ws") {
    if (form.ws_headers?.trim()) {
      const headers = parseWSHeaders(form.ws_headers);
      if (Object.keys(headers).length) body.ws_headers = headers;
    }
    put("ws_max_early_data");
    if (form.core === "sing-box") put("ws_early_data_header_name");
    else put("ws_heartbeat_period");
  }
  if (form.security === "tls") {
    ["tls_min_version", "tls_max_version"].forEach(put);
    if (form.core === "xray") {
      put("tls_session_resumption");
      if (!outbound) put("tls_reject_unknown_sni");
    }
  }
  if (form.security === "reality" && !outbound) {
    put("reality_max_time_diff");
    if (form.core === "xray") for (const direction of fallbackDirections) {
      const limit: Record<string, number> = {};
      for (const key of fallbackLimitKeys) {
        const name = `reality_limit_fallback_${direction}_${key}`;
        const value = form[name]?.trim();
        if (value) limit[key] = integer(name, value);
      }
      if (Object.keys(limit).length) body[`reality_limit_fallback_${direction}`] = limit;
    }
  }
  return body;
}

export function clientOptionsFromInbound(row: Record<string, unknown>) {
  const form = protocolOptionsForm(row);
  form.padding_scheme = "";
  form.auth_timeout = "";
  form.tls_reject_unknown_sni = "";
  form.reality_max_time_diff = "";
  for (const key of Object.keys(form)) if (key.startsWith("reality_limit_fallback_")) form[key] = "";
  return form;
}

export function importedProtocolOptions(fields: Record<string, unknown>) {
  const form = protocolOptionsForm();
  for (const key of protocolOptionKeys) if (typeof fields[key] === "string") form[key] = fields[key] as string;
  return form;
}
