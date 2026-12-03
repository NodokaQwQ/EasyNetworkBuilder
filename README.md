<p align="center">
  <img src="docs/brand/enb-logo.png" alt="ENB Logo" width="128" height="128" />
</p>

<h1 align="center">ENB · Easy Network Builder</h1>

**自托管的服务器监控、代理节点管理与虚拟内网运维面板。**

ENB 基于 [Lite-Plus](https://github.com/nuomiiiii/Lite-Plus) 及其配套 Web、Agent 二次开发，将服务器状态、Xray / sing-box、用户订阅、EasyTier 设备与受控宿主机操作集中到一个管理入口。适合管理自有或已获授权的多台服务器，不只是一个展示在线状态的探针。

[项目特点](#项目特点) · [界面预览](#界面预览) · [功能概览](#功能概览) · [快速开始](#快速开始) · [使用与配置指南](docs/guide.md) · [部署与更新](#部署与更新) · [开发](#开发) · [上游与许可证](#上游与许可证)

**分组件许可：[Head 后端 MIT](head/LICENSE) · [Node GPLv3](node/LICENSE)**。管理前端上游授权待确认，完整范围见 [LICENSE](LICENSE)。

> [!IMPORTANT]
> 当前已发布版本为 **Head / Node 0.2.0**（Linux/amd64）；**Head 0.2.1 正在准备发布，Node 保持 0.2.0**。未移动 Docker latest，未自动部署线上。已发布身份与验证见 [0.2.0](releases/0.2.0.md)，本次变更与待验收项见 [0.2.1](releases/0.2.1.md)，不宣称完整业务或生产验收。官方镜像为 [`docker.io/nodokaqwq/enb`](https://hub.docker.com/r/nodokaqwq/enb)，可部署版本和兼容来源以 [发布目录](releases/README.md) 及实际可读取的稳定清单为准。

## 项目特点

### 从监控延伸到节点管理

在 CPU、内存、磁盘、流量和网络质量监测之外，统一管理代理入站、出站、路由、转发、用户、套餐、证书与订阅。服务器监控、宿主机流量和代理用户用量各有对应视图，不混为同一份计量数据。

### EasyTier 设备发现与单一网络接入

读取 EasyTier 设备、虚拟地址、跳数和路径时延；通过可信 SSH 部署受管 Node 并管理其生命周期。0.1.0 支持**创建/导入一个网络、向未入网服务器部署 EasyTier 并验证接入**，并增加 Mesh 观测、IPv4 规划、受限 Docker 接管、TOML 模板与编辑更新、身份/密钥维护及显式依赖安装/端口放行。可通过 SSH 观测网络而无需 Head 入网；不做多网络，不接管代理。新增能力未包含于 Head 0.0.5，受支持布局、风险与未完成的端到端验收见[单一网络管理](deploy/easytier/NETWORK.md)。

### 区分 Node 与宿主机的权限

Node 内的终端、文件、命令、MCP、防火墙和服务保护分别授权；宿主机 SSH 终端、SFTP、命令以及指定 Compose 项目另行管理。敏感入口要求管理员二次认证，SSH 使用固定主机指纹校验，保存的凭据加密且不回显。

**Head 0.2.1（发布准备中）**：「虚拟内网」新增独立的 **Head 宿主机** SSH 入口，经明确确认及管理员二次认证保存，可在本机部署独立 Node，复用权限管理、终端／SFTP／命令、Node 维护和 Node 驱动的容器管理。不依赖 EasyTier 发现，也不自动让宿主机入网或开启出口；普通发现设备仍禁止使用本机地址。配置方法见[使用指南](docs/guide.md#head-宿主机部署-node)。

### 服务管理与双目标工作台（0.1.0）

经独立授权扫描 SSH 主机上的 Docker / Compose 与宿主机 Nginx，明确接管后查看状态、日志及执行受限变更；校验、差异预览、一次性确认和配置备份用于减少网页误操作，不是系统沙箱，也不保证业务数据回滚。终端工作台区分宿主机 SSH / SFTP 与 Node 容器会话，不静默回退到其他目标。详见[服务管理](docs/service-management.md)和[权限边界](deploy/easytier/PERMISSIONS.md)。

**Head / Node 0.2.0**：日常 Docker / Compose 管理改由 Node 执行，不回退 SSH；「虚拟内网 → 权限与宿主机管理」增加默认关闭的宿主机容器管理权限，应用时给 Node 挂载 Docker Socket（通常等同 root）。新增容器与镜像／网络／卷管理及新建 Compose；仍不包含交互 PTY、实时日志或完整高级 Compose 支持。隔离验收与未完成边界见 [0.2.0](releases/0.2.0.md)。SSH 保留用于部署、权限应用、升级恢复及宿主机 Nginx。

### 代理内核独立管理（0.1.0）

Xray 与 sing-box 可分别使用随 Node 打包的集成内核，或选择官方发行版独立运行；支持显式升降级及默认关闭的自动升级。**内核版本不等于 Node 版本**。独立模式不执行按用户硬限速 / IP 数限制，统计与额度能力依赖目标版本及 API；切换可能中断连接，失败不会静默启用旧内核。完整限制见 [0.1.0 说明](releases/0.1.0.md#外置代理内核管理head--node)。

### 可追溯的版本与更新流程

Head 与 Node 独立发布，从受信 Git 清单发现版本，按不可变镜像 digest 部署。Head 更新由宿主机独立更新器执行，无需向 Head 容器开放 Docker Socket；通过来源版本检查、停机快照、就绪校验和失败恢复控制升级过程。

### Material Design 3 界面

管理后台采用 Material You 风格的明暗配色、统一组件与图表样式，并使用 Inter、JetBrains Mono 和 Material Symbols。公共监控页与管理后台分离，内置 **ENB Material You** 主题，支持节点卡片、列表、流量与网络质量趋势以及节点详情。

### 与 Lite / Lite-Plus 的关系

ENB 的直接开发底座是 **Lite-Plus**，不是从零实现的监控系统。监控、双内核管理、订阅、账单、告警和部分远程能力继承自上游；EasyTier 接入、SSH 受管部署、分层权限、宿主机管理、ENB 发布更新流程和视觉改造是本项目重点扩展。源码按组件命名为 `head/`、`head-web/`、`node/`，上游归属、导入基线及原许可证保留在 [UPSTREAM.md](UPSTREAM.md) 与各组件声明中。

## 界面预览

以下为本地隔离环境中使用**虚构数据**渲染的界面示例，非生产截图；设备名、账号、流量、延迟与版本状态均为演示值。管理地址使用文档保留网段，组网规划使用虚构私有网段，域名使用 `example.com`。图片展示源码界面，不作为实际部署、连接或权限生效的验收证明。

### 公共监控大屏 · ENB Material You

![ENB 公共监控大屏：服务器概览、流量趋势、延迟曲线与节点卡片（虚构数据）](docs/images/public-dashboard.png)

### 管理后台 · EasyTier 虚拟内网

![ENB 虚拟内网：设备发现、SSH 配置与 Node 生命周期操作（虚构数据）](docs/images/virtual-network.png)

### Mesh 观测与 IPv4 规划

只展示已观测的直连边、路径延迟、地址预留与下一个建议地址；不把路由可达当作全网直连，也不把建议地址当作全网无冲突保证。

![ENB Mesh 拓扑、虚拟 IPv4 地址规划与高级网络维护入口（虚构数据）](docs/images/mesh-ip-planning.png)

### Node 与宿主机分层授权

Node 容器内功能、宿主机 SSH / SFTP / 命令以及指定 Compose 项目分别授权。关闭某个网页入口不等于限制同一账号的 shell 权限。

![ENB Node 与宿主机分层权限：独立功能开关与 Compose 白名单（虚构数据）](docs/images/node-host-permissions.png)

### 卡片式容器管理与全页详情

按服务器切换容器卡片，查看备注、镜像/tag、状态和资源采样；点开进入全页详情，顶部可返回列表。普通容器无需扫描接管，ENB / Node 控制组件始终强制保护。此处展示当前源码，尚未发布部署。

![ENB 容器卡片：服务器侧栏、资源采样与控制组件保护（虚构数据）](docs/images/container-cards.png)

<details>
<summary>展开查看全页详情、版本保留与 Compose 配置差异</summary>

每个容器可独立设置保留 0–100 个操作前版本，默认 1；设为 0 需确认关闭。版本仅保留配置与实际镜像，不备份容器可写层、数据库或数据卷，也不保证恢复成功；当前没有网页版本列表或一键回滚。

![ENB 全页容器详情：独立版本数量、启动命令与端口映射（虚构数据）](docs/images/container-details.png)

Compose 编辑读取原项目文件，核对 YAML 与差异后校验，再确认应用。通用风险在启用容器权限时集中确认，编辑页不重复要求风险勾选；图中仅校验虚构草稿，没有执行重建。

![ENB Compose 配置编辑、差异预览与校验（虚构数据）](docs/images/service-config-diff.png)

更多画面见[完整图片索引](docs/images/README.md)，包括关闭版本保存确认、控制组件保护、资源清单、新建 Compose 和非交互命令。

</details>

### 代理内核独立管理 · 暗色模式

Xray 与 sing-box 各自选择集成或上游独立模式；显示实际运行状态、目标版本及能力限制，自动升级默认关闭。图中的 `demo-version` / `demo-next` 不是可安装版本。

![ENB 代理内核独立管理：模式、版本、自动升级与能力限制（虚构数据，暗色模式）](docs/images/proxy-core-manager.png)

从初始化到日常运维见 [使用与配置指南](docs/guide.md)；截图来源、脱敏规则和复现方式见 [图片说明](docs/images/README.md)。

## 功能概览

### 监控与网络质量

| 模块 | 已实现能力 |
| --- | --- |
| 服务器监控 | CPU、内存、磁盘、负载、网络速率、累计流量、连接数、进程数、运行时间与在线状态；采集网卡等参数可配置 |
| 仪表盘 | 模块开关与排序、实时与历史曲线、流量排行、每日明细及续费日历 |
| 延迟监测 | IPv4 / IPv6 目标探测、延迟与丢包历史、网络质量告警 |
| 回程监测 | 运营商与线路识别、预期线路对比、状态与历史事件；当前源码支持按服务器聚合多个目标，并自动关联延迟监测 |
| 成本中心 | 多币种费用汇总、资费与计费周期、到期提醒、续费和附加费用记录 |
| 通知告警 | 离线、负载、延迟丢包和流量告警，多渠道分发、同类内容汇总及流量报告 |
| 公共主题 | 与管理 UI 独立，支持公开或私有站点、明暗模式、分组筛选、搜索与节点详情 |

### 代理内核与订阅

| 模块 | 已实现能力 |
| --- | --- |
| 双内核 | 集成 Xray / sing-box，管理内核配置并下发到配套 Node |
| 内核版本管理（0.1.0） | 每 Node / 内核选择集成或官方独立模式，历史版本、显式升降级、摘要校验、运行状态与能力警告；可单独开启自动升级 |
| 入站与出站 | VLESS、VMess、Trojan、Shadowsocks、HTTP、Hysteria2、TUIC、AnyTLS 等；按协议与内核支持 TLS / Reality；可从分享链接或已有入站导入出站 |
| 路由与转发 | 配置路由规则，连接线路机与落地入站，多条线路可复用落地 |
| 用户与套餐 | 用户启停、额度、有效期、套餐分配与用量统计 |
| 证书 | 代理入站相关证书管理与配置关联 |
| 订阅 | 节点列表及 Clash / Mihomo、sing-box、Loon、Surge 等客户端模板；按系统、套餐和订阅绑定模板，支持客户端识别、预览与二维码 |

协议支持不代表所有客户端、传输组合或版本均兼容。Hysteria2、TUIC、AnyTLS 使用 sing-box；实际连接应按目标客户端验收。订阅模板与计量说明见 [订阅文档](head/docs/subscription-templates.md)。

### 虚拟内网与受控运维

| 模块 | 已实现能力 |
| --- | --- |
| 设备发现 | 从已有 EasyTier RPC 读取设备名称、虚拟 IPv4 / IPv6、版本、跳数与路径时延，仅输出白名单字段 |
| 单一网络（0.1.0） | 创建 / TOML 或手动导入、密钥加密、SSH 部署、种子/成员验证与 SSH 观测点；高级模板、Mesh、IPv4 规划及显式受限接管/维护 |
| SSH 接入 | 密码或密钥认证、独立核实主机指纹、连接测试，以及部署所需的可选 sudo 配置 |
| Node 生命周期 | 部署到 SSH 登录用户的 `~/enb/node`；任务状态、冲突检测、显式覆盖、撤销部署并保留数据、恢复原 Compose |
| 镜像获取 | 从稳定清单选择兼容 Node，先检查缓存、限时拉取；失败后可经已授权设备 SSH 中转，校验镜像身份后运行 |
| Node 权限 | 终端、文件、命令、MCP、防火墙、服务保护独立白名单；支持为受管 Node 应用权限并重建容器 |
| 宿主机管理 | SSH 网页终端、SFTP 文件和限时命令；受管 Node Docker 状态、日志与启停；其他明确授权 Compose 项目的状态、日志与启停 |
| 双目标工作台（0.1.0） | 默认宿主机 SSH，可另开 Node 容器标签；宿主机通过唯一 Node 关联和 EasyTier 虚拟 IP 连接，SFTP 单独授权，不回退公网或容器 |
| 服务管理（0.1.0） | 独立扫描授权、受保护资源标记、显式接管 Compose / 独立容器 / 宿主机 Nginx 站点；受限编辑、差异预览、配置备份与任务记录 |
| 防火墙与服务保护 | 主机入站规则、禁止 ping、默认拒绝，以及按策略观察或封禁来源 IP；依赖 Node 功能开关、系统权限和相应后端 |
| 远程与 MCP | 继承上游终端、文件、任务及 MCP 授权能力；需满足站点、Node 本地开关与对应权限，不默认获得任意宿主机权限 |
| 账号安全 | 管理员登录、双因素认证、通行密钥、会话管理及敏感操作重新验证 |
| 安全加固（0.1.0） | 敏感请求同源检查、备份二次认证、设置键白名单、长连接凭据重验、请求/输出限额与日志脱敏；不等于独立安全审计 |

> [!WARNING]
> 权限开关是**功能入口授权，不是操作系统沙箱**。终端或命令具有 SSH / Agent 运行账号本身的权限；Docker 访问通常等同 root 权限。请只在自有或已获授权的设备上使用，并启用 HTTPS 与双因素认证。

## 架构

```text
浏览器
  ├─ 公共监控主题
  └─ 管理后台
          │ HTTPS / HTTP API / JSON-RPC / WebSocket
          ▼
       Head（Go）
          ├─ 数据、监控、用户、套餐与订阅
          ├─ 已有 EasyTier RPC / 受管 SSH 观测点 → 发现设备
          ├─ 单一网络配置 → SSH 部署新的 EasyTier 成员（显式确认）
          ├─ SSH / SFTP → 已授权宿主机与受管 Compose
          └─ Unix Socket → 宿主机独立 Head 更新器
          ▲
          │ Node 主动连接 / 状态上报 / 控制与回执
       Node（Go）
          ├─ 系统指标与网络探测
          ├─ Xray / sing-box
          └─ 经授权的远程操作与防护
```

EasyTier 是可选接入能力，不是所有监控功能的前置依赖。原有 Node 部署流程需要可用的设备发现、已入网目标及可达的 SSH / Docker Compose；新增单网络接入流程可先部署 EasyTier，再关联 Node，设备发现可来自原 RPC 或明确选择的受管 SSH 观测点。

## 快速开始

### 环境要求

- 官方稳定镜像目前仅发布 **Linux / amd64**；上游支持的平台不等于 ENB 已发布的平台。
- 运行 Head 需要 Docker；受管 Node 部署需要目标机预先安装 Docker 和 Compose v2。
- 使用已有 EasyTier RPC 发现时，应先由管理员完成组网、RPC 访问控制及 Head 到 RPC 的连通性配置。
- 0.1.0 也可经 SSH 创建种子和部署成员；需 Docker Compose/TUN 等环境，不要求先入网或让 Head 接入。支持的系统可显式确认安装缺失依赖和放行端口，云安全组与入口可达性仍需人工处理。见[单一网络管理](deploy/easytier/NETWORK.md)。
- 正式访问需配置可信 HTTPS；内网映射不替代 TLS 证书和 DNS / 反向代理配置。

### 启动一个基础 Head

以下命令在仓库根目录执行，从已检出的稳定清单选择已发布镜像；要获取 0.1.0，需确认检出的目录已包含其发布记录。仅启动基础面板，不安装 EasyTier 或宿主更新器，也不修改现有服务。需要 Git、Python 3 和 Docker；已有实例不要用此命令另建或覆盖数据目录。

```sh
git clone https://github.com/NodokaQwQ/EasyNetworkBuilder.git
cd EasyNetworkBuilder

# 从已检出的稳定清单读取精确镜像 digest，不运行可变 latest。
export ENB_HEAD_IMAGE="$(python3 -c 'import json; print(json.load(open("releases/head-stable.json"))["releases"][0]["image"])')"

mkdir -p data
chmod 700 data
docker run -d \
  --name enb-head \
  --restart unless-stopped \
  --platform linux/amd64 \
  -p 127.0.0.1:28777:28777 \
  -v "$(pwd)/data:/app/data" \
  "$ENB_HEAD_IMAGE" \
  /app/Lite server --listen 0.0.0.0:28777
```

从宿主机访问 `http://127.0.0.1:28777`，按首次安装向导初始化，再进入 `/admin`。远程初始化应使用 SSH 隧道；对外服务时，由管理员配置 HTTPS 反向代理。此示例只绑定回环地址，不应直接改为公网明文访问。

`data/` 保存数据库、实例密钥及其他持久数据。备份与恢复应保留完整目录，不要只复制主 SQLite 文件，也不要将它提交到仓库。

### 接入受管 Node

1. 按 [EasyTier 接入说明](deploy/easytier/README.md) 配置已有 RPC 的访问方式。
2. 在「虚拟内网 → 部署设置」填写主控 HTTPS 地址、可选虚拟 IP 映射及 EasyTier RPC / 实例名。
3. 为目标设备配置 SSH，**从独立可信渠道核实主机指纹**，再保存凭据并测试连接。
4. 在「权限与宿主机管理」只授权所需功能，检查目标端口与部署条件后确认部署。
5. 等待任务完成和新的 Node 连接，核对采集、内核配置及实际业务；不要仅凭容器启动判定全部可用。

上述 Node 部署流程不会替你安装 Docker、修改 sudoers、开放防火墙或迁移旧代理；0.1.0 单网络高级维护的依赖安装/端口放行是另外显式授权的操作，不在 Node 部署时自动执行。仓库子目录中的上游安装脚本和示例可能仍指向 Lite-Plus 发布源，**不能当作 ENB 官方安装或升级入口**。

## 部署与更新

| 场景 | 文档 |
| --- | --- |
| 首次使用、配置入口、常用运维流程与排障 | [使用与配置指南](docs/guide.md) |
| EasyTier 接入、SSH 部署、暂停 / 恢复与流量口径 | [接入与受管部署](deploy/easytier/README.md) |
| 单一网络创建 / 导入、未入网服务器接入与验证 | [单一网络管理](deploy/easytier/NETWORK.md) |
| Node 与宿主机授权、Compose 白名单及限制 | [权限边界](deploy/easytier/PERMISSIONS.md) |
| 服务扫描、受保护资源、Compose 与宿主机 Nginx 变更 | [服务管理](docs/service-management.md) |
| Head 独立更新器、首次接入、数据布局与失败恢复 | [Head 更新器](deploy/updater/README.md) |
| 受管 Node 升级、内核数据快照与回滚 | [Node 更新](deploy/updater/NODE.md) |
| 稳定清单、构建发布、兼容来源与供应链边界 | [版本目录与发布流程](releases/README.md) |
| Head / Node 0.1.0 构建身份、兼容范围、测试结果与未验收项 | [0.1.0 合并说明](releases/0.1.0.md) |
| 此前已发布 Head 基线及验证范围 | [Head 0.0.5](releases/0.0.5.md) |

- 更新由管理员手动确认；版本检查不等于无人值守自动升级，不通过移动 `latest` 更新现有服务。
- Head 更新器需人工安装，仅支持符合要求的单实例、本地 SQLite 和持久数据 bind 布局；不向 Head 挂载 Docker Socket。
- 升级会短暂中断服务；失败恢复停机快照可能丢失升级期间的新写入，不是零停机更新。
- 停止并保留数据后，恢复使用原 Compose、镜像和数据，不自动套用新部署模板。**强制覆盖不是无损升级。**
- 不承诺从原 Lite、Lite-Plus 或任意自定义布局直接无损迁移；只开放清单明确列出的升级来源。
- 0.1.0 兼容仅 Head `0.0.5 → 0.1.0`、Node `0.0.1 → 0.1.0`，Node 最低要求 Head `0.1.0`；须先更新 Head，再单独更新 Node，不能并行升级。隔离升级/回滚事务、真实 Node→Head 同 Token/持久目录回连及两核心集成模式上报已通过；不等于 SSH 部署或完整代理业务验收。
- 0.1.0 安全加固将退出登录、备份下载和主题切换改为 POST；旧书签/自定义脚本需调整。默认不信任代理转发的客户端 IP；反向代理部署应显式设置 `ENB_TRUSTED_PROXIES`（或兼容项 `LITE_TRUSTED_PROXIES`），仅列可信代理 IP / CIDR，不要全网信任。详见 [0.1.0 升级注意事项](releases/0.1.0.md#升级注意事项)。

### 配置入口

| 配置 | 位置 |
| --- | --- |
| 新 Node 的主控 HTTPS 地址与可选虚拟 IP | 虚拟内网 → 部署设置 |
| 已有 EasyTier RPC 与实例名 | 虚拟内网 → 部署设置；留空使用环境配置 |
| SSH 账号、端口、凭据、指纹及部署 sudo | 虚拟内网 → 对应设备 SSH 配置 |
| Node 权限、宿主机入口与 Compose 目录授权 | 对应设备 → 权限与宿主机管理 |
| 代理入站、出站、路由、用户与订阅 | 节点管理对应页面 |
| Head 监听、持久数据、网络模式及 CLI 路径 | 宿主机 Compose / 环境变量 |
| 更新器路径、Socket 与 systemd | root 控制的宿主机配置 |

## 当前边界

- **构建不等于完整验收**：Head / Node 0.1.0 已从 `8968ffc28564d2674f4d2712443d490ff8255207` 干净构建并推送，镜像 digest 与清单 UTC 发布时间见版本说明。源码测试、镜像冒烟、隔离升级事务与真实 Agent 回连结果已记录，但新增网络、服务和工作台不能据此视为全部端到端可用；既有 Node 0.0.1 不包含后续 Xray 竞态源码修复。
- **计量不是同一口径**：新受管 Node 使用 host 网络，并选择可识别的宿主出口网卡统计整机流量，包括其他程序和容器；用户 / 套餐用量来自内核。多出口、bond、VLAN、隧道或策略路由需要人工核定，历史不会自动补算，不承诺与云厂商账单精确一致。
- **host 网络直接占宿主机端口**：旧 bridge 部署不自动迁移，应保留 Token、快照和配置，在维护窗口检查双栈监听、端口冲突和回退方案。
- **部分端到端验收仍缺失**：单网络 create/save/read 持久化、不返回 secret 及匿名 RPC 拒绝已通过，但跨服务器 SSH + Docker + TUN、服务管理重建/Nginx reload、双目标 PTY/SFTP 尚未完成全流程验收。上游源码本地构建的双内核已通过 VLESS + TCP echo / 用户字节统计，但不等于官方发布资产安装或全部协议/计量验收；历史跨节点镜像流式中转、完整 Mihomo 订阅真实连接也不能从本轮构建或单元测试推定通过。详见 [0.1.0 验证边界](releases/0.1.0.md#验证记录与未验收边界)。
- **不宣称已完成独立安全审计**：HTTPS 与 digest 校验不等于发布者签名，当前发布目录尚无签名验证；请保护清单控制权、SSH 凭据、Agent Token 和实例密钥。

## 开发

```text
head/             Head 后端（Go、Gin、GORM）
head-web/         管理前端（React、TypeScript、MUI、Vite）
node/             Node 与 Xray / sing-box 集成
enb-theme/         ENB Material You 公共监控主题
deploy/easytier/   接入、受管部署、镜像构建与验收工具
deploy/updater/    独立 Head 更新器与 Node 更新说明
releases/         Head / Node 稳定版本清单与发布说明
scripts/          ENB 版本验证、构建与发布工具
docs/images/      仅含虚构数据的文档图片
```

`head/`、`head-web/`、`node/` 均为根仓库管理的普通源码目录，并非子模块。Head 与 Node 使用独立 Go 模块，通过网络协议通信，不互相导入实现。构建以各目录的依赖文件和 Dockerfile 为准：Head 的 `go.mod` 要求 Go 1.26.10，Node 要求 Go 1.27；当前镜像使用 Go 1.27.3 与 Node.js 26。部分前端测试依赖较新的 Node.js API，建议使用镜像一致的工具链。

在仓库根目录验证发布清单与更新器：

```sh
python3 scripts/release.py validate
python3 -m unittest discover -s deploy/updater -p 'test_*.py'
```

在 `head-web/` 中验证管理前端：

```sh
npm ci
npm test
npm run build
```

Head、Node 的 Go 测试应在各自目录运行，并对相关变更执行竞态检查与 `go vet`；Node 的内核构建需保留对应 build tags。涉及外网 GeoIP、系统防火墙、Docker 或远程设备的测试有环境依赖，不应将跳过或模拟测试解释为真实业务验收。Head 镜像构建会嵌入管理前端和公共主题，详见 [发布流程](releases/README.md)。

## 上游与许可证

感谢 [Lite](https://github.com/nuomiiiii/Lite)、[Lite-Plus](https://github.com/nuomiiiii/Lite-Plus)、[Lite-Plus-web](https://github.com/nuomiiiii/Lite-Plus-web)、[Lite-Plus-agent](https://github.com/nuomiiiii/Lite-Plus-agent)，以及 Xray、sing-box、EasyTier 和其他开源依赖。

本仓库采用**分组件许可证**，完整范围见 [LICENSE](LICENSE)：

| 组件 | 目录 | 许可 |
| --- | --- | --- |
| Head 后端 | `head/` | [MIT](head/LICENSE) |
| Node / Agent（含内嵌内核集成） | `node/` | [GPLv3](node/LICENSE) |
| Head 管理前端 | `head-web/` | [上游授权待确认](head-web/LICENSING.md)，不擅自宣称整体 MIT |
| ENB 自有主题、文档和工具 | `enb-theme/`、`docs/`、`scripts/`、`deploy/` | [MIT](LICENSES/MIT.txt)，第三方内容除外 |

导入基线及来源见 [UPSTREAM.md](UPSTREAM.md)。保留上游版权、NOTICE 和依赖许可证；目录改名不会消除这些义务。Head/Node 独立授权不等于整个仓库或镜像全部 MIT。分发 Node 需履行 GPL 对应源码等义务，捆绑 EasyTier、sing-box、Xray 等程序仍须遵循各自许可证。逐项发行审查仍需执行。

请勿提交真实域名、服务器地址、凭据、订阅 Token、私钥或运行数据。当前文档脱敏不等于清除 Git 历史，历史内容仍需另行审查。
