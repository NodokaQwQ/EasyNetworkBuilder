export const coreMessages = {
  zh: {
    title: "代理内核运行模式与版本", help: "Xray 与 sing-box 可分别选择 ENB 集成内核或上游独立内核。完整配置始终保存，切回集成模式后恢复适用功能。此处不升级 Node 本身。",
    node: "Node", core: "代理内核", mode: "运行模式", embedded: "ENB 集成模式（完整能力）", upstream: "上游独立模式（部分能力）", actual: "实际运行", latest: "最新稳定版", running: "运行中", stopped: "未运行 / 无启用入站", delivery: "操作状态", reported: "Node 上报时间",
    unsupported: "尚未收到此 Node 的双模式能力上报，请确认在线并更新 Node。旧版本不会执行切换。", degradation: "独立模式不执行按用户硬限速或 IP 数限制；流量、额度和在线统计取决于目标内核/API。用户变更可能重启整个内核。未生效的配置仍保留；认证或传输不兼容的入站不会降级为无认证或明文代理。",
    version: "目标官方版本", version_help: "支持升级与降级。可选择历史发行版或填写精确标签（例如 v1.14.4）；执行时由 Node 从官方仓库重新核实并校验摘要。", check: "检测最新 / 刷新版本", official_versions: "选择官方发行版", prerelease: "预发行", older: "加载更早版本（手动降级）", checked: "版本列表检查时间",
    auto: "开启自动升级", auto_help: "默认关闭。开启后 Node 每 6 小时检测并仅升级到更新的官方稳定版（会中断连接）。手动更换版本会暂停自动升级；固定版本后可再次开启。不自动降级，不在失败时切回旧内核。",
    inactive: "当前能力限制 / 未生效项", apply: "保存并应用", confirm_title: "确认切换或更改内核版本", confirm_help: "运行中的代理连接可能断开；独立模式部分管控配置将不生效。切换失败可能保持代理停止，不会静默启用旧版本或集成内核。手动降级到旧版本可能重新引入漏洞，请自行核实。",
    confirm: "我已了解功能降级、连接中断与版本安全风险", bundled: "随 Node 打包的版本", password: "管理员密码", otp: "动态口令", cancel: "取消", passkey: "使用通行密钥确认", auth_failed: "管理员重新验证失败",
  },
  en: {
    title: "Proxy core modes and versions", help: "Select bundled or official upstream cores independently for Xray and sing-box. Full configuration is preserved and applicable features resume when switching back. This does not update Node itself.",
    node: "Node", core: "Proxy core", mode: "Runtime mode", embedded: "ENB bundled (full features)", upstream: "Official upstream (partial features)", actual: "Actual runtime", latest: "Latest stable", running: "Running", stopped: "Stopped / no active inbounds", delivery: "Operation", reported: "Node report time",
    unsupported: "No switchable-core capability report received. Ensure Node is online and updated. Older Nodes cannot switch modes.", degradation: "Upstream mode does not enforce per-user hard speed or IP-count limits. Usage, quota and presence depend on the target core/API. User changes may restart the core. Unsupported settings are retained; incompatible authentication or transports never become anonymous/plaintext proxies.",
    version: "Target official version", version_help: "Upgrade or downgrade using an official release or an exact tag (e.g. v1.14.4). Node re-resolves official metadata and verifies the checksum before execution.", check: "Check latest / refresh", official_versions: "Official releases", prerelease: "Pre-release", older: "Load older releases (downgrade)", checked: "Version list checked",
    auto: "Enable automatic upgrades", auto_help: "Off by default. Node checks every 6 hours and only upgrades to a newer official stable release (connections interrupt). Manual version changes pause auto-upgrade; re-enable after pinning. No automatic downgrades or silent fallback to old cores.",
    inactive: "Current limitations / inactive settings", apply: "Save and apply", confirm_title: "Confirm core mode or version change", confirm_help: "Active proxy connections may disconnect. Some controls are inactive in upstream mode. A failed switch may leave the proxy stopped; it never silently enables an old/bundled core. Downgrades may reintroduce vulnerabilities; verify your target version.",
    confirm: "I accept feature degradation, downtime and version security risks", bundled: "Bundled with Node", password: "Administrator password", otp: "One-time code", cancel: "Cancel", passkey: "Confirm with passkey", auth_failed: "Administrator reauthentication failed",
  },
};
