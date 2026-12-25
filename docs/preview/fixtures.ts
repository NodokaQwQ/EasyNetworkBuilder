// Invented fixtures, not redacted production exports. No real credentials exist.
const hostID = "demo-host-01";
export const peer = { id: "demo-peer-01", hostname: "demo-edge-01" };
const now = "2026-12-25T08:00:00Z";
const network = { revision: 1, name: "enb-demo-mesh", mode: "create", cidr: "10.144.144.0/24", peers: ["tcp://edge.example.com:11010"], has_secret: true, observer_host_id: hostID };
const host = { id: hostID, hostname: peer.hostname, ipv4: "10.144.144.1", listen_port: 11010, rpc_port: 15888, peer_id: peer.id, state: "joined", ssh: { address: "192.0.2.11", port: 22, username: "operator", fingerprint: "", auth_type: "key", sudo: false, has_credentials: true } };
const nodes = [
  { id: peer.id, hostname: peer.hostname, ipv4: "10.144.144.1", local: true },
  { id: "demo-peer-02", hostname: "demo-relay-02", ipv4: "10.144.144.2", local: false },
  { id: "demo-peer-03", hostname: "demo-edge-03", ipv4: "10.144.144.3", local: false },
  { id: "demo-peer-04", hostname: "demo-edge-04", ipv4: "10.144.144.4", local: false },
];
export const topology = {
  nodes,
  links: [
    { source: peer.id, target: nodes[1].id, latency_ms: 12, protocol: "UDP" },
    { source: peer.id, target: nodes[2].id, latency_ms: 21, protocol: "TCP/UDP" },
    { source: nodes[1].id, target: nodes[2].id, latency_ms: 24 },
    { source: nodes[1].id, target: nodes[3].id, latency_ms: 18 },
  ],
  observed_at: now,
  partial: true,
};
const target = { id: "demo-app", profile_id: hostID, kind: "compose", name: "demo-web", directory: "/srv/demo-web", files: ["/srv/demo-web/compose.yaml"], env_files: [], container_id: "", revision: 1, health_url: "" };
const container = { id: "a".repeat(64), name: "demo-web-1", image: "nginx:alpine", state: "running", health: "healthy", project: "demo-web", service: "web", directory: target.directory, config_files: target.files[0], environment_file: "", protected: "", forced_protected: false, command: ["nginx", "-g", "daemon off;"], entrypoint: ["/docker-entrypoint.sh"], working_dir: "", size_rw: 256000, config_digest: "fictional-digest", metrics: { cpu: 1.8, memory: 25165824, memory_limit: 1073741824, sampled_at: now }, mounts: [], networks: { "demo-web_default": { NetworkID: "demo-network" } }, ports: { "80/tcp": [{ HostIp: "127.0.0.1", HostPort: "8080" }] } };
const retention: Record<string, number> = { [container.id]: 1, ["c".repeat(64)]: 3 };
const policy = { profile_id: hostID, enabled: true, scan_enabled: false, use_sudo: false, transport: "virtual", interval_seconds: 60, protected_ids: [], protected_domains: ["head.example.com"], revision: 1, last_success: now, last_attempt: now, scan_error: "", nginx_status: "active", containers: [
  container,
  { ...container, id: "b".repeat(64), name: "enb-node", image: "docker.io/nodokaqwq/enb:demo-node", project: "enb-managed-node", service: "node", directory: "/home/operator/enb/node", config_files: "/home/operator/enb/node/compose.yaml", protected: "ENB / Node 控制组件", forced_protected: true, command: ["--enable-remote-control=true"], entrypoint: ["/app/node"], working_dir: "/app", ports: {}, networks: { host: {} }, metrics: { cpu: 0.6, memory: 33554432, memory_limit: 1073741824, sampled_at: now } },
  { ...container, id: "c".repeat(64), name: "demo-cache", image: "redis:alpine", project: "", service: "", command: ["redis-server"], entrypoint: ["docker-entrypoint.sh"], working_dir: "/data", protected: "", metrics: { cpu: 0.3, memory: 12582912, memory_limit: 536870912, sampled_at: now }, networks: { "demo-backend": { NetworkID: "demo-backend" } }, ports: { "6379/tcp": [{ HostIp: "127.0.0.1", HostPort: "6379" }] } },
] };
const source = "services:\n  web:\n    image: nginx:alpine\n    ports: [\"127.0.0.1:8080:80\"]\n    restart: unless-stopped\n";
const demoNodes = ["Tokyo Edge", "Frankfurt Relay", "Singapore Edge", "Los Angeles Core"].map((name, i) => ({ uuid: `demo-public-${i + 1}`, name, cpu_name: "Demo Virtual CPU", cpu_cores: 2 + i * 2, arch: "amd64", os: "Debian 13", virtualization: "KVM", ipv4: `192.0.2.${20 + i}`, ipv6: `2001:db8::${20 + i}`, region: ["JP", "DE", "SG", "US"][i], mem_total: (2 + i * 2) * 1073741824, disk_total: (40 + i * 20) * 1073741824, group: i % 2 ? "中继与核心" : "边缘节点", tags: "演示节点", price: 5 + i * 2, currency: "USD", billing_cycle: 30, bandwidth: "1 Gbps", effective_traffic_limit: 2199023255552, traffic_limit_type: "sum", weight: i }));

