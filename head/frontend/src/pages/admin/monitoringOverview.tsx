import { useEffect, useId, useMemo, useState } from "react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router-dom";
import Button from "@mui/material/Button";
import IconButton from "@mui/material/IconButton";
import MenuItem from "@mui/material/MenuItem";
import Paper from "@mui/material/Paper";
import TextField from "@mui/material/TextField";
import ToggleButton from "@mui/material/ToggleButton";
import ToggleButtonGroup from "@mui/material/ToggleButtonGroup";
import {
  Area, AreaChart, CartesianGrid, Pie, PieChart, Tooltip, XAxis, YAxis,
} from "recharts";
import AdminPageTitle, { AdminSectionTitle } from "@/components/admin/AdminPageTitle";
import ChartGradient from "@/components/admin/ChartGradient";
import { ChevronRight, RefreshCw } from "@/components/admin/muiIcons";
import { ChartContainer } from "@/components/ui/chart";
import { useNodeDetails } from "@/contexts/NodeDetailsContext";
import { usePingTask } from "@/contexts/PingTaskContext";
import { useRPC2 } from "@/contexts/RPC2Context";
import { chartSeriesColor } from "@/theme/chartPalette";
import { pingTrend, routeDistribution, type PingWindow, type RouteSummary } from "@/utils/monitoringOverview";
import type { RouteEvent } from "./returnRoute";

const ranges = [1, 6, 24, 168];
const noParams = {};

const surfaceCardSx = {
  p: { xs: 2, md: 3 },
  borderRadius: "16px",
  bgcolor: "background.paper",
  minWidth: 0,
} as const;

function useOverviewQuery<T>(method: string, params: object, refresh: number) {
  const { client } = useRPC2();
  const [result, setResult] = useState<{ data?: T; params: object; refresh: number }>();
  useEffect(() => {
    let current = true;
    client.callViaHTTP<object, T>(method, params, { timeout: 30000 }).then(
      (data) => { if (current) setResult({ data, params, refresh }); },
      () => { if (current) setResult({ params, refresh }); },
    );
    return () => { current = false; };
  }, [client, method, params, refresh]);
  return {
    data: result?.params === params ? result.data : undefined,
    loading: result?.params !== params || result.refresh !== refresh,
  };
}

function clock(time: number) {
  return new Date(time).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit", hourCycle: "h23" });
}

function TrendChart({ data, label, loss }: {
  data: ReturnType<typeof pingTrend>;
  label: string;
  loss: boolean;
}) {
  const { t } = useTranslation();
  const id = useId().replace(/:/g, "");
  const color = chartSeriesColor(loss ? 1 : 0);
  const unit = loss ? "%" : " ms";
  const multiDay = data.end - data.start > 86400000;
  return (
    <div className="min-w-0 rounded-[12px] border border-[var(--border)] bg-[var(--md-sys-color-surface-container-low)] p-4">
      <div className="flex items-center gap-2 text-sm text-muted-foreground">
        <span className="size-2 rounded-full" style={{ background: color }} />{label}
      </div>
      <div className="enb-mono mb-2 mt-1 text-2xl font-semibold">
        {data.average === null ? "—" : <>{data.average.toFixed(2)}<span className="ml-1 text-sm font-normal text-muted-foreground">{unit}</span></>}
      </div>
      {data.average === null ? (
        <div className="grid h-48 place-items-center text-sm text-muted-foreground">{t("monitoring_overview.empty")}</div>
      ) : (
        <ChartContainer className="h-48 w-full aspect-auto" config={{ value: { label, color } }}>
          <AreaChart data={data.points} margin={{ top: 10, left: 0, bottom: 0, right: 16 }}>
            <defs><ChartGradient id={id} color={color} /></defs>
            <CartesianGrid vertical={false} stroke="var(--chart-grid-line)" strokeDasharray="4 4" />
            <XAxis type="number" dataKey="time" domain={[data.start, data.end]} scale="time"
              tickLine={false} axisLine={false} minTickGap={26}
              tickFormatter={multiDay ? (time) => new Date(time).toLocaleDateString([], { month: "numeric", day: "numeric" }) : clock} />
            <YAxis width={54} tickLine={false} axisLine={false} domain={[0, "auto"]}
              tickFormatter={(value) => `${Number(value.toFixed(2))}${loss ? "%" : ""}`} />
            <Tooltip labelFormatter={(time) => new Date(time).toLocaleString()}
              formatter={(v) => [`${Number(v).toFixed(2)}${unit}`, label]}
              contentStyle={{ background: "var(--chart-tooltip-bg)", borderColor: "var(--border)", borderRadius: 12 }} />
            <Area type="linear" dataKey="value" stroke={color} strokeWidth={2} fill={`url(#${id})`}
              dot={{ r: 1.5, fill: color, strokeWidth: 0 }} activeDot={{ r: 4 }} isAnimationActive={false} />
          </AreaChart>
        </ChartContainer>
      )}
    </div>
  );
}

