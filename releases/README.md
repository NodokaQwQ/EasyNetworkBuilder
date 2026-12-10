# ENB 版本目录

## Head 0.2.22（2026-12-10）

仅发布 Head，Node 保持 0.2.1。新增远程工作台入口、宿主机 Nginx APT 安装、反向代理/TLS 与配置同步和编辑；原生安装附件随 [GitHub Release](https://github.com/NodokaQwQ/EasyNetworkBuilder/releases/tag/head-v0.2.22) 发布。仅开放 **Head 0.2.21 → 0.2.22**，镜像与验证边界见 [0.2.22.md](0.2.22.md)。

## Head 0.2.21 / Node 0.2.1（2026-12-05）

自动申请和续期证书改用 ECDSA P-384，同时包含界面、文档和 Node 更新状态调整。仅开放 Head 0.2.2 → 0.2.21、Node 0.2.0 → 0.2.1；先更新 Head。镜像身份、验证范围和安全边界见 [0.2.21.md](0.2.21.md)。不自动升级线上，不移动 Docker latest。

Head、Node 的 ENB 正式版本分别从 **0.0.1** 起步。旧 Lite/ENB 测试镜像仍保留真实旧版本，不改标签、不冒充0.0.1。

## Head 0.2.2（2026-12-03）

只更新 Head，Node 保持 0.2.0。修复重名／改名、外部链接及分享往返丢参，补齐 Mihomo VLESS XHTTP、当前 Loon XHTTP／gRPC 与新版 Surge VLESS／HTTPUpgrade 原生适配；无法映射字段明确警告。仅开放 **Head 0.2.1 → 0.2.2**。

干净源码及标签 `e5e51ece7c4a90385d5351c9afea6a851928eeaf`，Linux/amd64，远端 index digest `sha256:9ac8a8dec909da519bad1283916813b372a13e1904a8a598fe66d7902fac328e`。源码回归、正式镜像冒烟与固定 digest 升级／失败数据回滚通过；Mihomo 两版实际连接通过，Loon／Surge 未实机验收。未移动 Docker latest，未升级线上。完整说明见 [0.2.2.md](0.2.2.md) / [GitHub Release](https://github.com/NodokaQwQ/EasyNetworkBuilder/releases/tag/head-v0.2.2)。

## Head 0.2.1（2026-12-03）

只更新 Head，Node 保持 0.2.0；新增显式授权的 Head 宿主机 SSH 接入，复用独立 Node 的部署与管理，修正进度条／滑块配色并内置 ENB 主题 1.2.1。仅开放 **Head 0.2.0 → 0.2.1**。干净源码及版本标签提交 `ef561b8890200226bd1b8ce296c9e31bc922aaba`，远端 index digest `sha256:8ca09dce8f9d965d13657217c3a7adb33bb542f59e744286a0e60d30fc45200e`，仅 Linux/amd64。

正式镜像及固定 digest 升级／健康失败完整数据回滚通过，版本清单保留历史、Node 目录不变。未移动 Docker latest，未升级线上；真实本机 SSH 部署与浏览器端到端边界见 [0.2.1.md](0.2.1.md) / [GitHub Release](https://github.com/NodokaQwQ/EasyNetworkBuilder/releases/tag/head-v0.2.1)。

## Head / Node 0.2.0（2026-12-03）

两组件统一更新至 **0.2.0**：新增 Node 显式授权的 Docker / Compose 容器管理、容器配置与版本保留，补齐 XHTTP / AnyTLS / TUIC 等高级协议参数，统一 MD3 界面，内置 ENB 主题升至 1.2.0，概览显示 Node 实际上报的核心版本。完整镜像身份、功能与限制见 [0.2.0.md](0.2.0.md)。

| 组件 | 唯一升级来源 | 最低 Head | GitHub Release |
| --- | --- | --- | --- |
| Head 0.2.0 | 0.1.1 | — | [Head 0.2.0](https://github.com/NodokaQwQ/EasyNetworkBuilder/releases/tag/head-v0.2.0) |
| Node 0.2.0 | 0.1.0 | 0.2.0 | [Node 0.2.0](https://github.com/NodokaQwQ/EasyNetworkBuilder/releases/tag/node-v0.2.0) |

共同干净构建提交 `86438a32d52818d78a2f7bea53ad51795bc213f0`，仅 Linux/amd64。Head index digest `sha256:4fdf744457031e5a4a62cee5edcefdb2a219c25f5e10b8d29a597238ece75e4f`，Node `sha256:6f802c927b789152d4e988a0444ca53058c27c4766a74c1af38595e498cbf6bf`。两镜像、源码标签、稳定目录与发布页分别维护，旧历史保留。

源码回归、固定 digest Head 升级/健康失败完整数据回滚、Node 事务/实际回连、容器重建/保留轮换与正式 Compose helper 验证通过；不宣称完整生产、跨服务器 SSH 或所有代理组合验收。**先升级 Head 并确认就绪，再单独升级 Node**；容器权限默认关闭，升级不会自动启用。未移动 Docker latest，未升级线上实例。

## Head 0.1.1（2026-11-29）

本次只更新 Head，Node 保持 0.1.0。修复首次服务授权，并支持复用已发现网络配置、补全缺失信息后登记托管。镜像 `docker.io/nodokaqwq/enb:head-v0.1.1`，Linux/amd64，干净构建源码 `3833f66604238886f882f4f8b1309288954040cc`，远端 index digest `sha256:19a35b5707ab9ecd10e38c8ec319f0562dc696dd8d3768d2ce13352edbbd0d3b`。

**仅开放 Head 0.1.0 → 0.1.1**；独立宿主机更新器与布局要求不变。隔离升级与失败回滚、镜像冒烟、全仓 race/vet、前端807测试/build和定向lint通过；发现托管API测试使用假数据CLI，不宣称跨服务器或完整生产验收。完整身份、限制及验证见 [0.1.1.md](0.1.1.md) / [GitHub Release](https://github.com/NodokaQwQ/EasyNetworkBuilder/releases/tag/head-v0.1.1)。历史记录与Node目录保持不变，未移动Docker latest，未升级线上。

## Head / Node 0.1.0（2026-11-29）

本轮版本均为 **0.1.0**，共用 [Head + Node 合并说明](0.1.0.md)。两镜像已从 `8968ffc28564d2674f4d2712443d490ff8255207` 干净构建并推送，源码提交及两个版本 Git 标签已推送，稳定版本树与两份 GitHub Release 已发布并保留全部旧记录。**未移动 Docker latest、未自动部署线上，不宣称完整业务或生产验收**。

| 组件 | 版本 | 唯一升级来源 | 最低 Head | 发布状态 |
| --- | --- | --- | --- | --- |
| Head | 0.1.0 | 仅 0.0.5 | — | 镜像已推送；隔离升级/回滚通过 |
| Node | 0.1.0 | 仅 0.0.1 | 0.1.0 | 镜像已推送；隔离事务、真实回连/集成模式上报通过 |

Head 远端 index digest 为 `sha256:4ba07c6f769f587d8f294859416194c5785555320af7db42a488f528acbcbf47`，Node 为 `sha256:4d25ade8fd10a1d17d2decfd9e321730579a21609bf3d60ebeaf55c5af05b8e3`。清单 UTC 发布时间分别为 `2026-11-29T13:32:39.422435Z` / `2026-11-29T13:32:41.501800Z`；amd64 manifest digest 见合并说明。平台仅 Linux/amd64，不因外置内核适配器存在 arm64 分支就宣称发布 arm64 镜像。兼容仅限表中来源；先升级 Head 并核对就绪，再单独升级 Node，内核切换与 Node 镜像更新是不同操作。

Head 全仓 race（含 GeoIP）/vet、Node 带正式标签的竞态测试与 vet、隔离命名空间 firewall race、管理前端 805/805 与构建、主题 5/5 与构建、发布脚本 4 / 更新器 18 / 服务 helper 10 项测试通过。管理前端 ESLint 为 0 errors / 89 warnings。隔离真实 Head 升级/失败回滚和 Node registry 拉取升级事务通过；上游源码本地构建的双核心通过 VLESS + TCP echo / 用户字节统计，**不是官方发布二进制验收**。测试条件、失败重测及尚未完成的业务边界见合并说明。

真实 Head 0.1.0 初始化登录、Node 0.0.1→0.1.0 同 Token/持久目录回连、实际版本更新及两核心 `embedded` / `reported_at` 上报通过；网络 create/save/read 持久化且不返回 secret，匿名网络/核心/服务 RPC 拒绝通过。此项不是 SSH 部署或完整代理业务验收。

GitHub Release 对应地址：[Head 0.1.0](https://github.com/NodokaQwQ/EasyNetworkBuilder/releases/tag/head-v0.1.0) / [Node 0.1.0](https://github.com/NodokaQwQ/EasyNetworkBuilder/releases/tag/node-v0.1.0)；两页面均已公开，Head 为 GitHub Latest。

0.1.0 汇总单一 EasyTier 网络与高级维护、服务扫描/接管与受限配置变更、宿主机/Node 双目标工作台、外置 Xray / sing-box 管理及安全加固。新增能力与限制、POST 接口和可信代理配置变更、尚未完成的真实业务验收见合并说明。下文历史版本信息不因本次文档更新而改变。

## 文件与发现

- 当前版本为 Head `0.2.22` / Node `0.2.1`。历史 Head `0.0.5` 允许来源仅 `0.0.4`；版本与验证边界见 [0.0.5.md](0.0.5.md)。其镜像 `docker.io/nodokaqwq/enb:head-v0.0.5`，Linux/amd64，源码 `520a701b343f38b3ab29de49fbb5574533ede3e1`，不可变 digest `sha256:b7aae6defda23e5753f9c0645454d9dc8b5deaabe77446214fa009765c99c89e`。不自动安装宿主机 updater 或更新线上，不移动 latest。实时可发现版本以已发布的 stable 清单为准。

- `versions.json`：下一次构建的 Head/Node 版本，各自递增。
- `head-stable.json` / `node-stable.json`：已发布、已验证镜像目录，最新版本优先。
- 默认 HTTPS：`https://raw.githubusercontent.com/NodokaQwQ/EasyNetworkBuilder/master/releases/<head|node>-stable.json`。
- Head/Node `0.0.1` 镜像已发布，真实远端 digest 见 stable 清单，验收范围见 [0.0.1.md](0.0.1.md)。Head 仍为首次安装基线，同版本更新被拒绝；Node 已开放受管 `0.2.1-enb-permissions.1 → 0.0.1`（仅 `~/enb/node`），不支持旧 `~/enb-test` 直接覆盖。不自动升级线上。
- 部署必须先人工接入包含本协议的 Head/宿主机更新器。旧二进制不会因为 Git 新增文件而自动获得升级能力。
- Head 页面初始化、打开更新弹窗、每30～35分钟检查，支持“立即检查”；Node升级页轮询任务并使用后端30分钟目录缓存，可手动强制检查。未打开面板时没有前端定时检查，不进行无人值守自动升级。
- Head 与 Node 都动态读取 Git 清单，后续发布 Node 不必重发 Head。失败显示检查错误，不能当作“已是最新”；提交升级时重新取清单，冻结核验后的 digest，网络失效不阻止回滚。
- Head 的发现由后端HTTPS查询；实际执行由宿主机更新器独立读取自己的 `release_url` 再核验。两者必须指向相同受信目录。可用 `ENB_HEAD_RELEASE_URL`、`ENB_NODE_RELEASE_URL` 覆盖后端地址（只允许HTTPS），变更前核对 updater 配置。
- 仓库必须允许部署机器读取原始文件。私有仓库、404、限流或代理故障会显示检查失败；不要把访问Token放进URL/Compose/发布清单。

## 发布步骤（显式操作，不自动部署）

当前源码目录为 `head/backend/`、`head/frontend/` 和 `node/`，正式镜像的主程序路径为 `/app/head`、`/app/node`；旧路径仅作为兼容链接保留，不改历史镜像。Go linker 参数须使用当前 ENB 模块路径。许可范围见根 [LICENSE](../LICENSE)：Head 后端 MIT、Node GPLv3，前端导入授权待确认，不能宣称完整 Head 镜像全部 MIT。发布 Node 时，应按精确构建提交提供完整对应源码及所需依赖源码、构建/安装材料和许可证；仅附本仓库许可证不代表完成第三方发行合规审查。

1. 开发、测试、审阅并提交源代码；修改 `versions.json`，本轮目标为 Head 0.2.2，Node 保持 0.2.0，**不要重复构建／推送 Node 0.2.0**。已发布版本/digest不可覆盖。源码默认值也应与正在开发的版本同步，正式镜像通过构建参数强制写入版本。本轮文档不代替版本文件和构建元数据的实际更新。
2. `python3 scripts/release.py validate` 检查目录。GitHub Actions 在清单/脚本变动时执行同一检查，不保存Docker凭据、不自动推送。
3. 构建对应镜像，默认要求干净Git，hash为完整提交ID：

```sh
python3 scripts/release.py build head
```

本轮标签为 `docker.io/nodokaqwq/enb:head-v0.2.2`，具体推送状态见上文。仅linux/amd64；Head包含固定EasyTier CLI。不要把新镜像digest反填成旧镜像版本。测试脏构建必须显式 `--allow-dirty --hash <带dirty的构建标识>`，不应用作正式发布。

4. 运行隔离启动、版本、权限、代理配置、升级迁移和回滚验收。核对Head兼容、所有允许来源版本；不只是help成功。参照 `deploy/easytier/smoke-images.py` 和 `deploy/updater/` 文档。**发版脚本不代替验收。**
5. 单独显式推送版本镜像并取得远端digest：

```sh
python3 scripts/release.py push head
```

6. 验收并核对远端身份后生成记录。以下是限定兼容范围的通用命令模板，占位参数须替换为对应镜像的真实 hash/digest；0.2.0 的记录已生成，**不要重复记录或覆盖已发布身份**。后续发版逐项核实来源、平台和验收，未通过的来源不得记录：

```sh
python3 scripts/release.py record head --hash HEAD_COMMIT_ID --digest sha256:HEAD_64_HEX_DIGEST \
  --from-version 0.2.1 --notes PATH_TO_PANEL_NOTES.md --verified
```

`--notes` 指向为面板准备的简短说明：写明功能变化、适用版本及操作步骤。构建身份、测试环境与验证记录写在 `releases/<版本>.md`。脚本核对远端版本标签的 manifest digest；使用 `--verified` 确认已完成该升级路径的验收。

7. 审阅生成diff，再提交并推送 `releases/` 到master；这是“让已部署实例发现新版”的发布动作。脚本不会自动Git提交/推送。等GitHub原始文件更新后，面板立即检查或等待周期检查。
8. 可选在稳定验收后人工移动 `head-latest` / `node-latest`。实际升级从清单固定digest读取，不依赖latest；本脚本故意不自动移动latest。

### Head 原生附件

推送新的 `head-vX.Y.Z` 标签后，[原生附件工作流](../.github/workflows/head-native-release.yml)使用同一 Head Dockerfile 的 `native-head` 构建目标导出 Linux/amd64 可执行程序。它校验版本与提交、打包并测试首次初始化和内嵌管理界面，随后将 `install-head.sh`、`enb-head-linux-amd64.tar.gz` 和对应 `.sha256` 附到该标签的 GitHub Release。已有附件不会被替换；若该标签还没有 Release，则创建草稿，由维护者审核后发布。旧标签不会自动补建。前端再分发授权和镜像、原生包的第三方声明应在公开发布前一并审核。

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

`schema=1`、`component=head|node`。每条记录包括 `version`（严格x.y.z）、`hash`（精确构建标识）、`image`（`docker.io/nodokaqwq/enb@sha256:...`）、`platform`（目前仅linux/amd64）、`channel=stable`、`from_versions`、`published_at`、`notes`、`rollback`。Node另需 `min_head`。

- Head回滚为 `restore-data-v1`；Node为 `restore-nodemgt-v1`。
- 新ENB数字版本只允许升级，不同hash不能覆盖相同版本；修复必须递增版本号。
- 旧 `0.2.1-enb-*` 到0.0.1是一次显式版本体系迁移，必须逐项在 `from_versions` 列出旧标识；不能仅按数值大小判断。不接受普通数字0.2.1降级至0.0.1。
- Node必须满足 `min_head`；未知旧Head版本不自动认为兼容。
- Git清单控制权属于软件供应链信任边界。HTTPS/digest防传输与镜像漂移，但**尚无签名校验**。保护master与清单审阅权限，禁止把未审核镜像写入目录。
- 不删除旧镜像/快照来“维护版本树”。撤回坏版本可经审阅从可发现清单移除，保留Git历史与镜像供恢复；已启动事务使用冻结的release信息，不因目录撤回而失去回滚能力。
