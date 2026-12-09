export type WorkspaceTarget = "host" | "container";
export const defaultWorkspaceTarget: WorkspaceTarget = "host";

export type HostCall = (uuid: string, operation: string, params?: Record<string, unknown>, signal?: AbortSignal) => Promise<Record<string, any>>;

export function workspaceCanOpen(target: WorkspaceTarget, uuid: string, online: ReadonlySet<string>) {
  return Boolean(uuid) && (target === "host" || online.has(uuid));
}
