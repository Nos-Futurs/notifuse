import dayjs from "../../../lib/dayjs";
import { DayjsRange } from "./dates";
import { Granularity, ValueFormat } from "./types";

/**
 * Measures come back from the analytics engine as numbers or, for anything
 * built on PostgreSQL numeric, as strings. Everything that reads a measure
 * goes through here.
 */
export function toNumber(value: unknown): number {
  if (typeof value === "number") return Number.isFinite(value) ? value : 0;
  if (typeof value === "string") {
    const parsed = parseFloat(value);
    return Number.isFinite(parsed) ? parsed : 0;
  }
  return 0;
}

const formats = new Map<string, Intl.NumberFormat>();
const language = () => (dayjs.locale() === "pt-br" ? "pt-BR" : dayjs.locale());
function display(value: number, options: Intl.NumberFormatOptions) {
  const locale = language();
  const key = locale + JSON.stringify(options);
  let formatter = formats.get(key);
  if (!formatter) {
    formatter = new Intl.NumberFormat(locale, options);
    formats.set(key, formatter);
  }
  return formatter.format(value);
}

export function formatNumber(value: number): string {
  if (!Number.isFinite(value) || Math.abs(value) < 0.5) return "0";
  if (Math.abs(value) < 999.5)
    return display(value, { maximumFractionDigits: 0 });
  const count =
    Math.abs(value) >= 999950 && Math.abs(value) < 1000000
      ? Math.sign(value) * 1000000
      : value;
  return display(count, {
    notation: "compact",
    minimumFractionDigits: 1,
    maximumFractionDigits: 1,
  });
}

function durationUnit(value: number, unit: "hour" | "minute" | "second") {
  if (language() === "en") return String(value) + unit[0];
  return display(value, {
    style: "unit",
    unit,
    unitDisplay: "short",
    maximumFractionDigits: 1,
  });
}
export function formatDuration(seconds: number): string {
  const whole =
    !Number.isFinite(seconds) || seconds <= 0 ? 0 : Math.round(seconds);
  if (whole < 60) return durationUnit(whole, "second");
  const hours = whole >= 3600;
  const units = hours ? Math.round(seconds / 60) : whole;
  const label = durationUnit(Math.floor(units / 60), hours ? "hour" : "minute");
  const rest = units % 60;
  return rest
    ? label + " " + durationUnit(rest, hours ? "minute" : "second")
    : label;
}
function percentage(value: number, digits: number) {
  return display(value / 100, {
    style: "percent",
    minimumFractionDigits: digits,
    maximumFractionDigits: digits,
  });
}
/**
 * Money, when the workspace has a currency configured. Without one the value
 * is still a quantity worth reading exactly, so it falls back to a plain
 * decimal rather than the abbreviated form used for counts.
 */
export function formatCurrency(value: number, currency?: string): string {
  if (Math.abs(value) < 0.005) value = 0;
  if (!currency) {
    return value.toLocaleString(language(), {
      maximumFractionDigits: Math.abs(value) >= 1000 ? 0 : 2,
    });
  }
  const format = (amount: number) =>
    new Intl.NumberFormat(language(), {
      style: "currency",
      currency,
      currencyDisplay: "narrowSymbol",
      minimumFractionDigits: 0,
      maximumFractionDigits: Math.abs(amount) >= 1000 ? 0 : 2,
    }).format(amount);

  const absolute = Math.abs(value);
  if (absolute >= 1_000_000)
    return format(value / 1_000_000).replace(/[\d.,]+/, (n) => `${n}M`);
  if (absolute >= 10_000)
    return format(value / 1_000).replace(/[\d.,]+/, (n) => `${n}K`);
  return format(value);
}

export function formatValue(
  value: number,
  format: ValueFormat,
  currency?: string,
): string {
  switch (format) {
    case "duration":
      return formatDuration(value);
    case "percentage":
      return percentage(value, 1);
    case "currency":
      return formatCurrency(value, currency);
    default:
      return formatNumber(value);
  }
}

/** Shorter than formatValue: chart axes have no room for "5m 12s". */
export function formatAxisValue(value: number, format: ValueFormat): string {
  switch (format) {
    case "duration":
      return Math.round(value) < 60
        ? durationUnit(Math.round(value), "second")
        : durationUnit(Number((value / 60).toFixed(1)), "minute");
    case "percentage":
      return percentage(value, 0);
    default:
      return formatNumber(value);
  }
}

/** Percentage change between two totals; 0 when there is nothing to compare. */
export function changePercent(current: number, previous: number): number {
  if (!previous) return 0;
  return ((current - previous) / previous) * 100;
}

/** Chart series name for a range, e.g. "Dec 21-27" or "Nov 28 - Dec 4". */
export function formatRangeSeriesName(range: DayjsRange): string {
  const { start, end } = range;
  if (start.isSame(end, "month"))
    return `${start.format("MMM D")}-${end.format("D")}`;
  return `${start.format("MMM D")} - ${end.format("MMM D")}`;
}

/**
 * X axis tick for a bucket timestamp at the given granularity.
 *
 * Buckets are read as UTC on purpose. The engine truncates in the query's
 * timezone and hands back the resulting wall clock with a "Z" it did not earn,
 * so converting it again — which is what parsing it as an instant does —
 * shifts every label by the gap between the workspace's timezone and the
 * viewer's, labelling a whole day of traffic as the day before.
 */
export function formatXAxisLabel(
  timestamp: string,
  granularity: Granularity,
): string {
  const parsed = dayjs.utc(timestamp);
  if (!parsed.isValid()) return timestamp;
  switch (granularity) {
    case "hour":
      return parsed.format(language() === "en" ? "ha" : "HH:mm");
    case "month":
      return parsed.format("MMM 'YY");
    case "year":
      return parsed.format("YYYY");
    default:
      return parsed.format(
        language() === "en"
          ? "MMM D"
          : language() === "ja"
            ? "M月D日"
            : "D MMM",
      );
  }
}
