import Box from "@mui/material/Box";
import Collapse from "@mui/material/Collapse";
import Divider from "@mui/material/Divider";
import IconButton from "@mui/material/IconButton";
import List from "@mui/material/List";
import ListItemButton from "@mui/material/ListItemButton";
import ListItemIcon from "@mui/material/ListItemIcon";
import ListItemText from "@mui/material/ListItemText";
import Popover from "@mui/material/Popover";
import Stack from "@mui/material/Stack";
import Tooltip from "@mui/material/Tooltip";
import Typography from "@mui/material/Typography";
import { Github } from "@/components/admin/muiIcons";
import {
  memo,
  useCallback,
  useEffect,
  useRef,
  useState,
  type MouseEvent,
  type ReactNode,
} from "react";
import { useTranslation } from "react-i18next";
import { Link, useLocation } from "react-router-dom";

import {
  guardRemoteManagementNav,
  useOptionalRemoteManagementGate,
} from "@/components/admin/RemoteManagementGate";
import { useReduceMotionPreference } from "@/lib/api";
import type { MenuItem as AdminMenuItem } from "@/types/menu";
import { ADMIN_HOVER_PRELOAD_DELAY_MS } from "@/utils/adminPreload";
import { iconMap } from "@/utils/iconHelper";
import { preloadAdminRoute } from "@/routes";
import { formatVersion } from "./adminShellModel";
import { ChromeIconButton } from "./ChromeActions";
import SidebarBrand from "./SidebarBrand";
import { materialSymbol } from "@/theme/MaterialSymbol";

const ExpandMore = materialSymbol("ExpandMore");
const Close = materialSymbol("Close");
const Menu = materialSymbol("Menu");
const ViewSidebar = materialSymbol("ViewSidebar");

function renderIcon(icon: string, active: boolean) {
  const link = /^(https?:\/\/|\/|\.\/|\.\.\/)/.test(icon);
  if (link) {
    return (
      <Box
        component="img"
        src={icon}
        alt=""
        sx={{
          width: 20,
          height: 20,
          objectFit: "contain",
          opacity: active ? 1 : 0.72,
        }}
      />
    );
  }
  const Icon = iconMap[icon];
  if (Icon) {
    return <Icon size={20} filled={active} />;
  }
  return (
    <Box
      sx={{
        width: 18,
        height: 18,
        borderRadius: "4px",
        bgcolor: "action.selected",
      }}
    />
  );
}

function navActive(pathname: string, to: string) {
  return (
    to !== "/" &&
    (pathname === to || (to !== "/admin" && pathname.startsWith(to)))
  );
}

// The drawer paints the whole row; the rail paints only its icon pill.
const navStateSx = {
  "--nav-base": "transparent",
  "--nav-ink": "var(--md-sys-color-on-surface)",
  color: "var(--md-sys-color-on-surface-variant)",
  "&.Mui-selected": {
    "--nav-base": "var(--md-sys-color-secondary-container)",
    "--nav-ink": "var(--md-sys-color-on-secondary-container)",
    color: "var(--md-sys-color-on-secondary-container)",
  },
  "@media (hover: hover)": {
    "&:hover": { "--nav-state": "8%" },
  },
  "&.Mui-focusVisible": { "--nav-state": "10%" },
  "&:active": { "--nav-state": "12%" },
} as const;

const navBackground = "color-mix(in srgb, var(--nav-ink) var(--nav-state, 0%), var(--nav-base))";

const navListSx = {
  display: "flex",
  flexDirection: "column",
  gap: 0.5,
  flexShrink: 0,
} as const;

const miniItemSx = {
  ...navStateSx,
  px: 0.5,
  py: 0.5,
  minHeight: 60,
  borderRadius: "var(--md-sys-shape-md)",
  flexDirection: "column",
  alignItems: "center",
  justifyContent: "center",
  gap: "4px",
  "&&, &&.Mui-selected": { bgcolor: "transparent" },
  "& .MuiListItemIcon-root": { minWidth: 0, color: "inherit" },
  "&.Mui-selected .MuiListItemText-primary": { color: "var(--md-sys-color-on-surface)" },
} as const;

