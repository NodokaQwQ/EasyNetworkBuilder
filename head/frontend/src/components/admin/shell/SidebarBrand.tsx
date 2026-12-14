import Box from "@mui/material/Box";

import { LITE_NAME } from "@/theme/brand";

export default function SidebarBrand({
  mini,
}: {
  mini: boolean;
}) {
  const iconSize = 32;
  return (
    <Box
      component="a"
      href="/"
      target="_blank"
      rel="noopener noreferrer"
      aria-label={LITE_NAME}
      data-testid="sidebar-brand"
      sx={{
        display: "inline-flex",
        alignItems: "center",
        justifyContent: "center",
        gap: 1,
        minHeight: 40,
        minWidth: 40,
        color: "text.primary",
        textDecoration: "none",
        borderRadius: 1,
        "&:focus-visible": {
          outline: "2px solid",
          outlineColor: "primary.main",
          outlineOffset: 4,
        },
      }}
    >
      <Box
        component="svg"
        width={iconSize}
        height={iconSize}
        viewBox="0 0 32 32"
        preserveAspectRatio="xMidYMid meet"
        aria-hidden="true"
        focusable="false"
        sx={{
          width: iconSize,
          height: iconSize,
          minWidth: iconSize,
          minHeight: iconSize,
          maxWidth: iconSize,
          maxHeight: iconSize,
          aspectRatio: "1 / 1",
          display: "block",
          flex: "0 0 auto",
          flexShrink: 0,
        }}
      >
        <rect x="0" y="0" width="32" height="32" rx="7" ry="7" fill="#5845FF" />
        <path
          d="M16.87 7.25 23.14 10.88Q24.01 11.38 24.01 12.38v7.24q0 1-.87 1.5l-6.27 3.63q-.87.5-1.74 0l-6.27-3.63q-.87-.5-.87-1.5v-7.24q0-1 .87-1.5l6.27-3.63q.87-.5 1.74 0Z"
          fill="none"
          stroke="#FFFFFF"
          strokeWidth="1.5"
          strokeLinejoin="round"
        />
        <path
          d="M16 16V7.06M16 16l7.74 4.47M16 16l-7.74 4.47"
          fill="none"
          stroke="#FFFFFF"
          strokeWidth="1.375"
          strokeLinecap="round"
        />
        <circle cx="16" cy="16" r="3.25" fill="#FFFFFF" />
      </Box>
      {mini ? null : (
        <Box
          component="span"
          aria-hidden="true"
          sx={{
            display: "inline-flex",
            flexDirection: "column",
            alignItems: "flex-start",
            minWidth: 0,
            whiteSpace: "nowrap",
          }}
        >
          <Box
            component="span"
            data-testid="sidebar-brand-wordmark"
            sx={{
              position: "relative",
              display: "inline-block",
              color: "text.primary",
              fontSize: 14,
              fontWeight: 600,
              lineHeight: "20px",
              maxWidth: "100%",
              overflow: "hidden",
              textOverflow: "ellipsis",
            }}
          >
            EasyNetworkBuilder
          </Box>
          <Box
            component="span"
            sx={{
              color: "text.secondary",
              fontSize: 10,
              fontWeight: 500,
              lineHeight: "14px",
              maxWidth: "100%",
              overflow: "hidden",
              textOverflow: "ellipsis",
            }}
          >
            OPERATIONS CONSOLE
          </Box>
        </Box>
      )}
    </Box>
  );
}
