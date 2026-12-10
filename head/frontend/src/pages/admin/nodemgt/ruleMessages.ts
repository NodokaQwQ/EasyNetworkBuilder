import { useTranslation } from "react-i18next";

const en = {
  fetchBlocked: "The rule-set address resolves to a private or reserved IP. Check Head DNS and proxy settings; fake-IP DNS mappings cannot be used for public imports.",
  fetchFailed: "Could not download the public rule set. Check its URL and Head's network access.",
  matchLabels: { DOMAIN: "Exact domain", "DOMAIN-SUFFIX": "Domain suffix", "DOMAIN-KEYWORD": "Domain keyword", "IP-CIDR": "IPv4 / CIDR", "IP-CIDR6": "IPv6 / CIDR", GEOIP: "Country / region IP", GEOSITE: "Site category", "RULE-SET": "Rule set", MATCH: "Final catch-all" } as Record<string, string>,
  form: "Form", source: "Source", templates: "Configuration templates", library: "Custom rule sets", basic: "Basic settings", rules: "Routing rules", providers: "Rule providers",
  apply: "Apply to draft", pending: "Apply or reset the form before saving or switching editors.", reset: "Reset form", advanced: "Advanced rules stay in the source and retain their order. New rules are inserted before the final catch-all.",
  type: "Match type", value: "Match value", policy: "Action / policy", noResolve: "Do not resolve domains", add: "Add rule", edit: "Edit rule", raw: "Advanced rule", up: "Move up", down: "Move down", remove: "Remove", empty: "No rules", region: "Region / country code", site: "Site category", geosite: "GEOSITE uses Mihomo's configured geodata. For Shadowrocket, choose a compatible domain rule set.",
  online: "Online rule set", preset: "Maintained public rule sets", custom: "Custom rule set", name: "Name", behavior: "Condition format", format: "Download format", url: "Public HTTP(S) URL", interval: "Update interval (seconds)", saveProvider: "Save provider", newSet: "New custom rule set", editSet: "Edit custom rule set", entries: "Conditions (one per line)", import: "Import public rule set", merge: "Append and deduplicate", sourceURL: "Imported from", save: "Save rule set", delete: "Delete rule set", cancel: "Cancel", referenced: "Referenced by templates", libraryHelp: "Templates reference these sets. Saved changes apply the next time subscriptions are fetched. Online imports create editable local snapshots.",
  importHelp: "Import YAML payload lists or plain text lists, up to 1 MiB. Select domain, ipcidr or policy-free classical conditions. MRS files remain online providers.",
  onlineHelp: "The client downloads online providers at the selected interval. Add a RULE-SET rule to choose its policy.", customHelp: "Select a library set. Mihomo uses an inline provider; Shadowrocket expands its conditions when delivering the configuration.",
  deleteHelp: "Remove this set permanently? Unlink it from templates first.", count: "conditions", select: "Choose…", unchanged: "Client default", yes: "Enabled", no: "Disabled", mode: "Routing mode", log: "Log level", port: "Mixed proxy port", lan: "Allow LAN access", ipv6: "IPv6", dns: "Enable DNS", dnsMode: "DNS mode", nameservers: "DNS servers (one per line)", fallback: "Fallback DNS (one per line)", bypass: "Bypass system traffic", skip: "Direct hosts / ranges", importSuccess: "Imported into draft", invalid: "Check the rule fields.", loading: "Reading configuration…", notSupported: "Use the source editor for this configuration.", nameRequired: "Name and conditions are required.",
};
type Messages = typeof en;
const zh: Messages = {
  fetchBlocked: "规则集地址解析为私有或保留 IP。请检查 Head 的 DNS 与代理配置；公开导入不接受 fake-IP 假地址。",
  fetchFailed: "无法下载公开规则集，请检查地址及 Head 的网络连接。",
  matchLabels: { DOMAIN: "完整域名", "DOMAIN-SUFFIX": "域名后缀", "DOMAIN-KEYWORD": "域名关键词", "IP-CIDR": "IPv4 / 网段", "IP-CIDR6": "IPv6 / 网段", GEOIP: "国家 / 地区 IP", GEOSITE: "站点分类", "RULE-SET": "规则集", MATCH: "最终兜底" },
  form: "表单", source: "源码", templates: "配置模板", library: "自定义规则集", basic: "基础配置", rules: "分流规则", providers: "规则集来源",
  apply: "应用到草稿", pending: "请先应用或重置表单修改，再保存或切换编辑方式。", reset: "重置表单", advanced: "高级规则保留在源码中，并维持原有顺序。新增规则默认插入最终兜底规则之前。",
  type: "匹配类型", value: "匹配内容", policy: "动作 / 策略", noResolve: "不解析域名", add: "添加规则", edit: "编辑规则", raw: "高级规则", up: "上移", down: "下移", remove: "移除", empty: "暂无规则", region: "地区 / 国家代码", site: "站点分类", geosite: "GEOSITE 使用 Mihomo 中配置的地理数据库。Shadowrocket 请选用兼容的域名规则集。",
  online: "在线规则集", preset: "公开维护的规则集", custom: "自定义规则集", name: "名称", behavior: "条件格式", format: "下载格式", url: "公开 HTTP(S) 地址", interval: "更新间隔（秒）", saveProvider: "保存规则集来源", newSet: "新建自定义规则集", editSet: "编辑自定义规则集", entries: "匹配条件（每行一条）", import: "导入公开规则集", merge: "追加并去重", sourceURL: "导入来源", save: "保存规则集", delete: "删除规则集", cancel: "取消", referenced: "被模板引用", libraryHelp: "模板可以引用这些规则集。保存修改后，下次拉取订阅时生效；在线导入生成可编辑的本地快照。",
  importHelp: "支持导入 YAML payload 或纯文本列表，最大 1 MiB。选择 domain、ipcidr 或不含动作策略的 classical 条件。MRS 文件请作为在线规则集使用。",
  onlineHelp: "客户端按更新间隔下载在线规则集；添加 RULE-SET 分流规则来指定使用的策略。", customHelp: "从规则集库选择。Mihomo 使用内联规则集，Shadowrocket 在下发配置时展开匹配条件。",
  deleteHelp: "确认永久删除此规则集？请先解除模板中的引用。", count: "条条件", select: "请选择…", unchanged: "使用客户端默认值", yes: "开启", no: "关闭", mode: "分流模式", log: "日志级别", port: "混合代理端口", lan: "允许局域网访问", ipv6: "IPv6", dns: "启用 DNS", dnsMode: "DNS 模式", nameservers: "DNS 服务器（每行一个）", fallback: "备用 DNS（每行一个）", bypass: "绕过系统流量", skip: "直连主机 / 网段", importSuccess: "已导入草稿", invalid: "请检查规则填写内容。", loading: "正在读取配置…", notSupported: "此配置请使用源码编辑。", nameRequired: "请填写名称和匹配条件。",
};
const tw: Messages = { ...zh, form: "表單", source: "原始碼", templates: "設定範本", library: "自訂規則集", basic: "基本設定", rules: "分流規則", providers: "規則集來源", apply: "套用至草稿", pending: "請先套用或重設表單修改，再儲存或切換編輯方式。", reset: "重設表單", type: "比對類型", value: "比對內容", policy: "動作 / 策略", noResolve: "不解析網域", add: "新增規則", edit: "編輯規則", up: "上移", down: "下移", remove: "移除", online: "線上規則集", custom: "自訂規則集", name: "名稱", behavior: "條件格式", format: "下載格式", interval: "更新間隔（秒）", saveProvider: "儲存規則集來源", newSet: "新增自訂規則集", editSet: "編輯自訂規則集", entries: "比對條件（每行一條）", import: "匯入公開規則集", merge: "附加並去重", sourceURL: "匯入來源", save: "儲存規則集", delete: "刪除規則集", cancel: "取消", referenced: "被範本引用", libraryHelp: "範本可引用規則集；儲存後於下次擷取訂閱時生效。線上匯入建立可編輯的本地快照。", yes: "開啟", no: "關閉", mode: "分流模式", port: "混合代理連接埠", nameservers: "DNS 伺服器（每行一個）", fallback: "備用 DNS（每行一個）", importSuccess: "已匯入草稿" };
const ja: Messages = { ...en, form: "フォーム", source: "ソース", templates: "設定テンプレート", library: "カスタムルールセット", basic: "基本設定", rules: "ルーティングルール", providers: "ルールセット配信元", apply: "下書きに適用", pending: "保存やエディターの切替前に、変更を適用またはリセットしてください。", reset: "リセット", type: "一致条件", value: "一致する値", policy: "動作 / ポリシー", noResolve: "名前解決しない", add: "ルール追加", edit: "ルール編集", up: "上へ", down: "下へ", remove: "削除", online: "オンラインルールセット", custom: "カスタムルールセット", name: "名前", behavior: "条件形式", format: "配信形式", interval: "更新間隔（秒）", saveProvider: "配信元を保存", newSet: "ルールセット作成", editSet: "ルールセット編集", entries: "条件（1行に1件）", import: "公開ルールセットを取り込む", merge: "追記・重複除去", sourceURL: "取込元", save: "ルールセット保存", delete: "ルールセット削除", cancel: "キャンセル", referenced: "参照元テンプレート", libraryHelp: "保存した変更は次回の購読取得時に反映されます。オンライン取込は編集可能なローカルコピーを作成します。", yes: "有効", no: "無効", mode: "ルーティングモード", log: "ログレベル", port: "混合プロキシポート", nameservers: "DNS サーバー（1行に1件）", fallback: "予備 DNS（1行に1件）", importSuccess: "下書きに取り込みました" };

export function useRuleMessages(): Messages {
  const { i18n } = useTranslation();
  const language = i18n.resolvedLanguage || i18n.language;
  if (/zh.*(TW|HK|Hant)/i.test(language)) return tw;
  if (/^zh/i.test(language)) return zh;
  if (/^ja/i.test(language)) return ja;
  return en;
}
