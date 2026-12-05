# Nodoka subscription routing template

`nodoka-mihomo.yaml` ports the previously deployed Shadowrocket routing profile
to ENB's Clash/Mihomo template format. It contains no nodes or credentials; ENB
injects only the nodes authorized for the requesting user.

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
This intentionally preserves the old IP-based mainland classification instead
of adding a broader domestic-domain whitelist.

## Deployment and use

Import `nodoka-mihomo.yaml` as a Mihomo template. To use it for a single
subscription, select it for the **Mihomo / Clash Meta** client on that subscription.

Update the ENB subscription in a Mihomo client and use rule mode. When specifying
an explicit client, use `target=mihomo`; the legacy `format=clash` delivery path
bypasses template rendering. Do not edit node credentials or server routes.

Shadowrocket is currently detected by ENB as a native node-list client, not a
full-profile template client. Continue importing its separate existing `.conf`
rules; refreshing the Shadowrocket node subscription alone does not install
these Mihomo rules. Loon/Surge/sing-box require their own format-specific template.
