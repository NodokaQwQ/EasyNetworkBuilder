import Box from "@mui/material/Box";
import Button from "@mui/material/Button";
import Chip from "@mui/material/Chip";
import Checkbox from "@mui/material/Checkbox";
import FormControlLabel from "@mui/material/FormControlLabel";
import { useState } from "react";
import CircularProgress from "@mui/material/CircularProgress";
import Dialog from "@mui/material/Dialog";
import DialogActions from "@mui/material/DialogActions";
import DialogContent from "@mui/material/DialogContent";
import DialogTitle from "@mui/material/DialogTitle";
import Divider from "@mui/material/Divider";
import Link from "@mui/material/Link";
import TextField from "@mui/material/TextField";
import Stack from "@mui/material/Stack";
import Typography from "@mui/material/Typography";
import type { Components } from "react-markdown";
import ReactMarkdown from "react-markdown";
import remarkGfm from "remark-gfm";
import { useTranslation } from "react-i18next";

import { GITHUB_ALERT_LABELS, remarkGithubAlerts } from "@/utils/githubMarkdown";
import {
  formatReleaseVersion,
  formatVersion,
  visibleReleaseBody,
  type GithubReleaseInfo,
  type SelfUpdateCapability,
  type UpdatePhase,
  type VersionInfo,
} from "./adminShellModel";
import { materialSymbol } from "@/theme/MaterialSymbol";
import { taskStageLabel, taskStatusLabel } from "@/utils/operationLabels";

const ArrowForward = materialSymbol("ArrowForward");
const OpenInNew = materialSymbol("OpenInNew");

const ALERT_TONES: Record<string, { light: string; dark: string }> = {
  note: { light: "#5845FF", dark: "#ACA3FF" },
  tip: { light: "#10B981", dark: "#6EE7B7" },
  important: { light: "#D946EF", dark: "#F2A6DE" },
  warning: { light: "#F59E0B", dark: "#FCD34D" },
  caution: { light: "#F43F5E", dark: "#FFB4AB" },
};

const markdownComponents: Components = {
  p: ({ children }) => (
    <Typography variant="body2" color="text.secondary" sx={{ mt: 1, lineHeight: 1.7 }}>
      {children}
    </Typography>
  ),
  li: ({ children }) => (
    <Typography
      component="li"
      variant="body2"
      color="text.secondary"
      sx={{ mt: 0.75, lineHeight: 1.7 }}
    >
      {children}
    </Typography>
  ),
  ul: ({ children }) => (
    <Box component="ul" sx={{ m: 0, mt: 0.5, pl: 2.25 }}>
      {children}
    </Box>
  ),
  ol: ({ children }) => (
    <Box component="ol" sx={{ m: 0, mt: 0.5, pl: 2.25 }}>
      {children}
    </Box>
  ),
  a: ({ children, href }) => (
    <Link href={href} target="_blank" rel="noopener noreferrer" underline="hover">
      {children}
    </Link>
  ),
  strong: ({ children }) => (
    <Box component="strong" sx={{ fontWeight: 600, color: "text.primary" }}>
      {children}
    </Box>
  ),
  h1: ({ children }) => (
    <Typography variant="subtitle1" sx={{ mt: 1.5, fontWeight: 700 }}>
      {children}
    </Typography>
  ),
  h2: ({ children }) => (
    <Typography variant="subtitle1" sx={{ mt: 1.5, fontWeight: 700 }}>
      {children}
    </Typography>
  ),
  h3: ({ children }) => (
    <Typography variant="subtitle2" sx={{ mt: 1.25, fontWeight: 700 }}>
      {children}
    </Typography>
  ),
  hr: () => <Divider sx={{ my: 2 }} />,
  blockquote: ({ children, className }) => {
    const alert = /km-md-alert--(\w+)/.exec(className ?? "")?.[1];
    const tone = alert ? ALERT_TONES[alert] : undefined;
    if (tone) {
      return (
        <Box
          className={className}
          sx={(theme) => {
            const color = theme.palette.mode === "dark" ? tone.dark : tone.light;
            return {
              mt: 1.5,
              px: 1.75,
              py: 1.25,
              borderLeft: `4px solid ${color}`,
              borderRadius: "12px",
              bgcolor: `${color}16`,
              color,
              "& .MuiTypography-root": { color: "text.primary", mt: 0.5 },
              "& .MuiTypography-root:first-of-type": { mt: 0.75 },
            };
          }}
        >
          <Typography sx={{ fontWeight: 700, fontSize: 13, letterSpacing: 0.2 }}>
            {GITHUB_ALERT_LABELS[alert ?? ""] ?? alert}
          </Typography>
          {children}
        </Box>
      );
    }
    return (
      <Box
        component="blockquote"
        sx={{
          m: 0,
          mt: 1.5,
          pl: 1.5,
          borderLeft: "3px solid",
          borderColor: "divider",
          color: "text.secondary",
        }}
      >
        {children}
      </Box>
    );
  },
  table: ({ children }) => (
    <Box sx={{ mt: 1.5, overflowX: "auto" }}>
      <Box
        component="table"
        sx={{
          width: "100%",
          borderCollapse: "collapse",
          "& th, & td": {
            border: "1px solid",
            borderColor: "divider",
            px: 1,
            py: 0.75,
            fontSize: 13,
            textAlign: "left",
          },
          "& th": { fontWeight: 700, bgcolor: "action.hover" },
        }}
      >
        {children}
      </Box>
    </Box>
  ),
  pre: ({ children }) => (
    <Box
      component="pre"
      sx={{
        mt: 1.5,
        mb: 0,
        overflowX: "auto",
        p: 1.5,
        borderRadius: "12px",
        bgcolor: "var(--md-sys-color-surface-container-high)",
        fontFamily: "var(--font-mono)",
        fontSize: 13,
        lineHeight: 1.55,
        "& code": { px: 0, bgcolor: "transparent" },
      }}
    >
      {children}
    </Box>
  ),
  code: ({ children }) => (
    <Box
      component="code"
      sx={{
        px: 0.6,
        borderRadius: "4px",
        fontFamily: "var(--font-mono, ui-monospace, SFMono-Regular, Menlo, monospace)",
        fontSize: "0.85em",
        bgcolor: "var(--md-sys-color-surface-container-high)",
      }}
    >
      {children}
    </Box>
  ),
};

