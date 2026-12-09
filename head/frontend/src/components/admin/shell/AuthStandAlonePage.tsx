import Box from "@mui/material/Box";
import Card from "@mui/material/Card";
import CardContent from "@mui/material/CardContent";
import Link from "@mui/material/Link";
import Stack from "@mui/material/Stack";
import Typography from "@mui/material/Typography";
import useMediaQuery from "@mui/material/useMediaQuery";
import type { Theme } from "@mui/material/styles";
import type { ReactNode } from "react";

import LiteBrand from "@/components/LiteBrand";
import { LITE_NAME } from "@/theme/brand";
import { getAppAssetUrl } from "@/utils/assetUrl";
import { LanguageMenu, ThemeMenu } from "./ChromeActions";

export const authFieldSx = (theme: Theme) => {
  const fill = theme.palette.background.paper;
  const text = theme.palette.text.primary;
  return {
    "& .MuiOutlinedInput-root": {
      minHeight: 60,
      borderRadius: "12px",
      bgcolor: fill,
      "& input": {
        px: 2,
        py: 1.75,
      },
      "& input:-webkit-autofill, & input:-webkit-autofill:hover, & input:-webkit-autofill:focus, & input:-webkit-autofill:active":
        {
          WebkitTextFillColor: text,
          caretColor: text,
          borderRadius: "inherit",
          WebkitBoxShadow: `0 0 0 100px ${fill} inset`,
          transition: "background-color 99999s ease-out 0s",
        },
    },
    "& .MuiInputLabel-root": {
      fontWeight: 600,
    },
  };
};

export const authPrimaryButtonSx = {
  mt: 0.25,
  minHeight: 52,
  borderRadius: "9999px",
  bgcolor: "primary.main",
  color: "primary.contrastText",
  fontSize: 15,
  fontWeight: 700,
  touchAction: "manipulation",
  "&:hover": {
    bgcolor: "primary.main",
    filter: "brightness(0.95)",
  },
  "&.Mui-disabled": {
    bgcolor: "primary.main",
    color: "primary.contrastText",
    opacity: 0.38,
  },
} as const;

export const authCancelButtonSx = {
  mt: 0.5,
  minHeight: 36,
  py: 0.5,
  bgcolor: "transparent",
  boxShadow: "none",
  fontSize: 15,
  fontWeight: 700,
  color: "primary.main",
  textDecoration: "none",
  "&:hover": { bgcolor: "transparent", textDecoration: "none" },
} as const;

function AuthToolbar() {
  const compact = useMediaQuery("(max-width:599.95px)");

  return (
    <Stack
      data-testid="admin-login-toolbar"
      direction="row"
      sx={{
        position: "relative",
        zIndex: 2,
        width: "100%",
        minHeight: { xs: 56, sm: 72 },
        alignItems: "center",
        justifyContent: "space-between",
        pl: {
          xs: "max(12px, var(--safe-area-left))",
          sm: "max(24px, var(--safe-area-left))",
        },
        pr: {
          xs: "max(8px, var(--safe-area-right))",
          sm: "max(24px, var(--safe-area-right))",
        },
        pt: "var(--safe-area-top)",
      }}
    >
      <Link
        href="/"
        underline="none"
        color="inherit"
        aria-label={LITE_NAME}
        sx={{ display: "inline-flex", alignItems: "center", lineHeight: 0 }}
      >
        <Stack direction="row" spacing={1} sx={{ alignItems: "center" }}>
          <Box
            component="img"
            width={compact ? 32 : 38}
            height={compact ? 32 : 38}
            src={getAppAssetUrl("assets/logo.png?v=enb-icon-5845ff")}
            alt=""
            sx={{
              width: compact ? 32 : 38,
              height: compact ? 32 : 38,
              minWidth: compact ? 32 : 38,
              minHeight: compact ? 32 : 38,
              aspectRatio: "1 / 1",
              flexShrink: 0,
              display: "block",
              objectFit: "contain",
            }}
          />
          <LiteBrand size={compact ? "sm" : "md"} />
        </Stack>
      </Link>
      <Stack direction="row" spacing={0} sx={{ alignItems: "center" }}>
        <ThemeMenu />
        <LanguageMenu />
      </Stack>
    </Stack>
  );
}