const railIndicatorSx = {
  width: 56,
  height: 32,
  borderRadius: "9999px",
  bgcolor: navBackground,
  display: "flex",
  alignItems: "center",
  justifyContent: "center",
  transition:
    "background-color 150ms cubic-bezier(0.2, 0, 0, 1), color 150ms cubic-bezier(0.2, 0, 0, 1)",
} as const;

const railLabelSx = {
  fontSize: 12,
  lineHeight: "16px",
  textAlign: "center",
  maxWidth: 72,
  overflow: "hidden",
  textOverflow: "ellipsis",
  whiteSpace: "nowrap",
} as const;

const navIconSx = {
  minWidth: 20,
  height: 20,
  color: "inherit",
  alignItems: "center",
  justifyContent: "center",
} as const;

const navRowSx = {
  ...navStateSx,
  mx: 1.25,
  py: 1.25,
  px: 1.75,
  minHeight: "var(--nav-row-height, 40px)",
  gap: 1.5,
  borderRadius: "var(--md-sys-shape-full)",
  alignItems: "center",
  "&&, &&.Mui-selected": { bgcolor: navBackground },
} as const;

const nestedNavRowSx = {
  ...navRowSx,
  ml: 4.25,
} as const;

const navLabelSx = {
  fontSize: "var(--nav-label-size, 13px)",
  lineHeight: "20px",
  whiteSpace: "normal",
  overflowWrap: "anywhere",
} as const;

function NavItemContent({
  icon,
  label,
  active,
  mini = false,
}: {
  icon: string;
  label: string;
  active: boolean;
  mini?: boolean;
}) {
  const symbol = <ListItemIcon sx={navIconSx}>{renderIcon(icon, active)}</ListItemIcon>;
  return (
    <>
      {mini ? <Box className="enb-rail-indicator" sx={railIndicatorSx}>{symbol}</Box> : symbol}
      <ListItemText
        sx={{ my: 0, minWidth: 0, ...(mini && { flex: "none", maxWidth: "100%" }) }}
        primary={label}
        slotProps={{
          primary: {
            sx: {
              ...(mini ? railLabelSx : navLabelSx),
              fontWeight: active ? 600 : 500,
            },
          },
        }}
      />
    </>
  );
}

function NavLinkItem({
  item,
  onNavigate,
  nested = false,
  mini = false,
}: {
  item: AdminMenuItem;
  onNavigate: () => void;
  nested?: boolean;
  mini?: boolean;
}) {
  const { t } = useTranslation();
  const location = useLocation();
  const remoteGate = useOptionalRemoteManagementGate();
  const label = item.rawLabel || t(item.labelKey);
  const isExternal = item.path.startsWith("http://") || item.path.startsWith("https://");
  const active = !isExternal && navActive(location.pathname, item.path);
  const openInNewTab =
    item.newTab === true || (isExternal && item.newTab !== false);
  const preload = () => {
    if (!isExternal && !item.reloadDocument) void preloadAdminRoute(item.path);
  };
  const hoverTimerRef = useRef<number | null>(null);
  const cancelHoverPreload = useCallback(() => {
    if (hoverTimerRef.current !== null) {
      window.clearTimeout(hoverTimerRef.current);
      hoverTimerRef.current = null;
    }
  }, []);
  useEffect(() => () => cancelHoverPreload(), [cancelHoverPreload]);
  const scheduleHoverPreload = () => {
    if (isExternal || item.reloadDocument) return;
    cancelHoverPreload();
    hoverTimerRef.current = window.setTimeout(() => {
      hoverTimerRef.current = null;
      preload();
    }, ADMIN_HOVER_PRELOAD_DELAY_MS);
  };
  const handleNavigateClick = (event: MouseEvent<HTMLElement>) => {
    if (
      remoteGate &&
      guardRemoteManagementNav(event, item.path, remoteGate)
    ) {
      return;
    }
    onNavigate();
  };

  const itemSx = mini ? miniItemSx : nested ? nestedNavRowSx : navRowSx;

  const content = (
    <NavItemContent icon={item.icon} label={label} active={active} mini={mini} />
  );

  const button = openInNewTab || item.reloadDocument ? (
    <ListItemButton
      component="a"
      href={item.path}
      data-admin-reload-document={item.reloadDocument ? "true" : undefined}
      target={openInNewTab ? "_blank" : undefined}
      rel={openInNewTab ? "noopener noreferrer" : undefined}
      onClick={handleNavigateClick}
      selected={active}
      aria-current={active ? "page" : undefined}
      sx={itemSx}
    >
      {content}
    </ListItemButton>
  ) : (
    <ListItemButton
      component={Link}
      to={item.path}
      selected={active}
      aria-current={active ? "page" : undefined}
      onPointerEnter={scheduleHoverPreload}
      onPointerLeave={cancelHoverPreload}
      onFocus={preload}
      onTouchStart={preload}
      onClick={handleNavigateClick}
      sx={itemSx}
    >
      {content}
    </ListItemButton>
  );

  if (!mini) return button;
  return (
    <Tooltip
      title={label}
      placement="right"
      arrow
      slotProps={{ transition: { timeout: 0 } }}
    >
      <Box>{button}</Box>
    </Tooltip>
  );
}

