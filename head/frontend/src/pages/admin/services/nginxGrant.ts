export type NginxGrant = { current: string; expiresAt: number };

export function nginxGrantLive(grant: NginxGrant) {
  return !!grant.current && grant.expiresAt > Date.now();
}

export async function requestNginxGrant(grant: NginxGrant, pageID: string, credentials?: object) {
  if (!credentials && nginxGrantLive(grant)) return true;
  const started = Date.now();
  const response = await fetch("/api/admin/client/remote/authorize", {
    method: "POST", credentials: "same-origin", headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ ...(credentials ?? { resume: true }), scope: "nginx", page_id: pageID }),
    signal: AbortSignal.timeout(15_000),
  });
  const result = await response.json();
  if (!response.ok) throw Error(result.message || `HTTP ${response.status}`);
  const data = result.data;
  if (!data?.grant || data.scope !== "nginx" || !Number.isFinite(data.remaining_ms)) return false;
  grant.current = data.grant;
  grant.expiresAt = started + data.remaining_ms;
  return nginxGrantLive(grant);
}

export async function withNginxGrant<T extends { next_grant?: string }>(
  grant: { current: string },
  pageID: string,
  request: (auth: { grant: string; page_id: string; confirmed: true }) => Promise<T>,
): Promise<T> {
  const current = grant.current;
  if (!current) throw Error("请重新验证远程管理身份");
  // The server consumes the grant before SSH starts. A lost response cannot be retried with it.
  grant.current = "";
  const result = await request({ grant: current, page_id: pageID, confirmed: true });
  if (result.next_grant && !grant.current) grant.current = result.next_grant;
  return result;
}
