import { afterEach, expect, it } from "vitest";
import dayjs, { localTimestamp, setDateLocale } from "./dayjs";
afterEach(() => setDateLocale("en"));
it("localizes a DST transition in the named timezone", () => {
  setDateLocale("fr");
  expect(localTimestamp("2026-03-29T01:15:00Z", "Europe/Paris")).toContain(
    "dimanche 29 mars 2026 03:15 · Europe/Paris",
  );
  expect(localTimestamp("2026-03-29T01:15:00Z", "bad-zone")).toContain(
    "01:15 · UTC",
  );
  expect(dayjs().subtract(3, "days").fromNow()).toBe("il y a 3 jours");
  setDateLocale("pt-BR");
  expect(dayjs.locale()).toBe("pt-br");
});
