import { match as pinyinMatch } from "pinyin-pro";

/** How well a text matched the words looked for, and which of its characters matched. */
export interface Hit {
  score: number;
  /** The indices, in the text, of the characters that matched, in order, each once. */
  marks: number[];
}

/** What the search is narrowed to by its first character: > 功能, @ 组织, # 项目. */
export type Scope = "command" | "org" | "project" | null;

const PREFIXES: Record<string, Exclude<Scope, null>> = { ">": "command", "@": "org", "#": "project" };

/** A query: the kind it is narrowed to, and its words, folded to lower case. */
export interface Query {
  scope: Scope;
  words: string[];
}

/** Splits what was typed into a scope, from its first character, and words, at spaces. */
export function parseQuery(raw: string): Query {
  const text = raw.trimStart();
  const scope = PREFIXES[text[0] ?? ""] ?? null;
  const rest = scope ? text.slice(1) : text;
  return { scope, words: rest.toLowerCase().split(/\s+/).filter(Boolean) };
}

const CHINESE = /[\u3400-\u9fff\uf900-\ufaff]/;
const LETTERS = /^[a-z]+$/;

/** The indices from start, count of them. */
function run(start: number, count: number): number[] {
  return Array.from({ length: count }, (_, i) => start + i);
}

/**
 * How one word matches a text, lower its lower-cased form: the same text,
 * its start, somewhere in it (the nearer the start the better), its
 * Chinese read as pinyin (full, first letters or both, the characters one
 * after another), or its characters in order with others between them (a
 * word of two or more); null when none of these.
 */
function matchWord(text: string, lower: string, word: string): Hit | null {
  if (lower === word) return { score: 100, marks: run(0, text.length) };
  const at = lower.indexOf(word);
  if (at === 0) return { score: 80, marks: run(0, word.length) };
  if (at > 0) return { score: 60 - Math.min(at, 20) / 2, marks: run(at, word.length) };
  if (LETTERS.test(word) && CHINESE.test(text)) {
    const marks = pinyinMatch(text, word, { continuous: true, insensitive: true });
    if (marks?.length) return { score: marks[0] === 0 ? 50 : 40, marks };
  }
  if (word.length < 2) return null;
  const marks: number[] = [];
  let from = 0;
  for (const ch of word) {
    const i = lower.indexOf(ch, from);
    if (i < 0) return null;
    marks.push(i);
    from = i + ch.length;
  }
  // Spread out over the text, it counts for less.
  return { score: Math.max(20 - (marks.at(-1)! - marks[0]! - word.length), 5), marks };
}

/**
 * How a text matches words: each of them must match it, and the score is
 * theirs on average; no words match everything with a score of 0. Null
 * when a word does not match.
 */
export function matchText(text: string, words: string[]): Hit | null {
  if (!words.length) return { score: 0, marks: [] };
  const lower = text.toLowerCase();
  let score = 0;
  const marks = new Set<number>();
  for (const word of words) {
    const hit = matchWord(text, lower, word);
    if (!hit) return null;
    score += hit.score;
    for (const m of hit.marks) marks.add(m);
  }
  const sorted = [...marks];
  sorted.sort((a, b) => a - b);
  return { score: score / words.length, marks: sorted };
}

/** A stretch of a text, matched or not, to draw it with the matches lit. */
export interface Piece {
  text: string;
  lit: boolean;
}

/** Cuts a text into the stretches of the characters marked and the others between them. */
export function pieces(text: string, marks: readonly number[]): Piece[] {
  const lit = new Set(marks);
  const out: Piece[] = [];
  for (let i = 0; i < text.length; i++) {
    const on = lit.has(i);
    const last = out.at(-1);
    if (last && last.lit === on) last.text += text[i];
    else out.push({ text: text[i]!, lit: on });
  }
  return out;
}

/** The characters of a text where any of words appears, in any case, for a snippet of a note. */
export function marksOf(text: string, words: readonly string[]): number[] {
  const lower = text.toLowerCase();
  const marks = new Set<number>();
  for (const word of words.filter(Boolean)) {
    for (let at = lower.indexOf(word); at >= 0; at = lower.indexOf(word, at + word.length)) {
      for (const i of run(at, word.length)) marks.add(i);
    }
  }
  const sorted = [...marks];
  sorted.sort((a, b) => a - b);
  return sorted;
}
