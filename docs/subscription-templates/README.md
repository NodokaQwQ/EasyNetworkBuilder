# Nodoka subscription routing template

`nodoka-mihomo.yaml` provides a Clash/Mihomo template based on the existing
Shadowrocket routing rules. ENB inserts nodes authorized for the requesting user
when generating the subscription.

Policy order:

1. Private domains and reserved IPv4/IPv6 ranges: DIRECT (including EasyTier CGNAT).
2. Advertising domains: REJECT.
3. Apple Music: DIRECT.
4. APNs domains and address ranges: PROXY.
5. GFW domains and Telegram address ranges: PROXY.
6. Mainland address ranges: DIRECT, resolving domains when necessary.
7. All remaining traffic: PROXY, following the client's manual node selection.

The private, reject, gfw, telegramcidr and cncidr providers use the corresponding
Loyalsoldier/clash-rules release lists and refresh every 24 hours through PROXY.
The cncidr provider replaces the old `GEOIP,CN,DIRECT` rule to avoid requiring a
separate GeoIP database; the two upstream databases may differ at their edges.
Mainland classification uses IP ranges, matching the previous routing policy.

## Deployment and use

Import `nodoka-mihomo.yaml` as a Mihomo template. To use it for a single
subscription, select it for the **Mihomo / Clash Meta** client on that subscription.

Update the ENB subscription in a Mihomo client and use rule mode. When specifying
an explicit client, use `target=mihomo`; the legacy `format=clash` delivery path
bypasses template rendering. Node credentials are supplied by ENB.

For Shadowrocket, maintain `.conf` files in **Node management → Rule management**,
set a default or bind one to a plan/subscription, and add the configuration link
from the subscription QR dialog to Shadowrocket's Configuration page. Select
**Shadowrocket** for its separate node subscription. See [Rule management](../rule-management.md).
Loon, Surge and sing-box use their own format-specific templates.
