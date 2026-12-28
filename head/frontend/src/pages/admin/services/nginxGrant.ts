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
