import assert from "node:assert/strict";
import test from "node:test";
import { parseXHTTPExtra, updateXHTTPExtra, xhttpExtraFormValue } from "../src/pages/admin/nodemgt/xhttp.ts";
import { parseShareLink } from "../src/pages/admin/nodemgt/shareLink.ts";
import { outboundFieldsFromInbound } from "../src/pages/admin/nodemgt/inboundToOutbound.ts";
import { readFileSync } from "node:fs";
import { updateXHTTPField, xhttpFieldValue, xhttpInputValue, XHTTP_FIELD_GROUPS, type XHTTPField } from "../src/pages/admin/nodemgt/xhttp.ts";

test("graphical XHTTP fields start empty and clearing removes only the edited override", () => {
  const fields: XHTTPField[] = XHTTP_FIELD_GROUPS.flatMap((group) => group.fields);
  for (const field of fields) {
    assert.equal(xhttpFieldValue({}, field.path), undefined, field.path.join("."));
    assert.equal(updateXHTTPField("", field.path, xhttpInputValue(field, "")), "");
    assert.equal(updateXHTTPField("", field.path, xhttpInputValue(field, "  ")), "");
  }
  let raw = JSON.stringify({ futureOption: { keep: true }, xmux: { maxConnections: "3-5", hMaxReusableSecs: "100-200" } });
  raw = updateXHTTPField(raw, ["xmux", "maxConnections"], "");
  assert.deepEqual(parseXHTTPExtra(raw), { futureOption: { keep: true }, xmux: { hMaxReusableSecs: "100-200" } });
  raw = updateXHTTPField(raw, ["xmux", "hMaxReusableSecs"], undefined);
  assert.deepEqual(parseXHTTPExtra(raw), { futureOption: { keep: true } });
});

test("XHTTP boolean fields distinguish default, true and explicit false; integers retain zero", () => {
  const boolean: XHTTPField = { path: ["noSSEHeader"], kind: "boolean" };
  assert.equal(xhttpInputValue(boolean, ""), undefined);
  assert.equal(xhttpInputValue(boolean, "true"), true);
  assert.equal(xhttpInputValue(boolean, "false"), false);
  const integer: XHTTPField = { path: ["scMaxBufferedPosts"], kind: "integer" };
  assert.equal(xhttpInputValue(integer, "0"), 0);
  assert.equal(xhttpInputValue(integer, "30"), 30);
  assert.equal(xhttpInputValue(integer, "1.5"), "1.5");
  assert.equal(xhttpInputValue(integer, "-"), "-");
  assert.deepEqual(parseXHTTPExtra(updateXHTTPField("", boolean.path, false)), { noSSEHeader: false });
  assert.deepEqual(parseXHTTPExtra(updateXHTTPField("", integer.path, 0)), { scMaxBufferedPosts: 0 });
  assert.equal(updateXHTTPField('{"noSSEHeader":false}', boolean.path, undefined), "");
});

test("nested download, HTTP/2 and header edits preserve unrelated imported options", () => {
  let raw = JSON.stringify({ downloadSettings: { tlsSettings: { alpn: ["h2"], serverName: "old.example" }, xhttpSettings: { extra: { xPaddingBytes: "50-100" } } } });
  raw = updateXHTTPField(raw, ["downloadSettings", "tlsSettings", "serverName"], "new.example");
  raw = updateXHTTPField(raw, ["downloadSettings", "port"], 8443);
  raw = updateXHTTPField(raw, ["h2Params", "MaxConcurrentStreams"], 0);
  raw = updateXHTTPField(raw, ["headers", "X-Test"], "custom");
  assert.equal(xhttpFieldValue(parseXHTTPExtra(raw), ["downloadSettings", "tlsSettings", "serverName"]), "new.example");
  assert.deepEqual(xhttpFieldValue(parseXHTTPExtra(raw), ["downloadSettings", "tlsSettings", "alpn"]), ["h2"]);
  assert.equal(xhttpFieldValue(parseXHTTPExtra(raw), ["downloadSettings", "xhttpSettings", "extra", "xPaddingBytes"]), "50-100");
  raw = updateXHTTPField(raw, ["headers", "X-Test"], "");
  assert.equal(parseXHTTPExtra(raw).headers, undefined);
});

