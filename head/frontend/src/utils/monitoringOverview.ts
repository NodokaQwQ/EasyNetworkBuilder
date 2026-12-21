export type PingSeries = {
  entity_id: string;
  metric_key: "ping.latency_ms" | "ping.loss";
  tags?: { task_id?: string };
  interval_seconds: number;
  points: { time: string; value: number | null; count?: number }[];
};

export type PingWindow = {
  start: string;
  end: string;
  series: PingSeries[];
};

export type RouteSummary = {
  active: number;
  healthy: number;
  switched: number;
  abnormal: number;
  suspected_blocked: number;
};

export function routeDistribution(summary: RouteSummary) {
  const { active, healthy, switched, abnormal } = summary;
  // Suspected blocks count nodes, not tasks, and cannot be a slice of this chart.
  return { healthy, switched, abnormal, other: Math.max(0, active - healthy - switched - abnormal) };
}

export function pingTrend(window: PingWindow, metric: PingSeries["metric_key"], server: string, task: string) {
  const buckets = new Map<number, { sum: number; count: number }>();
  const start = Date.parse(window.start);
  const end = Date.parse(window.end);
  let sum = 0;
  let count = 0;
  let interval = 0;
  for (const series of window.series) {
    if (series.metric_key !== metric || (server && series.entity_id !== server) ||
        (task && series.tags?.task_id !== task)) continue;
    interval = series.interval_seconds * 1000;
    for (const point of series.points) {
      const samples = point.count ?? 1;
      if (point.value == null || point.value < 0 || samples <= 0) continue;
      const value = metric === "ping.loss" ? Math.min(1, point.value) * 100 : point.value;
      // The first bucket can start before the requested window.
      const time = Math.max(start, Date.parse(point.time));
      const bucket = buckets.get(time) ?? { sum: 0, count: 0 };
      bucket.sum += value * samples;
      bucket.count += samples;
      buckets.set(time, bucket);
      sum += value * samples;
      count += samples;
    }
  }

  const points: { time: number; value: number | null }[] = [];
  for (const [time, bucket] of [...buckets].sort(([a], [b]) => a - b)) {
    const previous = points[points.length - 1];
    if (previous && interval > 0 && time - previous.time > interval) {
      points.push({ time: previous.time + interval, value: null });
    }
    points.push({ time, value: bucket.sum / bucket.count });
  }
  return { start, end, points, average: count ? sum / count : null };
}
