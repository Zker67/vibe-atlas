import { describe, expect, test } from "bun:test";
import { marksOf, matchText, parseQuery, pieces } from "../src/lib/search";

const words = (q: string) => parseQuery(q).words;

describe("parseQuery", () => {
  test("words at spaces, lower case", () => {
    expect(parseQuery("  SeeDream   图层 ")).toEqual({ scope: null, words: ["seedream", "图层"] });
  });
  test("a first character narrows the search", () => {
    expect(parseQuery(">设置")).toEqual({ scope: "command", words: ["设置"] });
    expect(parseQuery("@ 公司")).toEqual({ scope: "org", words: ["公司"] });
    expect(parseQuery("#")).toEqual({ scope: "project", words: [] });
  });
  test("nothing typed", () => {
    expect(parseQuery("   ")).toEqual({ scope: null, words: [] });
  });
});

describe("matchText", () => {
  test("the same text, its start, then somewhere in it", () => {
    const same = matchText("Vibe Atlas", words("vibe atlas"))!;
    const start = matchText("Vibe Atlas", words("vibe"))!;
    const inside = matchText("Vibe Atlas", words("atlas"))!;
    expect(start.score).toBeGreaterThan(inside.score);
    expect(same.score).toBeGreaterThan(inside.score);
    expect(inside.marks).toEqual([5, 6, 7, 8, 9]);
  });
  test("an exact title beats a longer one", () => {
    expect(matchText("设置", words("设置"))!.score).toBeGreaterThan(matchText("设置 · 外观", words("设置"))!.score);
  });
  test("pinyin: full, first letters, both", () => {
    expect(matchText("全部项目", words("qbxm"))?.marks).toEqual([0, 1, 2, 3]);
    expect(matchText("全部项目", words("quanbu"))?.marks).toEqual([0, 1]);
    expect(matchText("全部项目", words("xiangmu"))?.marks).toEqual([2, 3]);
    expect(matchText("背包地下城", words("bbdxc"))?.marks).toEqual([0, 1, 2, 3, 4]);
  });
  test("pinyin takes characters one after another", () => {
    expect(matchText("生图 skill 搜寻与支持", words("skill"))?.marks).toEqual([3, 4, 5, 6, 7]);
    expect(matchText("全部项目", words("qxm"))).toBeNull();
  });
  test("pinyin ranks under the characters themselves", () => {
    expect(matchText("项目", words("项目"))!.score).toBeGreaterThan(matchText("项目", words("xm"))!.score);
  });
  test("characters in order with others between", () => {
    expect(matchText("全部项目", words("全项"))?.marks).toEqual([0, 2]);
    expect(matchText("AIGC-Studio", words("asd"))?.marks).toEqual([0, 5, 8]);
    expect(matchText("全部项目", words("项全"))).toBeNull();
  });
  test("a single character: in the text, or a first letter of its pinyin", () => {
    expect(matchText("全部项目", words("x"))?.marks).toEqual([2]);
    expect(matchText("全部项目", words("z"))).toBeNull();
    expect(matchText("全部项目", words("目"))?.marks).toEqual([3]);
  });
  test("every word must match", () => {
    expect(matchText("SeeDream 5.5 原生透明", words("seedream 透明"))?.marks).toEqual([0, 1, 2, 3, 4, 5, 6, 7, 15, 16]);
    expect(matchText("SeeDream 5.5 原生透明", words("seedream 视频"))).toBeNull();
  });
  test("no words match with no score", () => {
    expect(matchText("任何", [])).toEqual({ score: 0, marks: [] });
  });
});

describe("pieces", () => {
  test("lit and plain stretches", () => {
    expect(pieces("全部项目", [0, 2, 3])).toEqual([
      { text: "全", lit: true },
      { text: "部", lit: false },
      { text: "项目", lit: true },
    ]);
    expect(pieces("abc", [])).toEqual([{ text: "abc", lit: false }]);
  });
});

describe("marksOf", () => {
  test("every place of every word, in any case", () => {
    expect(marksOf("…接入 SeeDream，seedream 图层", ["seedream", "图层"])).toEqual([
      4, 5, 6, 7, 8, 9, 10, 11, 13, 14, 15, 16, 17, 18, 19, 20, 22, 23,
    ]);
    expect(marksOf("abc", [])).toEqual([]);
  });
});
