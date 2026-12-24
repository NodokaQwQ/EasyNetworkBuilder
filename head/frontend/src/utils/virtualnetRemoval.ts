import { createRandomId } from "./randomId.ts";

/** Each destructive remote request gets its own grant and is sent only once. */
export async function removeVirtualNetworkHost(
  host: { id: string; updated_at: string },
  credentials: object,
) {
  const pageID = createRandomId();
  let grant = "";
  try {
    const authorization = await fetch("/api/admin/client/remote/authorize", {
      method: "POST", credentials: "same-origin", headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ ...credentials, scope: "remote", page_id: pageID }),
      signal: AbortSignal.timeout(30000),
    });
    const auth = await authorization.json();
    grant = typeof auth.data?.grant === "string" ? auth.data.grant : "";
    if (!authorization.ok || !grant) throw Error(auth.message || "管理员二次认证失败");
    const response = await fetch("/api/rpc2", {
      method: "POST", credentials: "same-origin", headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ jsonrpc: "2.0", id: createRandomId(), method: "admin:virtualnet.network.host.remove",
        params: { host_id: host.id, updated_at: host.updated_at, confirmed: true, grant, page_id: pageID } }),
      signal: AbortSignal.timeout(30000),
    });
    const data = await response.json();
    if (typeof data.result?.next_grant === "string") grant = data.result.next_grant;
    if (!response.ok || data.error || data.result?.error || !data.result?.job?.id) {
      throw Error(data.error?.message || data.result?.error || "移除任务未确认提交，请刷新任务列表后再操作。");
    }
    return data.result.job;
  } finally {
    if (grant) {
      await fetch("/api/admin/client/remote/revoke", {
        method: "POST", credentials: "same-origin", headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ grant }), keepalive: true, signal: AbortSignal.timeout(5000),
      }).catch(() => {});
    }
  }
}
