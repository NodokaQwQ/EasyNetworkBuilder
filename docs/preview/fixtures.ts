// Invented fixtures, not redacted production exports. No real credentials exist.
const hostID = "demo-host-01";
export const peer = { id: "demo-peer-01", hostname: "demo-edge-01" };
const now = new Date().toISOString();
const network = { revision: 1, name: "enb-demo-mesh", mode: "create", cidr: "10.144.144.0/24", peers: ["tcp://edge.example.com:11010"], has_secret: true, observer_host_id: hostID };
const host = { id: hostID, hostname: peer.hostname, ipv4: "10.144.144.1", listen_port: 11010, rpc_port: 15888, peer_id: peer.id, state: "joined", ssh: { address: "192.0.2.11", port: 22, username: "operator", fingerprint: "", auth_type: "key", sudo: false, has_credentials: true } };
const nodes = [
  { id: peer.id, hostname: peer.hostname, ipv4: "10.144.144.1", local: true },
  { id: "demo-peer-02", hostname: "demo-relay-02", ipv4: "10.144.144.2", local: false },
  { id: "demo-peer-03", hostname: "demo-edge-03", ipv4: "10.144.144.3", local: false },
  { id: "demo-peer-04", hostname: "demo-edge-04", ipv4: "10.144.144.4", local: false },
];
const target = { id: "demo-app", profile_id: hostID, kind: "compose", name: "demo-web", directory: "/srv/demo-web", files: ["/srv/demo-web/compose.yaml"], env_files: [], container_id: "", revision: 1, health_url: "" };
const container = { id: "a".repeat(64), name: "demo-web-1", image: "nginx:alpine", state: "running", health: "healthy", project: "demo-web", service: "web", directory: target.directory, config_files: target.files[0], environment_file: "", protected: "", mounts: [], networks: {}, ports: {} };
const policy = { profile_id: hostID, enabled: true, scan_enabled: false, use_sudo: false, transport: "virtual", interval_seconds: 60, protected_ids: [], protected_domains: ["head.example.com"], revision: 1, last_success: now, last_attempt: now, scan_error: "", nginx_status: "active", containers: [
  container,
  { ...container, id: "b".repeat(64), name: "enb-node", image: "docker.io/nodokaqwq/enb:node-0.1.0", project: "enb-managed-node", service: "node", directory: "/home/operator/enb/node", config_files: "/home/operator/enb/node/compose.yaml", protected: "ENB / Node 控制组件" },
] };
const source = "services:\n  web:\n    image: nginx:alpine\n    ports: [\"127.0.0.1:8080:80\"]\n    restart: unless-stopped\n";

function rpc(method: string, params: Record<string, any> = {}): unknown {
  switch (method) {
    case "admin:virtualnet.network": return network;
    case "admin:virtualnet.network.detect": return { source_revision: "fictional-preview-revision", rpc: "127.0.0.1:15888", instance: "default", peer_count: nodes.length, name: network.name, cidr: network.cidr, peers: network.peers, has_secret: true, missing: [], warnings: [], can_deploy: true };
    case "admin:virtualnet.network.hosts": return [host];
    case "admin:virtualnet.jobs": return [];
    case "admin:virtualnet.network.topology": return { nodes, links: [{ source: peer.id, target: nodes[1].id, latency_ms: 12 }, { source: nodes[1].id, target: nodes[2].id, latency_ms: 24 }, { source: nodes[1].id, target: nodes[3].id, latency_ms: 18 }], partial: true };
    case "admin:virtualnet.network.addresses": return { cidr: network.cidr, next: "10.144.144.5", reserved: { "10.144.144.1": peer.hostname }, observed: Object.fromEntries(nodes.map(n => [n.ipv4, n.id])), conflicts: [], discovery_error: false };
    case "admin:virtualnet.permissions": return {
      policy: { peer_id: peer.id, revision: 1, node_image: "", projects: [{ name: "demo-web", directory: "/srv/demo-web" }], node_terminal: true, node_files: false, node_exec: false, node_mcp: false, node_firewall: false, node_protection: false, host_terminal: true, host_files: true, host_exec: false, node_docker: true },
      node_associated: true,
      agent: { remote_control_enabled: true, remote_permissions: "terminal" },
    };
    case "admin:services.list": return params.profile_id ? { policy, targets: [target], tasks: [] } : { hosts: [{ id: hostID, name: peer.hostname, address: "10.144.144.1", sudo: false }] };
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
    else if (url.pathname === "/api/admin/client/remote/authorize") result = { data: { grant: "fictional-preview-grant" } };
    else if (url.pathname === "/api/admin/client/remote/revoke") result = {};
    else if (url.pathname === "/api/rpc2") result = { jsonrpc: "2.0", id: body.id, result: rpc(body.method, body.params) };
    else throw Error(`Unmocked request blocked: ${url.pathname}`);
    return new Response(JSON.stringify(result), { headers: { "Content-Type": "application/json" } });
  };
}
