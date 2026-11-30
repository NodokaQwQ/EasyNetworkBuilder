# EasyTier 配置字段覆盖

适配基线：EasyTier **v2.6.4** 的 `common/config.rs`、`common.proto` 和 `acl.proto`，不是可变最新版。此页描述未发布源码；配置可解析／保存不代表实际路由、ACL、VPN 或转发业务已完成验收。

入口：虚拟内网 → 高级配置与网络维护 → TOML 模板／节点 TOML。基础导入仍只提取共享网络身份与 peer；要保留高级字段必须显式选择高级模板。

## 顶层字段

| 字段 | 支持与约束 |
| --- | --- |
| `instance_id`, `instance_name`, `hostname` | 字符串；新部署由主机规划生成，编辑保留实例 ID／名称 |
| `ipv4`, `dhcp` | 导入可解析；受管节点坚持规划段内静态 IPv4，不启用 DHCP |
| `ipv6` | IPv6 地址／前缀（如 `fd42:1234::1/64`）；无 IPv6 地址池规划 |
| `ipv6_public_addr_auto`, `ipv6_public_addr_provider` | 布尔值；公网地址提供方是上游 Linux 功能 |
| `ipv6_public_addr_prefix` | 规范 IPv6 CIDR |
| `network_identity` | `network_name` / `network_secret`；共享密钥加密保存、不回显，全网身份变更走专用事务 |
| `listeners` | 受管主机显式 TCP/UDP 主端口及可选 WS/WSS/QUIC/FakeTCP 端口计划，不能任意占用 RPC |
| `mapped_listeners` | 显式映射入口 URL；不会据此自动放行端口 |
| `peer` | `uri`、可选 Base64 32 字节 `peer_public_key`；模板仅将同 URI 的公钥保留到新部署 |
| `proxy_network` | `cidr`、可选 `mapped_cidr`（相同前缀长度）和 `allow`（tcp/udp/icmp） |
| `routes` | 规范 IPv4 CIDR 数组；`manual_routes` 是 CLI 名，会拒绝，不自动重命名旧配置 |
| `exit_nodes` | IP 地址数组；可能改变出口路由 |
| `vpn_portal_config` | `client_cidr`（规范 IPv4 CIDR）、`wireguard_listen`（IP:端口） |
| `socks5_proxy` | `socks5://IP:端口`，不含凭据／查询／路径，如 `socks5://127.0.0.1:1080` |
| `port_forward` | 数组，每项 `bind_addr`、`dst_addr` 为 IP:端口（IPv6 用方括号），`proto` 为 tcp/udp |
| `secure_mode` | 布尔 `enabled`，可选 Base64 32 字节 X25519 密钥对；节点私钥遮蔽，模板剥离节点公私钥、不跨成员复制 |
| `flags` | 下方全部 41 项；未知键／错误类型拒绝，不采用子串黑名单 |
| `acl` | `acl_v1.chains` / `acl_v1.group`，见下方；未知键拒绝 |
| `tcp_whitelist`, `udp_whitelist` | 端口字符串数组，例如 `["80", "8000-9000"]`，不是 IP 白名单 |
| `stun_servers`, `stun_servers_v6` | 字符串数组；空数组可显式不使用 STUN |
| `source` | 表，`source = "user"` 或 `"webhook"`；保留来源标记，不启动外部配置客户端 |
| `netns` | **不支持**；当前 host 网络容器不能安全切换任意宿主命名空间 |
| `credential_file` | **不支持**；当前单文件 bind 未提供凭据存储挂载和生命周期管理 |

另：RPC／日志不是上述网络 Config 的可编辑字段；由固定启动参数和 Docker `none` 日志驱动管控，不能向 TOML 添加路径绕过。