export const subscriptionDemo = [{ id: "demo-sub", username: "Demo User", user_id: "demo-user", url: "https://head.example.com/sub/demo-token", path: "/sub/demo-token" }];
const ruleSets = [
  { id: "demo-sites", name: "常用直连域名", behavior: "domain", entries: ["+.example.com", "api.example.net", "+.internal.example"], source_url: "https://rules.example.com/direct.yaml", revision: 2 },
  { id: "demo-network", name: "办公内网地址", behavior: "ipcidr", entries: ["10.144.144.0/24", "2001:db8:144::/48"], source_url: "", revision: 1 },
];
const mihomoRules = ["RULE-SET,custom-sites,DIRECT", "DOMAIN-KEYWORD,stream,PROXY", "GEOIP,CN,DIRECT,no-resolve", "MATCH,PROXY"];
const mihomoContent = `mode: rule
log-level: info
mixed-port: 7890
allow-lan: false
ipv6: true
dns:
  enable: true
  enhanced-mode: fake-ip
  nameserver: [https://dns.example.com/dns-query]
proxies: []
proxy-groups:
  - {name: PROXY, type: select, include-all: true, proxies: [DIRECT]}
rule-providers:
  custom-sites:
    type: inline
    behavior: domain
    x-enb-rule-set: demo-sites
    payload: []
rules:
${mihomoRules.map(rule => `  - ${rule}`).join("\n")}
`;
const shadowContent = `[General]
dns-server = system
ipv6 = true

[Rule]
IP-CIDR,10.144.144.0/24,DIRECT,no-resolve
DOMAIN-SUFFIX,example.com,DIRECT
DOMAIN-KEYWORD,stream,PROXY
GEOIP,CN,DIRECT
FINAL,PROXY
`;
export const templateDemo = {
  templates: [{ id: "demo-mihomo", name: "日常分流 · Mihomo", kind: "clash", content: mihomoContent, revision: 3 }, { id: "demo-shadowrocket", name: "移动设备 · Shadowrocket", kind: "shadowrocket", content: shadowContent, revision: 2 }],
  builtins: [{ id: "builtin-clash", name: "Mihomo", kind: "clash", content: mihomoContent }, { id: "builtin-shadowrocket", name: "Shadowrocket", kind: "shadowrocket", content: shadowContent }],
  bindings: [{ id: "demo-binding", scope: "subscription", scope_id: "demo-sub", client: "mihomo", template_id: "demo-mihomo" }, { id: "demo-conf-binding", scope: "subscription", scope_id: "demo-sub", client: "shadowrocket-config", template_id: "demo-shadowrocket" }],
};
export const subscriptionPreviewDemo = { name: "Demo User", url: "https://head.example.com/sub/demo-token?target=shadowrocket", shadowrocketConfigURL: "https://head.example.com/sub/demo-token?target=shadowrocket-config", client: "v2ray", links: ["trojan://fictional-password@proxy.example.com:443#Demo%20Node"], body: "", warnings: [] };

const proxySite = { domain: "app.example.com", upstream: "http://127.0.0.1:8080", tls: "library", cert_id: "demo-cert", websocket: true, digest: "fictional-site-digest" };
const nginxConfig = "server {\n    listen 80;\n    server_name app.example.com;\n    location / { proxy_pass http://127.0.0.1:8080; }\n}\n";
const nginxSync = { minutes: 30, synced_at: now, files: [
  { path: "/etc/nginx/nginx.conf", digest: "fictional-main-digest", read_only: "Nginx 主配置", form: false, sites: [] },
  { path: "/etc/nginx/sites-enabled/app.example.com.conf", digest: "fictional-site-digest", read_only: "", form: true, sites: [{ names: ["app.example.com"], listen: ["80", "443 ssl"], upstream: "http://127.0.0.1:8080", tls: true }] },
] };

