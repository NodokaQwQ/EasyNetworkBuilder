# ENB Node 0.2.2

内嵌 [sing-box](https://github.com/SagerNet/sing-box/releases/tag/v1.14.9) 从 v1.14.4 升至 v1.14.9。独立模式继续使用已选版本，内嵌 Xray 保持 v26.11.9。

## 升级

适用 Linux/amd64，升级路径为 **Node 0.2.1 → 0.2.2**，需要 Head 0.2.21 或更高版本。备份节点数据后，在维护窗口打开「虚拟内网 → 升级 Node」，点击「立即检查 Node 更新」，选择 0.2.2 并升级。节点重新上线后，在「节点管理 → 代理内核」核对版本。

## 镜像与源码

- [源码标签 node-v0.2.2](https://github.com/NodokaQwQ/EasyNetworkBuilder/tree/node-v0.2.2)：`525ea4a9ef7a5a8e26acbee3396d0dfea794e69e`。
- 镜像：`docker.io/nodokaqwq/enb:node-v0.2.2` 和 `ghcr.io/nodokaqwq/enb:node-v0.2.2`。
- 两仓库 OCI index：`sha256:cadc82eeea1a4afa177f3be37f0363419e5a50600497ae4d8cf342cfd2c72583`。
- Linux/amd64 manifest：`sha256:ca12b2180b80270728101dce89901e0eb12b775777cc670bef1da89744848834`。

## 验证

- `go mod verify`、`with_quic,with_utls` 全包测试和 `go vet` 通过。防火墙包因普通用户权限不足，单独在隔离双栈网络命名空间复测通过。内核适配、运行时和更新包竞态测试通过。
- [镜像构建](https://github.com/NodokaQwQ/EasyNetworkBuilder/actions/runs/49225724381)和[正式镜像验收](https://github.com/NodokaQwQ/EasyNetworkBuilder/actions/runs/49226693221)通过。核对了 Docker Hub 镜像的源码提交、版本及实际链接的两款内核，验证了启动和权限参数。
- 隔离 Compose 以管理员权限执行受管升级脚本，验证从 0.2.1 升级、回滚到旧镜像、恢复停机快照、保留失败数据及再次升级提交。未连接线上节点或执行跨服务器 SSH 验收。
- 标签触发的 [Head Compose 更新器检查](https://github.com/NodokaQwQ/EasyNetworkBuilder/actions/runs/49225724442)等待 `/status` 就绪超时；上一条 master 构建的同一检查也失败。该检查使用 Head 镜像，独立于上述 Node 升级验收。
