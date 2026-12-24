/** 说到的时间：保留原话，另推算大概范围，本地日期 YYYY-MM-DD */
export interface When {
  text: string;
  from: string;
  to: string;
}

const DAY = 86_400_000;

export function toDay(date: Date): string {
  const m = String(date.getMonth() + 1).padStart(2, "0");
  const d = String(date.getDate()).padStart(2, "0");
  return `${date.getFullYear()}-${m}-${d}`;
}

function fromDay(day: string): Date {
  const [y = 1970, m = 1, d = 1] = day.split("-").map(Number);
  return new Date(y, m - 1, d);
}

/** 那天零点，本地时间 */
export const dayStart = (day: string) => fromDay(day).toISOString();

export function addDays(day: string, n: number): string {
  const d = fromDay(day);
  d.setDate(d.getDate() + n);
  return toDay(d);
}

/** b 比 a 晚几天，按本地日历日算 */
export function daysBetween(a: string, b: string): number {
  return Math.round((fromDay(b).getTime() - fromDay(a).getTime()) / DAY);
}

export function dateLine(now: Date): string {
  return `${now.getMonth() + 1} 月 ${now.getDate()} 日 周${"日一二三四五六"[now.getDay()]}`;
}

/** 今天或之前最近的一个周几，0 是周日 */
export function lastWeekday(now: Date, weekday: number): string {
  return addDays(toDay(now), -((now.getDay() - weekday + 7) % 7));
}

/** 那一周的周一 */
export const mondayOf = (day: string) => lastWeekday(fromDay(day), 1);

/** 不是今年、又隔了半年以上的，写上年份，不然分不清是哪一年 */
export function dayText(day: string, now = new Date()): string {
  const d = fromDay(day);
  const far = d.getFullYear() !== now.getFullYear() && Math.abs(daysBetween(day, toDay(now))) > 183;
  return `${far ? `${d.getFullYear()} 年 ` : ""}${d.getMonth() + 1} 月 ${d.getDate()} 日`;
}

/** 今天 09:30 */
export function stamp(at: string, now: Date): string {
  const d = new Date(at);
  const day = toDay(d);
  const name = day === toDay(now) ? "今天" : day === addDays(toDay(now), -1) ? "昨天" : dayText(day, now);
  return `${name} ${String(d.getHours()).padStart(2, "0")}:${String(d.getMinutes()).padStart(2, "0")}`;
}

const WEEK = "一二三四五六日";
const weekIndex = (c: string) => (c === "天" ? 6 : WEEK.indexOf(c));