type MiniFlyout = {
  item: AdminMenuItem;
  anchorEl: HTMLElement;
};

const MiniGroupButton = memo(function MiniGroupButton({
  childActive,
  label,
  icon,
  onClick,
  buttonRef,
}: {
  childActive: boolean;
  label: string;
  icon: string;
  onClick: (event: MouseEvent<HTMLDivElement>) => void;
  buttonRef: (node: HTMLElement | null) => void;
}) {
  return (
    <ListItemButton
      ref={buttonRef}
      selected={childActive}
      onClick={onClick}
      sx={miniItemSx}
      aria-haspopup="menu"
    >
      <NavItemContent icon={icon} label={label} active={childActive} mini />
    </ListItemButton>
  );
});

function MiniGroup({
  item,
  childActive,
  open,
  onOpen,
  onClose,
  onKeep,
  onCloseSoon,
}: {
  item: AdminMenuItem;
  childActive: boolean;
  open: boolean;
  onOpen: (anchorEl: HTMLElement) => void;
  onClose: () => void;
  onKeep: () => void;
  onCloseSoon: () => void;
}) {
  const { t } = useTranslation();
  const label = item.rawLabel || t(item.labelKey);
  const buttonRef = useRef<HTMLElement | null>(null);
  const openRef = useRef(open);
  openRef.current = open;

  const setButtonRef = useCallback((node: HTMLElement | null) => {
    buttonRef.current = node;
    if (node) {
      node.setAttribute("aria-expanded", openRef.current ? "true" : "false");
    }
  }, []);

  useEffect(() => {
    buttonRef.current?.setAttribute("aria-expanded", open ? "true" : "false");
  }, [open]);

  const onButtonClick = useCallback(
    (event: MouseEvent<HTMLDivElement>) => {
      const isKeyboardClick = event.detail === 0;
      const hoverMenu = window.matchMedia(
        "(hover: hover) and (pointer: fine)",
      ).matches;
      if (hoverMenu && !isKeyboardClick) {
        onOpen(event.currentTarget);
        return;
      }
      if (openRef.current) onClose();
      else onOpen(event.currentTarget);
    },
    [onOpen, onClose],
  );

  return (
    <Box
      data-admin-mini-group=""
      onMouseEnter={() => {
        onKeep();
        if (!window.matchMedia("(hover: hover) and (pointer: fine)").matches) {
          return;
        }
        if (buttonRef.current) onOpen(buttonRef.current);
      }}
      onMouseLeave={onCloseSoon}
    >
      <MiniGroupButton
        childActive={childActive}
        label={label}
        icon={item.icon}
        onClick={onButtonClick}
        buttonRef={setButtonRef}
      />
    </Box>
  );
}