function publicRPC(method: string, params: Record<string, any>) {
  if (method === "public:getPublicSettings") return { sitename: "EasyNetworkBuilder", description: "全球节点 · 虚构演示", theme_settings: { ForceTheme: "light", CustomLogo: "data:image/svg+xml," + encodeURIComponent('<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 32 32"><rect width="32" height="32" rx="7" fill="#5845ff"/><path d="M16 7 25 12.2v7.6L16 25l-9-5.2v-7.6L16 7Z M16 7v9l8 4.6 M16 16l-8 4.6" fill="none" stroke="white" stroke-width="1.6"/><circle cx="16" cy="16" r="3.4" fill="white"/></svg>') } };
  if (method === "public:getMe") return { logged_in: false, language: "zh-CN" };
  if (method === "common:getNodes") return Object.fromEntries(demoNodes.map(n => [n.uuid, n]));
  if (method === "common:getNodesLatestStatus") return Object.fromEntries(demoNodes.map((n, i) => [n.uuid, { client: n.uuid, time: now, online: true, cpu: 12 + i * 7.3, ram: n.mem_total * (0.25 + i * 0.08), ram_total: n.mem_total, disk: n.disk_total * (0.18 + i * 0.05), disk_total: n.disk_total, swap: 0, swap_total: 0, load: 0.3 + i * 0.15, net_in: 1250000 + i * 400000, net_out: 650000 + i * 200000, net_total_up: (70 + i * 45) * 1073741824, net_total_down: (100 + i * 30) * 1073741824, process: 96 + i * 15, connections: 128 + i * 24, connections_udp: 12, uptime: 86400 * (12 + i), ping: { "1": { name: "Demo DNS", latest: 20 + i * 12, avg: 22 + i * 12, min: 18, max: 75, loss: 0, tail: 38 } } }]));
  if (method === "public:getPublicPingTasks") return [{ id: 1, name: "Demo DNS", default_on: true, type: "icmp", interval: 60, clients: demoNodes.map(n => n.uuid) }];
  if (method === "public:queryMetrics") return { series: (params.entity_ids || []).flatMap((id: string, i: number) => (params.metric_keys || []).map((key: string) => ({ entity_id: id, metric_key: key, tags: key.startsWith("ping.") ? { task_id: "1" } : {}, interval_seconds: 900, points: Array.from({ length: 48 }, (_, j) => ({ time: new Date(Date.parse(now) - (47 - j) * 1800000).toISOString(), value: key === "ping.loss" ? 0 : key === "ping.latency_ms" ? 24 + i * 15 + Math.sin(j * 0.7 + i) * 7 : key.startsWith("traffic.") ? (0.6 + i * 0.3 + Math.sin(j / 4) * 0.2) * 1073741824 : (0.8 + i * 0.5 + Math.sin(j / 3) * 0.2) * 1048576 })) }))) };
  throw Error(`Unmocked public RPC blocked: ${method}`);
}

