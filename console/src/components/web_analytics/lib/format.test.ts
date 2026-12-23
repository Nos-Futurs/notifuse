import { describe, expect, it } from "vitest";
import {
  formatCurrency,
  formatXAxisLabel,
  formatDuration,
  formatNumber,
  toNumber,
  changePercent,
} from "./format";

describe("formatXAxisLabel", () => {
  it("reads a bucket as wall clock, not as an instant to re-convert", () => {
    // The engine truncates in the query's timezone and serialises the result
    // with a "Z". Treating that as UTC and converting to the viewer's zone
    // would move a day boundary, so a browser west of the workspace would see
    // every bucket labelled one day early.
    expect(formatXAxisLabel("2026-08-09T00:00:00Z", "day")).toBe("Aug 9");
    expect(formatXAxisLabel("2026-08-09T09:00:00Z", "hour")).toBe("9am");
    expect(formatXAxisLabel("2026-08-01T00:00:00Z", "month")).toBe("Aug '26");
    expect(formatXAxisLabel("2026-01-01T00:00:00Z", "year")).toBe("2026");
  });

  it("passes an unparseable bucket through untouched", () => {
    expect(formatXAxisLabel("not-a-date", "day")).toBe("not-a-date");
  });
});

describe("measure parsing", () => {
  it("accepts the strings PostgreSQL numerics arrive as", () => {
    expect(toNumber("20.0")).toBe(20);
    expect(toNumber(null)).toBe(0);
    expect(toNumber(undefined)).toBe(0);
    expect(toNumber("")).toBe(0);
    expect(toNumber(42)).toBe(42);
  });

  it("treats a missing comparison as no change rather than infinite growth", () => {
    expect(changePercent(10, 0)).toBe(0);
    expect(changePercent(150, 100)).toBe(50);
    expect(changePercent(50, 100)).toBe(-50);
  });
});

describe("formatters", () => {
  it("abbreviates counts and spells out durations", () => {
    expect(formatNumber(999)).toBe("999");
    expect(formatNumber(1500)).toBe("1.5K");
    expect(formatNumber(2_400_000)).toBe("2.4M");
    expect(formatDuration(45)).toBe("45s");
    expect(formatDuration(312)).toBe("5m 12s");
    expect(formatDuration(300)).toBe("5m");
    expect(formatDuration(9000)).toBe("2h 30m");
    expect(formatDuration(0)).toBe("0s");
  });
});

it("carries rounded values across units and applies the same precision to refunds", () => {
  expect(formatDuration(59.6)).toBe("1m");
  expect(formatDuration(299.8)).toBe("5m");
  expect(formatDuration(3599.8)).toBe("1h");
  expect(formatDuration(7199)).toBe("2h");
  expect(formatNumber(999_999)).toBe("1.0M");
  expect(formatNumber(-0.2)).toBe("0");
  expect(formatCurrency(-1234.57)).toBe((-1235).toLocaleString());
});

it("uses console number and time units regardless of the browser language", async () => {
  const { setDateLocale } = await import("../../../lib/dayjs");
  const { formatValue } = await import("./format");
  setDateLocale("fr");
  try {
    const spaces = (v: string) => v.replace(/\s/g, " ");
    expect(spaces(formatNumber(1500))).toBe("1,5 k");
    expect(spaces(formatDuration(312))).toBe("5 min 12 s");
    expect(spaces(formatValue(12.5, "percentage"))).toBe("12,5 %");
    expect(spaces(formatCurrency(12345))).toBe("12 345");
  } finally {
    setDateLocale("en");
  }
});