function MiniFlyoutMenu({
  flyout,
  onKeep,
  onClose,
  onCloseSoon,
  onNavigate,
}: {
  flyout: MiniFlyout | null;
  onKeep: () => void;
  onClose: () => void;
  onCloseSoon: () => void;
  onNavigate: () => void;
}) {
  const { t } = useTranslation();
  const reduceMotion = useReduceMotionPreference();
  const open = Boolean(flyout);
  const item = flyout?.item ?? null;
  const [slide, setSlide] = useState(false);

  useEffect(() => {
    if (!open || reduceMotion) {
      setSlide(false);
      return;
    }
    const timer = window.setTimeout(() => setSlide(true), 40);
    return () => window.clearTimeout(timer);
  }, [open, reduceMotion]);

  useEffect(() => {
    if (!open) return;
    const anchorGroup = flyout?.anchorEl?.closest("[data-admin-mini-group]") ?? null;
    const onPointerDown = (event: PointerEvent) => {
      const target = event.target;
      if (!(target instanceof Element)) return;
      if (target.closest("[data-admin-mini-group]")) return;
      if (target.closest(".admin-mini-nav-menu")) return;
      onClose();
    };
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key !== "Escape") return;
      event.preventDefault();
      onClose();
      flyout?.anchorEl?.focus();
    };
    const onFocusIn = (event: FocusEvent) => {
      const target = event.target;
      if (!(target instanceof Element)) return;
      if (anchorGroup?.contains(target)) return;
      if (target.closest(".admin-mini-nav-menu")) return;
      onClose();
    };
    document.addEventListener("pointerdown", onPointerDown, true);
    document.addEventListener("keydown", onKeyDown, true);
    document.addEventListener("focusin", onFocusIn, true);
    return () => {
      document.removeEventListener("pointerdown", onPointerDown, true);
      document.removeEventListener("keydown", onKeyDown, true);
      document.removeEventListener("focusin", onFocusIn, true);
    };
  }, [open, onClose, flyout]);

  const label = item ? item.rawLabel || t(item.labelKey) : "";

  return (
    <Popover
      open={open}
      anchorEl={flyout?.anchorEl ?? null}
      onClose={onClose}
      disableAutoFocus
      disableEnforceFocus
      disableRestoreFocus
      disableScrollLock
      hideBackdrop
      transitionDuration={0}
      marginThreshold={0}
      anchorOrigin={{ vertical: "top", horizontal: "right" }}
      transformOrigin={{ vertical: "top", horizontal: "left" }}
      slotProps={{
        root: {
          sx: { pointerEvents: "none" },
        },
        paper: {
          elevation: 0,
          onMouseEnter: onKeep,
          onMouseLeave: onCloseSoon,
          className: `admin-mini-nav-menu${slide && !reduceMotion ? " admin-mini-nav-slide" : ""}`,
          sx: {
            ml: 1,
            minWidth: 248,
            py: 1,
            maxHeight: "calc(100dvh - 16px)",
            overflowY: "auto",
            pointerEvents: "auto",
            borderRadius: "var(--md-sys-shape-lg)",
            bgcolor: "var(--md-sys-color-surface-container)",
            boxShadow: "var(--md-sys-elevation-2)",
          },
        },
      }}
    >
      {item ? (
        <Box
          key={item.path}
          sx={
            reduceMotion
              ? undefined
              : {
                  animation: "adminMiniFlySwap 160ms cubic-bezier(0.2, 0, 0, 1)",
                  "@keyframes adminMiniFlySwap": {
                    from: { opacity: 0, transform: "translateY(6px)" },
                    to: { opacity: 1, transform: "translateY(0)" },
                  },
                }
          }
        >
          <Typography
            variant="subtitle2"
            sx={{
              px: 3,
              py: 0.75,
              color: "text.secondary",
              lineHeight: "20px",
              whiteSpace: "nowrap",
            }}
          >
            {label}
          </Typography>
          <List component="div" disablePadding sx={navListSx}>
            {item.children?.map((child) => (
              <NavLinkItem
                key={child.path}
                item={child}
                onNavigate={() => {
                  onClose();
                  onNavigate();
                }}
              />
            ))}
          </List>
        </Box>
      ) : null}
    </Popover>
  );
}

function SidebarVersionLabel({
  version,
  hash,
}: {
  version: string;
  hash?: string | null;
}) {
  const snapshot = version.match(/^snapshot-(.+)$/i);
  const normalizedHash = hash?.trim();
  const visibleHash =
    normalizedHash && normalizedHash !== "unknown" ? normalizedHash : null;

  if (snapshot) {
    return (
      <span className="min-w-0">
        <span className="block">Snapshot</span>
        <span className="block break-words">
          {snapshot[1]}
          {visibleHash ? ` · ${visibleHash}` : ""}
        </span>
      </span>
    );
  }

  return (
    <span className="min-w-0 truncate">
      {formatVersion(version, hash)}
    </span>
  );
}