function RouteChart({ summary }: { summary: RouteSummary }) {
  const { t } = useTranslation();
  const counts = routeDistribution(summary);
  const slices = [
    { name: t("return_route.state.healthy"), value: counts.healthy, fill: "var(--ops-color-healthy)" },
    { name: t("return_route.state.switched"), value: counts.switched, fill: "var(--ops-color-warning)" },
    { name: t("return_route.state.probe_error"), value: counts.abnormal, fill: "var(--md-sys-color-error)" },
    { name: t("monitoring_overview.other"), value: counts.other, fill: "var(--md-sys-color-outline)" },
  ];
  return (
    <>
      {summary.active > 0 ? (
        <div className="flex flex-wrap items-center justify-center gap-x-6 gap-y-2 py-3">
          <div className="relative size-40">
            <PieChart width={160} height={160}>
              <Pie data={slices.filter((item) => item.value)} dataKey="value" innerRadius={58} outerRadius={78}
                startAngle={90} endAngle={-270} stroke="none" isAnimationActive={false} />
            </PieChart>
            <div className="pointer-events-none absolute inset-0 flex flex-col items-center justify-center">
              <strong className="enb-mono text-2xl">{summary.active}</strong>
              <span className="text-xs text-muted-foreground">{t("monitoring_overview.active")}</span>
            </div>
          </div>
          <dl className="min-w-36 flex-1 space-y-3 text-sm">
            {slices.map(({ name, fill, value }) => (
              <div key={name} className="flex items-center justify-between gap-3">
                <dt className="flex items-center gap-2"><span className="size-2 shrink-0 rounded-full" style={{ background: fill }} />{name}</dt>
                <dd className="enb-mono font-semibold">{value}</dd>
              </div>
            ))}
          </dl>
        </div>
      ) : <p className="py-10 text-center text-sm text-muted-foreground">{t("admin_dashboard.return_route_none")}</p>}
      {summary.suspected_blocked > 0 && (
        <p className="mt-2 rounded-[12px] bg-[var(--md-sys-color-error-container)] px-3 py-2 text-sm text-[var(--md-sys-color-on-error-container)]">
          {t("admin_dashboard.return_route_blocked_nodes", { count: summary.suspected_blocked })}
        </p>
      )}
    </>
  );
}

function RecentEvents({ events }: { events: RouteEvent[] }) {
  const { t } = useTranslation();
  if (!events.length) return <p className="py-10 text-center text-sm text-muted-foreground">{t("return_route.empty.no_records")}</p>;
  return (
    <ul className="divide-y divide-[var(--border)] text-sm">
      {events.map((event) => {
        const recovery = event.kind.endsWith("recovery");
        return (
          <li key={event.id} className="flex items-center gap-3 py-2.5">
            <time className="enb-mono shrink-0 text-xs text-muted-foreground" dateTime={event.occurred_at}
              title={new Date(event.occurred_at).toLocaleString()}>{clock(Date.parse(event.occurred_at))}</time>
            <div className="min-w-0 flex-1">
              <div className="break-words font-medium">{event.node_name || event.client} · {event.task_name || event.target}</div>
              {(event.from_line || event.to_line) && <div className="enb-mono break-words text-xs text-muted-foreground">{event.from_line || "—"} → {event.to_line || "—"}</div>}
            </div>
            <span className={`km-dashboard-chip shrink-0 px-2.5 py-0.5 text-xs ${recovery ? "km-dashboard-chip--green" : "km-dashboard-chip--orange"}`}>
              {t(`return_route.kind.${event.kind}`)}
            </span>
          </li>
        );
      })}
    </ul>
  );
}

