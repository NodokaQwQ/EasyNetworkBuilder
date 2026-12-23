# 上游来源

以下普通源码目录由 ENB 根仓库统一管理，导入日期为 2026-11-27。二次开发改动与 ENB 一起提交。

| 目录 | 原始上游 | 导入基线提交 |
| --- | --- | --- |
| `head/backend/` | https://github.com/nuomiiiii/Lite-Plus | `fb4fa1d2a8536630ca91abd94854bd7c61082021` |
| `node/` | https://github.com/komari-monitor/komari-agent and https://github.com/nuomiiiii/Lite-agent | `5ea143ff01a957c0aa31693c0e8a797ee7db46ce` (MIT) |
| `head/frontend/` | https://github.com/nuomiiiii/Lite-Plus-web | `d34e60a37544ecdfdfba9dbbf4e897c828585ef2` |

## 最终上游

Lite 与 Lite-Plus 的最终上游为 [Komari](https://github.com/komari-monitor/komari)。
ENB 当前 Head 直接导入的是 Lite-Plus；Komari 是其最终上游来源，当前主分支核验提交为
`745e6f0f2d41cfabf295f0137812db9031b2015e`。

Lite-Plus-agent 的最终上游为 [Komari Agent](https://github.com/komari-monitor/komari-agent)，
当前主分支核验提交为 `90ce9ce28c7481ebeaef94fca7fa66030675911d`。

上表用于追溯导入来源，现有源码包含后续 ENB 改动。各目录和依赖保留其许可证与版权声明。

后续同步上游应显式导入并审阅，不在这三个目录中运行面向上游的 `git push`。本地备份与运维状态不属于公开发行内容。

## ENB 组件命名与授权

- 原 `lite-plus` 目录现为 `head/backend/`，Go 模块为 `github.com/NodokaQwQ/EasyNetworkBuilder/head/backend`，保留上游 MIT 文件和 NOTICE。
- 原 `lite-plus-agent` 目录现为 `node/`，Go 模块为 `github.com/NodokaQwQ/EasyNetworkBuilder/node`，保留上游 GPLv3 文件。
- 原 `lite-plus-web` 目录现为 `head/frontend/`，使用 [MIT 许可证](head/frontend/LICENSE)。上游与第三方声明见 [head/frontend/LICENSING.md](head/frontend/LICENSING.md)。
- 旧环境变量、数据库文件名、协议字段、主题格式和迁移检测沿用必要的 Lite/Komari 兼容标识。产品展示使用 ENB，历史发行身份与上游归属保持原样。
- 子目录 `.github/` 是导入的上游自动化历史，不是本仓库生效的工作流。ENB 使用根 `.github/workflows/` 与 `scripts/release.py`；不要通过旧安装/自动发布脚本向上游发版。

完整许可范围见 [LICENSE](LICENSE)。

## Node 许可证边界

Komari Agent 的原始许可证是 MIT，但 Lite-Plus-agent 在其 `0.0.0.1` 发布中将自身
许可证改为 GPLv3；当前 Node 还包含 Lite-Plus-agent 与 ENB 的后续改动，以及进程内
集成的 sing-box/Xray。仅替换 Docker 基础镜像、程序名或上游链接，不能把这些派生代码
重新授权为 MITNC-1.0。若要让 Node 采用 MITNC-1.0，需要取得相关权利人的授权，或以
Komari Agent 为起点对非 Komari 部分进行独立重写并重新审计依赖；本次没有冒充完成该迁移。

## 提交历史与发布源码

默认分支从 2026-11-26 更换开发底座时开始保留 ENB 开发历史，以及此后的实际贡献。此前历史归档在 [`archive/pre-standalone-history-20261211`](https://github.com/NodokaQwQ/EasyNetworkBuilder/tree/archive/pre-standalone-history-20261211)。

2026-12-11 整理历史时，当前文件树与全部已发布标签保持一致。已发布版本仍按原标签、提交标识和镜像摘要追溯；上表的导入基线与各组件版权声明保留。已有旧克隆应先保存本地分支和修改，再从新的 `origin/master` 建立工作分支，避免将归档历史重新合回默认分支。
