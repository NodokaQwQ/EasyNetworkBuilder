# 服务管理（Node 容器管理源码，未发布部署）

入口位于控制台「节点管理」与「远程管理」之间，路由 `/admin/services`。

## 保护的目的

**只防止服务管理网页误操作，不限制用户的 SSH / sudo / 工作台 / 命令行。**
本模块不修改系统用户或 sudoers。独立容器权限会向 Node 挂载 Docker Socket，通常等同宿主机 root 权限。
后端规则与前端禁用按钮共同执法，但不是恶意 root 管理员的安全隔离。

ENB / Node / EasyTier 的项目、名称、镜像、敏感挂载和已登记 EasyTier 容器 ID
用于识别受保护资源；同 Compose 项目和共享存储保守地一起保护。可额外登记完整容器 ID。
候选 Compose 不允许加入控制网络、控制数据卷、敏感宿主目录、特权、Docker socket、
namespace join、设备、cap_add、build、生命周期 hook；这类高级操作请直接使用 SSH。
不同部署方式无法靠名称自动百分百识别，首次使用必须核对清单并补充保护 ID / 面板入口域名。

## 使用

1. 在「虚拟内网」关联唯一 Node。在「权限与宿主机管理」启用 **Node 宿主机容器管理（Docker / Compose）**，
   使用支持此功能的新版不可变 Node 镜像，通过已有固定指纹 SSH 流程应用权限并重建 Node。
   SSH 用于这一步部署维护，日常 Docker 操作要求 Node 在线且在当前连接声明 `host-containers` v1，不回退 SSH。
2. 开启站点「允许远程管理」，进入服务管理并完成密码/2FA 或 passkey 二次认证。
3. 在「扫描与授权」保存服务管理与可选定时扫描。SSH 地址／sudo 选项仅用于宿主机 Nginx。
   「容器与资源」可独立读取当前 Node 容器清单和操作资源，不要求先授权定时扫描。
4. 立即扫描，检查受保护标记。定时扫描仅执行固定发现命令，不会自动拉镜像、重启或部署。
5. 核对 Compose 项目名、绝对目录、多个 `-f` 的原始顺序和 `--env-file` 上下文后接管。
   路径必须与 Docker 标签相符；源文件与 env 文件必须位于所选项目目录内。缺失文件、符号链接、不确定上下文不自动修复。
   profiles、外部 include/extends 等上下文复杂的项目首版请保留命令行管理。
6. 编辑时可用常用字段生成 YAML 草稿，也可直接修改完整原文件；未知字段保留。
   多文件、`.env` 和渲染配置摘要共同检测外部变更，`.env` 内容不返回网页。
7. 校验后查看差异，确认重建影响，再应用。确认 token 绑定登录、SSH 身份、权限修订、
   目标与草稿，五分钟有效、一次使用；变更通过单次 HTTP 发送，不自动重放。

Compose 应用先校验并拉取镜像，再备份、原子替换源文件，执行 `up -d --no-build --wait`。
不执行 down / prune / 删除卷 / remove-orphans。失败恢复源文件，**不保证恢复已重建的运行状态，
更不恢复数据库等持久数据**；操作中断时检查现场后再操作，不盲目重试。

备份保存在工作目录 `.enb-service-backups/<ID>.json`，目录 0700、文件 0600，保留文件内容；
含凭据的源文件也可能存在其中，应纳入宿主机备份/访问控制。面板历史只记录任务状态与 ID，
不存原始日志、YAML、环境变量。可以输入备份 ID 载入草稿，重新校验/确认后应用；这不是数据回滚。

## Node 执行链路与资源管理

