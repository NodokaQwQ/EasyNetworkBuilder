# XHTTP 自定义参数

使用 **Xray 内核**，在入站的「传输」或出站的「流设置」中选择 `xhttp`。

- 基础配置：`path`、`host`、`mode`。
- Padding 控件：`xPaddingBytes`（单个整数或 `200-800` 范围）、`xPaddingObfsMode`、`xPaddingKey`、`xPaddingHeader`、`xPaddingPlacement`、`xPaddingMethod`。
- 其他图形化输入栏：请求/会话/上行布局、上传与服务端限制、`xmux` 连接复用、自定义请求头、`downloadSettings` 独立下载连接和 `h2Params` HTTP/2 设置。选择 XHTTP 后出现在同一传输页；Padding 默认展开，其他分组可按需展开。
- 输入栏留空使用内核默认，清空已有内容即恢复默认。布尔项提供「内核默认值 / 开启 / 关闭」三态，显式 `false` 和数值 `0` 按所填值保存。范围字段支持整数或 `200-800` 形式。
- **原始 JSON**：在折叠分组中编辑复杂嵌套或新版本字段，与表单使用同一对象，保留未编辑字段。常规设置可直接使用表单。

例如：

```json
{
  "xPaddingBytes": "200-800",
  "xPaddingObfsMode": true,
  "xPaddingPlacement": "cookie",
  "xPaddingMethod": "tokenish",
  "noGRPCHeader": false,
  "noSSEHeader": false,
  "scMaxEachPostBytes": 1000000,
  "scMinPostsIntervalMs": "10-30",
  "scMaxBufferedPosts": 30,
  "scStreamUpServerSecs": "20-80",
  "xmux": {
    "maxConnections": "3-5",
    "hMaxRequestTimes": "600-900",
    "hMaxReusableSecs": "1800-3000",
    "hKeepAlivePeriod": 0
  }
}
```

也可配置 `headers`、`serverMaxHeaderBytes`、`downloadSettings`、`h2Params`，以及 `uplinkHTTPMethod`、`sessionID*`、`seq*`、`uplinkData*`、`uplinkChunkSize` 等参数。具体行为和可用字段取决于客户端及节点的 Xray 版本。

## 填写要求

- 留空使用内核默认值。`xPaddingBytes` 填写大于零的数值或范围。
- Extra 中不要放 `host`、`path`、`mode` 或再次嵌套 `extra`；这些基础字段在上方单独设置。`headers` 不可包含 `Host`，请使用基础 `host` 字段。
- `xmux.maxConnections` 与 `xmux.maxConcurrency` 不能同时设置为正数。
- 使用 `GET` 上行或将上行数据放在 header/cookie 时，必须选择 `packet-up`。
- Padding 混淆、位置、键名和会话/上行布局等影响协议格式的参数应在客户端与服务端保持一致。客户端专用参数（如 `xmux`、`downloadSettings`）按实际需要配置。
- 配置会通过 API 保存，并写入 Xray 的 `xhttpSettings.extra`。从入站复制出站、链式落地出站及后续落地同步会保留 Extra；VLESS/Trojan 分享链接使用 URL 编码的 `extra` JSON 参数，VMess 链接携带 `mode` 与 `extra`。
- Mihomo 订阅支持 **VLESS XHTTP**，按 Mihomo 1.19.34 原生字段适配。Padding、请求头、会话/上行布局、上传限制转换为 `xhttp-opts` 下的 kebab-case 字段；`xmux` 转为 `reuse-settings`，`downloadSettings` 转为 `download-settings`。范围输出字符串，保留显式 `false` / `0`。使用前升级到支持相关字段的客户端版本。
- Loon 按当前官方文档输出 VLESS/VMess/Trojan 原生 XHTTP（含 padding、会话/上行布局、XMUX 和独立下载）及 gRPC。Surge iOS 6.0+/Mac 6.12+ 输出原生 VLESS（含 REALITY、XHTTP、gRPC、HTTPUpgrade），VMess/Trojan 的 HTTPUpgrade 也不再被旧库误过滤。Surge 不支持独立下载，且忽略 XMUX 连接数量/keepalive，对这些项逐一警告；TLS 指纹体系与 Xray 不同，近似转换也提示。请在管理员预览中核对这些提示，再将订阅导入相应版本的客户端。
- Mihomo VMess/Trojan XHTTP 和传统 Clash/Stash/sing-box XHTTP 会被过滤，并在预览提示。旧 `format=clash` 节点列表按 Mihomo 原生 XHTTP 输出；传统 Clash 兼容性检查使用 `target=clash`。
- 仅服务端使用的 `scStreamUpServerSecs`、`scMaxBufferedPosts`、`serverMaxHeaderBytes`、`noSSEHeader` 不复制到 Mihomo 客户端。`h2Params`、未知扩展及下载设置内无原生等效项会在管理员订阅预览逐项提示；原始 Xray 分享链接仍保留完整 Extra。
