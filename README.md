<p align="center">
  <img src="docs/brand/enb-logo.png" alt="ENB Logo" width="128" height="128" />
</p>

<h1 align="center">ENB · Easy Network Builder</h1>

**自托管的服务器监控、代理节点管理与虚拟内网运维面板。**

ENB 基于 [Lite-Plus](https://github.com/nuomiiiii/Lite-Plus) 及其配套 Web、Agent 二次开发；Lite / Lite-Plus 的最终上游为 [Komari](https://github.com/komari-monitor/komari)。ENB 可在一个面板中管理服务器监控、Xray / sing-box、用户订阅、EasyTier 设备与宿主机。

[文档站](https://enb.oproxy.world) · [项目特点](#项目特点) · [快速开始](#快速开始) · [功能概览](#功能概览) · [使用与配置指南](docs/guide.md) · [部署与更新](#部署与更新) · [界面预览](#界面预览) · [开发](#开发) · [上游与许可证](#上游与许可证)

**分组件许可：[Head 后端 MIT](head/backend/LICENSE) · [Head 前端 MIT](head/frontend/LICENSE) · [Node MIT baseline](node/LICENSE) · [ENB 自有文档/工具 MITNC-1.0](LICENSES/MITNC.txt)**。历史 Lite-based Node 版本保持原许可证。完整范围见 [LICENSE](LICENSE)。

> [!IMPORTANT]
> 当前稳定版：**Head 0.2.24 · Node 0.2.21**（Linux/amd64），公共主题 1.2.2。安装包与变更见[发布目录](releases/README.md)。官方镜像仓库：[`docker.io/nodokaqwq/enb`](https://hub.docker.com/r/nodokaqwq/enb)。
>
> 可选预览版：[Head 0.3.0 Preview](releases/0.3.0.md)。0.2.24 用户可在面板中手动升级；默认安装仍使用正式版。

## 项目特点

### 从监控延伸到节点管理

在 CPU、内存、磁盘、流量和网络质量监测之外，统一管理代理入站、出站、路由、转发、用户、套餐、证书与订阅。服务器监控、宿主机流量和代理用户用量分别展示，便于按对应口径查看。

### EasyTier 设备发现与单一网络接入

在「虚拟内网」查看设备地址、跳数与路径时延，配置 SSH 后即可部署和维护 Node。要向网络添加成员，可创建或导入一个 EasyTier 网络，规划 IPv4、选择连接入口，再部署服务器。详见[单一网络管理](deploy/easytier/NETWORK.md)。

### 区分 Node 与宿主机的权限

Node 内的终端、文件、命令、MCP、防火墙和服务保护分别授权；宿主机 SSH 终端、SFTP、命令以及指定 Compose 项目另行管理。敏感入口要求管理员二次认证，SSH 使用固定主机指纹校验，保存的凭据加密且不回显。

在「虚拟内网 → Head 宿主机」配置并核实 SSH 连接，即可在本机部署 Node，分别授权终端、SFTP、命令和容器管理。见[配置步骤](docs/guide.md#head-宿主机部署-node)。

### 服务管理与双目标工作台

在工作台选择宿主机 SSH / SFTP 或 Node 容器，分别打开会话。权限按设备配置，详见[权限说明](deploy/easytier/PERMISSIONS.md)。

在「虚拟内网 → 权限与宿主机管理」启用宿主机容器管理并应用权限后，即可通过在线 Node 查看容器、镜像、网络与卷，编辑或新建 Compose 项目。此权限会给 Node 挂载 Docker Socket，通常等同宿主机 root 权限。详见[服务管理](docs/service-management.md)。

### 代理内核独立管理

Xray 与 sing-box 可分别选择 Node 自带的集成内核，或从官方发行版选择精确版本。需要按用户限速或限制 IP 数时请选择集成模式。切换内核请安排维护窗口；统计与额度能力取决于所选版本及 API。见[内核管理说明](releases/0.1.0.md#外置代理内核管理head--node)。

### 可追溯的版本与更新流程

Head 与 Node 独立发布，从受信 Git 清单发现版本。Head 原生安装使用独立 systemd 更新服务，Compose 默认附带 updater 容器；更新均经过来源版本检查、下载校验、停机快照、就绪校验和失败恢复。Docker Socket 只提供给 updater。

### 规则表单与用户订阅

在「节点管理 → 规则管理」用表单维护 DNS、域名、关键词、IP 网段和地区分流，或切换源码保留高级配置。Mihomo 与 Shadowrocket 可以引用自定义规则集，也可使用公开维护的在线列表。Shadowrocket 按用户分别提供节点订阅和配置文件链接，详见[规则管理指南](docs/rule-management.md)。

### Material Design 3 界面

管理后台采用 Material You 风格的明暗配色、统一组件与图表样式，并使用 Inter、JetBrains Mono 和 Material Symbols。公共监控页与管理后台分离，内置 **ENB Material You** 主题，支持节点卡片、列表、流量与网络质量趋势以及节点详情。

### 与 Lite / Lite-Plus 的关系

ENB 基于 **Lite-Plus** 二次开发。监控、双内核管理、订阅、账单、告警和部分远程能力继承自上游；EasyTier 接入、SSH 受管部署、分层权限、宿主机管理、ENB 发布更新流程和视觉改造是本项目重点扩展。Lite / Lite-Plus 的最终上游是 [Komari](https://github.com/komari-monitor/komari)，但这不改变导入代码的原许可证。控制端源码位于 `head/`，分为 `backend/` 和 `frontend/`，节点端位于 `node/`。上游归属、导入基线及原许可证保留在 [UPSTREAM.md](UPSTREAM.md) 与各组件声明中。

## 快速开始

### 环境要求

- 官方稳定版支持 **Linux / amd64**。
- Head 可通过 systemd 安装脚本、原生可执行程序或 Docker Compose 部署。
- 受管 Node 通过 SSH 安装，目标服务器需具备 Docker Compose v2、iproute2 及可用端口。
- EasyTier 成员部署还需要 TUN。网络接入步骤见[单一网络管理](deploy/easytier/NETWORK.md)。
- 正式访问配置域名、可信 HTTPS 和反向代理。

### 部署 Head（三选一）

**方式一：一键安装（推荐，systemd）**

在 Linux/amd64 服务器上执行，需要 Python 3.10+：

```sh
curl -fsSL https://enb.oproxy.world/install.sh | sudo bash
```

脚本选择当前稳定版，下载并校验原生安装包，启动 `enb-head.service` 和独立的 `enb-native-updater.service`，数据位于 `/var/lib/enb-head/data`。初始化后可在面板升级 Head。指定版本时使用：

```sh
curl -fsSL https://enb.oproxy.world/install.sh | sudo bash -s -- --version 0.2.24
```

**方式二：原生可执行程序**

从 [GitHub Release](https://github.com/NodokaQwQ/EasyNetworkBuilder/releases/latest) 下载 `enb-head-linux-amd64.tar.gz` 和对应 `.sha256`，在下载目录执行：

```sh
sha256sum -c enb-head-linux-amd64.tar.gz.sha256
mkdir -m 700 enb-head
tar -xzf enb-head-linux-amd64.tar.gz -C enb-head
cd enb-head
./enb-head server --listen 127.0.0.1:28777
```

管理前端和公共主题已内嵌。使用 EasyTier 发现时另装 `easytier-cli`，通过 `ENB_EASYTIER_CLI` 指定路径；systemd 环境项写入 `/etc/enb-head.env`。详见[原生部署](deploy/native/README.md)。

**方式三：Docker Compose**

```sh
sudo -i
git clone https://github.com/NodokaQwQ/EasyNetworkBuilder.git /opt/enb/head
cd /opt/enb/head
mkdir -p data && chmod 700 data
docker compose up -d
```

仓库 Compose 默认同时启动 Head 与 updater；Head 固定官方镜像 digest，updater 首次从随仓库分发的 Dockerfile 构建。项目、配置及父目录需要由 root 控制。请在项目目录运行 Compose，或显式设置 `ENB_PROJECT_DIR` 为项目的宿主机绝对路径。可通过 `ENB_HEAD_IMAGE` 指定首次部署镜像；升级后 `docker-compose.override.yaml` 记录生效版本，后续 `docker compose up -d` 会继续使用它。

三种方式均从 `http://127.0.0.1:28777` 打开初始化向导，再进入 `/admin`。远程初始化使用 SSH 隧道，随后配置 HTTPS 反向代理。备份时保留完整数据目录，更新步骤见[部署与更新](#部署与更新)。

### 接入受管 Node

1. 在「虚拟内网 → 部署设置」填写主控 HTTPS 地址、可选虚拟 IP 映射及已有 EasyTier RPC / 实例名；也可先[创建或导入网络](deploy/easytier/NETWORK.md)。
2. 为设备配置 SSH，从独立可信渠道核实主机指纹，保存凭据并测试连接。
3. 在「权限与宿主机管理」授权所需功能，检查端口和 Docker Compose 条件后确认部署。
4. 等待 Node 回连，核对采集网卡和指标，再配置代理、用户与订阅。

Head 本机也可部署 Node，步骤见[使用指南](docs/guide.md#head-宿主机部署-node)。

## 功能概览

### 监控与网络质量

| 模块 | 已实现能力 |
| --- | --- |
| 服务器监控 | CPU、内存、磁盘、负载、网络速率、累计流量、连接数、进程数、运行时间与在线状态；采集网卡等参数可配置 |
| 仪表盘 | 模块开关与排序、实时与历史曲线、流量排行、每日明细及续费日历 |
| 延迟监测 | IPv4 / IPv6 目标探测、延迟与丢包历史、网络质量告警 |
| 回程监测 | 运营商与线路识别、预期线路对比、状态与历史事件；按服务器管理多个目标，自动关联延迟监测 |
| 成本中心 | 多币种费用汇总、资费与计费周期、到期提醒、续费和附加费用记录 |
| 通知告警 | 离线、负载、延迟丢包和流量告警，多渠道分发、同类内容汇总及流量报告 |
| 公共主题 | 与管理 UI 独立，支持公开或私有站点、明暗模式、分组筛选、搜索与节点详情 |

### 代理内核与订阅

| 模块 | 已实现能力 |
| --- | --- |
| 双内核 | 集成 Xray / sing-box，管理内核配置并下发到配套 Node |
| 内核版本管理 | 每 Node / 内核选择集成或官方独立模式，历史版本、升降级、摘要校验、运行状态与能力差异；可单独开启自动升级 |
| 入站与出站 | VLESS、VMess、Trojan、Shadowsocks、HTTP、Hysteria2、TUIC、AnyTLS 等；按协议与内核支持 TLS / Reality；可从分享链接或已有入站导入出站 |
| 路由与转发 | 配置路由规则，连接线路机与落地入站，多条线路可复用落地 |
| 用户与套餐 | 用户启停、额度、有效期、套餐分配与用量统计 |
| 证书 | 代理入站相关证书管理与配置关联 |
| 订阅 | 节点列表及 Clash / Mihomo、sing-box、Loon、Surge 等客户端模板；Shadowrocket 节点与配置链接；按系统、套餐和订阅绑定，支持客户端识别、预览与二维码 |
| 规则管理 | Mihomo / Shadowrocket 基础配置与分流表单、源码编辑、规则排序、在线来源、自定义规则集及公开列表导入 |

Hysteria2、TUIC、AnyTLS 使用 sing-box。为目标客户端选择订阅模板，在预览中核对节点与参数后导入客户端。详见[订阅文档](head/backend/docs/subscription-templates.md)。

### 虚拟内网与受控运维

| 模块 | 已实现能力 |
| --- | --- |
| 设备发现 | 从已有 EasyTier RPC 读取设备名称、虚拟 IPv4 / IPv6、版本、跳数与路径时延，仅输出白名单字段 |
| 单一网络 | 创建 / TOML 或手动导入、密钥加密、SSH 部署、种子/成员验证与 SSH 观测点；高级模板、Mesh、IPv4 规划及受管实例维护 |
| SSH 接入 | 密码或密钥认证、独立核实主机指纹、连接测试，以及部署所需的可选 sudo 配置 |
| Node 生命周期 | 部署到 SSH 登录用户的 `~/enb/node`；任务状态、冲突检测、显式覆盖、撤销部署并保留数据、恢复原 Compose |
| 镜像获取 | 从稳定清单选择兼容 Node，先检查缓存、限时拉取；失败后可经已授权设备 SSH 中转，校验镜像身份后运行 |
| Node 权限 | 终端、文件、命令、MCP、防火墙、服务保护独立白名单；支持为受管 Node 应用权限并重建容器 |
| 宿主机管理 | SSH 网页终端、SFTP 文件和限时命令；受管 Node Docker 状态、日志与启停；其他明确授权 Compose 项目的状态、日志与启停 |
| 双目标工作台 | 默认宿主机 SSH，可另开 Node 容器标签；按设备关联和授权连接，SFTP 单独授权 |
| 服务管理 | 按服务器查看容器卡片、配置与操作前版本，编辑或新建 Compose，管理镜像、网络和卷；宿主机 Nginx 安装、反向代理 / TLS 与现有配置同步编辑 |
| 防火墙与服务保护 | 主机入站规则、禁止 ping、默认拒绝，以及按策略观察或封禁来源 IP；依赖 Node 功能开关、系统权限和相应后端 |
| 远程与 MCP | 终端、文件、任务与 MCP 授权；按站点、Node 本地开关和功能权限控制访问 |
| 账号安全 | 管理员登录、双因素认证、通行密钥、会话管理及敏感操作重新验证 |
| 安全加固 | 敏感请求同源检查、备份二次认证、设置键白名单、长连接凭据重验、请求/输出限额与日志脱敏 |

> [!WARNING]
> 在自有或已获授权的设备上使用，启用 HTTPS 与双因素认证，并按需授权。终端和命令使用 SSH / Node 运行账号的系统权限，Docker 访问通常等同宿主机 root 权限。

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

基础监控由 Node 直接连接 Head。需要虚拟内网时，可使用已有 RPC 或受管 SSH 观测点发现设备，也可先部署 EasyTier 成员，再关联并部署 Node。

## 部署与更新

| 场景 | 文档 |
| --- | --- |
| 首次使用、配置入口、常用运维流程与排障 | [使用与配置指南](docs/guide.md) |
| 原生 Head 的服务、数据位置、面板更新与手工恢复 | [原生 Head](deploy/native/README.md) |
| EasyTier 接入、SSH 部署、暂停 / 恢复与流量口径 | [接入与受管部署](deploy/easytier/README.md) |
| 单一网络创建 / 导入、未入网服务器接入与验证 | [单一网络管理](deploy/easytier/NETWORK.md) |
| Node 与宿主机授权、Compose 白名单及连接条件 | [权限说明](deploy/easytier/PERMISSIONS.md) |
| 容器配置与版本保留、Compose、资源与宿主机 Nginx | [服务管理](docs/service-management.md) |
| Head 独立更新器、首次接入、数据布局与失败恢复 | [Head 更新器](deploy/updater/README.md) |
| 受管 Node 升级、内核数据快照与回滚 | [Node 更新](deploy/updater/NODE.md) |
| 稳定清单、构建发布、兼容来源与镜像校验 | [版本目录与发布流程](releases/README.md) |
| 规则表单、在线来源、Shadowrocket 节点与配置订阅 | [规则管理](docs/rule-management.md) |
| 当前 Head 版本变化与升级路径 | [Head 0.2.24](releases/0.2.24.md) |

- 一键安装和默认 Compose 均包含独立更新器，在面板从稳定清单选择兼容版本。先更新 Head，待就绪后再单独更新 Node。
- Head 使用单实例和本地 SQLite；Compose 将完整数据放在一个 bind 目录。自定义部署的接入方式见更新器文档。
- 升级会短暂中断服务。请安排维护窗口并备份完整持久目录；回滚恢复停机快照，快照后的写入可能丢失。
- 恢复已暂停的 Node 使用原 Compose、镜像和数据。要更换版本，请使用「升级 Node」。
- 0.1.0 安全加固将退出登录、备份下载和主题切换改为 POST；旧书签/自定义脚本需调整。默认不信任代理转发的客户端 IP；反向代理部署应显式设置 `ENB_TRUSTED_PROXIES`（或兼容项 `LITE_TRUSTED_PROXIES`），仅列可信代理 IP / CIDR，不要全网信任。详见 [0.1.0 升级注意事项](releases/0.1.0.md#升级注意事项)。

### 配置入口

| 配置 | 位置 |
| --- | --- |
| 新 Node 的主控 HTTPS 地址与可选虚拟 IP | 虚拟内网 → 部署设置 |
| 已有 EasyTier RPC 与实例名 | 虚拟内网 → 部署设置；留空使用环境配置 |
| SSH 账号、端口、凭据、指纹及部署 sudo | 虚拟内网 → 对应设备 SSH 配置 |
| Node 权限、宿主机入口与 Compose 目录授权 | 对应设备 → 权限与宿主机管理 |
| 代理入站、出站、路由、用户与订阅 | 节点管理对应页面 |
| Mihomo / Shadowrocket 规则及自定义规则集 | 节点管理 → 规则管理 |
| Head 监听、持久数据、网络模式及 CLI 路径 | Compose 配置、原生启动参数或 systemd 环境文件 |
| 更新器路径、Socket 与 systemd | root 控制的宿主机配置 |

## 部署前检查

- **选择采集网卡**：整机流量取自宿主出口网卡，用户和套餐用量取自代理内核。使用多出口、bond、VLAN 或隧道时，请核对包含和排除的网卡。
- **检查监听端口**：host 网络直接占用宿主机端口。准备从 bridge 迁移时，先保存 Token、配置与快照，核对 IPv4 / IPv6 监听和端口占用，再安排维护窗口。

## 界面预览

以下画面于 2026-12-11 从 Head 0.2.23 与公共主题 1.2.2 的界面组件生成，使用虚构设备、地址和指标。完整图片与复现步骤见[图片说明](docs/images/README.md)。

### 公共监控大屏

![ENB 公共监控：服务器、当前速率与网络质量趋势（虚构数据）](docs/images/public-dashboard.png)

### 规则管理与配置表单

在一个页面维护 Mihomo 与 Shadowrocket，选择域名、关键词、IP 网段和地区规则，调整顺序并预览生成配置。

![规则管理：基础配置、匹配方式、策略及规则排序（虚构数据）](docs/images/rule-form.png)

![自定义规则集：导入公开列表并供模板共用（虚构数据）](docs/images/custom-rule-sets.png)

### EasyTier 虚拟内网

![虚拟内网：设备发现、Head 宿主机、SSH 关联与 Node 操作（虚构数据）](docs/images/virtual-network.png)

### 容器与服务

![容器管理：服务器侧栏、运行状态和资源采样（虚构数据）](docs/images/container-cards.png)

### 宿主机 Nginx

![本机 Nginx：运行状态、配置同步与反向代理（虚构数据）](docs/images/nginx-management.png)

<details>
<summary>查看 Mesh、权限、容器详情、Compose 和代理内核</summary>

![Mesh 直连观测与 IPv4 规划（虚构数据）](docs/images/mesh-ip-planning.png)

![Node 与宿主机分层权限（虚构数据）](docs/images/node-host-permissions.png)

![容器详情与操作前版本保留（虚构数据）](docs/images/container-details.png)

![Compose 配置草稿、差异与校验（虚构数据）](docs/images/service-config-diff.png)

![代理内核独立管理（虚构数据，暗色模式）](docs/images/proxy-core-manager.png)

</details>

## 开发

```text
head/             Head 控制端
  backend/        后端（Go、Gin、GORM）
  frontend/       管理前端（React、TypeScript、MUI、Vite）
node/             Node 与 Xray / sing-box 集成
enb-theme/         ENB Material You 公共监控主题
deploy/easytier/   接入、受管部署、镜像构建与验收工具
deploy/updater/    独立 Head 更新器与 Node 更新说明
releases/         Head / Node 稳定版本清单与发布说明
scripts/          ENB 版本验证、构建与发布工具
docs/images/      仅含虚构数据的文档图片
```

`head/` 和 `node/` 均为根仓库管理的普通源码目录，并非子模块。`head/backend/` 和 `node/` 使用独立 Go 模块，通过网络协议通信，不互相导入实现。构建以各目录的依赖文件和 Dockerfile 为准：Head 的 `go.mod` 要求 Go 1.26.10，Node 要求 Go 1.27；当前镜像使用 Go 1.27.3 与 Node.js 26。部分前端测试依赖较新的 Node.js API，建议使用镜像一致的工具链。

在仓库根目录验证发布清单与更新器：

```sh
python3 scripts/release.py validate
python3 -m unittest discover -s deploy/updater -p 'test_*.py'
```

在 `head/frontend/` 中验证管理前端：

```sh
npm ci
npm test
npm run build
```

在 `head/backend/` 和 `node/` 中分别执行 Go 测试和 `go vet`；Node 的内核测试使用对应 build tags。GeoIP、系统防火墙、Docker 和远程设备相关测试需要相应环境。Head 镜像内嵌管理前端和公共主题，详见[发布流程](releases/README.md)。

## 上游与许可证

感谢 [Komari](https://github.com/komari-monitor/komari)、[Komari Agent](https://github.com/komari-monitor/komari-agent)、[Lite](https://github.com/nuomiiiii/Lite)、[Lite-Plus](https://github.com/nuomiiiii/Lite-Plus)、[Lite-Plus-web](https://github.com/nuomiiiii/Lite-Plus-web)、[Lite-Plus-agent](https://github.com/nuomiiiii/Lite-Plus-agent)，以及 Xray、sing-box、EasyTier 和其他开源依赖。

本仓库采用**分组件许可证**，完整范围见 [LICENSE](LICENSE)：

| 组件 | 目录 | 许可 |
| --- | --- | --- |
| Head 后端 | `head/backend/` | [MIT](head/backend/LICENSE) |
| Node / Agent（MIT baseline） | `node/` | [MIT](node/LICENSE) |
| Head 管理前端 | `head/frontend/` | [MIT](head/frontend/LICENSE) |
| ENB 自有主题、文档和工具 | `enb-theme/`、`docs/`、`scripts/`、`deploy/` | [MITNC-1.0](LICENSES/MITNC.txt)，第三方内容除外 |

导入基线及来源见 [UPSTREAM.md](UPSTREAM.md)。分发时保留上游版权、NOTICE 和依赖许可证；提供 Node 对应源码，并遵循 EasyTier、sing-box、Xray 等捆绑程序各自的许可证。

提交示例和排障资料前，请将域名、地址及凭据替换为演示值，排除私钥、订阅 Token 和运行数据。
