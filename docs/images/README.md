# 文档预览图

本目录整套图片均已按当前源码重新截取，使用实际组件、项目主题及**虚构数据**，不是生产截图或 AI 概念图。容器管理展示未发布部署的源码能力，不代表稳定镜像已包含这些入口。

## 图片索引

### 监控与组网

| 图片 | 内容 |
| --- | --- |
| [public-dashboard.png](public-dashboard.png) | 公共监控大屏；四台虚构服务器、资源、流量与网络质量曲线 |
| [virtual-network.png](virtual-network.png) | EasyTier 虚拟内网、SSH 关联、Node 操作与设备清单 |
| [mesh-ip-planning.png](mesh-ip-planning.png) | 已观测直连边、IPv4 预留 / 建议地址及高级维护入口 |
| [mesh-topology-preview.png](mesh-topology-preview.png) | 独立拓扑，开启全网连线 |
| [node-host-permissions.png](node-host-permissions.png) | Node / 宿主机分层权限及 Compose 白名单，未应用 |

### 容器与服务

| 图片 | 内容 |
| --- | --- |
| [container-cards.png](container-cards.png) | 服务器二级侧栏、备注、镜像/tag、状态与资源采样 |
| [container-details.png](container-details.png) | 全页详情、顶部返回、独立版本数量、命令及端口表单 |
| [container-retention-disable.png](container-retention-disable.png) | 版本数量设为 0 时的关闭确认，未确认 |
| [container-management.png](container-management.png) | ENB Node 强制保护详情及禁用的变更入口 |
| [service-config-diff.png](service-config-diff.png) | 原项目 Compose YAML、镜像差异及校验，未应用 |
| [container-resources.png](container-resources.png) | 镜像、网络、数据卷清单及当前组件的 JSON 输出 |
| [container-compose-create.png](container-compose-create.png) | 新项目表单与 YAML 示例，未部署 |
| [container-command.png](container-command.png) | 已选虚构容器的非交互式 argv 命令，未执行 |
| [service-inventory.png](service-inventory.png) | 与新版容器卡片相同，保留文件名兼容旧文档引用，不再展示旧扫描 / 接管界面 |

### 代理内核

| 图片 | 内容 |
| --- | --- |
| [proxy-core-manager.png](proxy-core-manager.png) | 暗色内核管理、独立模式能力限制及默认关闭的自动升级 |

## 数据与安全边界

- [隔离预览](../preview/)直接加载 `head-web/` 管理组件与 `enb-theme/` 公共主题源码，不代理真实 Head、Node、EasyTier RPC、SSH 或 Docker。
- 名称、账号、ID、费用、流量、延迟、认证及运行状态均为虚构值，没有使用生产响应、数据库、密码或密钥。
- 管理地址使用 `192.0.2.0/24`，IPv6 使用 `2001:db8::/32`，域名使用 `example.com`；组网规划使用虚构私有段 `10.144.144.0/24`，符合实际规划器限制。
- `demo-version` / `demo-next` / `demo-node` 为不可安装的占位版本。示例镜像标签仅用于界面展示，不是生产固定版本建议。
- 预览拒绝未知请求及真实 WebSocket，只模拟读取、校验和浏览器内存中的版本策略；不会应用草稿、部署项目、执行命令或变更服务器。公共监控的「连接中」不表示已建立真实连接。
- 所有图片保留右下角虚构数据标记。截图不证明实际部署、业务健康、权限生效或恢复成功；版本保存也不包括容器可写层、数据库及数据卷。

## 重新生成

仓库根目录执行（仅安装管理前端依赖即可）：

```sh
npm --prefix head-web ci
node docs/preview/server.mjs
```

服务仅监听 `127.0.0.1:43879`。下面是文档专用组件预览，不是完整后台路由。浏览器统一使用 **1440 × 1100** 视口、设备缩放 1、减少动态效果；页面使用完整长图，弹窗使用视口截图。自动化截图显式指定 `scale: "device"`，避免图像被默认缩小。

| 路径（同上本地地址） | 操作 / 输出 |
| --- | --- |
| `/public.html` | 等待图表与本地旗帜加载，完整截图 → `public-dashboard.png` |
| `/?view=virtual` | 完整截图 → `virtual-network.png` |
| `/?view=network` | 完整截图 → `mesh-ip-planning.png` |
| `/?view=topology` | 开启「全网连线」→ `mesh-topology-preview.png` |
| `/?view=permissions` | 空白点击「验证身份」，不勾选风险确认、不应用；视口截图 → `node-host-permissions.png` |
| `/?view=services` | 无需验证，完整截图 → `container-cards.png`；同图另存为 `service-inventory.png` |
| 同上 → 应用缓存 | 全页详情完整截图 → `container-details.png`；版本数量填 0，点「保存版本策略」，只截确认弹窗 → `container-retention-disable.png`，随后取消 |
| 返回列表 → enb-node | 强制保护详情完整截图 → `container-management.png` |
| 返回列表 → 网站入口 | 点击「编辑端口 / 网络 / 启动配置」，YAML 镜像改为 `nginx:stable-alpine`，点「校验配置」；不应用，完整截图 → `service-config-diff.png` |
| 返回列表 → 部署与资源 | 点击「读取镜像、网络和数据卷」，完整截图 → `container-resources.png` |
| 同上 → 新建 Compose | 先切换外层「容器」再返回「部署与资源」清空输出；项目名 `demo-new-app`，其余保留默认；不部署，完整截图 → `container-compose-create.png` |
| 同上 → 容器命令 | 选择 `demo-web-1`，命令填 `["id"]`；不执行，完整截图 → `container-command.png` |
| `/?view=cores&dark=1` | 完整截图 → `proxy-core-manager.png` |

预览没有真实认证，**不要输入真实凭据**，也不要把预览入口部署为管理站点。完成截图后关闭浏览器预览标签并停止本地服务。更新时核对全部图片与指南，不再保留冒充当前界面的历史截图。
