# Subscription templates and client selection

Update the Head backend and management frontend together. Head generates subscription configurations; Node can keep its current compatible version.

## Administration

**Node management → Rule management** edits the same Mihomo templates as Template management and adds Shadowrocket `.conf` files. Shadowrocket node delivery is explicitly selectable as `shadowrocket`; `target=shadowrocket-config` serves its separately bound configuration file under the same subscription token and account checks. Configuration files preserve their contents and do not expand nodes or external subscriptions. The subscription QR dialog includes a dedicated configuration link. See [Rule management](../../../docs/rule-management.md).

Open **Node management → Subscriptions → Template management**, or **Node management → Rule management** for Mihomo and Shadowrocket. Filter by type. **New template** offers a basic configuration, file import or an empty editor for pasting a complete configuration. The star sets the system default for clients of the same template type. **Apply to…** assigns a template to a plan or user subscription and allows restoring inheritance. The preview compares saved or draft content with the selected subscription's generated configuration. Supported files are Clash/Mihomo YAML, Loon `.lcf`, Surge `.conf`, sing-box JSON and Shadowrocket `.conf`. Node templates replace embedded nodes with the user's authorized nodes; Shadowrocket configuration files preserve their own sections and use a separate node subscription.

Mihomo and Shadowrocket offer basic-setting and ordered-rule forms alongside the source editor. Form changes apply to the draft before saving. The rule-set library stores policy-free domain, CIDR and classical conditions; public YAML/text lists can be imported into editable drafts. Mihomo expands library references to inline providers and Shadowrocket expands them into native conditions. Updating a referenced set affects the next authorized subscription fetch. See the [form and rule-set guide](../../../docs/rule-management.md).

Bind saved templates by client, at the system, plan, or subscription level. Resolution is **subscription → newest active plan with a matching binding → system default → built-in**. A blank binding inherits the next level. Remove bindings before deleting a template. Deleting a user, subscription, or plan removes its bindings. Template content changes take effect on the next request.

Enable **Identify client automatically** on a subscription to select the output using the requesting client's User-Agent. Existing subscriptions retain fixed mode after migration. The existing format remains the fallback for unrecognized clients. Explicit client links are available from the preview selector and can be copied or scanned as a QR code.

## Requests and compatibility

Append `?target=mihomo`, `clash`, `loon`, `surge`, `surge-mac`, `stash`, `sing-box`, or `v2ray` to an existing subscription URL. The token and path stay the same. Precedence is explicit `target`, explicit legacy `format`, automatic client detection (when enabled), then the stored format. Stored `format=clash` and `format=sing-box` always keep the original node-list output. Full templates are used for `?target=` and automatic client detection.

Clash/Mihomo templates use the shared V3 processor, including `include-all`, `filter`, `exclude-filter`, protocol filters and region groups. DNS, routing and rule-provider definitions remain part of the template. Native Loon/Surge templates replace `[Proxy]` using the appropriate producer, preserving other sections; Loon also generates `[Proxy Chain]` as needed. `__PROXY_NODES__` expands to the compatible authorized node names in native proxy groups. Native templates should use this marker or native regex selection rather than referring to sample nodes removed during import.

Sing-box templates contain complete JSON. Selector/urltest `outbounds` arrays may contain the `__PROXY_NODES__` or MiaoMiaoWu `{all}` marker; it expands to compatible generated outbound tags. An empty group uses the template's direct outbound, adding one if necessary. Template selectors and direct outbounds are preserved; embedded network outbounds are removed. This is the supported JSON template dialect; arbitrary third-party template scripting is not executed.

The adapter covers Shadowsocks, VMess, VLESS, Trojan, Hysteria2, TUIC, AnyTLS and external Hysteria nodes. It combines a pinned producer library with native adapters for Mihomo 1.19.34 VLESS XHTTP, Loon VLESS/VMess/Trojan XHTTP and gRPC, and Surge iOS 6.0+/Mac 6.12+ VLESS/HTTPUpgrade.

