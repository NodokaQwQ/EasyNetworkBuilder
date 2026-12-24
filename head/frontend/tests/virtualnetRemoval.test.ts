import assert from "node:assert/strict";
import test from "node:test";
import { removeVirtualNetworkHost } from "../src/utils/virtualnetRemoval.ts";

test("remote removal binds reauthentication to one request and revokes the rotated grant", async () => {
  const calls: { url: string; body: any }[] = [];
  const original = globalThis.fetch;
  globalThis.fetch = async (url, init) => {
    calls.push({ url: String(url), body: JSON.parse(String(init?.body)) });
    return Response.json(calls.length === 1 ? { data: { grant: "initial" } } : calls.length === 2 ? { result: { job: { id: "job-1" }, next_grant: "rotated" } } : {});
  };
  try {
    assert.equal((await removeVirtualNetworkHost({ id: "host-1", updated_at: "revision" }, { password: "example" })).id, "job-1");
    assert.equal(calls.length, 3);
    assert.equal(calls[1].body.params.page_id, calls[0].body.page_id);
    assert.equal(calls[1].body.params.grant, "initial");
    assert.equal(calls[1].body.params.host_id, "host-1");
    assert.equal(calls[1].body.params.updated_at, "revision");
    assert.equal(calls[2].body.grant, "rotated");
  } finally { globalThis.fetch = original; }
});

test("lost removal response is never retried and the original grant is revoked", async () => {
  const original = globalThis.fetch;
  const calls: string[] = [];
  globalThis.fetch = async (url) => {
    calls.push(String(url));
    if (calls.length === 1) return Response.json({ data: { grant: "initial" } });
    if (calls.length === 2) throw Error("connection lost");
    return Response.json({});
  };
  try {
    await assert.rejects(removeVirtualNetworkHost({ id: "host-1", updated_at: "revision" }, {}), /connection lost/);
    assert.deepEqual(calls, ["/api/admin/client/remote/authorize", "/api/rpc2", "/api/admin/client/remote/revoke"]);
  } finally { globalThis.fetch = original; }
});
