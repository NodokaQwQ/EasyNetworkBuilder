# 上游来源

以下普通源码目录由 ENB 根仓库统一管理，导入日期为 2026-11-27。二次开发改动与 ENB 一起提交。

| 目录 | 原始上游 | 导入基线提交 |
| --- | --- | --- |
| `head/backend/` | https://github.com/nuomiiiii/Lite-Plus | `fb4fa1d2a8536630ca91abd94854bd7c61082021` |
| `node/` | https://github.com/komari-monitor/komari-agent and https://github.com/nuomiiiii/Lite-agent | `5ea143ff01a957c0aa31693c0e8a797ee7db46ce` (MIT) |
| `head/frontend/` | https://github.com/nuomiiiii/Lite-Plus-web | `d34e60a37544ecdfdfba9dbbf4e897c828585ef2` |

上表用于追溯导入来源，现有源码包含后续 ENB 改动。各目录和依赖保留其许可证与版权声明。

后续同步上游应显式导入并审阅，不在这三个目录中运行面向上游的 `git push`。本地备份与运维状态不属于公开发行内容。

## ENB 组件命名与授权

- 原 `lite-plus` 目录现为 `head/backend/`，Go 模块为 `github.com/NodokaQwQ/EasyNetworkBuilder/head/backend`，保留上游 MIT 文件和 NOTICE。
- 原 `lite-plus-agent` 目录现为 `node/`，Go 模块为 `github.com/NodokaQwQ/EasyNetworkBuilder/node`，保留上游 GPLv3 文件。
- 原 `lite-plus-web` 目录现为 `head/frontend/`，使用 [MIT 许可证](head/frontend/LICENSE)。上游与第三方声明见 [head/frontend/LICENSING.md](head/frontend/LICENSING.md)。
- 旧环境变量、数据库文件名、协议字段、主题格式和迁移检测沿用必要的 Lite/Komari 兼容标识。产品展示使用 ENB，历史发行身份与上游归属保持原样。
- 子目录 `.github/` 是导入的上游自动化历史，不是本仓库生效的工作流。ENB 使用根 `.github/workflows/` 与 `scripts/release.py`；不要通过旧安装/自动发布脚本向上游发版。

完整许可范围见 [LICENSE](LICENSE)。

## 提交历史与发布源码

默认分支从 2026-11-26 更换开发底座时开始保留 ENB 开发历史，以及此后的实际贡献。此前历史归档在 [`archive/pre-standalone-history-20261211`](https://github.com/NodokaQwQ/EasyNetworkBuilder/tree/archive/pre-standalone-history-20261211)。

2026-12-11 整理历史时，当前文件树与全部已发布标签保持一致。已发布版本仍按原标签、提交标识和镜像摘要追溯；上表的导入基线与各组件版权声明保留。已有旧克隆应先保存本地分支和修改，再从新的 `origin/master` 建立工作分支，避免将归档历史重新合回默认分支。
