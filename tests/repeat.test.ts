import { describe, expect, test } from "bun:test";
import { firstRepeat, nextRepeat, parseRepeat, repeatLabel, repeatText, weekdayOf } from "../src/lib/repeat";

const at = (y: number, m: number, d: number, h = 0, min = 0) => new Date(y, m - 1, d, h, min).getTime();
const rule = (t: string) => parseRepeat(t)!;

describe("repeat rules", () => {
  test("read, written back and said as Go does", () => {
    const cases: [string, string][] = [
      ["daily@09:00", "每天 09:00"],
      ["weekdays@18:05", "工作日 18:05"],
      ["weekly:1,4@09:30", "每周一、周四 09:30"],
      ["weekly:1,2,3,4,5,6,7@07:00", "每天 07:00"],
      ["monthly:31@20:30", "每月 31 号 20:30"],
    ];
    for (const [text, label] of cases) {
      const parsed = parseRepeat(text);
      expect(parsed).not.toBeNull();
      expect(repeatText(parsed!)).toBe(text);
      expect(repeatLabel(text)).toBe(label);
    }
    for (const bad of ["", "daily", "hourly@09:00", "weekly@09:00", "weekly:8@09:00", "monthly:32@09:00", "daily:1@09:00", "daily@24:00"]) {
      expect(parseRepeat(bad)).toBeNull();
    }
    expect(repeatLabel("")).toBe("");
  });

  test("the next time", () => {
    expect(nextRepeat(rule("daily@09:00"), at(2026, 12, 16, 8, 59))).toBe(at(2026, 12, 16, 9));
    expect(nextRepeat(rule("daily@09:00"), at(2026, 12, 16, 9))).toBe(at(2026, 12, 17, 9));
    // Friday evening: the next weekday is Monday.
    expect(nextRepeat(rule("weekdays@09:00"), at(2026, 12, 18, 20))).toBe(at(2026, 12, 21, 9));
    expect(nextRepeat(rule("weekly:1,4@09:00"), at(2026, 12, 16, 12))).toBe(at(2026, 12, 17, 9));
    expect(nextRepeat(rule("weekly:1,4@09:00"), at(2026, 12, 17, 9))).toBe(at(2026, 12, 21, 9));
    // The 31st falls on the last day of shorter months.
    expect(nextRepeat(rule("monthly:31@20:00"), at(2027, 1, 31, 20))).toBe(at(2027, 2, 28, 20));
    expect(nextRepeat(rule("monthly:31@20:00"), at(2028, 2, 1))).toBe(at(2028, 2, 29, 20));
    // First due: at or after the time set, never before now.
    expect(firstRepeat(rule("weekly:1,4@09:00"), at(2026, 12, 16, 9), at(2026, 12, 16, 8))).toBe(at(2026, 12, 17, 9));
    expect(firstRepeat(rule("daily@09:00"), at(2026, 12, 16, 9), at(2026, 12, 16, 8))).toBe(at(2026, 12, 16, 9));
    expect(firstRepeat(rule("daily@09:00"), at(2026, 12, 15, 9), at(2026, 12, 16, 10))).toBe(at(2026, 12, 17, 9));
    expect(weekdayOf(at(2026, 12, 20))).toBe(7);
  });
});