const NUMBER = "[1-9]\\d?|[一二两三四五六七八九十]";
const count = (s: string) => (s === "两" ? 2 : Number(s) || "一二三四五六七八九十".indexOf(s) + 1);
/** 名字和前面、后面的字连着看，免得把“上周三的纪要”“每周一”“3 号楼”当成日子 */
const DAYS: [RegExp, (m: RegExpExecArray, today: string) => { from: string; to: string } | null][] = [
  [/大后天|后天|明天|明早|明晚|今天|今晚/, ([w = ""], today) => {
    const day = addDays(today, w === "大后天" ? 3 : w === "后天" ? 2 : w[0] === "明" ? 1 : 0);
    return { from: day, to: day };
  }],
  [/(?<![上每下大一两三四五六几个])(?:(这|本|下下|下)?个?(?:周|星期)([一二三四五六日天])(?:[、和到至](?:周|星期)?([一二三四五六日天])|(?:周|星期)([一二三四五六日天])|(?<=六)(日))?|(这|本|下下|下)(?:周|个?星期)(?![一二三四五六日天末]))/, ([, prefix, first, b1, b2, b3, whole], today) => {
    const monday = mondayOf(today);
    const skip = (s?: string) => (s === "下下" ? 14 : s === "下" ? 7 : 0);
    if (whole) return { from: skip(whole) ? addDays(monday, skip(whole)) : today, to: addDays(monday, skip(whole) + 6) };
    let base = addDays(monday, skip(prefix));
    const a = weekIndex(first!);
    const b = b1 ?? b2 ?? b3 ? weekIndex((b1 ?? b2 ?? b3)!) : a;
    if (!prefix && addDays(base, Math.max(a, b)) < today) base = addDays(base, 7);
    return { from: addDays(base, a), to: addDays(base, b < a ? b + 7 : b) };
  }],
  [/(?<![上每下几个])(这|本|下)?个?周末(?!愉快|好)/, ([, prefix], today) => {
    const to = addDays(mondayOf(today), prefix === "下" ? 13 : 6);
    const from = addDays(to, -1);
    return { from: from < today ? today : from, to };
  }],
  [/(?<![\d.每])(?:(\d{4}) ?年 ?)?(1[0-2]|0?[1-9]) ?月 ?(3[01]|[12]\d|0?[1-9]) ?[日号](的)?/, ([, year, m, d, past], today) => {
    const on = (y: number) => toDay(new Date(y, Number(m) - 1, Number(d)));
    const y = Number(today.slice(0, 4));
    let day = on(year ? Number(year) : y);
    if (Number(day.slice(8)) !== Number(d)) return null;
    // “12 月 1 日的纪要”说的是过去；没写年份的“3 月 5 日”在年底说，是明年
    if (day < today && (past || year || daysBetween(day, today) < 60)) return null;
    if (day < today) day = on(y + 1);
    return { from: day, to: day };
  }],
  [/(?<![\d.每第a-zA-Z月-])(?:(下)个?月 ?)?(3[01]|[12]\d|[1-9]) ?号(?![线楼店院门机房码字位桌厅馆库])(的)?/, ([, next, d, past], today) => {
    const [y, m] = today.split("-").map(Number);
    const on = (n: number) => toDay(new Date(y!, m! - 1 + n, Number(d)));
    const day = on(next ? 1 : 0);
    if (day >= today) return Number(day.slice(8)) === Number(d) ? { from: day, to: day } : null;
    return past ? null : { from: on(1), to: on(1) };
  }],
  [/(?<![每上])(下)?个?月底/, ([, next], today) => {
    const [y, m] = today.split("-").map(Number);
    const to = toDay(new Date(y!, m! + (next ? 1 : 0), 0));
    const from = addDays(to, -2);
    return { from: from < today ? today : from, to };
  }],
  [new RegExp(`(?<![第\\d.])(${NUMBER}) ?(天|周|个星期)(?:之|以)?(后|内)`), ([, n, unit, end], today) => {
    const day = addDays(today, count(n!) * (unit === "天" ? 1 : 7));
    return { from: end === "内" ? today : day, to: day };
  }],
];
const TAIL = /^ ?(左右|之前|以前|前|内)/;

/** 从一句话里认出时间：保留原话，另推算一个大概范围。有好几处时取最先说到的 */
export function parseWhen(text: string, now: Date): { when: When; rest: string } | null {
  const today = toDay(now);
  let best: { at: number; raw: string; from: string; to: string } | null = null;
  for (const [pattern, read] of DAYS) {
    const m = pattern.exec(text);
    if (!m || (best && m.index >= best.at)) continue;
    const range = read(m, today);
    if (range) best = { at: m.index, raw: m[0].replace(/的$/, ""), ...range };
  }
  if (!best) return null;
  const tail = TAIL.exec(text.slice(best.at + best.raw.length));
  const raw = best.raw + (tail?.[0] ?? "");
  let { from } = best;
  if (tail && /前$/.test(tail[1]!) && from > today) from = today;
  const rest = (text.slice(0, best.at) + text.slice(best.at + raw.length)).replace(/^[\s，,、的]+/, "").trim();
  return { when: { text: raw, from, to: best.to }, rest };
}

/** 照钟点打招呼 */
export function greet(now: Date): string {
  const h = now.getHours();
  return h < 5 ? "夜深了" : h < 9 ? "早上好" : h < 12 ? "上午好" : h < 14 ? "中午好" : h < 18 ? "下午好" : "晚上好";
}
