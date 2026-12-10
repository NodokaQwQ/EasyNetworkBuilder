# 安装和使用 ENB Head 更新器

版本来源及发布清单格式见[发布目录](../../releases/README.md)。默认源为仓库中的 `releases/head-stable.json`。

在面板选择并确认 Head 版本后，宿主机更新器拉取固定镜像、创建停机快照、重建服务并检查数据库和版本。请预留维护窗口。

## 环境与数据布局

- Linux、systemd、Python 3.10+ 和 Docker Compose v2。首次接入需安装更新器，并使用支持 ENB 更新协议的 Head。
- 程序、配置、Compose、`.env`、状态目录及其父目录由 root 控制，仅允许 root 写入。现有布局不满足时，先备份并迁移，再核对网络、端口、实例密钥和数据。
- 使用单实例 Head，主 SQLite、指标 SQLite、实例密钥及其他持久数据位于 `/app/data` 对应的单个 bind 目录。维护期间暂停其他写入者。额外可写挂载、Compose build、特权容器、符号链接、特殊文件及外部数据库需手动更新。核实布局后设置 `local_sqlite_layout_confirmed=true`。
- Head 只读挂载更新器 Socket 目录。该 Socket 可提交 Head 升级任务，请限制为 Head 和更新器使用。
- 在 root 控制的配置中指定可信的 HTTPS 发布清单。更新器按 stable 通道、平台和来源版本选择 `docker.io/nodokaqwq/enb@sha256:...` 镜像。
- 更新器进程独立于 Head。持久 journal 在停机前写盘，更新器重启发现中断则尝试恢复旧镜像/数据；恢复失败进入 `rollback_failed` 并拒绝再次更新，需宿主机人工处理。
- 快照可能含凭据，保存在宿主机受限目录。备份、旧镜像和失败数据需定期检查并手动清理。

## 安装

1. 使用支持 ENB 更新协议的 Head 镜像，核对现有 Compose 数据布局，以及 `/api/version` 的 `enb_update_ready=true`。
2. 将 `enb-updater.py` 安装至 `/usr/local/lib/enb-updater/enb-updater.py`，root:root、0755；配置复制至 `/etc/enb-updater/config.json`，root:root、0600。先建立 root 控制的项目目录和 `/var/lib/enb-updater`，逐项修改配置，尤其 Compose 项目名必须与现有项目一致。
3. 配置信任的 ENB HTTPS 发布源，默认使用仓库的稳定清单。
4. 安装 `enb-updater.service` 至 `/etc/systemd/system/`，执行 `systemctl daemon-reload`、`systemctl enable --now enb-updater`。
5. 原 Head Compose 增加以下配置，不改动原端口/网络/启动参数/数据目录；非 root Head 需要配置专用 socket GID、socket 父目录组和 `group_add`，并核实权限。默认样例仅 root Head 可访问。

```yaml
services:
  head:
    environment:
      ENB_UPDATER_SOCKET: /run/enb-updater/control.sock
    volumes:
      - /run/enb-updater:/run/enb-updater:ro
```

6. 挂载**目录**而不是单个 socket，避免更新器重启后旧 socket inode 失效。首次重建 Head 后在面板检查升级能力。更新弹窗要求显式勾选中断/回滚风险。

## 发布清单格式

构建镜像时，将 `utils.CurrentVersion` 和 `utils.VersionHash` 编入准确值。先推不可变版本标签并核对平台及 digest、验证迁移和回滚，再原子更新 HTTPS 清单；只有稳定版才移动 `head-latest`。Node 发布独立。

```json
{
  "schema": 1,
  "releases": [{
    "version": "0.3.0",
    "hash": "REPLACE_WITH_EXACT_BUILD_HASH",
    "image": "docker.io/nodokaqwq/enb@sha256:REPLACE_WITH_64_LOWERCASE_HEX_DIGEST",
    "platform": "linux/amd64",
    "channel": "stable",
    "rollback": "restore-data-v1",
    "from_versions": ["0.2.1-enb-updater.1"],
    "published_at": "2026-11-27T00:00:00Z",
    "notes": "本版本说明及数据库迁移/兼容性限制"
  }]
}
```

上例用于说明字段，使用前替换占位符。`from_versions` 填写已验证的升级来源，同版本不同 hash 的修复也需审核。列表按最新优先排序，各架构分别记录；降级通过恢复旧镜像和对应数据处理。

更新按清单中的固定 digest 拉取。新镜像需保留更新协议、Socket 配置和就绪报告；验证失败或超时会进入恢复流程。

## 事务与恢复

1. 从清单重新核验版本/hash，持久化任务并互斥（同时还有进程级 flock）。
2. 校验 Compose、实际容器、数据挂载、就绪状态、来源版本及备份磁盘空间；拉取 digest 并检查镜像架构，旧 Head 继续运行。
3. 停止且核实 Head 已退出，保存原 Compose 和已有 override，复制整个数据树并同步磁盘。
4. 写 `enb-update.override.json`（仅 Head image），`compose up -d --no-deps --pull never head`，保留原配置。
5. 检查容器运行/健康状态与 `/api/version` 的完整版本/hash、数据库及布局就绪，成功才报告完成。
6. 失败则停止 Head，把失败数据目录改名保留，将快照复制并恢复原目录、权限与 uid/gid，锁定原运行 image ID 后重建并复核。停机备份前失败不换数据。更新器中断后优先回滚，不盲目继续升级。

日后手工管理必须始终带 override：

```sh
docker compose -p enb-head -f /opt/enb/head/compose.yaml -f /opt/enb/head/enb-update.override.json up -d --no-deps head
```

该覆盖文件记录当前镜像。维护期间暂停其他 Compose 操作、镜像清理和配置编辑。更新会中断长连接；回滚恢复停机快照，快照之后的写入会丢失。完成后检查 Head、Node 回连与代理业务。

`rollback_failed` 时保留现场，从 `/var/lib/enb-updater/task.json` 核对原 image ID 和任务 ID、备份目录及 `.enb-failed-*`。停止 Head 后人工恢复完整数据与镜像并检查；不要在运行时复制 SQLite，不要直接删除 journal 来绕过失败门槛。恢复确认后将 journal 归档再启动更新器。

## 本地验证

```sh
python3 -m unittest discover -s deploy/updater -p 'test_*.py' -v
```
