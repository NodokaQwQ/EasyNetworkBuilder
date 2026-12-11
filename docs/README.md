# ENB 文档

Easy Network Builder 是自托管的服务器监控、代理节点管理与 EasyTier 虚拟内网运维面板。Head 提供控制面板和数据存储，Node 在受管服务器上采集指标并运行已配置的服务。

## 开始使用

- [部署 Head](deployment.md)：选择 systemd、原生程序或 Docker Compose，完成初始化与 HTTPS 配置。
- [使用与配置指南](guide.md)：接入第一台 Node，配置监控、代理、订阅与宿主机权限，排查常见问题。

## 专题指南

| 任务 | 文档 |
| --- | --- |
| 通过已有 EasyTier 网络接入服务器 | [受管 Node 部署](../deploy/easytier/README.md) |
| 创建或导入网络，再加入成员 | [EasyTier 单一网络](../deploy/easytier/NETWORK.md) |
| 授权终端、SFTP、命令与宿主机管理 | [权限与远程工作台](../deploy/easytier/PERMISSIONS.md) |
| 管理容器、Compose 和宿主机 Nginx | [服务管理](service-management.md) |
| 配置 Mihomo、Shadowrocket 分流与规则集 | [规则与订阅](rule-management.md) |
| 更新并恢复 Head 或 Node | [Head 更新器](../deploy/updater/README.md) · [Node 更新](../deploy/updater/NODE.md) |

[版本目录](../releases/README.md)列出稳定版本和允许的升级路径。[界面截图](images/README.md)使用演示数据。
