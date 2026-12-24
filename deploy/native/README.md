# 原生部署 ENB Head

适用于 Linux/amd64。安装脚本需要 Bash、systemd、curl、Python 3.10+、常见 GNU 命令（含 `sha256sum`）、`flock` 及 `getent` / `groupadd`；程序直接运行无需 systemd 或 Docker。访问 HTTPS 服务需宿主机 CA 证书；时区名称依赖宿主机 `tzdata`。如需发现或管理 EasyTier 网络，另装与该网络匹配的 `easytier-cli`。

安装和下载入口见[快速开始](../../README.md#快速开始)。两种原生方式都使用同一个含界面和公共主题的 `enb-head`，并默认按快速开始示例绑定回环地址。安装器会从稳定清单确认 Linux/amd64 的版本/hash，拒绝路径穿越、链接和特殊文件归档，并在注册 systemd 前运行程序的 `version` 校验。

| | 安装脚本 | 直接运行 |
| --- | --- | --- |
| 程序 | `/opt/enb-head/enb-head` | 解压目录的 `enb-head` |
| 数据 | `/var/lib/enb-head/data` | 启动时工作目录下的 `data/` |
| 日志 | `journalctl -u enb-head` | 标准输出、标准错误 |
| 环境变量 | `/etc/enb-head.env`（如 `ENB_EASYTIER_CLI=/usr/local/bin/easytier-cli`） | 启动程序前设置 |

## 面板更新

一键安装默认附带 `enb-native-updater.service`。更新器以 root 独立运行，Head 使用 systemd 动态用户，通过 `enb-updater` 组访问 `/run/enb-updater/control.sock`。更新器配置位于 `/opt/enb-head/enb-native-updater.json`，事务和停机备份位于 `/var/lib/enb-native-updater`。

初始化后在面板「ENB 更新」中选择兼容版本并确认中断及回滚风险。更新器独立核验稳定清单，下载对应 GitHub Release 的原生归档和 SHA-256，校验可执行程序的 version/hash 后停止 Head，备份完整数据和旧程序，原子替换程序并重新启动。新版本未就绪时恢复旧程序、安装版本标记、完整数据及权限；失败数据另行保留。更新器重启会恢复未完成事务。

systemd 的 `DynamicUser` 可能将 `/var/lib/enb-head` 链接到 `/var/lib/private/enb-head`，安装器会记录实际路径。不要手工移动运行中的目录。更新器代码和 unit 独立维护，Head 升级只替换 Head 程序。更新器 Socket 仅允许 root 和 `enb-updater` 组访问，Socket 父目录及更新器配置必须保持 root 控制。

```sh
sudo systemctl status enb-head enb-native-updater
sudo journalctl -u enb-native-updater -n 100 --no-pager
```

已有旧版原生安装以及直接运行程序的方式按下方手工更新。旧版安装包未携带更新服务，需在维护窗口迁移到带更新器的安装布局；安装器会拒绝覆盖已有不同版本。

## 更新与恢复

手工维护前先停止 `enb-native-updater`，确认没有进行中的更新事务，再执行：

1. 阅读目标版本说明，安排维护窗口。
2. 停止程序；systemd 部署执行 `sudo systemctl stop enb-head`。备份整个 `data/` 和旧程序。
3. 按[快速开始](../../README.md#快速开始)下载、校验并解压新版本，运行 `enb-head version` 核对版本。
4. 替换程序，从原工作目录启动。systemd 部署以 root 安装新程序为 `0755`，将新版本号写入 `/opt/enb-head/.installed-version`，再执行 `sudo systemctl start enb-head`。
5. 检查登录、数据库、Node 连接和常用功能。需要回退时，保留失败数据，从停机备份恢复旧程序和完整数据。

使用一键安装的布局维护完成后重新启动 `enb-native-updater`。若任务进入 `rollback_failed`，保留 `/var/lib/enb-native-updater/task.json`、备份和 `.enb-failed-*`，先恢复旧程序与一致数据并验证服务，再由管理员归档事务记录。

[Compose 更新器](../updater/README.md)与原生更新器使用同一 Unix Socket 协议，分别管理镜像和原生程序。
