export function parseXHTTPExtra(raw: string): Record<string, unknown> {
  try {
    const value: unknown = JSON.parse(raw.trim() || "{}");
    if (!value || Array.isArray(value) || typeof value !== "object") throw new Error();
    for (const key of ["host", "path", "mode", "extra"]) {
      if (Object.hasOwn(value, key)) throw new Error();
    }
    return value as Record<string, unknown>;
  } catch {
    throw new Error("invalid xhttp_extra JSON object");
  }
}

export function xhttpExtraFormValue(value: unknown): string {
  if (typeof value === "string") return value;
  return value && typeof value === "object" && !Array.isArray(value) ? JSON.stringify(value, null, 2) : "";
}

export function updateXHTTPExtra(raw: string, key: string, value: unknown): string {
  return updateXHTTPField(raw, [key], value);
}

export type XHTTPField = {
  path: readonly string[];
  kind?: "integer" | "boolean";
  options?: readonly string[];
  placeholder?: string;
};

const field = (key: string, config: Omit<XHTTPField, "path"> = {}): XHTTPField => ({ path: [key], ...config });
const nested = (parent: string, keys: string[], kind?: "integer"): XHTTPField[] =>
  keys.map((key) => ({ path: [parent, key], kind }));

// Keep ranges as strings: Xray accepts both a single integer and "from-to".
export const XHTTP_FIELD_GROUPS = [
  { key: "padding", fields: [
    field("xPaddingBytes", { placeholder: "100-1000" }),
    field("xPaddingObfsMode", { kind: "boolean" }),
    field("xPaddingKey", { placeholder: "x_padding" }),
    field("xPaddingHeader", { placeholder: "X-Padding" }),
    field("xPaddingPlacement", { options: ["cookie", "header", "query", "queryInHeader"] }),
    field("xPaddingMethod", { options: ["repeat-x", "tokenish"] }),
  ] },
  { key: "request", fields: [
    field("noGRPCHeader", { kind: "boolean" }), field("noSSEHeader", { kind: "boolean" }),
    field("uplinkHTTPMethod", { placeholder: "POST" }),
    field("sessionIDPlacement", { options: ["path", "cookie", "header", "query"] }),
    field("sessionIDKey"), field("sessionIDTable"), field("sessionIDLength"),
    field("seqPlacement", { options: ["path", "cookie", "header", "query"] }), field("seqKey"),
    field("uplinkDataPlacement", { options: ["auto", "body", "cookie", "header"] }),
    field("uplinkDataKey"), field("uplinkChunkSize"),
  ] },
  { key: "limits", fields: [
    field("scMaxEachPostBytes"), field("scMinPostsIntervalMs"),
    field("scMaxBufferedPosts", { kind: "integer" }), field("scStreamUpServerSecs"),
    field("serverMaxHeaderBytes", { kind: "integer" }),
  ] },
  { key: "xmux", fields: [
    ...nested("xmux", ["maxConcurrency", "maxConnections", "cMaxReuseTimes", "hMaxRequestTimes", "hMaxReusableSecs"]),
    ...nested("xmux", ["hKeepAlivePeriod"], "integer"),
  ] },
  { key: "download", fields: [
    ...nested("downloadSettings", ["address"]), ...nested("downloadSettings", ["port"], "integer"),
    { path: ["downloadSettings", "network"], options: ["xhttp"] },
    { path: ["downloadSettings", "security"], options: ["none", "tls", "reality"] },
    ...["serverName", "fingerprint"].map((key) => ({ path: ["downloadSettings", "tlsSettings", key] })),
    ...["serverName", "fingerprint", "publicKey", "shortId", "spiderX"].map((key) => ({ path: ["downloadSettings", "realitySettings", key] })),
    ...["host", "path"].map((key) => ({ path: ["downloadSettings", "xhttpSettings", key] })),
    { path: ["downloadSettings", "xhttpSettings", "mode"], options: ["auto", "packet-up", "stream-up", "stream-one"] },
  ] },
  { key: "h2", fields: [
    ...nested("h2Params", ["MaxConcurrentStreams", "MaxDecoderHeaderTableSize", "MaxEncoderHeaderTableSize", "MaxReadFrameSize", "MaxReceiveBufferPerConnection", "MaxReceiveBufferPerStream", "SendPingTimeout", "PingTimeout", "WriteByteTimeout"], "integer"),
    { path: ["h2Params", "StrictMaxConcurrentRequests"], kind: "boolean" as const },
    { path: ["h2Params", "PermitProhibitedCipherSuites"], kind: "boolean" as const },
  ] },
] satisfies { key: string; fields: XHTTPField[] }[];

export function xhttpFieldValue(extra: Record<string, unknown>, path: readonly string[]): unknown {
  let value: unknown = extra;
  for (const key of path) {
    if (!value || typeof value !== "object" || Array.isArray(value)) return undefined;
    value = (value as Record<string, unknown>)[key];
  }
  return value;
}

export function updateXHTTPField(raw: string, path: readonly string[], value: unknown): string {
  if (!path.length) throw new Error("XHTTP field path required");
  const extra = parseXHTTPExtra(raw);
  const update = (object: Record<string, unknown>, index: number) => {
    const key = path[index];
    if (index === path.length - 1) {
      if (value === "" || value === undefined) delete object[key];
      else object[key] = value;
      return;
    }
    const current = object[key];
    const child = current && typeof current === "object" && !Array.isArray(current)
      ? current as Record<string, unknown> : {};
    update(child, index + 1);
    if (Object.keys(child).length) object[key] = child;
    else delete object[key];
  };
  update(extra, 0);
  return Object.keys(extra).length ? JSON.stringify(extra, null, 2) : "";
}

export function xhttpInputValue(field: XHTTPField, input: string): unknown {
  if (input.trim() === "") return undefined;
  if (field.kind === "boolean") return input === "true";
  if (field.kind === "integer" && /^-?\d+$/.test(input) && Number.isSafeInteger(Number(input))) return Number(input);
  return input;
}
