# 部署 ENB Head

官方稳定版支持 **Linux / amd64**。选择一种方式安装 Head，然后完成初始化、配置 HTTPS，再接入 Node。ENB 文档站提供安装脚本下载，你的 Head 需要自己的访问地址。

## systemd 一键安装

在具备 Bash、systemd、curl、Python 3.10+ 和常见 GNU 工具的服务器上执行：

```sh
curl -fsSL https://enb.oproxy.world/install.sh | sudo bash
```

安装器从稳定清单选定版本，校验原生安装包并启动 `enb-head.service` 及 `enb-native-updater.service`。程序位于 `/opt/enb-head/`，持久数据位于 `/var/lib/enb-head/data`。初始化后可在面板升级 Head。指定版本时，在 `sudo bash` 后追加 `-s -- --version <版本号>`。

```sh
sudo systemctl status enb-head
sudo journalctl -u enb-head -n 100 --no-pager
```

依赖、环境变量、面板更新和手工恢复步骤见[原生部署说明](../deploy/native/README.md)。

## 直接运行原生程序

从 [GitHub Release](https://github.com/NodokaQwQ/EasyNetworkBuilder/releases/latest) 下载 `enb-head-linux-amd64.tar.gz` 及对应 `.sha256`，在下载目录执行：

```sh
sha256sum -c enb-head-linux-amd64.tar.gz.sha256
mkdir -m 700 enb-head
tar -xzf enb-head-linux-amd64.tar.gz -C enb-head
cd enb-head
./enb-head server --listen 127.0.0.1:28777
```

程序内嵌管理前端和公共监控主题，数据默认保存在启动工作目录的 `data/`。使用 EasyTier 发现时，另装与网络匹配的 `easytier-cli`，必要时通过 `ENB_EASYTIER_CLI` 指定可执行文件路径。

## Docker Compose

预先安装 Docker Engine 与 Compose v2，然后执行：

```sh
sudo -i
git clone https://github.com/NodokaQwQ/EasyNetworkBuilder.git /opt/enb/head
cd /opt/enb/head
mkdir -p data && chmod 700 data
docker compose up -d
docker compose ps
docker compose logs --tail 100
```

仓库的 [Compose 文件](../docker-compose.yaml)同时部署 Head 和独立 updater，首次构建 updater 镜像。项目、配置和父目录需要由 root 控制，并在项目目录执行 Compose（或显式设置 `ENB_PROJECT_DIR`）。Head 固定官方镜像 digest，把 `./data` 挂载到 `/app/data`，宿主机端口只监听 `127.0.0.1:28777`。首次部署可通过 `ENB_HEAD_IMAGE` 设置镜像；更新后的镜像记录在自动加载的 `docker-compose.override.yaml` 中。

## 初始化与 HTTPS

在 Head 本机打开 `http://127.0.0.1:28777`。远程安装时，在本地电脑通过 SSH 转发端口：

```sh
ssh -N -L 28777:127.0.0.1:28777 operator@192.0.2.10
```

替换示例 SSH 用户和地址，在本地浏览器打开同一地址，完成初始化后进入 `/admin`。

为正式访问配置域名、有效的 TLS 证书和支持 WebSocket 的反向代理。代理需要保留正确的 Host 和协议头。代理若运行在另一个容器中，应使用该容器能访问的 Head 地址。需要转发客户端 IP 时，用 `ENB_TRUSTED_PROXIES` 列出 Head 实际看到的可信代理 IP 或 CIDR。详见[Head 监听与反向代理](guide.md#head-监听https-与反向代理)。

## 接入 Node 与备份

按[使用与配置指南](guide.md#推荐上手顺序)接入第一台 Node，检查回连、系统指标和采集网卡。使用已有 EasyTier 网络时参照[受管 Node 部署](../deploy/easytier/README.md)。

备份 Head 时保留完整 `data/`、实例密钥、启动配置与精确版本。进行文件级备份前，应停机并确认没有写入。更新前阅读目标版本说明，先更新 Head，确认就绪后再按兼容要求更新 Node。默认原生安装与 Compose 均附带[独立更新器](../deploy/updater/README.md)；直接运行程序时参照[手工升级](../deploy/native/README.md#更新与恢复)。
