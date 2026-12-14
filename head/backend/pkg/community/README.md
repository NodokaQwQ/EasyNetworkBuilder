# ENB 社区镜像

在 [catalog.yaml](catalog.yaml) 的 `apps` 追加一个应用并提交 PR。合并到 ENB `master` 后，支持当前格式的 Head 刷新即可读取，无需为每次清单更新发布新版本。清单包含 Compose 模板与文本配置，不托管镜像本身。

## 清单格式（schema 1）

- `id` 是唯一的默认项目名，长度 1 至 63 位，使用小写字母、数字、`-` 和 `_`，以字母或数字开头。填写 `name`、`description` 和默认宿主机 `port`（1 至 65535）。
- `compose` 使用 YAML 多行字符串。支持 `services` 和项目级命名卷 `volumes`。每个服务允许 `image`、`restart`、`ports`、`volumes`。优先使用有明确版本的公开镜像。
- 整个项目只发布一个 TCP 端口，格式为 `"{{BIND}}:{{PORT}}:80"`，最后一段为应用的容器端口。监听地址和端口由部署窗口填写。不要使用环境变量插值。
- 配置模板放在 `files` 映射中，以 `./文件名:/容器内路径:ro` 挂载。只接受平铺的文本文件，文件名以字母或数字开头，可含 `.`、`_`、`-`，最多 96 位。最多 8 个文件、合计 128 KiB；`compose.yaml` 单独限 64 KiB。不要提交凭据或私有数据。
- 以 `nginx` 为多配置文件示例，`uptime-kuma` 为数据卷示例，`it-tools` 为仅镜像示例。需要其他 Compose 字段时使用控制台「新建 Compose」。

提交前在 `head/backend` 运行 `go test ./pkg/community`，并将两个占位符替换为实际地址和端口，使用 `docker compose config` 校验，再在独立测试项目中验证镜像、挂载文件和服务端口。
