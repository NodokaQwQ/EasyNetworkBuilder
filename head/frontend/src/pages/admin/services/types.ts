export type Container = { id: string; name: string; image: string; state: string; health: string; project: string; service: string; directory: string; config_files: string; environment_file: string; protected: string; forced_protected?: boolean; config_digest?: string; command?: string[]; entrypoint?: string[]; working_dir?: string; size_rw?: number | null; metrics?: { cpu: number | null; memory: number; memory_limit: number; sampled_at: string }; mounts: unknown[]; networks: Record<string, unknown>; ports: Record<string, unknown> };
export type Policy = { profile_id: string; enabled: boolean; scan_enabled: boolean; use_sudo: boolean; transport: string; interval_seconds: number; protected_ids: string[]; protected_domains: string[]; revision: number; last_attempt: string; last_success: string; scan_error: string; containers: Container[]; nginx_status: string };
export type Target = { id: string; profile_id: string; kind: string; name: string; directory: string; files: string[]; env_files: string[]; container_id: string; revision: number; health_url: string };
export type Task = { id: string; target_id: string; action: string; status: string; message: string; backup_id: string; created_at: string };
export type ConfigFile = { path: string; content: string };
export type Preview = { files: ConfigFile[]; digest: string; warnings: string[]; service_fields?: Record<string, { image?: string; command?: string[]; ports?: { target: number; published?: string; host_ip?: string; protocol?: string }[]; networks?: Record<string, unknown> }> };
export type Snapshot = { policy: Policy; targets: Target[]; tasks: Task[] };

export type NginxAction = "install" | "test" | "start" | "reload";
export type NginxProxy = { domain: string; upstream: string; digest?: string; tls: "off" | "library" | "upload"; cert_id?: string };
export type NginxProxyOperation =
  | { action: "proxy-list"; profile_id: string }
  | { action: "proxy-save" | "proxy-remove"; profile_id: string; site: NginxProxy; pem?: { chain: string; key: string } };
export type NginxConfigFile = {
  path: string;
  digest: string;
  sites: { names: string[]; listen: string[]; upstream: string; tls: boolean }[];
  form: boolean;
  read_only?: string;
};
export type NginxSync = { files: NginxConfigFile[] | null; minutes: number; synced_at?: string; error?: string };
export type NginxConfigResult = { sync?: NginxSync; content?: string; error?: string; next_grant?: string };
export type NginxConfigOperation = {
  action: "sync" | "read" | "save" | "schedule";
  profile_id: string;
  path?: string;
  digest?: string;
  content?: string;
  domain?: string;
  upstream?: string;
  minutes?: number;
};
export type NginxResult = {
  status?: {
    package: "apt" | "missing" | "incomplete" | "other";
    version: string;
    service: string;
    apt_available: boolean;
    can_manage: boolean;
  };
  task?: { status: string; message: string };
  error?: string;
  next_grant?: string;
  sites?: NginxProxy[];
  warning?: string;
};

export function sourceDiff(before: ConfigFile[], after: ConfigFile[]) {
  return after.map(file => {
    const old = before.find(f => f.path === file.path)?.content || "";
    if (old === file.content) return `${file.path}\n(no changes)`;
    const a = old.split("\n"), b = file.content.split("\n");
    let start = 0; while (start < a.length && start < b.length && a[start] === b[start]) start++;
    let end = 0; while (end < a.length - start && end < b.length - start && a[a.length - end - 1] === b[b.length - end - 1]) end++;
    return `--- ${file.path}\n+++ ${file.path}\n@@ line ${start + 1} @@\n${a.slice(start, a.length - end).map(l => `- ${l}`).join("\n")}\n${b.slice(start, b.length - end).map(l => `+ ${l}`).join("\n")}`;
  }).join("\n\n");
}