function rpc(method: string, params: Record<string, any> = {}): unknown {
  if (method.startsWith("public:") || method.startsWith("common:")) return publicRPC(method, params);
  switch (method) {
    case "admin:virtualnet.network": return network;
    case "admin:virtualnet.network.detect": return { source_revision: "fictional-preview-revision", rpc: "127.0.0.1:15888", instance: "default", peer_count: nodes.length, name: network.name, cidr: network.cidr, peers: network.peers, has_secret: true, missing: [], warnings: [], can_deploy: true };
    case "admin:virtualnet.network.hosts": return [host];
    case "admin:virtualnet.jobs": return [];
    case "admin:virtualnet.network.topology": return topology;
    case "admin:virtualnet.discover": return { rpc: "127.0.0.1:15888", instance: "default", peers: nodes.map((n, i) => ({ ...n, ipv6: `2001:db8::${i + 1}`, version: "demo-version", hops: i ? 1 : 0, latency_ms: i ? 12 + i * 6 : 0 })) };
    case "admin:virtualnet.profiles": return nodes.slice(1).map((n, i) => ({ peer_id: n.id, updated_at: now, address: n.ipv4, port: 22, username: "operator", fingerprint: "", auth_type: "key", sudo: false, has_credentials: true, paused: false, node_uuid: `demo-node-0${i + 2}`, node_order: i }));
    case "admin:virtualnet.settings": return { control_url: "https://head.example.com", control_ip: "10.144.144.1", easytier_rpc: "127.0.0.1:15888", easytier_instance: "default" };
    case "admin:virtualnet.network.addresses": return { cidr: network.cidr, next: "10.144.144.5", reserved: { "10.144.144.1": peer.hostname }, observed: Object.fromEntries(nodes.map(n => [n.ipv4, n.id])), conflicts: [], discovery_error: false };
    case "admin:virtualnet.network.template": return { config: 'ipv4 = "10.144.144.1/24"\n[network_identity]\nnetwork_name = "enb-demo-mesh"\nnetwork_secret = "<masked>"\n' };
    case "admin:virtualnet.permissions": return {
      policy: { peer_id: peer.id, revision: 1, node_image: "", projects: [{ name: "demo-web", directory: "/srv/demo-web" }], node_terminal: true, node_files: false, node_exec: false, node_mcp: false, node_firewall: false, node_protection: false, node_containers: true, host_terminal: true, host_files: true, host_exec: false, node_docker: true },
      node_associated: true,
      agent: { remote_control_enabled: true, remote_permissions: "terminal" },
    };
    case "admin:services.list": return params.profile_id
      ? { policy, targets: [target], tasks: [] }
      : {
        nodes: [
          { id: "demo-node-01", name: peer.hostname, address: "192.0.2.11", virtual_ip: "10.144.144.1", region: "JP", profile_id: hostID },
          { id: "demo-node-02", name: "demo-relay-02", address: "192.0.2.12", virtual_ip: "10.144.144.2", region: "SG", profile_id: "demo-host-02" },
        ],
        hosts: [
          { id: hostID, name: peer.hostname, address: "10.144.144.1", sudo: false },
          { id: "demo-host-02", name: "demo-relay-02", address: "10.144.144.2", sudo: false },
        ],
      };
    case "admin:services.nginx": {
      if (params.action === "status") return { status: { package: "apt", version: "1.28.0", service: "active", apt_available: true, can_manage: true } };
      if (params.action === "proxy-list") return { sites: [proxySite] };
      if (params.action === "proxy-preview") return { site: params.site, config: nginxConfig };
      throw Error("Preview blocks Nginx changes");
    }
    case "admin:services.nginx_config": {
      if (["list", "sync"].includes(params.action)) return { sync: nginxSync };
      if (params.action === "read") return { content: nginxConfig };
      throw Error("Preview blocks Nginx changes");
    }
    case "admin:nodemgt.root_cert.list": return [{ id: "demo-cert", domain: "example.com", status: "issued", not_after: "2027-03-01T00:00:00Z" }];
    case "admin:nodemgt.template.list": return templateDemo;
    case "admin:nodemgt.rules.inspect": return { config: params.kind === "clash" ? {
      settings: { mode: "rule", "log-level": "info", "mixed-port": 7890, "allow-lan": false, ipv6: true, "dns.enable": true, "dns.enhanced-mode": "fake-ip", "dns.nameserver": ["https://dns.example.com/dns-query"] }, rules: mihomoRules,
      providers: [{ name: "custom-sites", type: "inline", behavior: "domain", format: "", url: "", interval: 0, rule_set_id: "demo-sites" }], policies: ["DIRECT", "REJECT", "PROXY"],
    } : { settings: { "dns-server": "system", ipv6: true }, rules: shadowContent.split("[Rule]\n")[1].trim().split("\n"), providers: [], policies: ["DIRECT", "REJECT", "PROXY"] }, rule_sets: ruleSets };
    case "admin:nodemgt.ruleset.list": return { rule_sets: ruleSets, references: { "demo-sites": [{ id: "demo-mihomo", name: "日常分流 · Mihomo" }] } };
    case "admin:nodemgt.template.preview": return { body: params.template.content, warnings: [] };
    case "admin:containers.catalog": return { revision: "demo-catalog", source: "bundled", apps: [] };
    case "admin:containers.operation": {
      let data: unknown;
      if (params.action === "inventory") data = policy.containers;
      else if (params.action === "metadata" && Number.isInteger(params.payload?.backup_retention) && params.payload.backup_retention >= 0 && params.payload.backup_retention <= 100 && policy.containers.some(c => c.id === params.payload.id && !c.protected)) {
        if (params.payload.backup_retention === 0 && params.payload.disable_backup_confirmed !== true) throw Error("Preview requires disable confirmation");
        retention[params.payload.id] = params.payload.backup_retention;
        data = { saved: true };
      }
      else if (params.action === "container-compose-read") data = { digest: "fictional-preview-digest", files: [{ path: target.files[0], content: source }], warnings: [], service_fields: { web: { image: "nginx:alpine", command: ["nginx", "-g", "daemon off;"], ports: [{ target: 80, published: "8080", host_ip: "127.0.0.1", protocol: "tcp" }], networks: { default: {} } } } };
      else if (params.action === "container-compose-validate") data = { valid: true };
      else if (params.action === "resources") data = {
        images: [{ Id: "sha256:" + "c".repeat(64), RepoTags: ["nginx:alpine"], Size: 51200000 }, { Id: "sha256:" + "d".repeat(64), RepoTags: ["redis:alpine"], Size: 42000000 }],
        networks: [{ Id: "e".repeat(64), Name: "demo-web_default", Driver: "bridge" }, { Id: "f".repeat(64), Name: "demo-backend", Driver: "bridge" }],
        volumes: { Volumes: [{ Name: "demo-web_data", Driver: "local" }, { Name: "demo-cache_data", Driver: "local" }] },
      };
      else throw Error("Preview blocks container commands and mutations");
      return { transport: "node", data, retention, notes: { [container.id]: "网站入口", ["c".repeat(64)]: "应用缓存" } };
    }
    case "admin:services.operation": {
      if (!["read", "validate"].includes(params.action)) throw Error("Preview blocks service mutations");
      return { next_grant: "fictional-preview-grant", token: params.action === "validate" ? "fictional-preview-confirmation" : undefined, preview: { digest: "fictional-preview-digest", files: params.action === "validate" ? params.files : [{ path: target.files[0], content: source }], warnings: ["仅演示校验预览；容器重建与数据库恢复未执行。"] } };
    }
    case "admin:nodemgt.core.list": return ["xray", "sing-box"].map(core => ({ node_uuid: "demo-node-01", core, mode: "upstream", version: "demo-version", auto_upgrade: false, delivery: { status: "applied" }, reported_at: now, reported: { mode: "upstream", version: "demo-version", desired_mode: "upstream", desired_version: "demo-version", auto_upgrade: false, running: true, latest_version: "demo-next", warnings: ["独立模式不执行按用户硬限速 / IP 数限制；统计与额度取决于目标内核 API。"] } }));
    default: throw Error(`Unmocked RPC blocked: ${method}`);
  }
}

