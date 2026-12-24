# ENB Head 后端

Head 提供管理 API、数据库、监控任务、代理配置、订阅，以及经授权的 SSH 运维连接。管理前端位于 [`../frontend/`](../frontend/)，Node 位于独立的 [EasyNetworkBuilder-Node](https://github.com/NodokaQwQ/EasyNetworkBuilder-Node) 仓库。

安装与使用见[项目 README](../../README.md)和[使用指南](../../docs/guide.md)，版本与兼容升级路径见[发布目录](../../releases/README.md)。

## 开发

使用与根 README 和正式 Dockerfile 一致的 Go、Node.js 工具链。先构建管理前端，再将其产物复制到内嵌目录；资源布局见 [Web 资源说明](web/public/readme.md)。

在本目录执行：

```sh
go test ./...
go vet ./...
go build -o head .
./head server --listen 127.0.0.1:28777
```

程序使用工作目录下的 `data/` 保存数据库、实例密钥和其他持久数据。开发时使用独立目录，避免读取或修改正在运行实例的数据。

正式构建从仓库根目录使用 `deploy/easytier/Dockerfile` 和 `scripts/release.py`，将管理前端、公共主题和 EasyTier CLI 一并打包。

## 主要模块

| 目录 | 职责 |
| --- | --- |
| `cmd/` | 程序入口、启动和后台任务 |
| `database/` | 数据模型、存储、监控和迁移 |
| `web/rpc/jsonrpc/` | JSON-RPC、权限和传输适配 |
| `web/api/` | 登录、文件、流式会话等 HTTP 接口 |
| `web/mcp/` | MCP OAuth、授权和操作调度 |
| `nodemgt/` | 代理配置、用户、套餐与订阅 |
| `virtualnet/` | EasyTier、SSH、受管 Node 与宿主机服务管理 |
| `web/public/` | 内嵌管理界面和公共主题 |

## 专项文档

- [RPC2 服务端架构](web/rpc/jsonrpc/README.md)
- [订阅模板与客户端选择](docs/subscription-templates.md)
- [按服务器管理回程监测](docs/return-route-server-tasks.md)
- [MCP 授权编辑](docs/mcp-authorization-management.md)
- [MCP 长期授权](docs/mcp-long-term-authorization.md)
- [SQLite 升级备份](docs/sqlite-upgrade-backup-safety.md)
- [访客审计 RPC](docs/visitor-audit-rpc.md)

## 来源与许可

后端基于 [Lite-Plus](https://github.com/nuomiiiii/Lite-Plus)，当前 ENB Head 代码使用 [MITNC-1.0](LICENSE)；Lite / Lite-Plus 的最终上游为 [Komari](https://github.com/komari-monitor/komari)。Node 已迁移到独立 GPLv3 仓库。导入基线及上游项目见 [UPSTREAM.md](../../UPSTREAM.md)。

导入的上游安装脚本、`pkg/selfupdate` 和子目录工作流保留用于兼容和开发参考。ENB 使用根目录的部署、更新及发行流程；原生 Head 更新见[原生部署](../../deploy/native/README.md)，Compose 更新见[Head 更新器](../../deploy/updater/README.md)。
