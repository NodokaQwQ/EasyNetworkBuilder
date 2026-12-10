# 原生部署 ENB Head

适用于 Linux/amd64。安装脚本需要 Bash、systemd、curl、常见 GNU 命令（含 `sha256sum`、`tar`）及 `flock`；程序直接运行无需 systemd 或 Docker。访问 HTTPS 服务需宿主机 CA 证书；时区名称依赖宿主机 `tzdata`。如需发现或管理 EasyTier 网络，另装与该网络匹配的 `easytier-cli`。

安装和下载入口见[快速开始](../../README.md#快速开始)。两种原生方式都使用同一个含界面和公共主题的 `enb-head`，并默认按快速开始示例绑定回环地址。

| | 安装脚本 | 直接运行 |
| --- | --- | --- |
| 程序 | `/opt/enb-head/enb-head` | 解压目录的 `enb-head` |
| 数据 | `/var/lib/enb-head/data` | 启动时工作目录下的 `data/` |
| 日志 | `journalctl -u enb-head` | 标准输出、标准错误 |
| 环境变量 | `/etc/enb-head.env`（如 `ENB_EASYTIER_CLI=/usr/local/bin/easytier-cli`） | 启动程序前设置 |

原生部署不使用 [Compose 更新器](../updater/README.md)。升级前核对目标版本说明，再停止程序（systemd 为 `sudo systemctl stop enb-head`），备份整个 `data/` 和旧程序。按[快速开始](../../README.md#快速开始)下载、校验并解压新版本，运行 `enb-head version` 核对版本，替换旧程序后从原工作目录启动。systemd 部署应以 root 安装新程序为 `0755`，同时将新版本号写入 `/opt/enb-head/.installed-version`，再运行 `sudo systemctl start enb-head`。如果升级需要回退，保留失败现场并从停机备份恢复旧程序和数据。
