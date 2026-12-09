import assert from "node:assert/strict";
import test from "node:test";
import { clientOptionsFromInbound, importedProtocolOptions, parseWSHeaders, protocolOptionsBody, protocolOptionsForm } from "../src/pages/admin/nodemgt/protocolOptions.ts";
import { outboundFieldsFromInbound } from "../src/pages/admin/nodemgt/inboundToOutbound.ts";
import { parseShareLink } from "../src/pages/admin/nodemgt/shareLink.ts";

test("optional protocol fields remain absent and clearing restores defaults", () => {
  for (const protocol of ["anytls", "tuic", "vless"]) {
    assert.deepEqual(protocolOptionsBody({ ...protocolOptionsForm(), protocol, transport: "ws", core: "xray", security: "tls" }, false), {});
  }
  const form = { ...protocolOptionsForm({ min_idle_session: 0 }), protocol: "anytls", transport: "tcp", core: "sing-box", security: "tls" };
  assert.deepEqual(protocolOptionsBody(form, true), { min_idle_session: 0 });
  form.min_idle_session = "";
  assert.deepEqual(protocolOptionsBody(form, true), {});
});

test("TUIC direction and explicit false survive serialization", () => {
  const form = { ...protocolOptionsForm({ congestion_control: "bbr", heartbeat: "10s", auth_timeout: "3s", udp_relay_mode: "native", udp_over_stream: false }), protocol: "tuic", core: "sing-box", transport: "quic" };
  assert.deepEqual(protocolOptionsBody(form, false), { congestion_control: "bbr", heartbeat: "10s", auth_timeout: "3s" });
  assert.deepEqual(protocolOptionsBody(form, true), { congestion_control: "bbr", heartbeat: "10s", udp_relay_mode: "native", udp_over_stream: false });
});

test("WS headers validation, core capabilities and explicit zero", () => {
  const form = { ...protocolOptionsForm({ ws_headers: { "X-Test": "a" }, ws_max_early_data: 0, ws_heartbeat_period: 0, ws_early_data_header_name: "X-Early" }), protocol: "vless", transport: "ws", core: "xray" };
  assert.deepEqual(protocolOptionsBody(form, false), { ws_headers: { "X-Test": "a" }, ws_max_early_data: 0, ws_heartbeat_period: 0 });
  form.core = "sing-box";
  assert.deepEqual(protocolOptionsBody(form, true), { ws_headers: { "X-Test": "a" }, ws_max_early_data: 0, ws_early_data_header_name: "X-Early" });
  for (const raw of ['[]', 'null', '{"Host":"a"}', '{"X-Test":1}', '{"X-Test":"a\\r\\nb"}', '{"X-Test":"a","x-test":"b"}']) assert.throws(() => parseWSHeaders(raw));
  form.ws_max_early_data = "1.2";
  assert.throws(() => protocolOptionsBody(form, true));
});

test("TLS and REALITY options preserve false and zero, strip server-only fields on copy", () => {
  const row = { protocol: "vless", transport: "tcp", security: "tls", core: "xray", tls_min_version: "1.2", tls_session_resumption: false, tls_reject_unknown_sni: true, reality_max_time_diff: 0, reality_limit_fallback_upload: { afterBytes: 0, bytesPerSec: 1024 } };
  const form = { ...protocolOptionsForm(row), protocol: "vless", security: "tls", core: "xray", transport: "tcp" };
  assert.deepEqual(protocolOptionsBody(form, false), { tls_min_version: "1.2", tls_session_resumption: false, tls_reject_unknown_sni: true });
  assert.equal(clientOptionsFromInbound(row).tls_reject_unknown_sni, "");
  const copy = outboundFieldsFromInbound(row);
  assert.equal(copy.fingerprint, "");
  assert.equal(copy.tls_min_version, "1.2");
  form.security = "reality";
  assert.deepEqual(protocolOptionsBody(form, false), { reality_max_time_diff: 0, reality_limit_fallback_upload: { afterBytes: 0, bytesPerSec: 1024 } });
  assert.deepEqual(protocolOptionsBody(form, true), {});
});

test("advanced share URI and VMess extension import does not lose overrides", () => {
  const opts = { ws_headers: { "X-Test": "a" }, ws_heartbeat_period: 0, ws_max_early_data: 2048, tls_session_resumption: false };
  const uri = `vless://id@edge.example:443?type=ws&enb_options=${encodeURIComponent(JSON.stringify(opts))}`;
  const parsed = parseShareLink(uri)!;
  assert.equal(parsed.ws_heartbeat_period, "0");
  assert.equal(parsed.tls_session_resumption, "false");
  assert.deepEqual(JSON.parse(parsed.ws_headers!), opts.ws_headers);
  const tuic = parseShareLink("tuic://id:pass@edge.example:443?congestion_control=bbr&udp_over_stream=false&heartbeat=10s")!;
  assert.equal(tuic.congestion_control, "bbr");
  assert.equal(tuic.udp_over_stream, "false");
  const vmess = parseShareLink("vmess://" + Buffer.from(JSON.stringify({ add: "edge.example", port: 443, id: "id", net: "ws", enb_options: opts })).toString("base64"))!;
  assert.equal(vmess.ws_max_early_data, "2048");
  assert.equal(importedProtocolOptions(parsed).tls_session_resumption, "false");
  assert.equal(importedProtocolOptions({}).ws_headers, "");
});
