import { describe, expect, test } from "bun:test";
import {
  defaultRule,
  firstRepeat,
  nextAfterDone,
  nextRepeat,
  parseRepeat,
  repeatLabel,
  repeatText,
  upcoming,
  weekdayOf,
  type RepeatRule,
} from "../src/lib/repeat";

const at = (y: number, m: number, d: number, h = 0, min = 0) => new Date(y, m - 1, d, h, min).getTime();
const rule = (t: string) => parseRepeat(t)!;

describe("repeat rules", () => {
  test("read and said as Go does", () => {
    const cases: [string, string][] = [
      ["FREQ=DAILY;BYHOUR=9;BYMINUTE=30;DTSTART=20261216T0930", "每天 09:30"],
      ["FREQ=DAILY;BYDAY=MO,TU,WE,TH,FR;BYHOUR=18;BYMINUTE=5;DTSTART=20261216T1805", "工作日 18:05"],
      ["FREQ=DAILY;INTERVAL=2;BYDAY=MO,TU,WE,TH,FR;BYHOUR=8;BYMINUTE=0;DTSTART=20261216T0800", "每 2 天（只在工作日）08:00"],
      ["FREQ=WEEKLY;BYDAY=MO,TH;BYHOUR=9;BYMINUTE=30;DTSTART=20261216T0930", "每周一、周四 09:30"],
      ["FREQ=WEEKLY;INTERVAL=2;BYDAY=MO,TH;BYHOUR=9;BYMINUTE=0;DTSTART=20261216T0930", "每 2 周的周一、周四 09:00"],
      ["FREQ=WEEKLY;BYDAY=MO,TU,WE,TH,FR,SA,SU;BYHOUR=7;BYMINUTE=0;DTSTART=20261216T0700", "每天 07:00"],
      ["FREQ=MONTHLY;BYMONTHDAY=31;BYHOUR=20;BYMINUTE=30;DTSTART=20261216T2030", "每月 31 号 20:30"],
      ["FREQ=MONTHLY;INTERVAL=2;BYMONTHDAY=15;BYHOUR=9;BYMINUTE=30;DTSTART=20261216T0930", "每 2 个月的 15 号 09:30"],
      ["FREQ=MONTHLY;BYMONTHDAY=-1;BYHOUR=20;BYMINUTE=0;DTSTART=20261216T2000", "每月最后一天 20:00"],
      ["FREQ=MONTHLY;BYDAY=3FR;BYHOUR=20;BYMINUTE=0;DTSTART=20261216T2000", "每月第 3 个周五 20:00"],
      ["FREQ=MONTHLY;INTERVAL=3;BYDAY=-1FR;BYHOUR=20;BYMINUTE=0;DTSTART=20261216T2000", "每 3 个月的最后一个周五 20:00"],
      ["FREQ=HOURLY;INTERVAL=3;DTSTART=20261216T0930", "每 3 小时"],
      ["FREQ=HOURLY;INTERVAL=2;X-WINDOW=0900-1800;DTSTART=20261216T0930", "每 2 小时，09:00–18:00 之间"],
      ["FREQ=DAILY;INTERVAL=3;BYHOUR=9;BYMINUTE=0;X-AFTER=DONE;DTSTART=20261216T0900", "完成后过 3 天 09:00"],
      ["FREQ=HOURLY;INTERVAL=2;X-AFTER=DONE;DTSTART=20261216T0900", "完成后过 2 小时"],
      [
        "FREQ=WEEKLY;INTERVAL=2;BYDAY=MO;BYHOUR=9;BYMINUTE=30;UNTIL=20270301;COUNT=10;DTSTART=20261216T0930",
        "每 2 周的周一 09:30，到 2027年3月1日，共 10 次",
      ],
    ];
    for (const [text, label] of cases) {
      const parsed = parseRepeat(text);
      expect(parsed).not.toBeNull();
      expect(repeatLabel(text)).toBe(label);
      // Written back (without DTSTART), it is the same rule.
      expect(`${repeatText(parsed!)};DTSTART=${text.split("DTSTART=")[1]}`).toBe(text);
    }
    for (const bad of ["", "daily@09:00", "FREQ=YEARLY", "FREQ=DAILY;BYSETPOS=1", "FREQ=DAILY;INTERVAL=0", "FREQ=WEEKLY;BYDAY=XX"]) {
      expect(parseRepeat(bad)).toBeNull();
    }
    expect(repeatLabel("")).toBe("");
  });

  test("the next time, as Go works it out", () => {
    const cases: [string, number, number][] = [
      ["FREQ=DAILY;BYHOUR=9;BYMINUTE=0;DTSTART=20261201T0900", at(2026, 12, 16, 8, 59), at(2026, 12, 16, 9)],
      ["FREQ=DAILY;BYHOUR=9;BYMINUTE=0;DTSTART=20261201T0900", at(2026, 12, 16, 9), at(2026, 12, 17, 9)],
      ["FREQ=DAILY;BYHOUR=9;BYMINUTE=0;DTSTART=20261220T0900", at(2026, 12, 16, 12), at(2026, 12, 20, 9)],
      ["FREQ=DAILY;INTERVAL=2;BYHOUR=9;BYMINUTE=0;DTSTART=20261216T0900", at(2026, 12, 16, 9), at(2026, 12, 18, 9)],
      ["FREQ=DAILY;INTERVAL=2;BYHOUR=9;BYMINUTE=0;DTSTART=20261216T0900", at(2027, 1, 1, 10), at(2027, 1, 3, 9)],
      ["FREQ=DAILY;BYDAY=MO,TU,WE,TH,FR;BYHOUR=9;BYMINUTE=0;DTSTART=20261201T0900", at(2026, 12, 18, 20), at(2026, 12, 21, 9)],
      ["FREQ=WEEKLY;INTERVAL=2;BYDAY=MO,TH;BYHOUR=9;BYMINUTE=0;DTSTART=20261216T0900", at(2026, 12, 16, 12), at(2026, 12, 17, 9)],
      ["FREQ=WEEKLY;INTERVAL=2;BYDAY=MO,TH;BYHOUR=9;BYMINUTE=0;DTSTART=20261216T0900", at(2026, 12, 17, 9), at(2026, 12, 28, 9)],
      ["FREQ=WEEKLY;INTERVAL=2;BYDAY=MO,TH;BYHOUR=9;BYMINUTE=0;DTSTART=20261216T0900", at(2026, 12, 28, 9), at(2026, 12, 31, 9)],
      ["FREQ=HOURLY;INTERVAL=3;DTSTART=20261216T0930", at(2026, 12, 16, 10), at(2026, 12, 16, 12, 30)],
      ["FREQ=HOURLY;INTERVAL=3;X-WINDOW=0900-1800;DTSTART=20261216T0930", at(2026, 12, 16, 17), at(2026, 12, 17, 9, 30)],
      ["FREQ=HOURLY;X-WINDOW=2200-0600;DTSTART=20261216T0000", at(2026, 12, 16, 7), at(2026, 12, 16, 22)],
      ["FREQ=MONTHLY;BYMONTHDAY=31;BYHOUR=20;BYMINUTE=0;DTSTART=20270101T2000", at(2027, 1, 31, 20), at(2027, 2, 28, 20)],
      ["FREQ=MONTHLY;BYMONTHDAY=31;BYHOUR=20;BYMINUTE=0;DTSTART=20270101T2000", at(2028, 2, 1), at(2028, 2, 29, 20)],
      ["FREQ=MONTHLY;BYDAY=3FR;BYHOUR=20;BYMINUTE=0;DTSTART=20261216T2000", at(2027, 1, 1), at(2027, 1, 15, 20)],
      ["FREQ=MONTHLY;BYDAY=3FR;BYHOUR=20;BYMINUTE=0;DTSTART=20261216T2000", at(2027, 1, 15, 20), at(2027, 2, 19, 20)],
      ["FREQ=MONTHLY;BYDAY=-1FR;BYHOUR=20;BYMINUTE=0;DTSTART=20261216T2000", at(2027, 1, 1), at(2027, 1, 29, 20)],
      ["FREQ=MONTHLY;INTERVAL=3;BYMONTHDAY=15;BYHOUR=8;BYMINUTE=0;DTSTART=20261215T0800", at(2026, 12, 15, 10), at(2027, 3, 15, 8)],
      ["FREQ=DAILY;BYHOUR=9;BYMINUTE=0;UNTIL=20261217;DTSTART=20261201T0900", at(2026, 12, 17, 9), 0],
    ];
    for (const [text, after, want] of cases) {
      expect([text, nextRepeat(rule(text), after)]).toEqual([text, want]);
    }
    const daily3: RepeatRule = { ...defaultRule("day"), interval: 3, afterDone: true };
    expect(nextAfterDone(daily3, at(2026, 12, 16, 15))).toBe(at(2026, 12, 19, 9));
    expect(nextAfterDone({ ...defaultRule("hour"), interval: 2, afterDone: true }, at(2026, 12, 16, 10, 7))).toBe(at(2026, 12, 16, 12, 7));
    expect(nextAfterDone({ ...defaultRule("month"), afterDone: true }, at(2027, 1, 31, 15))).toBe(at(2027, 2, 28, 9));
    // First: on or after the time set, never before now.
    const weekly = { ...defaultRule("week"), weekdays: [1, 4] };
    expect(firstRepeat(weekly, at(2026, 12, 16, 9), at(2026, 12, 16, 8))).toBe(at(2026, 12, 17, 9));
    expect(firstRepeat(defaultRule(), at(2026, 12, 15, 9), at(2026, 12, 16, 10))).toBe(at(2026, 12, 17, 9));
    expect(firstRepeat({ ...defaultRule(), interval: 2, afterDone: true }, at(2026, 12, 15, 9), at(2026, 12, 16, 10))).toBe(at(2026, 12, 18, 9));
    // The preview: the next three, its count included.
    expect(upcoming({ ...weekly, count: 2 }, at(2026, 12, 16, 9), at(2026, 12, 16, 8), 3)).toEqual([at(2026, 12, 17, 9), at(2026, 12, 21, 9)]);
    expect(weekdayOf(at(2026, 12, 20))).toBe(7);
  });
});
