# ENB Node 0.2.21

适用 Linux/amd64，升级路径为 **Node 0.2.2 → 0.2.21**，要求 Head 0.2.24 或更高版本。

## 社区镜像部署

支持在「服务管理 → 部署与资源 → 社区镜像」中选择 Nginx、Caddy、Uptime Kuma 或 IT-Tools 模板，核对项目名、监听地址、端口和配置后一键部署。Node 会在 `/srv/compose-apps/<项目名>` 创建独立项目，已有目录或同名项目不会被覆盖。部署失败的预检阶段会清理本次创建的文件；进入启动阶段后保留配置，便于检查宿主机状态。

需要先在 Head 的「权限与宿主机管理」中启用 Node 宿主机容器管理，并完成管理员身份验证。旧版 Node 仍可由 Head 预览模板，但不支持一键部署。

## 镜像与源码

- [源码标签 node-v0.2.21](https://github.com/NodokaQwQ/EasyNetworkBuilder/tree/node-v0.2.21)：`d0b5a8b7002907ff527c40714f11a47230782a79`。
- 镜像：`docker.io/nodokaqwq/enb:node-v0.2.21` 和 `ghcr.io/nodokaqwq/enb:node-v0.2.21`。
- OCI index：`sha256:dfcc5b811273e6dc06f34318e3ee4d6308f388852fa1088911df97d1f101e972`。
- 配套 Head：0.2.24；内嵌 sing-box v1.14.9 和 Xray v26.11.9 保持不变。

## 验收

- Node 全包 `with_quic,with_utls` 测试、竞态测试、`go vet`、隔离双栈防火墙测试、Head 社区清单及发布脚本测试通过。
- [Node 0.2.21 验收](https://github.com/NodokaQwQ/EasyNetworkBuilder/actions/runs/49305063919)使用正式 Docker Hub 镜像，核对版本、源码提交、启动冒烟和权限参数。
- 实际 Compose 验证从 Node 0.2.2 升级、失败回滚和数据快照恢复；Nginx/Caddy 模板通过 Node 官方 Compose helper 部署并访问，重复项目部署被拒绝。
- 未连接线上 Node，未移动 Docker `latest` 标签。