Native padding, session, reuse and download options map to each client's fields. Unsupported nodes, unmapped options, Surge download settings and ignored XMUX fields appear in administrator preview warnings. Public responses include the `X-Subscription-Warning-Count` header. See [XHTTP options](../../../docs/xhttp.md).

Mihomo passed loopback connection tests. Loon/Surge have documentation and regression coverage; device connections remain to be tested. Validate the generated configuration with the intended client version before use.

Public delivery and administrator preview use the same generator and user-grant checks. Disabled subscriptions, inactive/expired users and invalid tokens cannot retrieve configurations. Responses use `Cache-Control: no-store` and `Vary: User-Agent`. Preview returns the actual response body, including Base64 for v2ray-family subscriptions; the UI separately decodes node links for QR display.

## Subscription names and account usage

Both headers are off by default. Enable each in **Node management → Subscriptions → Entry management**, then fetch the subscription again. Header settings are independent of the listener's port, path and HTTPS settings.

When **Publish subscription name** is on, successful public responses include `Content-Disposition` with the name **username · plan name**, and `Profile-Title` as `base64:` plus the same UTF-8 name. The name uses the newest currently active assignment whose plan still exists. An assignment is active when its start is not in the future and its end is absent or strictly after the request time. Without an active plan, the name is the username alone; display names are not substituted. Unicode names use the standard UTF-8 `filename*` parameter. Control characters, quotes, and path separators are sanitized. An existing client subscription may retain its manually edited name; use a new import to verify automatic naming.

When **Publish usage and expiry** is on, `Subscription-Userinfo` publishes `upload=0; download=<UsedBytes>; total=<QuotaBytes>`, in bytes. `download` carries aggregate chargeable usage; `total` is the user's current quota, including edits and top-ups. Usage follows the reset cycle and refreshes when the client fetches the subscription. Counters cover ENB account usage; third-party quotas from external links are separate.

- **Unlimited / no finite quota:** nonpositive quota values publish `total=0`, and negative usage is clamped to zero. Clash Verge displays a zero total and hides the progress bar; unlimited wording depends on the client.
- **Permanent validity:** when the user's `ExpiresAt` is absent, `expire` is omitted. Clash Verge displays `-`. A finite expiry is sent as a Unix timestamp in seconds from the user's current expiry, not a historical assignment. Quota and expiry are independent: a permanent account can still have a finite traffic allowance.
- **Shared pool:** pool accounting is pending implementation. For a user with a pool ID or an active shared plan, Head returns the subscription name and omits `Subscription-Userinfo`, including expiry. Before enabling shared counters, implement a pool total and chargeable usage for the same reset cycle. Members should see the shared balance and their own effective expiry.

Successful authorized responses attach the enabled headers. If name or quota lookup fails, Head returns the configuration without the affected headers. Reverse proxies and subscription converters must preserve them for client display.

Client references: [Clash Verge response headers](https://www.clashverge.dev/guide/url_schemes.html), [quota and expiry display](https://github.com/clash-verge-rev/clash-verge-rev/blob/dev/src/components/profile/profile-item.tsx), and [traffic formatting](https://github.com/clash-verge-rev/clash-verge-rev/blob/dev/src/utils/parse-traffic.ts). Keep the username/plan naming rule unchanged for unlimited accounts; do not append an unlimited label to the name.

## Implementation and checks

- Template models and bindings: `nodemgt/models`, `nodemgt/store/subscription_templates.go`.
- Template engine adapter and client selection: `nodemgt/subtpl`.
- Shared preview/delivery pipeline: `nodemgt/subhttp/generate.go`.
- Administrator RPC methods: `admin:nodemgt.template.list`, `.upsert`, `.delete`, `.bind`, `.preview`.
- HTTP subscription URLs expose no template administration API.
- In `head/backend/`, run `go test ./nodemgt/... ./web/rpc/jsonrpc`; in `head/frontend/`, run `npm test` and `npm run build`.

The adapter uses `github.com/MMWOrg/mmwX-plugins/proxyparser v0.4.0`. The upstream repository moved to `mmwx-group/mmwX-plugins`; its Go module path is unchanged.