URL 允许 tcp/udp/ws/wss/quic/faketcp，显式端口 1～65535，空路径或根路径；不允许 URL 凭据、非根路径、查询、片段。wg/ring、自定义 WebSocket 路径和隐式端口尚未适配。额外监听使用同一传输时端口不能重叠，不能占 RPC；QUIC/UDP 可和 WSS/TCP 同号。已有主机默认额外端口为 0，部署尝试后不能通过 SSH 凭据表单改变监听计划。

安全模式未提供节点密钥时由上游运行时生成，不承诺重启后保持该密钥身份。需要稳定公钥固定时，应逐节点通过受控 TOML 编辑设置匹配密钥对并核对 peer 公钥；不要把一台节点的私钥放进全网共享模板。临时 credential 入网、凭据签发／撤销／持久存储不属于此次适配。

## 41 项 flags

布尔值（30 项）：

```text
enable_encryption enable_ipv6 latency_first enable_exit_node no_tun
use_smoltcp disable_p2p relay_all_peer_rpc disable_udp_hole_punching
multi_thread bind_device enable_kcp_proxy disable_kcp_input disable_relay_kcp
proxy_forward_by_system accept_dns private_mode enable_quic_proxy
disable_quic_input disable_relay_quic enable_relay_foreign_network_kcp
enable_relay_foreign_network_quic disable_sym_hole_punching p2p_only
disable_tcp_hole_punching lazy_p2p need_p2p disable_upnp disable_relay_data
enable_udp_broadcast_relay
```

其余 11 项：

| 字段 | 类型 |
| --- | --- |
| `default_protocol` | tcp / udp / ws / wss / quic / faketcp |
| `dev_name`, `relay_network_whitelist`, `tld_dns_zone` | 字符串 |
| `encryption_algorithm` | 空字符串 / xor / aes-gcm / aes-256-gcm / chacha20；依目标内核编译特性 |
| `mtu`, `multi_thread_count`, `quic_listen_port` | uint32 整数；`quic_listen_port` 已被上游标记弃用 |
| `data_compress_algo` | 整数枚举 0/1/2（Invalid/None/Zstd），实际选择 None=1 或 Zstd=2 |
| `foreign_relay_bps_limit`, `instance_recv_bps_limit` | 非负整数，受 TOML 有符号 64 位整数范围限制 |

“字段支持”不覆盖受管不变量：`dev_name` 必须保留、`no_tun` 不能启用；模板缺省 flags 与受管默认值合并，不因提供部分 flags 而丢弃禁用 UPnP 等缺省设置。Windows 专属功能不会因此在 Linux 生效。修改 `accept_dns`、出口、加密或转发策略仍需自行验收。

## ACL 示例（真实 acl_v1 schema）

将下面段落加入已有 TOML；仅示范拒绝入站并允许特定来源 SSH，**不要直接用于不匹配的实际网络**：

```toml
[[acl.acl_v1.chains]]
name = "protect"
chain_type = 1 # Inbound=1, Outbound=2, Forward=3
enabled = true
default_action = 2 # Allow=1, Drop=2

[[acl.acl_v1.chains.rules]]
name = "allow-management"
priority = 1000
enabled = true
protocol = 1 # TCP=1, UDP=2, ICMP=3, ICMPv6=4, Any=5
ports = ["22"]
source_ips = ["10.144.144.0/24"]
action = 1
```

链支持 `name`, `chain_type`, `description`, `enabled`, `rules`, `default_action`。规则支持 `name`, `description`, `priority`, `enabled`, `protocol`, `ports`, `source_ips`, `destination_ips`, `source_ports`, `action`, `rate_limit`, `burst_limit`, `stateful`, `source_groups`, `destination_groups`。组支持 `acl.acl_v1.group.members` 和 `declares` 数组（`group_name`, `group_secret`）。组密钥读出遮蔽；保留占位符才能沿用原值，组重命名需新密钥。

旧 `[acl] default_policy = "deny"` 从未是此上游 schema 的有效拒绝策略，现会明确拒绝；不能仅凭 `--check-config` 返回成功判断规则生效。编辑仍有独立 SSH、二次认证、一次性确认、摘要冲突检查与回退流程。