type AdminSidebarProps = {
  menuItems: AdminMenuItem[];
  footerItems: AdminMenuItem[];
  isMobile: boolean;
  mini: boolean;
  onToggleMini: () => void;
  onClose: () => void;
  onNavigate: () => void;
  currentVersion?: string;
  currentReleaseURL?: string;
  versionHash?: string | null;
  openGroups: Record<string, boolean>;
  onToggleGroup: (path: string) => void;
};

export default function AdminSidebar({
  menuItems,
  footerItems,
  isMobile,
  mini,
  onToggleMini,
  onClose,
  onNavigate,
  currentVersion,
  currentReleaseURL,
  versionHash,
  openGroups,
  onToggleGroup,
}: AdminSidebarProps) {
  const { t } = useTranslation();
  const location = useLocation();
  const reduceMotion = useReduceMotionPreference();
  const [miniFlyout, setMiniFlyout] = useState<MiniFlyout | null>(null);
  const miniCloseTimer = useRef<number | null>(null);

  const cancelMiniClose = useCallback(() => {
    if (miniCloseTimer.current != null) {
      window.clearTimeout(miniCloseTimer.current);
      miniCloseTimer.current = null;
    }
  }, []);

  const keepMiniFlyout = useCallback(() => {
    cancelMiniClose();
  }, [cancelMiniClose]);

  const closeMiniFlyout = useCallback(() => {
    cancelMiniClose();
    setMiniFlyout(null);
  }, [cancelMiniClose]);

  const closeMiniFlyoutSoon = useCallback(() => {
    cancelMiniClose();
    miniCloseTimer.current = window.setTimeout(() => {
      setMiniFlyout(null);
      miniCloseTimer.current = null;
    }, 140);
  }, [cancelMiniClose]);

  const openMiniFlyout = useCallback(
    (item: AdminMenuItem, anchorEl: HTMLElement) => {
      cancelMiniClose();
      setMiniFlyout((current) => {
        if (current?.item.path === item.path && current.anchorEl === anchorEl) {
          return current;
        }
        return { item, anchorEl };
      });
    },
    [cancelMiniClose],
  );

  useEffect(() => {
    if (!mini) closeMiniFlyout();
  }, [mini, closeMiniFlyout]);

  useEffect(() => () => cancelMiniClose(), [cancelMiniClose]);

  const renderGroup = (item: AdminMenuItem): ReactNode => {
    if (!item.children?.length) {
      return (
        <NavLinkItem
          key={item.path}
          item={item}
          mini={mini}
          onNavigate={onNavigate}
        />
      );
    }

    const childActive = item.children.some((child) =>
      navActive(location.pathname, child.path),
    );

    if (mini) {
      return (
        <MiniGroup
          key={item.path}
          item={item}
          childActive={childActive}
          open={miniFlyout?.item.path === item.path}
          onOpen={(anchorEl) => openMiniFlyout(item, anchorEl)}
          onClose={closeMiniFlyout}
          onKeep={keepMiniFlyout}
          onCloseSoon={closeMiniFlyoutSoon}
        />
      );
    }

    const open = Boolean(openGroups[item.path]);
    return (
      <Box key={item.path}>
        <ListItemButton
          onClick={() => onToggleGroup(item.path)}
          aria-expanded={open}
          selected={childActive && !open}
          sx={navRowSx}
        >
          <NavItemContent
            icon={item.icon}
            label={item.rawLabel || t(item.labelKey)}
            active={childActive && !open}
          />
          <ExpandMore
            sx={{
              fontSize: 20,
              flexShrink: 0,
              transform: open ? "rotate(0deg)" : "rotate(-90deg)",
              transition: reduceMotion
                ? "none"
                : "transform 200ms cubic-bezier(0.2, 0, 0, 1)",
            }}
          />
        </ListItemButton>
        <Collapse in={open} timeout={reduceMotion ? 0 : 140} unmountOnExit={false}>
          <Box sx={{ ...navListSx, pt: 0.5 }}>
            {item.children.map((child) => (
              <NavLinkItem
                key={child.path}
                item={child}
                nested
                onNavigate={onNavigate}
              />
            ))}
          </Box>
        </Collapse>
      </Box>
    );
  };

  const versionLabel = currentVersion
    ? `${t("common.version", "版本")}：${formatVersion(currentVersion, versionHash)}`
    : "";

  const toggleLabel = mini
    ? t("navigation.expand", "展开导航")
    : t("navigation.collapse", "收起导航");

  return (
    <Stack
      component="nav"
      sx={{
        height: "100%",
        minHeight: 0,
        ...(isMobile && { "--nav-row-height": "48px", "--nav-label-size": "14px" }),
      }}
    >
      <Stack
        direction={mini ? "column" : "row"}
        sx={{
          pl: mini ? 0 : 2,
          pr: mini ? 0 : 1.25,
          py: 1.5,
          gap: 0.5,
          minHeight: isMobile ? 64 : 72,
          flexShrink: 0,
          alignItems: "center",
          justifyContent: "space-between",
        }}
      >
        <SidebarBrand mini={mini} />
        {isMobile ? (
          <ChromeIconButton
            testId="mobile-sidebar-close"
            label={t("close", "关闭导航")}
            onClick={() => onClose()}
          >
            <Close />
          </ChromeIconButton>
        ) : (
          <Tooltip title={toggleLabel} placement="right">
            <IconButton
              data-testid="admin-nav-toggle"
              aria-label={toggleLabel}
              aria-expanded={!mini}
              onClick={onToggleMini}
              sx={{ flexShrink: 0 }}
            >
              {mini ? <Menu /> : <ViewSidebar sx={{ transform: "scaleX(-1)" }} />}
            </IconButton>
          </Tooltip>
        )}
      </Stack>

      <Stack sx={{ flex: 1, overflowY: "auto", overflowX: "hidden", py: 1.5 }}>
        <List component="div" disablePadding sx={navListSx}>
          {menuItems.map(renderGroup)}
        </List>
        {mini ? (
          <MiniFlyoutMenu
            flyout={miniFlyout}
            onKeep={keepMiniFlyout}
            onClose={closeMiniFlyout}
            onCloseSoon={closeMiniFlyoutSoon}
            onNavigate={onNavigate}
          />
        ) : null}
        <List component="div" disablePadding sx={{ ...navListSx, mt: "auto" }}>
          <Divider sx={{ mx: mini ? 1.5 : 3, mt: 1.5, mb: 1 }} />
          {footerItems.map((item) => (
            <NavLinkItem
              key={item.path}
              item={item}
              mini={mini}
              onNavigate={onNavigate}
            />
          ))}
          {currentVersion && currentReleaseURL ? (
            mini ? (
              <Tooltip
                title={versionLabel}
                placement="right"
                arrow
                slotProps={{ transition: { timeout: 0 } }}
              >
                <ListItemButton
                  data-testid="sidebar-version"
                  component="a"
                  href={currentReleaseURL}
                  target="_blank"
                  rel="noopener noreferrer"
                  sx={miniItemSx}
                >
                  <Box className="enb-rail-indicator" sx={railIndicatorSx}>
                    <ListItemIcon sx={{ minWidth: 0, color: "text.secondary" }}>
                      <Github size={18} strokeWidth={1.5} />
                    </ListItemIcon>
                  </Box>
                  <ListItemText
                    sx={{ my: 0, flex: "none", maxWidth: "100%" }}
                    primary={currentVersion}
                    slotProps={{
                      primary: {
                        className: "enb-mono",
                        sx: {
                          ...railLabelSx,
                          fontWeight: 500,
                          color: "var(--md-sys-color-on-surface-variant)",
                        },
                      },
                    }}
                  />
                </ListItemButton>
              </Tooltip>
            ) : (
              <ListItemButton
                data-testid="sidebar-version"
                component="a"
                href={currentReleaseURL}
                target="_blank"
                rel="noopener noreferrer"
                sx={navRowSx}
                title={versionLabel}
              >
                <ListItemIcon sx={navIconSx}>
                  <Github size={18} strokeWidth={1.5} />
                </ListItemIcon>
                <ListItemText
                  sx={{ my: 0, minWidth: 0 }}
                  primary={
                    <SidebarVersionLabel
                      version={currentVersion}
                      hash={versionHash}
                    />
                  }
                  slotProps={{
                    primary: {
                      component: "span",
                      sx: { ...navLabelSx, display: "flex", fontWeight: 500 },
                    },
                  }}
                />
              </ListItemButton>
            )
          ) : null}
        </List>
      </Stack>
    </Stack>
  );
}
