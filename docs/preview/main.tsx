import React from "react";
import { createRoot } from "react-dom/client";
import { MemoryRouter } from "react-router-dom";
import { Box, Chip, Stack, Typography } from "@mui/material";
import MuiAppProvider from "@/theme/MuiAppProvider";
import { RPC2Provider } from "@/contexts/RPC2Context";
import { AccountProvider } from "@/contexts/AccountContext";
import { NodeDetailsProvider } from "@/contexts/NodeDetailsContext";
import EasyTierAdvanced from "@/pages/admin/EasyTierAdvanced";
import NodePermissions from "@/pages/admin/NodePermissions";
import ServiceManagement from "@/pages/admin/services";
import CoreManager from "@/pages/admin/nodemgt/CoreManager";
import VirtualNetwork from "@/pages/admin/virtualnet";
import EasyTierTopology from "@/pages/admin/EasyTierTopology";
import AdminChartTokens from "@/components/admin/AdminChartTokens";
import RuleManagement from "@/pages/admin/nodemgt/RuleManagement";
import { SubPreviewBody } from "@/pages/admin/nodemgt/subPreview";
import { i18nReady, changeUiLanguage } from "@/i18n/config";
import { installFixtures, peer, topology, subscriptionDemo, templateDemo, subscriptionPreviewDemo } from "./fixtures";
import "./admin.css";
import "@/adminMaterial.css";
import "./preview.css";

installFixtures();
document.documentElement.dataset.adminShellActive = "true";
const view = new URLSearchParams(location.search).get("view") || "network";
const dark = new URLSearchParams(location.search).has("dark");
document.documentElement.classList.toggle("dark", dark);
const titles: Record<string, string> = { virtual: "EasyTier 虚拟内网", topology: "Mesh 直连拓扑", network: "Mesh 观测与 IPv4 规划", permissions: "Node 与宿主机分层授权", services: "容器与服务管理", cores: "代理内核独立管理", rules: "规则管理", subscription: "Shadowrocket 节点与配置订阅" };

function Preview() {
  return <MemoryRouter initialEntries={["/admin/virtualnet"]}><MuiAppProvider appearance={dark ? "dark" : "light"}><RPC2Provider>
    <AdminChartTokens />
    <Box sx={{ maxWidth: 1160, mx: "auto", p: 4 }}>
      <Stack direction="row" sx={{ alignItems: "center", gap: 2, mb: 3 }}>
        <Box component="svg" viewBox="0 0 32 32" aria-hidden="true" sx={{ width: 44, height: 44, display: "block", flexShrink: 0 }}>
          <rect x="0" y="0" width="32" height="32" rx="7" fill="#5845FF" />
          <path d="M16 7 25 12.2v7.6L16 25l-9-5.2v-7.6L16 7Z" fill="none" stroke="white" strokeWidth="1.6" strokeLinejoin="round" />
          <path d="M16 16V7m0 9 8 4.6M16 16 8 20.6" fill="none" stroke="white" strokeWidth="1.5" strokeLinecap="round" />
          <circle cx="16" cy="16" r="3.4" fill="white" />
        </Box>
        <Box sx={{ flexGrow: 1 }}><Typography variant="overline" color="text.secondary">ENB · Easy Network Builder</Typography><Typography variant="h5" sx={{ fontWeight: 700 }}>{titles[view]}</Typography></Box>
        <Chip label="源码组件 · 隔离预览" variant="outlined" />
      </Stack>
      {view === "network" && <EasyTierAdvanced network={{ revision: 1, name: "enb-demo-mesh", cidr: "10.144.144.0/24", has_secret: true }} hosts={[{ id: "demo-host-01", hostname: peer.hostname, ipv4: "10.144.144.1", state: "joined" }]} onChanged={async () => {}} />}
      {view === "virtual" && <VirtualNetwork />}
      {view === "topology" && <EasyTierTopology topology={topology} />}
      {view === "permissions" && <NodePermissions peer={peer} onClose={() => {}} />}
      {view === "services" && <ServiceManagement />}
      {view === "cores" && <AccountProvider><NodeDetailsProvider><CoreManager /></NodeDetailsProvider></AccountProvider>}
      {view === "rules" && <RuleManagement subs={subscriptionDemo} plans={[{ id: "demo-plan", name: "演示套餐" }]} initial={templateDemo} />}
      {view === "subscription" && <SubPreviewBody preview={subscriptionPreviewDemo} />}
      <Typography sx={{ mt: 3, textAlign: "right", color: "text.secondary", fontSize: 12 }}>ENB SOURCE PREVIEW · 虚构演示数据</Typography>
    </Box>
    <Box className="preview-badge">ENB SOURCE PREVIEW · 虚构演示数据</Box>
  </RPC2Provider></MuiAppProvider></MemoryRouter>;
}
async function main() {
  await i18nReady;
  await changeUiLanguage("zh-CN");
  createRoot(document.getElementById("root")!).render(<Preview />);
}
void main();
