# 上游来源

以下目录自 2026-11-27 起作为普通源码目录，由 ENB 根仓库统一管理，不再是嵌套 Git 仓库或子模块。二次开发改动与 ENB 一起提交。

| 目录 | 原始上游 | 导入基线提交 |
| --- | --- | --- |
| `head/backend/` | https://github.com/nuomiiiii/Lite-Plus | `fb4fa1d2a8536630ca91abd94854bd7c61082021` |
| `node/` | https://github.com/nuomiiiii/Lite-Plus-agent | `2e33a53227a15640390a78ef261cfd6b055351c9` |
| `head/frontend/` | https://github.com/nuomiiiii/Lite-Plus-web | `d34e60a37544ecdfdfba9dbbf4e897c828585ef2` |

基线不是当前完整源码状态：包含后续 ENB 内核升级与虚拟内网管理等改动。各目录保留原许可证和版权声明，依赖组件仍遵守其各自许可证；统一存储不改变这些义务。

后续同步上游应显式导入并审阅，不在这三个目录中运行面向上游的 `git push`。本地备份与运维状态不属于公开发行内容。

## ENB 组件命名与授权

- 原 `lite-plus` 目录现为 `head/backend/`，Go 模块为 `github.com/NodokaQwQ/EasyNetworkBuilder/head/backend`，保留上游 MIT 文件和 NOTICE。
- 原 `lite-plus-agent` 目录现为 `node/`，Go 模块为 `github.com/NodokaQwQ/EasyNetworkBuilder/node`，保留上游 GPLv3 文件。
- 原 `lite-plus-web` 目录现为 `head/frontend/`。导入基线没有独立 LICENSE，授权范围见 [head/frontend/LICENSING.md](head/frontend/LICENSING.md)，不因重命名视为获得 MIT 授权。
- 旧环境变量、数据库文件名、协议字段、主题格式和迁移检测中的 Lite/Komari 名称可能作为兼容标识保留，不代表当前组件名。上游仓库 URL、版权、历史发行身份不改写。
- 子目录 `.github/` 是导入的上游自动化历史，不是本仓库生效的工作流。ENB 使用根 `.github/workflows/` 与 `scripts/release.py`；不要通过旧安装/自动发布脚本向上游发版。

完整许可边界见 [LICENSE](LICENSE)。本次命名与声明整理不更新旧镜像，不改历史标签，不部署线上。
