# ENB 版本目录

## 当前稳定版本（2026-12-24）

当前稳定版本为 Head `0.4.9.1`、Node `0.4.5`，均为 Linux/amd64。Head 镜像的 canonical registry 是 `docker.io/nodokaqwq/enb`，Node 镜像来自独立的 `EasyNetworkBuilder-Node` 仓库；面板和 Compose 始终使用稳定清单中的 immutable digest。

Head `0.4.9.1` 已发布 Docker 镜像。尤其 `0.3.1`～`0.4.4` 的 Docker 与原生附件 hash 不同，严格校验的原生安装器会拒绝它们。不得将 catalog 中 Docker 的 hash 改成原生附件的 SHA。

- Head `0.4.9.1`：修复 EasyTier peer ID 重启后已有 Node 关联丢失；镜像摘要见 [`head-stable.json`](head-stable.json)。
- Node `0.4.5`：稳定构建继续使用纯数字上报版本，并允许带 hash 的 Node `0.4.2/0.4.3/0.4.4` 迁移；镜像摘要见 [`node-stable.json`](node-stable.json)。

以下为历史版本和验收记录。

## Head 0.3.0 Preview（2026-12-21）

可选预览版，支持 **Head 0.2.24 → 0.3.0**。新增监测概览、Telegram 查询与小程序入口、设备档案清理和版本选择，调整服务管理选机。默认安装仍为 0.2.24，详见[发布说明](0.3.0.md)。

## Node 0.2.21（2026-12-14）

支持从「服务管理 → 部署与资源 → 社区镜像」一键部署 Compose 项目。升级路径为 **Node 0.2.2 → 0.2.21**，要求 Head 0.2.24 或更高版本。镜像与验收记录见 [node-0.2.21.md](node-0.2.21.md)。

## Head 0.2.24（2026-12-14）

虚拟内网 Node 操作共用 30 分钟身份验证，调整侧栏导航，新增社区镜像目录与模板预览。新版原生安装包和默认 Compose 部署随附独立更新器。升级路径为 **Head 0.2.23 → 0.2.24**，兼容性和验收记录见 [0.2.24.md](0.2.24.md)。

## Node 0.2.2（2026-12-14）

内嵌 sing-box 从 v1.14.4 升至 v1.14.9。适用于 Linux/amd64，升级路径为 **Node 0.2.1 → 0.2.2**，要求 Head 0.2.21 或更高版本。镜像与验证记录见 [node-0.2.2.md](node-0.2.2.md)。

## Head 0.2.23（2026-12-10）

新增规则管理、基础配置与匹配规则表单、在线和自定义规则集，以及 Shadowrocket 用户节点 / 配置订阅和二维码。同步控制台文案与公共主题 1.2.2。升级路径为 **Head 0.2.22 → 0.2.23**，配套 Node 为 0.2.1。镜像身份、原生附件及升级回滚验证见 [0.2.23.md](0.2.23.md)。

## Head 0.2.22（2026-12-10）

