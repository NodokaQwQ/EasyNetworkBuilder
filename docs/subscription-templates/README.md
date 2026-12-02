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

On 2026-12-02, saved in ENB as **Nodoka 分流（沿用 Shadowrocket）** and assigned
only to the **Nodoka** subscription's **Mihomo / Clash Meta** client. It is not
a system default, and other users/client bindings are unchanged.

Update the ENB subscription in a Mihomo client and use rule mode. When specifying
an explicit client, use `target=mihomo`; the legacy `format=clash` delivery path
bypasses template rendering. Do not edit node credentials or server routes.

Shadowrocket is currently detected by ENB as a native node-list client, not a
full-profile template client. Continue importing its separate existing `.conf`
rules; refreshing the Shadowrocket node subscription alone does not install
these Mihomo rules. Loon/Surge/sing-box require their own format-specific template.

## Verification

- ENB Nodoka preview and public `target=mihomo` response: 52 rules, five rule
  providers, all 11 REALITY nodes retaining the MLKEM compatibility option.
- Another user's public Mihomo response remains the original one-rule config.
- Installed `verge-mihomo -t` accepts the template.
- All five provider files downloaded successfully; an isolated Mihomo process
  loaded their cached contents without parse errors and was then stopped.
- No changes to the running client, server routing, or existing Shadowrocket
  static files. Actual application traffic on the updated client is not tested.
