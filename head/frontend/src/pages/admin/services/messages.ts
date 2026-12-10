import type { NginxAction } from "./types";

export const nginxActionLabels: Record<NginxAction, string> = {
  install: "通过 APT 安装 Nginx",
  test: "校验 Nginx 配置",
  start: "启动 Nginx",
  reload: "重载 Nginx",
};

// Shared defaults keep this new module usable in every existing console locale.
// Explicit per-language bundles are registered without rewriting other locale keys.
export const serviceMessages = {
  zh: {
    form_title: "常用配置", service_key: "Compose 服务名称", field_image: "镜像", field_command: "启动命令（YAML 字符串或列表）", field_ports: "端口（YAML 列表）", field_volumes: "挂载（YAML 列表）", field_networks: "网络（YAML 列表或映射）", form_draft: "更新 YAML 草稿",
    health_url: "应用后健康检查 URL（Nginx 必填，HTTP(S)，不含凭据和查询参数）",
    title: "服务管理", boundary: "网页保护控制本页的容器操作，不限制 SSH、终端或命令行访问。",
    no_hosts: "请先在虚拟内网页面关联 Node，并授权宿主机容器管理。", host: "服务器", authorized: "已通过管理员二次认证；授权过期后需要重新验证。",
    inventory: "容器", managed: "已接管", policy: "扫描设置", history: "操作记录", scan: "刷新清单", refresh: "刷新记录", last_scan: "最近成功刷新",
    stale: "点击「立即扫描」获取最新容器状态。", empty: "暂无容器记录，请先授权并扫描。", protected: "网页保护", standalone: "独立容器", details: "详情", adopt: "接管",
    add_nginx: "接管 Nginx 站点文件", nginx_hint: "宿主机 Nginx 请打开「本机 Nginx」；容器内 Nginx 请通过容器配置和文件维护。",
    edit: "编辑配置", release: "取消接管", policy_hint: "Docker / Compose 固定通过 Node 执行，须先在虚拟内网权限中启用宿主机容器管理；这里单独保存定时扫描和保护规则。下方 SSH / sudo 设置用于宿主机 Nginx。",
    enable: "允许服务管理", auto_scan: "允许后台定时只读扫描", sudo: "允许此模块使用已配置的 sudo", transport: "SSH 通道", management_address: "显式使用已核实的管理地址", interval: "扫描间隔（30–3600 秒）",
    protected_ids: "额外保护容器（完整 ID，每行一个）", protected_domains: "面板入口域名（每行一个，接管 Nginx 前必填）", save_policy: "保存授权", backup: "备份 ID", name: "项目 / 服务名", directory: "工作目录（绝对路径）",
    config_paths: "配置文件绝对路径（按加载顺序，每行一个）", env_paths: "环境文件绝对路径（可选，按顺序；留空使用原 .env）", adopt_hint: "请核对项目名、原始多文件顺序和环境文件上下文。接管不会修改容器。缺失配置、符号链接及控制链路资源需在命令行处理。",
    confirm: "确认对所选目标执行此操作", edit_hint: "修改 YAML 后生成草稿，校验并检查差异，再应用配置。Compose 应用可能重建整个项目。",
    diff: "配置差异", load_backup: "载入备份到草稿", confirm_apply: "确认应用以上配置差异", validate: "校验并生成预览", apply: "确认应用", completed: "操作完成，请检查业务状态。", confirm_title: "确认服务操作", operation_hint: "核对所选目标和操作，启停与重启会中断服务。", execute: "执行"
  },
  en: {
    form_title: "Common settings", service_key: "Compose service name", field_image: "Image", field_command: "Command (YAML string/list)", field_ports: "Ports (YAML list)", field_volumes: "Mounts (YAML list)", field_networks: "Networks (YAML list/mapping)", form_draft: "Update YAML draft",
    health_url: "Post-apply health URL (required for Nginx; HTTP(S), no credentials or query)",
    title: "Service management", boundary: "Web protection controls container operations on this page. Existing SSH, terminal and CLI access is unchanged.",
    no_hosts: "Link a Node in Virtual Network and enable host container management.", host: "Server", authorized: "Administrator reauthentication complete. Reauthenticate when the grant expires.",
    inventory: "Containers", managed: "Managed", policy: "Scan settings", history: "Operation history", scan: "Refresh inventory", refresh: "Refresh records", last_scan: "Last successful refresh",
    stale: "Select Scan now to get the latest container status.", empty: "No container records. Authorize and scan this host first.", protected: "Web protected", standalone: "Standalone container", details: "Details", adopt: "Adopt",
    add_nginx: "Adopt Nginx site file", nginx_hint: "Open Host Nginx for the host service. For container Nginx, use container configuration and file access.",
    edit: "Edit configuration", release: "Release management", policy_hint: "Docker / Compose always use Node; first enable host container management in Virtual Network permissions. This form controls background scans and protection. Use the SSH/sudo settings below for host Nginx.",
    enable: "Allow service management", auto_scan: "Allow readonly background scans", sudo: "Allow configured sudo in this module", transport: "SSH transport", management_address: "Explicitly use pinned management endpoint", interval: "Scan interval (30–3600 seconds)",
    protected_ids: "Additional protected containers (full IDs, one per line)", protected_domains: "Panel entry domains (one per line; required for Nginx adoption)", save_policy: "Save authorization", backup: "Backup ID", name: "Project / service name", directory: "Working directory (absolute)",
    config_paths: "Absolute config paths (one per line, loading order)", env_paths: "Absolute env files (optional, ordered; blank retains original .env)", adopt_hint: "Verify the original project name, file loading order and env context. Adoption does not change containers. Missing sources, symlinks and protected resources require CLI management.",
    confirm: "Confirm this operation on the selected target", edit_hint: "Edit YAML, update the draft, validate and review changes, then apply. Applying Compose may recreate the entire project.",
    diff: "Configuration changes", load_backup: "Load backup into draft", confirm_apply: "Confirm applying these changes", validate: "Validate & preview", apply: "Confirm apply", completed: "Completed; verify application health.", confirm_title: "Confirm service operation", operation_hint: "Verify the target and action. Starting, stopping or restarting interrupts service.", execute: "Execute"
  }
};
