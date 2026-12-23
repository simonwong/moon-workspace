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

const WHEN =
  /(今天|明天|后天|(?:这|本|下)(?:周|个?星期)(?![一二三四五六日天])|(这|本|下)?(?:周|星期)([一二三四五六日天])(?:[、和到至]?(?:周|星期)?([一二三四五六日天])(?![一-龥]?[件个次]))?)(左右|之前|以前|前)?/;

/** 从一句话里认出时间：保留原话，另推算一个大概范围 */
export function parseWhen(
  text: string,
  now: Date
): { when: When; rest: string } | null {
  const m = WHEN.exec(text);
  if (!m) return null;
  const [raw, core = "", prefix, first, second, tail] = m;
  const today = toDay(now);
  const monday = addDays(today, -((now.getDay() + 6) % 7));
  let from = today;
  let to = today;

  if (core === "明天") from = to = addDays(today, 1);
  else if (core === "后天") from = to = addDays(today, 2);
  else if (first) {
    let base = prefix === "下" ? addDays(monday, 7) : monday;
    const a = weekIndex(first);
    const b = second ? weekIndex(second) : a;
    if (!prefix && addDays(base, Math.max(a, b)) < today) base = addDays(base, 7);
    from = addDays(base, a);
    to = addDays(base, b < a ? b + 7 : b);
  } else if (core.startsWith("下")) {
    from = addDays(monday, 7);
    to = addDays(monday, 13);
  } else if (core !== "今天") {
    to = addDays(monday, 6);
  }
  if (tail && tail !== "左右" && from > today) from = today;

  const rest = (text.slice(0, m.index) + text.slice(m.index + raw.length))
    .replace(/^[\s，,、]+/, "")
    .trim();
  return { when: { text: raw, from, to }, rest };
}
