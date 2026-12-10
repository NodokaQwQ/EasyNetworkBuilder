export const coreMessages = {
  zh: {
    title: "代理内核运行模式与版本", help: "分别为 Xray 和 sing-box 选择运行模式和版本。集成内核随 Node 更新，独立内核从官方发行版安装。",
    node: "Node", core: "代理内核", mode: "运行模式", embedded: "ENB 集成模式", upstream: "官方独立模式", actual: "实际运行", latest: "最新稳定版", running: "运行中", stopped: "未运行 / 无启用入站", delivery: "操作状态", reported: "Node 上报时间",
    unsupported: "请确认 Node 在线并升级到支持内核切换的版本。", degradation: "独立模式不支持按用户硬限速和 IP 数限制；统计与额度能力取决于内核版本及 API。修改用户可能重启内核。",
    version: "目标官方版本", version_help: "支持升级与降级。可选择历史发行版或填写精确标签（例如 v1.14.4）；执行时由 Node 从官方仓库重新核实并校验摘要。", check: "检测最新 / 刷新版本", official_versions: "选择官方发行版", prerelease: "预发行", older: "加载更早版本（手动降级）", checked: "版本列表检查时间",
    auto: "开启自动升级", auto_help: "默认关闭。开启后每 6 小时检查并升级到较新的官方稳定版，升级会中断连接。手动更换版本后自动升级暂停，可再次开启。",
    inactive: "当前能力限制 / 未生效项", apply: "保存并应用", confirm_title: "确认切换或更改内核版本", confirm_help: "切换将重启代理并中断连接。独立模式不支持按用户硬限速和 IP 数限制。失败可能使代理停止，请检查内核状态和错误信息；降级前请核对目标版本的安全公告。",
    confirm: "我已了解功能降级、连接中断与版本安全风险", bundled: "随 Node 打包的版本", password: "管理员密码", otp: "动态口令", cancel: "取消", passkey: "使用通行密钥确认", auth_failed: "管理员重新验证失败",
  },
  en: {
    title: "Proxy core modes and versions", help: "Choose a mode and version for Xray and sing-box. Bundled cores update with Node; standalone cores use official releases.",
    node: "Node", core: "Proxy core", mode: "Runtime mode", embedded: "ENB bundled", upstream: "Official standalone", actual: "Actual runtime", latest: "Latest stable", running: "Running", stopped: "Stopped / no active inbounds", delivery: "Operation", reported: "Node report time",
    unsupported: "Ensure Node is online and updated to a version that supports core switching.", degradation: "Standalone mode does not support per-user hard speed or IP-count limits. Usage and quota capabilities depend on the core version and API. User changes may restart the core.",
    version: "Target official version", version_help: "Upgrade or downgrade using an official release or an exact tag (e.g. v1.14.4). Node re-resolves official metadata and verifies the checksum before execution.", check: "Check latest / refresh", official_versions: "Official releases", prerelease: "Pre-release", older: "Load older releases (downgrade)", checked: "Version list checked",
    auto: "Enable automatic upgrades", auto_help: "Off by default. Checks every 6 hours for newer official stable releases. Upgrades interrupt connections. Manual version changes pause automatic upgrades; you can enable them again.",
    inactive: "Current limitations / inactive settings", apply: "Save and apply", confirm_title: "Confirm core mode or version change", confirm_help: "Switching restarts the proxy and interrupts connections. Standalone mode lacks per-user hard speed and IP-count limits. Failure may leave the proxy stopped; check its status and error details. Review security advisories before downgrading.",
    confirm: "I accept feature degradation, downtime and version security risks", bundled: "Bundled with Node", password: "Administrator password", otp: "One-time code", cancel: "Cancel", passkey: "Confirm with passkey", auth_failed: "Administrator reauthentication failed",
  },
};
