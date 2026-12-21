import AppBar from "@mui/material/AppBar";
import IconButton from "@mui/material/IconButton";
import Tab from "@mui/material/Tab";
import Tabs from "@mui/material/Tabs";
import Tooltip from "@mui/material/Tooltip";
import { useTranslation } from "react-i18next";
import { Link, useLocation } from "react-router-dom";
import { materialSymbol } from "@/theme/MaterialSymbol";
import { telegramSections } from "@/utils/telegramMiniApp";
import { logout } from "./useAdminShell";

const Logout = materialSymbol("Logout");

export default function TelegramMiniNav() {
  const { t } = useTranslation();
  const { pathname } = useLocation();
  return (
    <AppBar position="static" color="inherit" elevation={0} sx={{
      flexDirection: "row", alignItems: "center", pt: "var(--safe-area-top)",
      pl: "var(--safe-area-left)", pr: "var(--safe-area-right)",
      borderBottom: 1, borderColor: "divider",
    }}>
      <Tabs value={pathname} variant="scrollable" scrollButtons={false} aria-label={t("navigation.nodemgt")}
        sx={{ flex: 1, minWidth: 0, "& .MuiTab-root": { minWidth: 60, flex: "1 0 auto", px: 1, textTransform: "none" } }}>
        {telegramSections.map((section) => {
          const path = `/admin/nodemgt/${section}`;
          return <Tab key={section} value={path} component={Link} to={`${path}?mini=telegram`} replace label={t(`nodemgt.tab_${section}`)} />;
        })}
      </Tabs>
      <Tooltip title={t("common.logout")}>
        <IconButton aria-label={t("common.logout")} onClick={logout} sx={{ mx: 0.5 }}><Logout /></IconButton>
      </Tooltip>
    </AppBar>
  );
}
