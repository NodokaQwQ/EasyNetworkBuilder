export type ClientRuleSet = { id: string; name: string; behavior: string; entries: string[]; source_url?: string; revision?: number };
export type RuleProvider = { name: string; type: string; behavior: string; format: string; url: string; interval: number; rule_set_id: string };
export type RuleConfig = { settings: Record<string, unknown>; rules: string[]; providers: RuleProvider[]; policies: string[] };
export type RuleChange = { settings?: Record<string, unknown>; rules?: string[]; provider?: RuleProvider; delete_provider?: string };
export type RuleDraft = { type: string; value: string; policy: string; noResolve: boolean };

export const RULE_TYPES = ["DOMAIN", "DOMAIN-SUFFIX", "DOMAIN-KEYWORD", "IP-CIDR", "IP-CIDR6", "GEOIP", "GEOSITE", "IP-ASN", "DST-PORT", "SRC-IP-CIDR", "RULE-SET", "MATCH"];
export const GEO_REGIONS = ["LAN", "CN", "HK", "TW", "MO", "JP", "SG", "MY", "KR", "US", "CA", "GB", "DE", "FR", "NL", "AU", "RU", "IN"];
export const SITE_CATEGORIES = ["cn", "geolocation-cn", "geolocation-!cn", "private", "apple", "google", "microsoft", "telegram", "youtube", "netflix", "spotify", "github", "category-ads-all"];

export const ONLINE_RULE_PRESETS = [
  { name: "Loyalsoldier · private", kind: "clash", behavior: "domain", format: "yaml", url: "https://raw.githubusercontent.com/Loyalsoldier/clash-rules/release/private.txt" },
  { name: "Loyalsoldier · reject", kind: "clash", behavior: "domain", format: "yaml", url: "https://raw.githubusercontent.com/Loyalsoldier/clash-rules/release/reject.txt" },
  { name: "Loyalsoldier · direct", kind: "clash", behavior: "domain", format: "yaml", url: "https://raw.githubusercontent.com/Loyalsoldier/clash-rules/release/direct.txt" },
  { name: "Loyalsoldier · proxy", kind: "clash", behavior: "domain", format: "yaml", url: "https://raw.githubusercontent.com/Loyalsoldier/clash-rules/release/proxy.txt" },
  { name: "Loyalsoldier · cncidr", kind: "clash", behavior: "ipcidr", format: "yaml", url: "https://raw.githubusercontent.com/Loyalsoldier/clash-rules/release/cncidr.txt" },
  { name: "blackmatrix7 · Telegram", kind: "shadowrocket", behavior: "classical", format: "text", url: "https://raw.githubusercontent.com/blackmatrix7/ios_rule_script/master/rule/Shadowrocket/Telegram/Telegram.list" },
  { name: "blackmatrix7 · Apple", kind: "shadowrocket", behavior: "classical", format: "text", url: "https://raw.githubusercontent.com/blackmatrix7/ios_rule_script/master/rule/Shadowrocket/Apple/Apple.list" },
  { name: "blackmatrix7 · Advertising", kind: "shadowrocket", behavior: "classical", format: "text", url: "https://raw.githubusercontent.com/blackmatrix7/ios_rule_script/master/rule/Shadowrocket/Advertising/Advertising.list" },
];

export function parseFormRule(raw: string, kind: string): RuleDraft | null {
  const parts = raw.split(",").map(s => s.trim());
  const type = parts[0];
  if (type === "MATCH" || type === "FINAL") return parts.length === 2 ? { type: "MATCH", value: "", policy: parts[1], noResolve: false } : null;
  if (!RULE_TYPES.includes(type) || (kind === "shadowrocket" && type === "GEOSITE") || parts.length < 3 || parts.length > 4 || (parts.length === 4 && parts[3] !== "no-resolve")) return null;
  return { type, value: parts[1], policy: parts[2], noResolve: parts.length === 4 };
}

export function buildFormRule(draft: RuleDraft, kind: string): string {
  let value = draft.value.trim();
  const policy = draft.policy.trim();
  if (!RULE_TYPES.includes(draft.type) || !policy || /[,\r\n]/.test(policy) || /[,\r\n]/.test(value) || (draft.type !== "MATCH" && !value) || (kind === "shadowrocket" && draft.type === "GEOSITE")) throw Error("invalid rule fields");
  if (draft.type === "MATCH") return `${kind === "shadowrocket" ? "FINAL" : "MATCH"},${policy}`;
  if (["IP-CIDR", "IP-CIDR6", "SRC-IP-CIDR"].includes(draft.type)) {
    const [address, prefix] = value.split("/");
    const ipv6 = address.includes(":");
    if (value.split("/").length > 2) throw Error("invalid CIDR");
    if (ipv6) { if (!/^[\da-f:]+$/i.test(address)) throw Error("invalid IPv6"); new URL(`http://[${address}]/`); }
    else if (address.split(".").length !== 4 || address.split(".").some(s => !/^\d{1,3}$/.test(s) || Number(s) > 255)) throw Error("invalid IPv4");
    const bits = ipv6 ? 128 : 32;
    if (prefix !== undefined && (!/^\d+$/.test(prefix) || Number(prefix) > bits)) throw Error("invalid prefix");
    if ((draft.type === "IP-CIDR" && ipv6) || (draft.type === "IP-CIDR6" && !ipv6)) throw Error("IP family mismatch");
    value = `${address}/${prefix ?? bits}`;
  }
  const canNoResolve = /^(IP-|SRC-IP-|GEOIP$)/.test(draft.type);
  return `${draft.type},${value},${policy}${draft.noResolve && canNoResolve ? ",no-resolve" : ""}`;
}

export function appendBeforeFinal(rules: string[], rule: string): string[] {
  const index = rules.findIndex(s => /^(MATCH|FINAL),/.test(s.trim()));
  const next = [...rules]; next.splice(index < 0 ? next.length : index, 0, rule); return next;
}

export function mergeRuleEntries(current: string, imported: string[]): string {
  return [...new Set([...current.split(/\r?\n/), ...imported].map(s => s.trim()).filter(Boolean))].join("\n");
}