export default function MonitoringOverview() {
  const { t } = useTranslation();
  const { nodeDetail } = useNodeDetails();
  const { pingTasks } = usePingTask();
  const [server, setServer] = useState("");
  const [task, setTask] = useState("");
  const [hours, setHours] = useState(6);
  const [refresh, setRefresh] = useState(Date.now);
  useEffect(() => {
    const timer = window.setInterval(() => {
      if (!document.hidden) setRefresh(Date.now());
    }, 60000);
    return () => window.clearInterval(timer);
  }, []);

  const params = useMemo(() => ({
    metric_keys: ["ping.latency_ms", "ping.loss"], hours, max_points: 96, aggregation: "avg", fill_empty: false,
  }), [hours]);
  const eventParams = useMemo(() => ({
    page: 1, page_size: 5, start: new Date(refresh - 86400000).toISOString(),
  }), [refresh]);
  const metrics = useOverviewQuery<PingWindow>("public:queryMetrics", params, refresh);
  const routes = useOverviewQuery<RouteSummary>("admin:getReturnRouteSummary", noParams, refresh);
  const events = useOverviewQuery<{ events: RouteEvent[]; total: number }>("admin:queryReturnRouteEvents", eventParams, refresh);
  const loading = metrics.loading || routes.loading || events.loading;
  const trends = useMemo(() => metrics.data && ({
    latency: pingTrend(metrics.data, "ping.latency_ms", server, task),
    loss: pingTrend(metrics.data, "ping.loss", server, task),
  }), [metrics.data, server, task]);
  const tasks = pingTasks?.filter((item) => !server || item.clients?.includes(server));
  const message = (pending: boolean) => (
    <div role="status" className="grid min-h-44 place-items-center text-sm text-muted-foreground">
      {pending ? t("common.loading") : t("admin_dashboard.data_unavailable")}
    </div>
  );

  return (
    <div className="@container grid min-w-0 gap-5 p-0 md:p-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <AdminPageTitle>{t("monitoring_overview.title")}</AdminPageTitle>
        <div className="flex items-center gap-2 text-xs text-muted-foreground">
          {metrics.data && <span className="enb-mono">{t("monitoring_overview.updated", { time: clock(Date.parse(metrics.data.end)) })}</span>}
          <IconButton title={t("common.refresh")} aria-label={t("common.refresh")} disabled={loading} onClick={() => setRefresh(Date.now())}>
            <RefreshCw size={18} className={loading ? "animate-spin" : ""} />
          </IconButton>
        </div>
      </div>
      <Paper component="section" variant="outlined" sx={surfaceCardSx} className="space-y-4">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <AdminSectionTitle>{t("monitoring_overview.trends")}</AdminSectionTitle>
          <Button component={Link} to="/admin/ping" size="small" endIcon={<ChevronRight size={16} />}>{t("ping.title")}</Button>
        </div>
        <div className="flex flex-wrap items-center gap-3">
          <TextField select size="small" label={t("common.server")} value={server} sx={{ flex: "1 1 150px", minWidth: 0 }}
            slotProps={{ select: { displayEmpty: true }, inputLabel: { shrink: true } }}
            onChange={(event) => { setServer(event.target.value); setTask(""); }}>
            <MenuItem value="">{t("monitoring_overview.all_servers")}</MenuItem>
            {nodeDetail.map((node) => <MenuItem key={node.uuid} value={node.uuid}>{node.name || node.uuid}</MenuItem>)}
          </TextField>
          <TextField select size="small" label={t("ping.task")} value={task} sx={{ flex: "2 1 200px", minWidth: 0 }}
            slotProps={{ select: { displayEmpty: true }, inputLabel: { shrink: true } }} onChange={(event) => setTask(String(event.target.value))}>
            <MenuItem value="">{t("monitoring_overview.all_tasks")}</MenuItem>
            {tasks?.map((item) => <MenuItem key={item.id} value={String(item.id)}>{item.name} · {item.target}</MenuItem>)}
          </TextField>
          <ToggleButtonGroup exclusive size="small" value={hours} aria-label={t("return_route.filter.range")}
            onChange={(_, value) => { if (value) setHours(value); }}>
            {ranges.map((value) => <ToggleButton key={value} value={value} className="enb-mono" sx={{ minWidth: 46, textTransform: "none" }}>{value === 168 ? "7d" : `${value}h`}</ToggleButton>)}
          </ToggleButtonGroup>
        </div>
        {trends ? (
          <div className="grid min-w-0 gap-4 @min-[44rem]:grid-cols-2">
            <TrendChart label={t("admin_dashboard.average_latency")} data={trends.latency} loss={false} />
            <TrendChart label={t("admin_dashboard.average_packet_loss")} data={trends.loss} loss />
          </div>
        ) : message(metrics.loading)}
      </Paper>
      <div className="grid min-w-0 gap-5 @min-[48rem]:grid-cols-[minmax(0,2fr)_minmax(0,3fr)]">
        <Paper component="section" variant="outlined" sx={surfaceCardSx}>
          <div className="flex flex-wrap items-center justify-between gap-2">
            <AdminSectionTitle>{t("monitoring_overview.routes")}</AdminSectionTitle>
            <Button component={Link} to="/admin/return-route" size="small" endIcon={<ChevronRight size={16} />}>{t("return_route.title")}</Button>
          </div>
          {routes.data ? <RouteChart summary={routes.data} /> : message(routes.loading)}
        </Paper>
        <Paper component="section" variant="outlined" sx={surfaceCardSx}>
          <div className="flex flex-wrap items-center justify-between gap-2">
            <AdminSectionTitle>{t("monitoring_overview.events")}{events.data && <span className="enb-mono"> · {events.data.total}</span>}</AdminSectionTitle>
            <Button component={Link} to="/admin/return-route?tab=records" size="small" endIcon={<ChevronRight size={16} />}>{t("return_route.tab.records")}</Button>
          </div>
          {events.data ? <RecentEvents events={events.data.events ?? []} /> : message(events.loading)}
        </Paper>
      </div>
    </div>
  );
}
