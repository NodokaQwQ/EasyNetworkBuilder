<p align="center">
  <img src="docs/brand/enb-logo.png" alt="ENB Logo" width="128" height="128" />
</p>

<h1 align="center">ENB · Easy Network Builder</h1>

**自托管的服务器监控、代理节点管理与虚拟内网运维面板。**

ENB 基于 [Lite-Plus](https://github.com/nuomiiiii/Lite-Plus) 及其配套 Web、Agent 二次开发，可在一个面板中管理服务器监控、Xray / sing-box、用户订阅、EasyTier 设备与宿主机。

[项目特点](#项目特点) · [界面预览](#界面预览) · [功能概览](#功能概览) · [快速开始](#快速开始) · [使用与配置指南](docs/guide.md) · [部署与更新](#部署与更新) · [开发](#开发) · [上游与许可证](#上游与许可证)

**分组件许可：[Head 后端 MIT](head/backend/LICENSE) · [Node GPLv3](node/LICENSE)**。管理前端上游授权待确认，完整范围见 [LICENSE](LICENSE)。

> [!IMPORTANT]
> 当前稳定版本见[发布目录](releases/README.md)（Linux/amd64）。官方镜像仓库：[`docker.io/nodokaqwq/enb`](https://hub.docker.com/r/nodokaqwq/enb)。

## 项目特点

### 从监控延伸到节点管理

在 CPU、内存、磁盘、流量和网络质量监测之外，统一管理代理入站、出站、路由、转发、用户、套餐、证书与订阅。服务器监控、宿主机流量和代理用户用量各有对应视图，不混为同一份计量数据。

### EasyTier 设备发现与单一网络接入

在「虚拟内网」查看设备地址、跳数与路径时延，配置 SSH 后即可部署和维护 Node。要向网络添加成员，可创建或导入一个 EasyTier 网络，规划 IPv4、选择连接入口，再部署服务器。详见[单一网络管理](deploy/easytier/NETWORK.md)。

### 区分 Node 与宿主机的权限

Node 内的终端、文件、命令、MCP、防火墙和服务保护分别授权；宿主机 SSH 终端、SFTP、命令以及指定 Compose 项目另行管理。敏感入口要求管理员二次认证，SSH 使用固定主机指纹校验，保存的凭据加密且不回显。

在「虚拟内网 → Head 宿主机」配置并核实 SSH 连接，即可在本机部署 Node，分别授权终端、SFTP、命令和容器管理。见[配置步骤](docs/guide.md#head-宿主机部署-node)。

### 服务管理与双目标工作台（0.1.0）

在工作台选择宿主机 SSH / SFTP 或 Node 容器，分别打开会话。权限按设备配置，详见[权限说明](deploy/easytier/PERMISSIONS.md)。

在「虚拟内网 → 权限与宿主机管理」启用宿主机容器管理并应用权限后，即可通过在线 Node 查看容器、镜像、网络与卷，编辑或新建 Compose 项目。此权限会给 Node 挂载 Docker Socket，通常等同宿主机 root 权限。详见[服务管理](docs/service-management.md)。

### 代理内核独立管理（0.1.0）

Xray 与 sing-box 可分别选择 Node 自带的集成内核，或从官方发行版选择精确版本。需要按用户限速或限制 IP 数时请选择集成模式。切换内核请安排维护窗口；统计与额度能力取决于所选版本及 API。见[内核管理说明](releases/0.1.0.md#外置代理内核管理head--node)。

### 可追溯的版本与更新流程

Head 与 Node 独立发布，从受信 Git 清单发现版本，按不可变镜像 digest 部署。Head 更新由宿主机独立更新器执行，无需向 Head 容器开放 Docker Socket；通过来源版本检查、停机快照、就绪校验和失败恢复控制升级过程。

### Material Design 3 界面

管理后台采用 Material You 风格的明暗配色、统一组件与图表样式，并使用 Inter、JetBrains Mono 和 Material Symbols。公共监控页与管理后台分离，内置 **ENB Material You** 主题，支持节点卡片、列表、流量与网络质量趋势以及节点详情。

### 与 Lite / Lite-Plus 的关系

ENB 的直接开发底座是 **Lite-Plus**，不是从零实现的监控系统。监控、双内核管理、订阅、账单、告警和部分远程能力继承自上游；EasyTier 接入、SSH 受管部署、分层权限、宿主机管理、ENB 发布更新流程和视觉改造是本项目重点扩展。控制端源码位于 `head/`，分为 `backend/` 和 `frontend/`，节点端位于 `node/`。上游归属、导入基线及原许可证保留在 [UPSTREAM.md](UPSTREAM.md) 与各组件声明中。

## 界面预览

以下截图使用虚构的设备、地址与流量数据，展示公共监控页和管理后台的操作入口。

### 公共监控大屏 · ENB Material You

![ENB 公共监控大屏：服务器概览、流量趋势、延迟曲线与节点卡片（虚构数据）](docs/images/public-dashboard.png)

### 管理后台 · EasyTier 虚拟内网

![ENB 虚拟内网：设备发现、SSH 配置与 Node 生命周期操作（虚构数据）](docs/images/virtual-network.png)

### Mesh 观测与 IPv4 规划

点击节点可查看观测到的直连和延迟；添加服务器时可查看已预留的 IPv4 和下一个建议地址。

![ENB Mesh 拓扑、虚拟 IPv4 地址规划与高级网络维护入口（虚构数据）](docs/images/mesh-ip-planning.png)

### Node 与宿主机分层授权

在设备权限页分别授权 Node 功能、宿主机 SSH / SFTP / 命令和指定 Compose 项目。宿主机命令使用 SSH 登录账号的权限。

![ENB Node 与宿主机分层权限：独立功能开关与 Compose 白名单（虚构数据）](docs/images/node-host-permissions.png)

### 卡片式容器管理与全页详情

选择服务器后，可按备注、容器名或镜像搜索卡片。点击卡片查看资源采样、端口和启动配置。

![ENB 容器卡片：服务器侧栏、资源采样与控制组件保护（虚构数据）](docs/images/container-cards.png)

<details>
<summary>展开查看全页详情、版本保留与 Compose 配置差异</summary>

在容器详情中可设置保留 0–100 个操作前版本，默认 1；选择 0 并确认即可关闭后续保存。版本保留配置与实际镜像，可写层文件、数据库和数据卷需单独备份。

![ENB 全页容器详情：独立版本数量、启动命令与端口映射（虚构数据）](docs/images/container-details.png)

编辑 Compose 时，先核对原项目的 YAML 与差异，点击「校验配置」，再确认应用。

![ENB Compose 配置编辑、差异预览与校验（虚构数据）](docs/images/service-config-diff.png)

更多画面见[完整图片索引](docs/images/README.md)，包括关闭版本保存确认、控制组件保护、资源清单、新建 Compose 和非交互命令。

</details>

### 代理内核独立管理 · 暗色模式

分别为 Xray 与 sing-box 选择运行模式和目标版本。开启自动升级后，Node 定期检查官方稳定版。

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

Hysteria2、TUIC、AnyTLS 使用 sing-box。为目标客户端选择订阅模板，在预览中核对节点与参数后导入客户端。详见[订阅文档](head/backend/docs/subscription-templates.md)。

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
| 安全加固（0.1.0） | 敏感请求同源检查、备份二次认证、设置键白名单、长连接凭据重验、请求/输出限额与日志脱敏 |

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

- 官方稳定镜像平台：**Linux / amd64**。
- Head 支持 systemd 安装脚本、原生可执行程序和 Docker Compose。受管 Node 仍通过 SSH 部署，目标机需要 Docker 和 Compose v2。
- 使用已有 EasyTier RPC 发现时，应先由管理员完成组网、RPC 访问控制及 Head 到 RPC 的连通性配置。
- 0.1.0 也可经 SSH 创建种子和部署成员；需 Docker Compose/TUN 等环境，不要求先入网或让 Head 接入。支持的系统可显式确认安装缺失依赖和放行端口，云安全组与入口可达性仍需人工处理。见[单一网络管理](deploy/easytier/NETWORK.md)。
- 正式访问需配置可信 HTTPS；内网映射不替代 TLS 证书和 DNS / 反向代理配置。

### 部署 Head（三选一）

**方式一：一键安装（推荐，systemd）**

自动选择稳定 Head 版本（Linux/amd64，需要 Python 3）：

```sh
curl -fsSL https://enb.oproxy.world/install.sh | sudo bash
```

安装脚本已上线；原生安装包将随下一次 Head Release 提供。

也可指定 [GitHub Release](https://github.com/NodokaQwQ/EasyNetworkBuilder/releases) 中已提供原生附件的版本：

```sh
curl -fsSL https://enb.oproxy.world/install.sh | sudo bash -s -- --version X.Y.Z
```

脚本下载并校验该版本的压缩包，安装并启动 `enb-head.service`，数据位于 `/var/lib/enb-head/data`。同版本可重跑；已有其他版本或部署冲突时会停止。

**方式二：原生可执行程序**。从同一 Release 下载 `enb-head-linux-amd64.tar.gz` 和对应的 `.sha256`，在下载目录运行：

```sh
sha256sum -c enb-head-linux-amd64.tar.gz.sha256
mkdir -m 700 enb-head
tar -xzf enb-head-linux-amd64.tar.gz -C enb-head
cd enb-head
./enb-head server --listen 127.0.0.1:28777
```

管理前端和公共主题已内嵌。需要 EasyTier 功能时，在宿主机另装 `easytier-cli`，可通过 `ENB_EASYTIER_CLI` 指定绝对路径；systemd 部署在 `/etc/enb-head.env` 配置后重启服务。

**方式三：Docker Compose**。在仓库根目录用 Compose v2 启动；默认镜像已固定到官方 digest，也可通过 `ENB_HEAD_IMAGE` 指定[稳定清单](releases/head-stable.json)中的镜像。

```sh
git clone https://github.com/NodokaQwQ/EasyNetworkBuilder.git
cd EasyNetworkBuilder
mkdir -p data && chmod 700 data
docker compose up -d
```

三种方式都从 `http://127.0.0.1:28777` 打开首次配置向导，再进入 `/admin`。远程初始化使用 SSH 隧道，对外服务配置 HTTPS 反向代理。备份时保留完整 `data/`（数据库、实例密钥及其他持久数据）。原生部署按[原生运行与升级说明](deploy/native/README.md)操作，Compose 实例使用[镜像更新流程](#部署与更新)。

### 接入受管 Node

1. 按 [EasyTier 接入说明](deploy/easytier/README.md) 配置已有 RPC 的访问方式。
2. 在「虚拟内网 → 部署设置」填写主控 HTTPS 地址、可选虚拟 IP 映射及 EasyTier RPC / 实例名。
3. 为目标设备配置 SSH，**从独立可信渠道核实主机指纹**，再保存凭据并测试连接。
4. 在「权限与宿主机管理」只授权所需功能，检查目标端口与部署条件后确认部署。
5. 等待 Node 回连，在设备详情核对采集网卡、内核配置，并从客户端连接所配置的代理。

部署前准备好 Docker、sudo 权限及所需端口。EasyTier 的依赖安装和端口放行在「高级维护」中单独操作。

## 部署与更新

| 场景 | 文档 |
| --- | --- |
| 首次使用、配置入口、常用运维流程与排障 | [使用与配置指南](docs/guide.md) |
| 原生 Head 的服务、数据位置和手工升级 | [原生 Head](deploy/native/README.md) |
| EasyTier 接入、SSH 部署、暂停 / 恢复与流量口径 | [接入与受管部署](deploy/easytier/README.md) |
| 单一网络创建 / 导入、未入网服务器接入与验证 | [单一网络管理](deploy/easytier/NETWORK.md) |
| Node 与宿主机授权、Compose 白名单及限制 | [权限边界](deploy/easytier/PERMISSIONS.md) |
| 服务扫描、受保护资源、Compose 与宿主机 Nginx 变更 | [服务管理](docs/service-management.md) |
| Head 独立更新器、首次接入、数据布局与失败恢复 | [Head 更新器](deploy/updater/README.md) |
| 受管 Node 升级、内核数据快照与回滚 | [Node 更新](deploy/updater/NODE.md) |
| 稳定清单、构建发布、兼容来源与供应链边界 | [版本目录与发布流程](releases/README.md) |
| 查看 Head / Node 0.1.0 的版本变更与兼容路径 | [0.1.0 发布说明](releases/0.1.0.md) |
| 此前已发布 Head 基线及验证范围 | [Head 0.0.5](releases/0.0.5.md) |

- 受管 Compose 部署可在面板检查更新，从稳定清单选择兼容版本。先更新 Head，待就绪后再单独更新 Node。
- Head 更新器需安装在宿主机上。使用单实例、本地 SQLite 和持久数据 bind 挂载；将更新器 Socket 目录挂给 Head。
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
| Head 监听、持久数据、网络模式及 CLI 路径 | Compose 配置、原生启动参数或 systemd 环境文件 |
| 更新器路径、Socket 与 systemd | root 控制的宿主机配置 |

## 部署前检查

- **选择采集网卡**：整机流量取自宿主出口网卡，用户和套餐用量取自代理内核。使用多出口、bond、VLAN 或隧道时，请核对包含和排除的网卡。
- **检查监听端口**：host 网络直接占用宿主机端口。准备从 bridge 迁移时，先保存 Token、配置与快照，核对 IPv4 / IPv6 监听和端口占用，再安排维护窗口。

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

感谢 [Lite](https://github.com/nuomiiiii/Lite)、[Lite-Plus](https://github.com/nuomiiiii/Lite-Plus)、[Lite-Plus-web](https://github.com/nuomiiiii/Lite-Plus-web)、[Lite-Plus-agent](https://github.com/nuomiiiii/Lite-Plus-agent)，以及 Xray、sing-box、EasyTier 和其他开源依赖。

本仓库采用**分组件许可证**，完整范围见 [LICENSE](LICENSE)：

| 组件 | 目录 | 许可 |
| --- | --- | --- |
| Head 后端 | `head/backend/` | [MIT](head/backend/LICENSE) |
| Node / Agent（含内嵌内核集成） | `node/` | [GPLv3](node/LICENSE) |
| Head 管理前端 | `head/frontend/` | [上游授权待确认](head/frontend/LICENSING.md)，不擅自宣称整体 MIT |
| ENB 自有主题、文档和工具 | `enb-theme/`、`docs/`、`scripts/`、`deploy/` | [MIT](LICENSES/MIT.txt)，第三方内容除外 |

导入基线及来源见 [UPSTREAM.md](UPSTREAM.md)。分发时保留上游版权、NOTICE 和依赖许可证；提供 Node 对应源码，并遵循 EasyTier、sing-box、Xray 等捆绑程序各自的许可证。

提交示例和排障资料前，请将域名、地址及凭据替换为演示值，排除私钥、订阅 Token 和运行数据。
