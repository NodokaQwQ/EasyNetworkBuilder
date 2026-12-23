# ENB Node 0.3.0 本地候选

这是 Node 0.3.0 的本地构建验收记录模板，不代表已推送或已发布到 stable feed。

- 目标平台：Linux/amd64。
- 待验收：在 Head 0.3.0 下从 Node 0.2.21 升级，验证启动、权限、回连和失败回滚。最低兼容 Head 版本尚未确认。
- 当前构建使用 Komari/Lite-agent MIT 基线：`line=mit`、`license=MIT`、`deprecated=false`、`installable=true`。
- `source_tag=node-v0.3.0` 是预定标签名。本地记录以构建标识和 `local_image_id` 区分镜像。

构建和记录命令见[本地候选流程](README.md#node-030-本地候选不推送)。
