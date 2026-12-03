# 协议高级参数

选择对应协议后，入站「传输」页和出站「流设置」页显示相关图形化输入项；TLS / REALITY 入站参数在「安全」页。

所有新增选项遵循 **留空使用内核默认，填写才覆盖，清空恢复默认**。布尔项为默认 / true / false 三态，显式 `false` 和 `0` 不会被丢弃。

## AnyTLS（sing-box）

- 入站 `padding_scheme`：多行策略编辑，每行一条 `key=value`。例如 `stop=8`、`0=30-30`、`1=100-400,c,500-1000`。校验 stop、记录编号及正数范围，不会自动填入示例。服务端会把策略同步给客户端，无需将服务端策略复制到出站。
- 出站 `idle_session_check_interval`、`idle_session_timeout`：时长格式，例如 `30s`、`2m`。
- 出站 `min_idle_session`：非负整数。这是空闲连接池参数，不是用户最大连接数限制。增加空闲会话可能降低建立连接的等待，也会增加资源占用。

## TUIC（sing-box）

- 入站/出站 `congestion_control`：`cubic` / `new_reno` / `bbr`。
- 入站/出站 `heartbeat`：例如 `10s`。
- 入站 `auth_timeout`：例如 `3s`。
- 出站 `udp_relay_mode`：`native` / `quic`；`udp_over_stream` 为三态。启用 UDP over stream 时不能选择 quic 转发模式。
- 本批不开放 0-RTT，不改变其默认行为。

## WebSocket

- `ws_headers`：键值请求头编辑器。Host 使用原有独立 Host 栏；拒绝换行、大小写重复及无效名称。
- `ws_max_early_data`：Early Data 字节上限，独立值优先于路径中的 `?ed=`，显式 0 禁用；其他查询参数保留。
- `ws_early_data_header_name`：仅 sing-box 显示。ENB 配置 Early Data 时默认使用 `Sec-WebSocket-Protocol` 以兼容 Xray；自定义承载头必须在两端一致。Xray 固定使用此标准承载头。
- `ws_heartbeat_period`：仅 Xray，单位秒，0 禁用。
- Xray 映射到 `wsSettings.headers/path/heartbeatPeriod`；sing-box 映射到 `headers/max_early_data/early_data_header_name`。ENB VLESS+WS 认证前置层也接通 Early Data 和心跳，不会因绕过内核 WS 而忽略参数。

## TLS / REALITY

- `tls_min_version` / `tls_max_version`：两内核 TLS 版本范围；建议 1.2 或 1.3。QUIC 必须 TLS 1.3。
- `tls_reject_unknown_sni`：Xray 入站，拒绝无法匹配证书的 SNI。ENB 终止 TLS 的认证前置层同样执行此设置。
- `tls_session_resumption`：Xray 会话恢复开关。sing-box 当前 schema 无等效开关，不能跨内核直接透传。
- 出站设置版本/会话恢复覆盖前，须选「原生 TLS（关闭 uTLS 指纹）」；否则拒绝保存，避免被指纹 ClientHello 覆盖。链式出站和入站复制会在存在这些覆盖时清空指纹。
- `reality_max_time_diff`：入站最大时间差，毫秒，0 不限制；sing-box 转换为 `max_time_difference` 时长。
- `reality_limit_fallback_upload/download`：仅 Xray 入站。每方向可填 `afterBytes`、`bytesPerSec`、`burstBytesPerSec`；阈值为字节，速率为字节/秒，0 不限速。只影响未认证回落流量，不是代理用户限速。
- 未开放跳过证书验证、密钥日志等危险调试项。

## 保存、复制与订阅

API 与存储保留可选值；内置与外置内核均读取同一映射。入站复制出站及链式落地同步只复制客户端适用项，不复制 padding_scheme、auth_timeout、拒绝未知 SNI、REALITY 时间差和回落限速等服务端选项。

sing-box 订阅与模板输出原生客户端参数；Mihomo 输出 AnyTLS 会话池、TUIC 和 WS 请求头/Early Data 的原生等效字段。TUIC 心跳转换为 Mihomo 的毫秒，AnyTLS 时长转换为秒。

AnyTLS 池时长在 Mihomo 中仅接受整数秒，TUIC 心跳仅接受整数毫秒；无法精确表示的正时长向上取整并在预览提示，不会截断为 0。sing-box 与 ENB 分享链接保留原始精度。

模板节点清理/去重名称后仍保留各自参数；额外链接同样读取 ENB 扩展，且不会覆盖原解析器识别的其他第三方字段。gRPC 服务名和 VMess ALPN 在分享导入导出中保留。旧 WS 路径中的 `?ed=` 会提取成原生 Early Data 字段，其他查询参数不变，显式 0 优先。

分享 URI 的通用字段尽量使用常见参数；`enb_options` 扩展用于 ENB 无损导入导出（VMess JSON 同名字段）。**第三方 URI 导入器不一定识别此扩展**，TLS 版本、Xray WS 心跳等参数不能据此宣称所有客户端已支持。优先使用客户端原生配置；模板预览对客户端专有选项给出兼容性提示。服务端专用项不会下发到订阅。

这些参数依赖客户端和实际外置内核版本。已知不支持的协议仍过滤，无法映射的字段在管理员预览中列明（含 Loon WS 请求头及 Loon/Surge Early Data）；普通订阅响应只通过 `X-Subscription-Warning-Count` 告知警告数量，不泄露节点名或参数值。Mihomo VLESS XHTTP 的原生映射及边界见 [XHTTP 参数](xhttp.md)。