test("all native XHTTP extra fields have graphical controls, with optional JSON collapsed", () => {
  const paths = XHTTP_FIELD_GROUPS.flatMap((group) => group.fields.map((field) => field.path.join(".")));
  for (const key of ["xPaddingBytes", "xPaddingObfsMode", "xPaddingKey", "xPaddingHeader", "xPaddingPlacement", "xPaddingMethod", "noGRPCHeader", "noSSEHeader", "uplinkHTTPMethod", "sessionIDPlacement", "sessionIDKey", "sessionIDTable", "sessionIDLength", "seqPlacement", "seqKey", "uplinkDataPlacement", "uplinkDataKey", "uplinkChunkSize", "scMaxEachPostBytes", "scMinPostsIntervalMs", "scMaxBufferedPosts", "scStreamUpServerSecs", "serverMaxHeaderBytes", "xmux.maxConcurrency", "xmux.maxConnections", "xmux.cMaxReuseTimes", "xmux.hMaxRequestTimes", "xmux.hMaxReusableSecs", "xmux.hKeepAlivePeriod", "downloadSettings.address", "h2Params.MaxConcurrentStreams"]) {
    assert.ok(paths.includes(key), key);
  }
  const ui = readFileSync("src/pages/admin/nodemgt/XHTTPFields.tsx", "utf8");
  assert.match(ui, /section\("headers"/);
  assert.match(ui, /section\("json"/);
  assert.doesNotMatch(ui, /defaultExpanded|<Switch/);
  const page = readFileSync("src/pages/admin/nodemgt/index.tsx", "utf8");
  assert.match(page, /sheet\.form\.transport === "xhttp"[\s\S]*?<XHTTPFields/);
});

test("XHTTP Extra editor preserves advanced options and explicit false values", () => {
  const original = { xPaddingBytes: "100-1000", noGRPCHeader: false, xmux: { maxConnections: "3-5" }, downloadSettings: { address: "dl.example" } };
  const updated = updateXHTTPExtra(xhttpExtraFormValue(original), "xPaddingObfsMode", true);
  assert.deepEqual(parseXHTTPExtra(updated), { ...original, xPaddingObfsMode: true });
  assert.deepEqual(parseXHTTPExtra(updateXHTTPExtra(updated, "xPaddingBytes", "")), { noGRPCHeader: false, xmux: original.xmux, downloadSettings: original.downloadSettings, xPaddingObfsMode: true });
  assert.deepEqual(parseXHTTPExtra(""), {});
  for (const raw of ["null", "[]", "123", '"text"', "{", '{"host":"override"}', '{"extra":{}}']) {
    assert.throws(() => parseXHTTPExtra(raw), /invalid xhttp_extra/);
  }
});

test("XHTTP URI and VMess import preserve mode, path, host and Extra", () => {
  const extra = { xPaddingBytes: "200-800", headers: { "X-Test": "a&b=中" }, noSSEHeader: false };
  const query = new URLSearchParams({ type: "xhttp", path: "/edge", host: "origin.example", mode: "packet-up", extra: JSON.stringify(extra) });
  for (const link of [
    `vless://test-id@cdn.example:443?${query}`,
    `vmess://${btoa(JSON.stringify({ add: "cdn.example", port: 443, id: "test-id", net: "xhttp", path: "/edge", host: "origin.example", mode: "packet-up", extra: { ...extra, headers: {} } }))}`,
  ]) {
    const fields = parseShareLink(link);
    assert.equal(fields?.transport, "xhttp");
    assert.equal(fields?.http_path, "/edge");
    assert.equal(fields?.http_host, "origin.example");
    assert.equal(fields?.http_mode, "packet-up");
    assert.equal(parseXHTTPExtra(fields?.xhttp_extra || "").xPaddingBytes, "200-800");
  }
  for (const value of ["[]", "null", "{"]) {
    query.set("extra", value);
    assert.equal(parseShareLink(`vless://test@cdn.example:443?${query}`), null);
  }
});

test("copying an XHTTP inbound to outbound preserves transport options", () => {
  const extra = { xPaddingBytes: "200-800", xmux: { maxConnections: 3 } };
  const fields = outboundFieldsFromInbound({ protocol: "vless", transport: "xhttp", http_path: "/edge", http_host: "origin.example", http_mode: "stream-up", xhttp_extra: extra });
  assert.equal(fields.http_path, "/edge");
  assert.equal(fields.http_host, "origin.example");
  assert.equal(fields.http_mode, "stream-up");
  assert.deepEqual(parseXHTTPExtra(fields.xhttp_extra), extra);
});
