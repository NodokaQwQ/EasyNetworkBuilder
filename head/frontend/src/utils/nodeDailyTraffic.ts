import type { LoadRecord } from "../pages/admin/nodeDetailPreview.ts";

const HOUR = 60 * 60 * 1000;
const DAY = 24 * HOUR;
const HISTORY_DAYS = 30;
const COUNTER_RECOVERY_WINDOW = 30 * 60 * 1000;

export type DailyTrafficPoint = {
  day: string;
  label: string;
  up: number | null;
  down: number | null;
  billable: number | null;
};

type Sample = Pick<DailyTrafficPoint, "up" | "down"> & { time: number };

function counter(value: unknown) {
  if (typeof value === "string" && value.trim()) value = Number(value);
  return typeof value === "number" && Number.isFinite(value) && value >= 0 ? value : null;
}

function dayPoint(day: string): DailyTrafficPoint {
  const label = `${Number(day.slice(5, 7))}/${Number(day.slice(8))}`;
  return { day, label, up: null, down: null, billable: null };
}

export function dailyFromLedger(rows: DailyTrafficPoint[]): DailyTrafficPoint[] {
  const days = new Map<string, DailyTrafficPoint>();
  for (const row of rows) {
    if (!/^\d{4}-\d{2}-\d{2}$/.test(row?.day)) continue;
    const up = counter(row.up);
    const down = counter(row.down);
    if (up == null && down == null) continue;
    days.set(row.day, { ...dayPoint(row.day), up, down, billable: counter(row.billable) });
  }
  return [...days.values()].sort((a, b) => a.day.localeCompare(b.day));
}

function beijingDay(time: number) {
  return new Intl.DateTimeFormat("en-CA", {
    timeZone: "Asia/Shanghai",
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
  }).format(new Date(time));
}

function networkSamples(rows: LoadRecord[], now: number) {
  const samples = new Map<number, Sample>();
  for (const row of rows) {
    const time = Date.parse(row?.time);
    if (!Number.isFinite(time) || time > now || time < now - HISTORY_DAYS * DAY) continue;
    const previous = samples.get(time);
    const up = counter(row.net_total_up) ?? previous?.up ?? null;
    const down = counter(row.net_total_down) ?? previous?.down ?? null;
    if (up != null || down != null) samples.set(time, { time, up, down });
  }
  return [...samples.values()].sort((a, b) => a.time - b.time);
}

export function dailyFromNetworkRecords(rows: LoadRecord[], now = Date.now()): DailyTrafficPoint[] {
  const samples = networkSamples(rows, now);
  const days = new Map<string, DailyTrafficPoint>();

  for (const key of ["up", "down"] as const) {
    const readings = samples.filter((sample) => sample[key] != null);
    let previous = readings[0];
    for (let i = 1; previous && i < readings.length; i++) {
      let current = readings[i];
      const baseline = previous[key]!;
      if (current[key]! < baseline) {
        const recovery = readings.slice(i).find(
          (candidate) => candidate.time - previous!.time <= COUNTER_RECOVERY_WINDOW && candidate[key]! >= baseline,
        );
        if (recovery) {
          const point = days.get(beijingDay(recovery.time)) ?? dayPoint(beijingDay(recovery.time));
          point[key] = (point[key] ?? 0) + (recovery[key]! - baseline);
          days.set(point.day, point);
          previous = recovery;
          i = readings.indexOf(recovery);
          continue;
        }
        // A persistent reset establishes a new baseline, never a delta from zero.
        previous = current;
        continue;
      }
      // A long gap cannot be attributed to the later day, so restart at its end.
      if (current.time - previous.time <= 2 * HOUR) {
        const day = beijingDay(current.time);
        const point = days.get(day) ?? dayPoint(day);
        point[key] = (point[key] ?? 0) + (current[key]! - baseline);
        days.set(day, point);
      }
      previous = current;
    }
  }
  return [...days.values()].sort((a, b) => a.day.localeCompare(b.day));
}
