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
    form_title: "常用字段（留空不改；其余字段保留；先生成草稿再校验）", service_key: "Compose services 下的服务键名", field_image: "镜像", field_command: "启动命令（YAML 字符串或列表）", field_ports: "端口（YAML 列表）", field_volumes: "挂载（YAML 列表）", field_networks: "网络（YAML 列表或映射）", form_draft: "更新 YAML 草稿",
    health_url: "应用后健康检查 URL（Nginx 必填，HTTP(S)，不含凭据和查询参数）",
    title: "服务管理", boundary: "保护规则仅防止服务管理网页误操作，不限制已有 SSH、终端或命令行权限。发现的服务默认只读，接管后才可维护。",
    no_hosts: "请先在虚拟内网页面关联 Node，并授权宿主机容器管理。", host: "服务器", authorized: "已通过管理员二次认证；授权过期后需要重新验证。",
    inventory: "发现的服务", managed: "已接管", policy: "扫描与授权", history: "操作记录", scan: "立即扫描", refresh: "刷新记录", last_scan: "最近成功扫描",
    stale: "点击「立即扫描」获取最新容器状态。", empty: "暂无容器记录，请先授权并扫描。", protected: "网页保护", standalone: "独立容器", details: "详情", adopt: "接管",
    add_nginx: "接管 Nginx 站点文件", nginx_hint: "首版编辑宿主机 Nginx 的指定 .conf；容器内 Nginx 先查看容器状态。站点校验使用私有挂载命名空间，不临时修改线上文件；需 python3、unshare、mount 及对应 sudo 权限。",
    edit: "编辑配置", release: "取消接管", policy_hint: "Docker / Compose 固定通过 Node 执行，须先在虚拟内网权限中启用宿主机容器管理；这里单独保存定时扫描和保护规则。下方 SSH / sudo 设置用于宿主机 Nginx。",
    enable: "允许服务管理", auto_scan: "允许后台定时只读扫描", sudo: "允许此模块使用已配置的 sudo", transport: "SSH 通道", management_address: "显式使用已核实的管理地址", interval: "扫描间隔（30–3600 秒）",
    protected_ids: "额外保护容器（完整 ID，每行一个）", protected_domains: "面板入口域名（每行一个，接管 Nginx 前必填）", save_policy: "保存授权", backup: "备份 ID", name: "项目 / 服务名", directory: "工作目录（绝对路径）",
    config_paths: "配置文件绝对路径（按加载顺序，每行一个）", env_paths: "环境文件绝对路径（可选，按顺序；留空使用原 .env）", adopt_hint: "请核对项目名、原始多文件顺序和环境文件上下文。接管不会修改容器。缺失配置、符号链接及控制链路资源需在命令行处理。",
    confirm: "我已核对目标与影响范围，确认此操作", edit_hint: "镜像、端口、挂载、网络、启动命令等通过原 YAML 维护；高级字段保留。应用可能重建整个项目。配置可能含密钥，请勿截图或复制到日志。备份只恢复配置，不恢复应用数据。",
    diff: "配置差异", load_backup: "载入备份到草稿", confirm_apply: "我已检查差异并接受重建 / reload 影响", validate: "校验并生成预览", apply: "确认应用", completed: "操作完成，请检查业务状态。", confirm_title: "确认服务操作", operation_hint: "仅影响所选接管目标。取消接管只移除面板记录；启停 / 重启会影响业务。禁止删除卷及全局清理。", execute: "执行"
  },
  en: {
    form_title: "Common fields (blank leaves unchanged; update draft before validating)", service_key: "Service key under Compose services", field_image: "Image", field_command: "Command (YAML string/list)", field_ports: "Ports (YAML list)", field_volumes: "Mounts (YAML list)", field_networks: "Networks (YAML list/mapping)", form_draft: "Update YAML draft",
    health_url: "Post-apply health URL (required for Nginx; HTTP(S), no credentials or query)",
    title: "Service management", boundary: "Protection prevents accidents in this service-management page only. Existing SSH, terminal and CLI access is unchanged. Discovered services are read-only until explicitly adopted.",
    no_hosts: "Link a Node in Virtual Network and enable host container management.", host: "Server", authorized: "Administrator reauthentication complete. Reauthenticate when the grant expires.",
    inventory: "Discovered services", managed: "Managed", policy: "Scanning & authorization", history: "Operation history", scan: "Scan now", refresh: "Refresh records", last_scan: "Last successful scan",
    stale: "Select Scan now to get the latest container status.", empty: "No container records. Authorize and scan this host first.", protected: "Web protected", standalone: "Standalone container", details: "Details", adopt: "Adopt",
    add_nginx: "Adopt Nginx site file", nginx_hint: "V1 edits selected host Nginx .conf files; container Nginx is inventory-only. Candidate validation uses a private mount namespace, never temporary live-file changes. Requires python3, unshare, mount and sufficient sudo rights.",
    edit: "Edit configuration", release: "Release management", policy_hint: "Docker / Compose always use Node; first enable host container management in Virtual Network permissions. This form controls background scans and protection. Use the SSH/sudo settings below for host Nginx.",
    enable: "Allow service management", auto_scan: "Allow readonly background scans", sudo: "Allow configured sudo in this module", transport: "SSH transport", management_address: "Explicitly use pinned management endpoint", interval: "Scan interval (30–3600 seconds)",
    protected_ids: "Additional protected containers (full IDs, one per line)", protected_domains: "Panel entry domains (one per line; required for Nginx adoption)", save_policy: "Save authorization", backup: "Backup ID", name: "Project / service name", directory: "Working directory (absolute)",
    config_paths: "Absolute config paths (one per line, loading order)", env_paths: "Absolute env files (optional, ordered; blank retains original .env)", adopt_hint: "Verify the original project name, file loading order and env context. Adoption does not change containers. Missing sources, symlinks and protected resources require CLI management.",
    confirm: "I verified the target and impact and confirm this operation", edit_hint: "Edit original YAML for images, ports, mounts, networks and startup commands. Advanced fields are retained. Apply may recreate the entire project. Sources can contain secrets: do not share screenshots or logs. Backups restore configuration, not application data.",
    diff: "Configuration changes", load_backup: "Load backup into draft", confirm_apply: "I reviewed the changes and accept recreation / reload impact", validate: "Validate & preview", apply: "Confirm apply", completed: "Completed; verify application health.", confirm_title: "Confirm service operation", operation_hint: "Only the selected adopted target is affected. Release removes panel records only. Start, stop and restart affect business availability. No volume deletion or global prune.", execute: "Execute"
  }
};
