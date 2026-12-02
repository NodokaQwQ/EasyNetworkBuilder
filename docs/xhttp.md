# XHTTP 自定义参数

使用 **Xray 内核**，在入站的「传输」或出站的「流设置」中选择 `xhttp`。

- 基础配置：`path`、`host`、`mode`。
- Padding 控件：`xPaddingBytes`（单个整数或 `200-800` 范围）、`xPaddingObfsMode`、`xPaddingKey`、`xPaddingHeader`、`xPaddingPlacement`、`xPaddingMethod`。
- 其他图形化输入栏：请求/会话/上行布局、上传与服务端限制、`xmux` 连接复用、自定义请求头、`downloadSettings` 独立下载连接和 `h2Params` HTTP/2 设置。选择 XHTTP 后出现在同一传输页；Padding 默认展开，其他分组可按需展开。
- 输入栏留空不写入覆盖值，清空已有内容即恢复默认。布尔项提供「内核默认值 / 开启 / 关闭」三态，显式 `false` 和数值 `0` 不会被当作空值丢弃。范围字段支持单个整数或 `200-800` 形式。
- **原始 JSON**：位于可选的折叠分组，供更复杂的嵌套或新版本字段使用；与输入栏编辑的是同一对象，不会互相覆盖或丢弃未编辑字段。常规设置无需编写 JSON。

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

注意：

- 留空使用内核默认值，不会自动写入示例值。`xPaddingBytes` 必须大于零，不能通过 `0` 关闭 Padding。
- Extra 中不要放 `host`、`path`、`mode` 或再次嵌套 `extra`；这些基础字段在上方单独设置。`headers` 不可包含 `Host`，请使用基础 `host` 字段。
- `xmux.maxConnections` 与 `xmux.maxConcurrency` 不能同时设置为正数。
- 使用 `GET` 上行或将上行数据放在 header/cookie 时，必须选择 `packet-up`。
- Padding 混淆、位置、键名和会话/上行布局等影响协议格式的参数应在客户端与服务端保持一致。客户端专用参数（如 `xmux`、`downloadSettings`）按实际需要配置。
- 配置会通过 API 保存，并写入 Xray 的 `xhttpSettings.extra`。从入站复制出站、链式落地出站及后续落地同步会保留 Extra；VLESS/Trojan 分享链接使用 URL 编码的 `extra` JSON 参数，VMess 链接携带 `mode` 与 `extra`。
- 不会因此为不支持 XHTTP 的订阅客户端添加兼容性；客户端必须支持相应 XHTTP 及 Extra 参数。