仅发布 Head，Node 保持 0.2.1。新增远程工作台入口、宿主机 Nginx APT 安装、反向代理/TLS 与配置同步和编辑；原生安装附件随 [GitHub Release](https://github.com/NodokaQwQ/EasyNetworkBuilder/releases/tag/head-v0.2.22) 发布。仅开放 **Head 0.2.21 → 0.2.22**，镜像与验证边界见 [0.2.22.md](0.2.22.md)。

## Head 0.2.21 / Node 0.2.1（2026-12-05）

自动申请和续期证书改用 ECDSA P-384，同时包含界面、文档和 Node 更新状态调整。升级路径为 Head 0.2.2 → 0.2.21、Node 0.2.0 → 0.2.1；先更新 Head。镜像身份与验证记录见 [0.2.21.md](0.2.21.md)。

Head、Node 的 ENB 正式版本分别从 **0.0.1** 起步，旧测试版本见历史清单。正式版本支持 `MAJOR.MINOR.PATCH` 和 `MAJOR.MINOR.PATCH.FIX`，第四段用于小修补版本。

## Head 0.2.2（2026-12-03）

只更新 Head，Node 保持 0.2.0。修复重名／改名、外部链接及分享往返丢参，补齐 Mihomo VLESS XHTTP、当前 Loon XHTTP／gRPC 与新版 Surge VLESS／HTTPUpgrade 原生适配；无法映射字段明确警告。仅开放 **Head 0.2.1 → 0.2.2**。

Linux/amd64。源码回归、镜像冒烟、升级／失败回滚及 Mihomo 两版连接验证通过。镜像身份与客户端验证记录见 [0.2.2.md](0.2.2.md) / [GitHub Release](https://github.com/NodokaQwQ/EasyNetworkBuilder/releases/tag/head-v0.2.2)。

## Head 0.2.1（2026-12-03）

只更新 Head，Node 保持 0.2.0；新增显式授权的 Head 宿主机 SSH 接入，复用独立 Node 的部署与管理，修正进度条／滑块配色并内置 ENB 主题 1.2.1。仅开放 **Head 0.2.0 → 0.2.1**。干净源码及版本标签提交 `ef561b8890200226bd1b8ce296c9e31bc922aaba`，远端 index digest `sha256:8ca09dce8f9d965d13657217c3a7adb33bb542f59e744286a0e60d30fc45200e`，仅 Linux/amd64。

镜像、升级与健康检查失败后的数据回滚验证通过，完整记录见 [0.2.1.md](0.2.1.md) / [GitHub Release](https://github.com/NodokaQwQ/EasyNetworkBuilder/releases/tag/head-v0.2.1)。

## Head / Node 0.2.0（2026-12-03）

两组件统一更新至 **0.2.0**：新增 Node 显式授权的 Docker / Compose 容器管理、容器配置与版本保留，补齐 XHTTP / AnyTLS / TUIC 等高级协议参数，统一 MD3 界面，内置 ENB 主题升至 1.2.0，概览显示 Node 实际上报的核心版本。完整镜像身份、功能与限制见 [0.2.0.md](0.2.0.md)。

| 组件 | 唯一升级来源 | 最低 Head | GitHub Release |
| --- | --- | --- | --- |
| Head 0.2.0 | 0.1.1 | — | [Head 0.2.0](https://github.com/NodokaQwQ/EasyNetworkBuilder/releases/tag/head-v0.2.0) |
| Node 0.2.0 | 0.1.0 | 0.2.0 | [Node 0.2.0](https://github.com/NodokaQwQ/EasyNetworkBuilder/releases/tag/node-v0.2.0) |

共同干净构建提交 `86438a32d52818d78a2f7bea53ad51795bc213f0`，仅 Linux/amd64。Head index digest `sha256:4fdf744457031e5a4a62cee5edcefdb2a219c25f5e10b8d29a597238ece75e4f`，Node `sha256:6f802c927b789152d4e988a0444ca53058c27c4766a74c1af38595e498cbf6bf`。两镜像、源码标签、稳定目录与发布页分别维护，旧历史保留。

源码回归、Head 升级与失败回滚、Node 升级与回连、容器重建和版本轮换验证通过。**先升级 Head 并确认就绪，再单独升级 Node**；需要容器管理时，在权限页启用并应用权限。测试条件与完整记录见 [0.2.0.md](0.2.0.md)。

## Head 0.1.1（2026-11-29）

本次只更新 Head，Node 保持 0.1.0。修复首次服务授权，并支持复用已发现网络配置、补全缺失信息后登记托管。镜像 `docker.io/nodokaqwq/enb:head-v0.1.1`，Linux/amd64，干净构建源码 `3833f66604238886f882f4f8b1309288954040cc`，远端 index digest `sha256:19a35b5707ab9ecd10e38c8ec319f0562dc696dd8d3768d2ce13352edbbd0d3b`。

升级路径为 **Head 0.1.0 → 0.1.1**，沿用独立宿主机更新器与数据布局。隔离升级、失败回滚、镜像冒烟和源码测试通过，完整记录见 [0.1.1.md](0.1.1.md) / [GitHub Release](https://github.com/NodokaQwQ/EasyNetworkBuilder/releases/tag/head-v0.1.1)。

## Head / Node 0.1.0（2026-11-29）

两组件版本均为 **0.1.0**，功能、镜像身份和测试记录见 [Head + Node 合并说明](0.1.0.md)。

| 组件 | 版本 | 唯一升级来源 | 最低 Head | 发布状态 |
| --- | --- | --- | --- | --- |
| Head | 0.1.0 | 仅 0.0.5 | — | 镜像已推送；隔离升级/回滚通过 |
| Node | 0.1.0 | 仅 0.0.1 | 0.1.0 | 镜像已推送；隔离事务、真实回连/集成模式上报通过 |

支持 Linux/amd64，先更新 Head，再单独更新 Node。隔离升级、失败回滚、Node 回连和源码测试通过，具体测试条件见合并说明。

GitHub Release：[Head 0.1.0](https://github.com/NodokaQwQ/EasyNetworkBuilder/releases/tag/head-v0.1.0) / [Node 0.1.0](https://github.com/NodokaQwQ/EasyNetworkBuilder/releases/tag/node-v0.1.0)。

## 文件与发现

- 面板当前从 stable 清单读取 Head `0.4.9.1` / Node `0.4.5` 的适用版本，历史镜像身份与升级路径见对应版本说明。

- `versions.json.head`：主仓库下一次 Head 发布游标。`node` 为历史参考值，Node 发布游标由独立仓库维护；Node catalog 同步不要求同步推进主仓库的 Node 游标。
- `head-stable.json` / `node-stable.json`：Head 统一维护的已发布、已验证镜像目录，Node catalog 由 Node 仓库发布工作流自动提交更新。
- 默认 HTTPS：`https://raw.githubusercontent.com/NodokaQwQ/EasyNetworkBuilder/master/releases/<head|node>-stable.json`。
- 首次安装与历史测试版本迁移见 [0.0.1.md](0.0.1.md)。受管部署使用 `~/enb/node`；旧 `~/enb-test` 请按迁移说明处理。
- 当前源码的一键安装与默认 Compose 已包含独立更新器；旧版原生包和自定义部署按[更新器说明](../deploy/updater/README.md)接入。
- Head 页面初始化、打开更新弹窗、每30～35分钟检查，支持“立即检查”；Node升级页轮询任务并使用后端30分钟目录缓存，可手动强制检查。未打开面板时没有前端定时检查，不进行无人值守自动升级。
- Head 与 Node 都动态读取 Git 清单，后续发布 Node 不必重发 Head。失败显示检查错误，不能当作“已是最新”；提交升级时重新取清单，冻结核验后的 digest，网络失效不阻止回滚。
- Head 的发现由后端HTTPS查询；实际执行由宿主机更新器独立读取自己的 `release_url` 再核验。两者必须指向相同受信目录。可用 `ENB_HEAD_RELEASE_URL`、`ENB_NODE_RELEASE_URL` 覆盖后端地址（只允许HTTPS），变更前核对 updater 配置。
- 仓库必须允许部署机器读取原始文件。私有仓库、404、限流或代理故障会显示检查失败；不要把访问Token放进URL/Compose/发布清单。

## 发布步骤

Head 源码目录为 `head/backend/`、`head/frontend/`，Node 源码位于独立的 `EasyNetworkBuilder-Node` 仓库。Head 使用 MITNC-1.0，Node 使用 GPLv3，第三方依赖遵循各自许可证，详见[许可说明](../docs/licensing.md)。发布前核对第三方许可；分发 Node 时提供精确构建对应的源码、依赖源码、构建／安装材料和许可证。

1. 完成开发、测试与审阅，同步 `versions.json.head`、源码 `CurrentVersion` 和 Dockerfile `ENB_VERSION` 后干净提交。将 `head-vX.Y.Z` 直接打在该源码提交上；Docker 与原生构建均注入同一完整 40 位提交 SHA。已发布版本与 digest 保持不变。
2. 运行 `python3 scripts/release.py validate` 检查 Head 和 Node catalog。Node 源码仓库的发布工作流负责构建镜像并自动提交 Node catalog 更新。
3. Head 的官方 tag 工作流要求推送的 `head-vX.Y.Z` 与 `versions.json.head` 完全一致；推送 tag 后，Docker Hub 镜像和原生附件工作流并行运行。等待两条工作流完成并核对 Docker Hub canonical digest 后，再更新 stable catalog；不要先发布 catalog。

本地手工发布镜像时使用下面的命令；它与 tag 工作流二选一，不能对同一版本重复推送：

```sh
python3 scripts/release.py build head
python3 scripts/release.py push head
```

Head 镜像标签为 `docker.io/nodokaqwq/enb:head-v<版本>`。Node 镜像在独立仓库中构建并发布为 `docker.io/nodokaqwq/enb-node:node-v<版本>`。当前平台为 Linux/amd64，Head 包含固定版本的 EasyTier CLI。测试工作区构建可使用 `--allow-dirty --hash <带 dirty 的构建标识>`；正式发布使用干净提交。

4. 验证镜像启动、版本、权限、代理配置、允许来源的迁移和失败回滚。Head 原生附件必须包含 updater 及其 unit；通过原生安装 / 动态用户 Socket 检查、容器更新器真实 Compose 升级 / 回滚，并检查原生程序升级和失败恢复后再开放对应来源版本。参照 `deploy/easytier/smoke-images.py`、`scripts/smoke-native-install.py`、`scripts/smoke-compose-updater.py` 和 `deploy/updater/` 文档，记录实际条件与结果。
5. 完成验证并核对 Docker Hub canonical 镜像身份后生成记录。自动 tag 发布先拉取已推送的版本 tag；本地发布则使用 `release.py push` 输出的 digest。将以下占位参数替换为本次提交、镜像 digest 和已验证的升级来源：

```sh
python3 scripts/release.py record head --hash HEAD_COMMIT_ID --digest sha256:HEAD_64_HEX_DIGEST \
  --from-version PREVIOUS_VERSION --notes PATH_TO_PANEL_NOTES.md --verified
```

`--notes` 指向为面板准备的简短说明：写明功能变化、适用版本及操作步骤。构建身份、测试环境与验证记录写在 `releases/<版本>.md`。脚本核对远端版本标签的 manifest digest，并下载已公开的原生附件核对 checksum、bundled updater 和 version/hash；Draft Release 必须先正式 Publish。使用 `--verified` 确认已完成该升级路径的验收。需要撤回旧目标时用 `--withdraw-version X.Y.Z`，该版本必须同时列为已验收 `--from-version`；旧客户端不认识 `deprecated`，不能只靠该字段撤回。

6. `record` 后同步 Compose 默认 digest，并将 Head 游标、源码与 Dockerfile 默认版本推进到下一候选版本；运行 `release.py validate`，审阅生成的 diff，再提交并推送。安装页工作流会再次校验 stable Head 的原生附件；GitHub 原始文件更新后，面板点击「立即检查」或等待周期检查发现新版。
7. 不移动可变 `latest` 标签；面板升级只使用清单中的固定 digest。需要镜像搬运时也必须保留同一 digest。

### Node 发布

Node 的源码、镜像和 GitHub Release 在 [EasyNetworkBuilder-Node](https://github.com/NodokaQwQ/EasyNetworkBuilder-Node) 中完成；`node-stable.json` 由独立 Node 发布流程维护并同步到此仓库。Node 发布说明必须显式声明 `from_versions` 和 `min_head`；独立 Node 发布不要求推进此仓库的 `versions.json.node` 游标，也不触发 Head 发布。

### Head 原生附件

推送新的 `head-vX.Y.Z` 标签后，[原生附件工作流](../.github/workflows/head-native-release.yml)使用同一 Head Dockerfile 的 `native-head` 构建目标导出 Linux/amd64 可执行程序。它校验版本与提交、打包并测试首次初始化和内嵌管理界面，随后将 `install-head.sh`、`enb-head-linux-amd64.tar.gz` 和对应 `.sha256` 附到该标签的 GitHub Release。已有附件不会被替换；若该标签还没有 Release，则创建草稿，由维护者审核后发布。旧标签不会自动补建。镜像和原生包应包含 Head 前后端的 MITNC-1.0 许可证、ENB 自有材料的 MITNC-1.0 许可证与适用的第三方声明。

需要本地构建并验收相同的附件时，从仓库根目录运行（将 `VERSION` 换为待验证版本，并使用干净源码）：

```sh
VERSION=X.Y.Z
REVISION=$(git rev-parse HEAD)
OUT=$(mktemp -d)
docker buildx build --platform linux/amd64 --target native-head \
  -f deploy/easytier/Dockerfile --build-arg ENB_VERSION="$VERSION" \
  --build-arg ENB_REVISION="$REVISION" --output "type=local,dest=$OUT/payload" .
bash scripts/package-head.sh "$OUT/payload" "$OUT/assets" "$VERSION" "$REVISION"
python3 scripts/smoke-native-head.py "$OUT/payload/enb-head"
```

## 清单契约

`schema=1`、`component=head|node`。每条记录包括 `version`（严格x.y.z）、`hash`（精确构建标识）、`image`（Head 为 `docker.io/nodokaqwq/enb@sha256:...`，Node 为 `docker.io/nodokaqwq/enb-node@sha256:...`）、`platform`（目前仅linux/amd64）、`channel=stable`、`from_versions`、`published_at`、`notes`、`rollback`。可选 `deprecated=true` 表示历史镜像仍可恢复但不再用于新安装或升级选择；当前独立 Node 使用 `line=gpl`、`license=GPL-3.0`、`installable=true` 和 `source_tag`。Node 另需 `min_head`。

- Head回滚为 `restore-data-v1`；Node为 `restore-nodemgt-v1`。
- 新ENB数字版本只允许升级，不同hash不能覆盖相同版本；修复必须递增版本号。
- 旧 `0.2.1-enb-*` 到0.0.1是一次显式版本体系迁移，必须逐项在 `from_versions` 列出旧标识；不能仅按数值大小判断。不接受普通数字0.2.1降级至0.0.1。
- Node 的目标版本需满足 `min_head`；Head 版本未知时先确认版本再升级。
- 发布清单使用 HTTPS 和 digest 校验，签名校验仍待实现。保护 master 与清单审阅权限，核对镜像来源后再发布。
- 撤回版本时，经审阅从可发现清单移除，保留 Git 历史、旧镜像和快照供恢复。已启动的事务使用提交时固定的版本信息。