export default function AuthStandAlonePage({
  title,
  description,
  children,
  testId = "admin-login-page",
  cardTestId = "admin-login-card",
  overlay = false,
}: {
  title: string;
  description?: string;
  children: ReactNode;
  testId?: string;
  cardTestId?: string;
  overlay?: boolean;
}) {
  return (
    <Box
      data-testid={testId}
      sx={(theme) => ({
        minHeight: "var(--app-viewport-height, 100dvh)",
        height: overlay ? "var(--app-viewport-height, 100dvh)" : undefined,
        width: overlay ? "100%" : undefined,
        display: "flex",
        flexDirection: "column",
        position: overlay ? "fixed" : "relative",
        inset: overlay ? 0 : undefined,
        zIndex: overlay ? theme.zIndex.modal : undefined,
        overflowX: "hidden",
        overflowY: "auto",
        WebkitOverflowScrolling: "touch",
        bgcolor: "background.default",
        "&::before": {
          content: '""',
          position: "absolute",
          inset: 0,
          pointerEvents: "none",
          background:
            theme.palette.mode === "dark"
              ? "radial-gradient(ellipse 80% 55% at 12% 8%, rgba(172, 163, 255, 0.16), transparent 58%), radial-gradient(ellipse 70% 50% at 92% 6%, rgba(242, 166, 222, 0.10), transparent 52%), radial-gradient(ellipse 60% 45% at 78% 92%, rgba(88, 69, 255, 0.14), transparent 55%)"
              : "radial-gradient(ellipse 80% 55% at 12% 8%, rgba(88, 69, 255, 0.12), transparent 58%), radial-gradient(ellipse 70% 50% at 92% 6%, rgba(217, 70, 239, 0.08), transparent 52%), radial-gradient(ellipse 60% 45% at 78% 92%, rgba(85, 79, 135, 0.10), transparent 55%)",
        },
      })}
    >
      <AuthToolbar />
      <Box
        sx={{
          flex: 1,
          display: "flex",
          alignItems: "center",
          justifyContent: "center",
          px: { xs: 1.5, sm: 3 },
          pt: { xs: 3, sm: 4 },
          pb: {
            xs: "max(40px, var(--safe-area-bottom))",
            sm: 6,
          },
          position: "relative",
          zIndex: 1,
        }}
      >
        <Card
          data-testid={cardTestId}
          sx={{
            width: "100%",
            maxWidth: 484,
            borderRadius: "28px",
            border: "1px solid var(--md-sys-color-outline-variant)",
            bgcolor: "background.paper",
            boxShadow: "var(--md-sys-elevation-3)",
          }}
        >
          <CardContent sx={{ p: { xs: 2.5, sm: 5.5 }, "&:last-child": { pb: { xs: 2.5, sm: 5.5 } } }}>
            <Box sx={{ mb: { xs: 3, sm: 5 }, textAlign: "center" }}>
              <Box
                component="img"
                src={getAppAssetUrl("assets/logo.png?v=enb-icon-5845ff")}
                alt=""
                sx={{
                  display: "block",
                  width: { xs: 52, sm: 60 },
                  height: { xs: 52, sm: 60 },
                  mx: "auto",
                  mb: { xs: 2, sm: 2.5 },
                  objectFit: "contain",
                }}
              />
              <Typography
                variant="h4"
                sx={{
                  fontSize: { xs: 20, sm: 23 },
                  lineHeight: { xs: "28px", sm: "32px" },
                  fontWeight: 700,
                  overflowWrap: "anywhere",
                }}
              >
                {title}
              </Typography>
              {description ? (
                <Typography
                  variant="body2"
                  color="text.secondary"
                  sx={{ mt: 1, overflowWrap: "anywhere" }}
                >
                  {description}
                </Typography>
              ) : null}
            </Box>
            {children}
          </CardContent>
        </Card>
      </Box>
    </Box>
  );
}
