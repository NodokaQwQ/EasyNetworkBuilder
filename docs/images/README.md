# 文档预览图

图片于 **2026-12-25** 使用 **Head 0.4.13+ / ENB 主题 1.2.2** 的实际界面组件重新生成，统一使用虚构数据。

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
| [service-inventory.png](service-inventory.png) | 容器卡片预览，文件名用于兼容旧文档引用 |

### 代理内核

| 图片 | 内容 |
| --- | --- |
| [proxy-core-manager.png](proxy-core-manager.png) | 暗色内核管理、独立模式能力限制及默认关闭的自动升级 |

### 规则与用户订阅

| 图片 | 内容 |
| --- | --- |
| [rule-management.png](rule-management.png) | Mihomo / Shadowrocket 模板及用户绑定 |
| [rule-basic-settings.png](rule-basic-settings.png) | DNS、IPv6、模式、端口等基础表单 |
| [rule-form.png](rule-form.png) | GEOIP 地区、策略、规则顺序与高级规则保留 |
| [rule-providers.png](rule-providers.png) | 公开在线来源和自定义规则集引用 |
| [custom-rule-sets.png](custom-rule-sets.png) | 自定义规则集库及引用信息 |
| [rule-set-import.png](rule-set-import.png) | 公开列表地址、条件格式和本地匹配条件草稿 |
| [shadowrocket-subscription.png](shadowrocket-subscription.png) | 独立节点和配置链接的二维码；全部为示例链接 |

### 宿主机 Nginx

| 图片 | 内容 |
| --- | --- |
| [nginx-management.png](nginx-management.png) | APT 版服务状态、配置同步、站点列表与反向代理入口 |
| [nginx-proxy.png](nginx-proxy.png) | 域名、上游、TLS 与节点管理证书选择 |

## 预览数据

[预览工具](../preview/)加载管理组件和公共主题，使用本地模拟数据。管理地址取自 `192.0.2.0/24` 和 `2001:db8::/32`，示例域名为 `example.com`。生成截图时请保留演示数据标记。

## 重新生成

仓库根目录执行（仅安装管理前端依赖即可）：

```sh
npm --prefix head/frontend ci
node docs/preview/server.mjs
```

服务仅监听 `127.0.0.1:43879`。下面是文档专用组件预览，不是完整后台路由。浏览器统一使用 **1440 × 1100** 视口、设备缩放 1、减少动态效果；页面使用完整长图，弹窗使用视口截图。自动化截图显式指定 `scale: "device"`，避免图像被默认缩小。

自动生成所有图片：在已有 Playwright 与 Chromium 的环境运行 `node docs/preview/capture.mjs`。依赖安装在其他目录时，可通过下面两个环境变量指定：

```sh
ENB_PLAYWRIGHT_MODULE=/absolute/path/to/playwright/index.mjs \
ENB_CHROMIUM_PATH=/absolute/path/to/chromium \
node docs/preview/capture.mjs
```

文档预览通过 `admin.css` 显式扫描真实前端源码生成 Tailwind 样式。截图脚本会检查页面横向溢出、规则列表宽度、未模拟请求与页面脚本错误；生成后仍需检查图片中的布局和文字。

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
| 返回列表 → 部署与资源 → 镜像 / 网络 / 卷 | 点击「读取镜像、网络和数据卷」，完整截图 → `container-resources.png` |
| 同上 → 新建 Compose | 项目名 `demo-new-app`，其余保留默认；不部署，完整截图 → `container-compose-create.png` |
| 同上 → 容器命令 | 目标容器选择 `demo-web-1`，命令填 `["id"]`；不执行，完整截图 → `container-command.png` |
| `/?view=cores&dark=1` | 完整截图 → `proxy-core-manager.png` |
| `/?view=rules` | 模板列表 → `rule-management.png`；编辑 Mihomo 的基础表单、分流规则、规则集来源 → 三张对应图片 |
| 同上 → 自定义规则集 | 列表 → `custom-rule-sets.png`；编辑示例规则集，保留未保存草稿 → `rule-set-import.png` |
| `/?view=subscription` | 展开 Shadowrocket 配置链接 → `shadowrocket-subscription.png` |
| `/?view=services` → 本机 Nginx | 状态与同步清单 → `nginx-management.png`；编辑示例站点 → `nginx-proxy.png` |

预览使用模拟认证和虚构数据，请使用示例值操作，仅在本地生成文档截图。完成后关闭预览标签并停止服务；更新界面时同步核对截图、图片索引和指南。
