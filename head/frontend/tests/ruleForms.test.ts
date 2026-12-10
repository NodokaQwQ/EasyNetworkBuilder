import assert from "node:assert/strict";
import test from "node:test";
import { appendBeforeFinal, buildFormRule, parseFormRule, mergeRuleEntries } from "../src/pages/admin/nodemgt/ruleForms.ts";

test("rule forms preserve advanced syntax and distinguish final rules by client", () => {
  assert.equal(parseFormRule("AND,((NETWORK,TCP),(DST-PORT,443)),PROXY", "clash"), null);
  assert.equal(parseFormRule("GEOSITE,cn,DIRECT", "shadowrocket"), null);
  for (const [kind, raw] of [["clash", "MATCH,DIRECT"], ["shadowrocket", "FINAL,DIRECT"]]) {
    const parsed = parseFormRule(raw, kind)!;
    assert.equal(buildFormRule(parsed, kind), raw);
  }
  const parsed = parseFormRule("GEOIP,CN,DIRECT,no-resolve", "clash")!;
  assert.equal(parsed.noResolve, true);
  assert.equal(buildFormRule(parsed, "clash"), "GEOIP,CN,DIRECT,no-resolve");
  assert.throws(() => buildFormRule({ type: "DOMAIN", value: "example.test\nMATCH,REJECT", policy: "DIRECT", noResolve: false }, "clash"));
});

test("IP form normalizes single addresses and validates prefix and family", () => {
  const rule = { type: "IP-CIDR", value: "192.0.2.1", policy: "DIRECT", noResolve: true };
  assert.equal(buildFormRule(rule, "clash"), "IP-CIDR,192.0.2.1/32,DIRECT,no-resolve");
  assert.equal(buildFormRule({ ...rule, type: "IP-CIDR6", value: "2001:db8::1" }, "shadowrocket"), "IP-CIDR6,2001:db8::1/128,DIRECT,no-resolve");
  for (const value of ["192.0.2.1/33", "999.0.0.1", "192.0.2.1/24/2", "2001:db8::1/32"]) assert.throws(() => buildFormRule({ ...rule, value }, "clash"));
});

test("new matches precede the catch-all without changing existing order", () => {
  const original = ["DOMAIN,api.example,DIRECT", "AND,((NETWORK,TCP),(DST-PORT,443)),PROXY", "MATCH,PROXY"];
  const next = appendBeforeFinal(original, "DOMAIN-KEYWORD,video,PROXY");
  assert.deepEqual(next, [original[0], original[1], "DOMAIN-KEYWORD,video,PROXY", original[2]]);
  assert.equal(original.length, 3);
  assert.deepEqual(appendBeforeFinal(["FINAL,DIRECT"], "RULE-SET,enb:demo,PROXY"), ["RULE-SET,enb:demo,PROXY", "FINAL,DIRECT"]);
});

test("online imports merge into editable custom sets without duplicate conditions", () => {
  assert.equal(mergeRuleEntries("+.example.test\napi.example\n", ["+.example.test", "cdn.example"]), "+.example.test\napi.example\ncdn.example");
});
