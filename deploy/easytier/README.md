# EasyTier 接入与受管 Node 部署

通过已有 EasyTier RPC 发现设备并部署 Node。要创建网络、加入新成员或配置 SSH 观测点，见[单一网络管理](NETWORK.md)。

## Head 接入

- 在虚拟内网的“部署设置”填写 EasyTier RPC `host:port` 和可选实例名；留空时使用 `ENB_EASYTIER_RPC` / `ENB_EASYTIER_INSTANCE`。保存后无需重启 Head。
- CLI 路径通过 Head 运行环境的 `ENB_EASYTIER_CLI` 设置，默认 `easytier-cli`。
- Head 必须能访问 RPC；共享网络命名空间的示例见 `compose.override.example.yaml`，通过 `EASYTIER_SERVICE` 指定原服务名称。已有 host 网络部署应使用适合自身的 Compose 配置，不能混用 service 网络。
- RPC 白名单应只允许可信来源；不要把原始 EasyTier 配置、网络密钥或 RPC 暴露到公网。

## 网页面板入口

1. 部署设置：主控 HTTPS origin（如 `https://head.example.com`）及可选虚拟 IP 映射。证书必须匹配域名，映射仅影响新 Node 的容器 DNS。
2. 设备 SSH 配置：登录账号、端口、密码或密钥、独立核实的主机指纹，以及可选 sudo。凭据加密保存，不回显。
3. 权限与宿主机管理：保存 Node 功能权限、受管 Node Docker、宿主机终端/文件/命令和明确授权的 Compose 目录；需要管理员二次认证。
4. 确认部署：安装到 SSH 登录用户的 `~/enb/node`。遇到已有安装时，先检查现场；需要替换时备份数据并单独确认强制覆盖。

部署设置用于新安装的 Node。使用前准备好主控 HTTPS、DNS、目标 SSH 和 Docker Compose。

## 新部署与镜像获取

新部署从官方 Node stable 清单选择与 Head 和 Linux/amd64 兼容的最新数字版本，并固定镜像 digest。清单读取失败时，请检查网络或发布源后重试。现有 Node 升级另按来源版本校验。

镜像获取先检查本地缓存，再尝试最多20秒拉取。失败后按当前发现的虚拟 IP 数值顺序尝试其他已授权设备；候选须有匹配当前地址的可信 SSH 凭据及 Node Docker 权限。命中镜像缓存直接传输，否则拉取也限20秒。

传输通过 SSH 经 Head 协调，单次最多 5 分钟、2 GiB。Head 需能访问镜像仓库元数据，核对 amd64 manifest、config 和导入镜像 ID 后启动。获取失败时任务在注册或停止旧服务前结束，请检查拉取与中转条件。

## 宿主机流量

新受管 Node 使用 host 网络；安装脚本读取IPv4/IPv6默认路由，只选择带 `/sys/class/net/<接口>/device` 的出口并去重。物理出口与IPv6隧道并存时跳过隧道；只有隧道、桥接或没有可识别出口时拒绝。不统计所有接口以免重复计数；bond/VLAN/多出口/策略路由须人工核定。

所选接口写入受限 `.env` 的 `ENB_HOST_NICS`，通过 `AGENT_INCLUDE_NICS` 传给Node。面板在线采集配置如覆盖该值，应同步调整包含/排除规则。宿主机累计流量与用户内核用量是不同口径，不能将迁移后的累计跳差当作新流量。

host网络会直接占用宿主机端口。旧bridge部署不能为迁移流量口径而强制覆盖；应保留Token/快照，核定ports与IPv4/IPv6监听映射，安排维护窗口再手工修改和回退。

## 恢复、覆盖与升级

- 撤销仅停止固定受管项目，保留文件、Token、快照及面板关联；恢复使用原Compose，不套用最新安装模板。
- 强制覆盖会删除确认的受管目录及其中的代理配置和数据，执行前请自行备份。更新版本请使用「升级 Node」。
- 升级Node使用单独版本页，要求已保存Node Docker权限、二次认证与风险确认；停机快照与失败回滚边界见 `../updater/NODE.md`。
- 不接管旧 `~/enb-test`、其他Compose或自定义数据布局；需要单独规划保留数据迁移。

## 首次部署配置

Head 监听端口、数据挂载、网络模式、CLI 路径、反向代理及 systemd 在宿主机配置。更新器使用 root 控制的目录，参数见 `../updater/config.example.json`。

文档示例使用保留地址和示例域名。提交前检查凭据、私钥、运行数据库和部署资料；历史提交中的敏感内容需另行处理。