function ReleaseMarkdown({ body }: { body?: string | null }) {
  const content = visibleReleaseBody(body);
  if (!content) return null;
  return (
    <ReactMarkdown
      remarkPlugins={[remarkGfm, remarkGithubAlerts]}
      skipHtml
      components={markdownComponents}
    >
      {content}
    </ReactMarkdown>
  );
}

type UpdateReleaseDialogProps = {
  open: boolean;
  onClose: () => void;
  isMobile: boolean;
  currentVersion?: string | null;
  versionInfo: VersionInfo | null;
  releasesSince: GithubReleaseInfo[];
  selfUpdate: SelfUpdateCapability | null;
  updatePhase: UpdatePhase;
  onUpdate: (target: GithubReleaseInfo) => void;
  releaseCheck?: { checkedAt?: string; error?: string };
  onCheck?: () => void;
};

export default function UpdateReleaseDialog({
  open,
  onClose,
  isMobile,
  currentVersion,
  versionInfo,
  releasesSince,
  selfUpdate,
  updatePhase,
  onUpdate,
  releaseCheck,
  onCheck,
}: UpdateReleaseDialogProps) {
  const { t } = useTranslation();
  const [selection, setSelection] = useState("");
  const [confirmation, setConfirmation] = useState("");
  const target = releasesSince.find((release) => release.tag_name === selection)
    ?? releasesSince.find((release) => !release.prerelease) ?? releasesSince[0];
  const identity = target ? JSON.stringify([target.tag_name, target.enb_hash, target.image]) : "";
  const confirmed = Boolean(identity && confirmation === identity);
  const close = () => {
    if (updatePhase !== "idle") return;
    setConfirmation("");
    setSelection("");
    onClose();
  };
  const canSelfUpdate =
    (versionInfo?.deployment === "docker" || versionInfo?.deployment === "linux") &&
    Boolean(selfUpdate?.supported) &&
    !releaseCheck?.error && Boolean(target?.image && target?.enb_hash);

  return (
    <Dialog
      data-testid="admin-update-dialog"
      open={open}
      onClose={close}
      maxWidth={false}
      slotProps={{
        paper: {
          sx: {
            width: isMobile
              ? "calc(100vw - 1.5rem)"
              : "min(920px, calc(100vw - 3rem))",
            maxWidth: "none",
            maxHeight: "min(86dvh, 760px)",
            display: "flex",
            flexDirection: "column",
            overflow: "hidden",
            borderRadius: "28px",
            border: "1px solid",
            borderColor: "divider",
            boxShadow: "var(--md-sys-elevation-3)",
          },
        },
      }}
    >
      <DialogTitle sx={{ fontWeight: 700, flexShrink: 0 }}>
        ENB 更新
      </DialogTitle>
      <DialogContent
        dividers
        sx={{
          flex: "1 1 auto",
          minHeight: 0,
          overflow: "auto !important",
          py: 2.5,
        }}
      >
        <Stack direction="row" spacing={1} sx={{ mb: 2.5, alignItems: "center", flexWrap: "wrap" }}>
          <Chip
            size="small"
            variant="outlined"
            label={formatVersion(currentVersion, versionInfo?.hash) || "—"}
            sx={{ fontFamily: "var(--font-mono)" }}
          />
          <ArrowForward sx={{ fontSize: 16, color: "text.disabled" }} />
          {releasesSince.length > 1 ? (
            <TextField select size="small" label="目标版本" value={target.tag_name}
              slotProps={{ select: { native: true } }} disabled={updatePhase !== "idle"}
              onChange={(event) => { setSelection(event.target.value); setConfirmation(""); }}>
              {releasesSince.map((release) => (
                <option key={release.tag_name} value={release.tag_name}>{formatReleaseVersion(release)}</option>
              ))}
            </TextField>
          ) : <Chip
            size="small"
            label={formatReleaseVersion(target) || "—"}
            sx={{
              fontWeight: 700,
              fontFamily: "var(--font-mono)",
              color: "var(--md-sys-color-on-secondary-container)",
              bgcolor: "var(--md-sys-color-secondary-container)",
              "& .MuiChip-label": { px: 1.25 },
            }}
          />}
        </Stack>
        <Typography variant="body2" color="warning.main" sx={{ mb: 2 }}>
          请在维护窗口升级 Head。Head 将短暂中断；回滚会恢复旧版本和停机快照，升级期间产生的数据可能丢失。
        </Typography>
        <Button onClick={onCheck} disabled={updatePhase !== "idle"}>立即检查更新</Button>
        {releaseCheck?.checkedAt && <Typography variant="caption">上次检查：{new Date(releaseCheck.checkedAt).toLocaleString()}</Typography>}
        {releaseCheck?.error && <Typography color="error">检查更新失败：{releaseCheck.error}。点击「立即检查更新」重试。</Typography>}
        {target?.image && versionInfo?.deployment === "docker" ? <Typography variant="caption" sx={{ overflowWrap: "anywhere" }}>{target.image}</Typography> : null}
        {selfUpdate?.last_result ? <Box sx={{ mt: 1 }}>
          <Typography variant="body2">更新任务：{taskStatusLabel(selfUpdate.last_result.status)} · {taskStageLabel(selfUpdate.last_result.stage || "")} · {selfUpdate.last_result.target_version}</Typography>
          <details><summary>任务详情</summary>{selfUpdate.last_result.status} / {selfUpdate.last_result.stage}{selfUpdate.last_result.message && ` — ${selfUpdate.last_result.message}`}</details>
        </Box> : null}
        {!selfUpdate?.supported ? <Box sx={{ mt: 1 }}>
          <Typography variant="body2">{selfUpdate?.reason === "unsupported_database_layout" ? "当前数据布局需手动更新，请先备份完整数据目录。" : selfUpdate?.reason === "enb_host_updater_not_configured" ? "请检查 Head 更新器服务及 Socket 连接。" : "面板更新暂不可用，请查看更新说明。"}</Typography>
          <Link href={selfUpdate && selfUpdate.deployment !== "docker" ? "https://github.com/NodokaQwQ/EasyNetworkBuilder/blob/master/deploy/native/README.md" : "https://github.com/NodokaQwQ/EasyNetworkBuilder/blob/master/deploy/updater/README.md"} target="_blank" rel="noreferrer">更新说明</Link>
          {selfUpdate?.reason && <details><summary>诊断详情</summary>{selfUpdate.reason}</details>}
        </Box> : null}
        {!releaseCheck?.error && releaseCheck?.checkedAt && !target ? <Typography variant="body2" sx={{ mt: 1 }}>当前没有已发布的兼容 ENB 更新。</Typography> : null}
        {target && (
          <Box data-testid="admin-update-release">
            <Stack
              direction="row"
              spacing={2}
              sx={{ alignItems: "baseline", justifyContent: "space-between", flexWrap: "wrap" }}
            >
              <Typography variant="subtitle1" sx={{ fontWeight: 700 }}>
                {formatReleaseVersion(target)}
              </Typography>
              {target.published_at ? (
                <Typography variant="caption" color="text.secondary">
                  {new Date(target.published_at).toLocaleString()}
                </Typography>
              ) : null}
            </Stack>
            <ReleaseMarkdown body={target.body} />
          </Box>
        )}
      </DialogContent>
      <DialogActions
        sx={{
          px: { xs: 2, sm: 3 },
          py: 2,
          flexWrap: "wrap",
          gap: 1,
          flexShrink: 0,
          bgcolor: "background.paper",
        }}
      >
        {canSelfUpdate ? <FormControlLabel control={<Checkbox checked={confirmed} disabled={updatePhase !== "idle"} onChange={(event) => setConfirmation(event.target.checked ? identity : "")} />} label="我已确认中断和数据回滚风险" /> : null}
        <Button onClick={close} disabled={updatePhase !== "idle"} color="inherit">
          {t("cancel", "取消")}
        </Button>
        {canSelfUpdate ? (
          <Button
            variant="contained"
            color="primary"
            onClick={() => { setConfirmation(""); onUpdate(target); }}
            disabled={!confirmed || updatePhase !== "idle"}
            startIcon={
              updatePhase === "idle" ? undefined : (
                <CircularProgress size={16} color="inherit" />
              )
            }
          >
            {updatePhase === "preparing"
              ? t("common.self_update_preparing", "正在下载并校验")
              : updatePhase === "restarting"
                ? t("common.self_update_restarting_short", "正在更新")
                : t("common.update_now", "立即更新")}
          </Button>
        ) : (
          <Button
            variant="outlined"
            component="a"
            href={target?.html_url ?? "#"}
            target="_blank"
            rel="noopener noreferrer"
            startIcon={<OpenInNew sx={{ fontSize: 16 }} />}
          >
            {versionInfo?.deployment === "docker" ? "Docker Hub" : "GitHub Release"}
          </Button>
        )}
      </DialogActions>
    </Dialog>
  );
}