export function installFixtures() {
  // This preview deliberately has no WebSocket/SSH connection to any backend.
  window.WebSocket = class { constructor() { throw Error("Preview blocks real WebSockets"); } } as unknown as typeof WebSocket;
  window.fetch = async (input, options) => {
    const url = new URL(typeof input === "string" ? input : input instanceof URL ? input.href : input.url, location.href);
    if (url.origin !== location.origin) throw Error("Preview blocks external requests");
    const body = options?.body ? JSON.parse(String(options.body)) : {};
    let result: unknown;
    if (url.pathname === "/api/me") result = { logged_in: true, uuid: "demo-admin", username: "Demo Admin", has_password: true, language: "zh-CN" };
    else if (url.pathname === "/api/admin/client/list") result = [{ uuid: "demo-node-01", name: peer.hostname, deployment_status: "applied", region: "", region_override: "" }];
    else if (url.pathname === "/api/admin/client/remote/authorize") result = body?.resume ? { data: {} } : { data: { grant: "fictional-preview-grant", remaining_ms: 1800000 } };
    else if (url.pathname === "/api/admin/client/remote/revoke") result = {};
    else if (url.pathname === "/api/rpc2") result = Array.isArray(body) ? body.map(item => ({ jsonrpc: "2.0", id: item.id, result: rpc(item.method, item.params) })) : { jsonrpc: "2.0", id: body.id, result: rpc(body.method, body.params) };
    else throw Error(`Unmocked request blocked: ${url.pathname}`);
    return new Response(JSON.stringify(result), { headers: { "Content-Type": "application/json" } });
  };
}
