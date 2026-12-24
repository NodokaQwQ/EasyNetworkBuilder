# Node 与 Komari Agent 重写审计

> 历史记录：本文记录独立拆仓前的 Node/Komari 迁移评估，不描述当前
> `EasyNetworkBuilder-Node` 仓库的最新实现或发布状态。

核查日期：2026-12-23。对比当前 `node/`、上游 Lite-Plus-agent 结构和
`komari-monitor/komari-agent` main `90ce9ce28c7481ebeaef94fca7fa66030675911d`。
本文件是工程迁移结论，不是完整法律意见或依赖许可证审计。

## 结论

可以以 Komari Agent 为 MIT 起点重新实现 ENB Node 的行为和接口，但不能把当前
Node 直接换底、改模块名或改许可证。当前 Node 是 Lite-Plus-agent GPLv3 基线的
后续改动，并且进程内直接链接 sing-box；重写必须重新实现 GPL 基线中的行为，且
必须把代理内核从 Node 进程中外置，或为随发行的每个内核保留独立许可证边界。

“功能和接口不变”可以作为验收目标，但不是代码迁移的捷径：当前 Head 使用的是
Lite-Plus 扩展协议，不是 Komari Agent 当前的完整协议。

## 差异规模

当前 Node 约 355 个已跟踪源码文件，Komari Agent 约 148 个；当前 Node 独有或
大幅扩展的主要区域如下：

| 区域 | 当前 Node | Komari Agent | 迁移判断 |
| --- | --- | --- | --- |
| 监控、网络探测、基础上报 | 有 | 有 | 可从 Komari 起步，按现有字段回归 |
| WebSocket、任务执行、PTY | 有 | 有 | 可复用设计并重写，保留当前线协议 |
| `nodemgt/` 双内核、用户、额度、IP 限制 | 有，约 87 个文件 | 无 | 必须独立重写 |
| `firewall/` | 有，约 67 个文件 | 无 | 必须独立重写 |
| `protection/` | 有，约 16 个文件 | 无 | 必须独立重写 |
| `containers/` | 有，约 14 个文件 | 无 | 必须独立重写 |
| MCP 文件/远控权限/运行时配置回执 | 有 | 有基础终端/文件能力，但接口不同 | 建立兼容适配层并重写 |
| 自更新、迁移、Lite 兼容布局 | 有 | 有 Komari 自己的实现 | 按 ENB 现有行为重写 |

## 必须保持的外部契约

以下契约应先冻结为测试 fixture，再替换实现：

- CLI 参数、环境变量、JSON 配置优先级和历史迁移字段，尤其是
  `--endpoint`、`--token`、`--enable-remote-control`、`--remote-permissions`、
  `--config`、监控筛选项、DNS/IP 族和压缩开关。
- 当前上报入口 `/api/clients/v2/rpc?token=...`，当前远程入口
  `/api/clients/remote`，以及当前 Node 与 Head 使用的认证头、gzip 和 WebSocket
  心跳行为。
- 当前 JSON-RPC 方法集合：基础上报、任务、ping/route、MCP exec/file、远程连接、
  运行时配置、`nodemgt.*`、防火墙和保护功能。Komari Agent 当前集合包含
  `agent.terminal.request`、`agent.file` 和版本切换，但不包含 ENB 当前的
  `nodemgt.*`、防火墙、保护和 MCP 扩展，不能直接替换。
- BasicInfo 字段、运行时配置状态/回执、任务结果、流量统计、在线状态和错误语义。
- 终端/文件/MCP WebSocket 帧格式、权限拒绝结果、会话保活、文件传输上限和重连行为。
- 受管容器的 `/app/node` 身份、`/.enb-node-container` 标记、持久化目录、升级清单
  和失败恢复语义。

## 许可证边界

- Komari Agent 的原始代码是 MIT，可以作为行为和工程结构的参考；直接复制的文件
  必须保留其 MIT 版权和许可，不应把上游部分伪装成仅 MITNC-1.0。
- 当前 Node 直接依赖 `github.com/sagernet/sing-box`，并在
  `node/nodemgt/coreadapter` 内调用其 Go API。sing-box 的许可证为 GPLv3-or-later，
  因此“重写 Agent 层”本身不足以让含内嵌 sing-box 的 Node 成为 MIT。
- Xray-core 当前为 MPL-2.0，但仍需随发行保留其声明；它与 sing-box 的处理不能
  混为一个许可证。
- 目标应是 MIT/ MITNC 的 Node 控制面 + 独立代理内核组件。若继续随同一镜像发行
  GPL 内核，镜像和完整发行包仍须清楚列出 GPL 组件及对应源码材料。

## 推荐迁移顺序

1. **冻结契约**：从当前 Node 测试和 Head 调用中提取 CLI、HTTP、WebSocket、JSON-RPC、
   BasicInfo、任务、MCP、远控和升级 fixture；这些测试先在现有 Node 上通过。
2. **建立新底座**：从 Komari Agent 当前 MIT 代码建立独立 `node-next/` 工作树，先只
   实现监控、连接、上报、任务、终端、文件和更新，模块路径与发行入口使用 ENB。
3. **兼容 Head 协议**：实现当前 ENB/Lite-Plus 的 `/api/clients/v2/rpc`、WebSocket
   事件和扩展 JSON-RPC，不改变 Head 的请求和响应；Komari 原生协议只作为内部参考。
4. **逐域重写 ENB 能力**：按 `runtime config → MCP → containers → firewall/protection
   → nodemgt` 顺序，每个域以 fixture、单元测试和真实隔离测试验收。
5. **外置代理内核**：设计 Node 与 Xray/sing-box 的本机受控 API/进程协议，保持用户
   和 Head 看到的配置、用量、IP 限制及错误语义；不能把 GPL Go 包继续链接进新 Node。
6. **双跑比较**：同一 Head、同一配置和隔离代理流量同时运行旧 Node 与新 Node，比较
   上报 JSON、控制回执、用户用量、连接 IP、重启恢复、升级回滚和权限拒绝结果。
7. **替换发行**：只有协议回归、代理内核外置、依赖许可证清单和跨平台构建都通过后，
   才替换稳定 Node 镜像；旧 GPL Node 版本仍按历史版本许可证保留。

## 可行性判断

工程上可行，预计是大规模重写而不是一次性移植。最难且不能省略的是 `nodemgt` 的
内核适配/额度/IP 限制和当前 Node 与 Head 的扩展协议；若要求保留“进程内 sing-box
完整能力”这一实现约束，则不能同时达到“Node 整体 MIT”。

## Sidecar 第一阶段

MIT Node 已加入可选 `ENB_NODE_SIDECAR_SOCKET` / `--sidecar-socket` Unix socket
边界。配置后才声明 `nodemgt`、`firewall`、`protection` 和 `host-containers`
能力；未配置 helper 时不伪装支持。

旧 GPL Node runtime 已提供独立 sidecar 入口并发布为
`docker.io/nodokaqwq/enb:node-sidecar-v0.3.0`，源码标签为
`node-sidecar-v0.3.0`。第一阶段真实验证了 `nodemgt.control/coreCheck`：sidecar
启动旧核心、先发异步 `core_status`，再按请求 ID 返回 `nodemgt.controlResult`。
MIT 客户端会跳过异步报告，避免把它误当同步回执。后续要继续接入 usage/presence、
firewall 和 containers，并完成共享 socket + `/app/nodemgt` 的容器链路验收。