- Head 只通过既有认证控制连接发送一次有期限的类型化请求，结果绑定请求 ID 和 Node UUID；断线不排队、不自动重试，不向 Head 开放 Docker Socket。
- Node 本地 `containers` 权限默认关闭，包括旧版空白权限白名单。启用时 SSH 权限覆盖增加 `/var/run/docker.sock`，撤销并重新应用后移除该覆盖挂载。
- 容器：清单、即时 stats、有限日志、启停／重启／暂停／恢复、非强制删除（保留卷）、非交互命令 argv 执行。
- 资源：镜像／网络／卷清单、镜像拉取、创建 bridge 网络／local 卷、删除未被任何容器引用的资源。不开放任意 Engine API、强制删除或 prune。
- Compose：原文件接管、草稿编辑／差异／校验、配置备份读取、应用、启停和重启；`up/start --wait`、重启轮询健康状态，可选 HTTP(S) 健康 URL 从宿主机网络执行。
- 新建 Compose 仅接受已有目录中尚不存在的 `compose.yaml`，不创建目录、不覆盖现有项目；校验并拉镜像后 `up --wait`。出现部分部署失败时保留配置以便排障。
- Compose 由 Node 使用自身本地不可变镜像启动短时 helper，仅把选中的项目目录挂到原绝对路径及 Docker Socket，不挂载整个宿主根目录。依赖官方镜像内的 Docker CLI／Compose 插件。
- 变更请求执行前写入本地接受标记，避免相同请求在 Node 重启后重做；这不是持久任务结果或自动恢复。新资源操作目前只有审计元数据，不提供可恢复的完整任务历史。

## Nginx

- Docker 定时扫描不再打开 SSH，不检查宿主机 nginx 安装状态；容器 Nginx 随 Docker 容器展示。
- 宿主机站点明确接管一个 `/etc/nginx/` 下 `.conf` 真文件，禁止全局 `nginx.conf`。
- 必须先登记面板入口域名，并填写部署后 HTTP(S) 健康检查 URL（不含凭据/查询参数）。
- 控制站点、include / 动态模块等复杂配置保守拒绝网页编辑。
- 候选文件在 `unshare --mount` 私有命名空间 bind 到原路径进行 `nginx -t`，不临时改写线上文件；
  应用后再次 `nginx -t`、reload、健康检查。失败恢复站点文件并尝试 reload 原配置。
- **容器内 Nginx 配置编辑尚未开放**；通过 Compose 管理容器生命周期，配置使用既有 SSH。
  不用错误的宿主路径代替容器内路径进行所谓校验。

## 依赖及限制

- Docker 管理当前面向 Linux Docker 容器化 Node，需 Docker Socket 及新版官方镜像；Compose helper 通过本地 Engine 中唯一的 `AGENT_TOKEN` 环境值和 `/app/nodemgt` 挂载识别 Node 镜像，仅在本地比较，不上报 Token。
  宿主机 Nginx 另需 SSH、python3、nginx、unshare、mount 及足够的提权权限，保留单独 Python helper。
- 每主机串行，后台最多每批 16 台、每台 40 秒；间隔 30–3600 秒，失败最少退避五分钟。
  主机失联保留最后成功快照，并标为陈旧/不可达，不把服务显示为停止。
- 不伪造原始 docker run，不自动转换 Compose。高级特权／build／外部上下文仍需 CLI；不是完整 1Panel / Portainer 替代品。
- 命令为非交互限时执行；无 PTY、实时日志流、镜像构建、注册表认证编辑、完整网络／卷驱动选项或容器文件管理。
- 已接管服务操作历史最多展示最近 50 条；Head／Node 重启与请求取消不保证撤销已被 Docker 接受的动作，实际状态需人工核实。
- 配置备份和变更接受标记尚无自动保留轮换；需关注磁盘。helper 异常终止可能留下 `.enb-node-compose.lock`，确认没有任务运行后人工处理，不能盲目删除正在使用的锁。
- 源码与模拟页面验证不等于生产可用验收；尚未发布镜像或部署真实服务器。

## 本轮验证

单元测试覆盖授权默认关闭/修订冲突/主机去重/不回退 SSH、当前连接能力绑定／跨 Node 回执、保护传播/配置路径、
表单保留未知字段/注释、管理员登录/二次认证/grant 重放，以及 helper 的敏感挂载、
共享控制网络、候选文件隔离、原子写入和 Nginx 私有命名空间命令。
新 Node helper 使用模拟 Engine／CLI 测试新建、应用、源文件漂移拒绝、失败恢复与备份。前端 818 项测试、构建、改动页面 ESLint 通过；历史模拟浏览器验证不覆盖本次新资源管理页。
Head 的 virtualnet／client API／jsonrpc／remote，以及 Node 的 containers／flags／server／cmd 相关竞态测试和 `go vet` 通过；未据此宣称全仓或真实 Docker 验收通过。
**本机 Docker Socket 无权限，未改变系统权限：真实 SSH/sudo、Docker Compose 重建/健康失败、
真实 Nginx namespace/reload 尚待隔离测试机端到端验收。**
