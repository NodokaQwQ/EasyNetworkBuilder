# ENB 版本目录

Head、Node 的 ENB 正式版本分别从 **0.0.1** 起步。旧 Lite/ENB 测试镜像仍保留真实旧版本，不改标签、不冒充0.0.1。

## Head / Node 0.1.0（测试构建中）

本轮目标版本均为 **0.1.0**，共用 [Head + Node 合并说明](0.1.0.md)。当前尚在测试构建，**不表示已推送镜像、已写入稳定清单或通过完整业务验收**；正式构建 hash、远端 digest、发布时间和实际测试结果待主代理核实补充，不复用旧版身份。

| 组件 | 目标版本 | 暂定升级来源 | 最低 Head | 发布状态 |
| --- | --- | --- | --- | --- |
| Head | 0.1.0 | 仅 0.0.5 | — | 待构建与隔离升级/回滚验收 |
| Node | 0.1.0 | 仅 0.0.1 | 0.1.0 | 待构建与隔离升级/回滚验收 |

以上兼容范围必须由主代理按实际验收确认，不能仅凭表格提前写入 stable 清单。计划平台仍为 Linux/amd64，不因外置内核适配器存在 arm64 分支就宣称发布 arm64 镜像。先升级 Head 并核对就绪，再单独升级 Node；内核切换与 Node 镜像更新是不同操作。

0.1.0 汇总单一 EasyTier 网络与高级维护、服务扫描/接管与受限配置变更、宿主机/Node 双目标工作台、外置 Xray / sing-box 管理及安全加固。新增能力与限制、POST 接口和可信代理配置变更、尚未完成的真实业务验收见合并说明。下文历史版本信息不因本次文档更新而改变。

## 文件与发现

- 0.1.0 稳定记录确认前，此前已发布基线仍为 Head `0.0.5`、Node `0.0.1`。Head 0.0.5 允许来源仅 `0.0.4`；版本与验证边界见 [0.0.5.md](0.0.5.md)。镜像 `docker.io/nodokaqwq/enb:head-v0.0.5`，Linux/amd64，源码 `520a701b343f38b3ab29de49fbb5574533ede3e1`，不可变 digest `sha256:b7aae6defda23e5753f9c0645454d9dc8b5deaabe77446214fa009765c99c89e`。不自动安装宿主机 updater 或更新线上，不移动 latest。实时可发现版本以 stable 清单为准。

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

1. 开发、测试、审阅并提交源代码；修改 `versions.json`，本轮目标为 Head/Node 0.1.0，后续组件仍可独立递增。已发布版本/digest不可覆盖。源码默认值也应与正在开发的版本同步，正式镜像通过构建参数强制写入版本。本轮文档不代替版本文件和构建元数据的实际更新。
2. `python3 scripts/release.py validate` 检查目录。GitHub Actions 在清单/脚本变动时执行同一检查，不保存Docker凭据、不自动推送。
3. 构建对应镜像，默认要求干净Git，hash为完整提交ID：

```sh
python3 scripts/release.py build head
python3 scripts/release.py build node
```

版本文件确认后，本轮预期标签为 `docker.io/nodokaqwq/enb:head-v0.1.0` / `node-v0.1.0`，**不是已推送声明**。仅linux/amd64；Head包含固定EasyTier CLI。不要把新镜像digest反填成旧镜像版本。测试脏构建必须显式 `--allow-dirty --hash <带dirty的构建标识>`，不应用作正式发布。

4. 运行隔离启动、版本、权限、代理配置、升级迁移和回滚验收。核对Head兼容、所有允许来源版本；不只是help成功。参照 `deploy/easytier/smoke-images.py` 和 `deploy/updater/` 文档。**发版脚本不代替验收。**
5. 单独显式推送版本镜像并取得远端digest：

```sh
python3 scripts/release.py push head
python3 scripts/release.py push node
```

6. 完成 [0.1.0.md](0.1.0.md) 的待补充段落，验收通过后才生成记录。以下是按暂定兼容范围准备的命令模板，**不是现在执行 `--verified` 的依据**；替换真实 hash/digest，确认版本文件为 0.1.0，并逐项验收来源，未通过的来源不得记录：

```sh
python3 scripts/release.py record head --hash HEAD_COMMIT_ID --digest sha256:HEAD_64_HEX_DIGEST \
  --from-version 0.0.5 --notes releases/0.1.0.md --verified
python3 scripts/release.py record node --hash NODE_COMMIT_ID --digest sha256:NODE_64_HEX_DIGEST \
  --from-version 0.0.1 --min-head 0.1.0 --notes releases/0.1.0.md --verified
```

脚本核对远端不可变版本tag的manifest digest，不能覆盖旧清单版本。`--verified`是操作人的验收声明，不是自动完成业务测试。尚无发布来源时先人工首次部署0.0.1；清单只列审核过的升级路径，不能用通配符。

7. 审阅生成diff，再提交并推送 `releases/` 到master；这是“让已部署实例发现新版”的发布动作。脚本不会自动Git提交/推送。等GitHub原始文件更新后，面板立即检查或等待周期检查。
8. 可选在稳定验收后人工移动 `head-latest` / `node-latest`。实际升级从清单固定digest读取，不依赖latest；本脚本故意不自动移动latest。

## 清单契约

`schema=1`、`component=head|node`。每条记录包括 `version`（严格x.y.z）、`hash`（精确构建标识）、`image`（`docker.io/nodokaqwq/enb@sha256:...`）、`platform`（目前仅linux/amd64）、`channel=stable`、`from_versions`、`published_at`、`notes`、`rollback`。Node另需 `min_head`。

- Head回滚为 `restore-data-v1`；Node为 `restore-nodemgt-v1`。
- 新ENB数字版本只允许升级，不同hash不能覆盖相同版本；修复必须递增版本号。
- 旧 `0.2.1-enb-*` 到0.0.1是一次显式版本体系迁移，必须逐项在 `from_versions` 列出旧标识；不能仅按数值大小判断。不接受普通数字0.2.1降级至0.0.1。
- Node必须满足 `min_head`；未知旧Head版本不自动认为兼容。
- Git清单控制权属于软件供应链信任边界。HTTPS/digest防传输与镜像漂移，但**尚无签名校验**。保护master与清单审阅权限，禁止把未审核镜像写入目录。
- 不删除旧镜像/快照来“维护版本树”。撤回坏版本可经审阅从可发现清单移除，保留Git历史与镜像供恢复；已启动事务使用冻结的release信息，不因目录撤回而失去回滚能力。
