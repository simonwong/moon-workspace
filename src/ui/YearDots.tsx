import { useState } from "react";
import { dayText } from "../domain/dates";
import type { Commits } from "../domain/model";
import type { Week } from "../domain/view";

const PER = 4;
const ROWS = 42;
const PITCH = 4;

/** 每周一列圆点。上面是仓库提交，下面是工作台记录：单位不同，所以分开画，不叠在一起 */
export function YearDots({ weeks, commits }: { weeks: Week[]; commits?: Commits }) {
  const [at, setAt] = useState<number | null>(null);
  const scale = Math.max(1, Math.ceil(Math.max(...weeks.map((w) => w.commits)) / (PER * ROWS)));
  const total = weeks.reduce((n, w) => n + w.commits, 0);
  const records = weeks.reduce((n, w) => n + w.records, 0);
  const on = at === null ? null : weeks[at]!;
  const doneText = (w: Week) => (w.done.length ? `，完成「${w.done.slice(0, 2).join("」「")}」${w.done.length > 2 ? `等 ${w.done.length} 件` : ""}` : "");
  const counts = (c: number, r: number) => [commits && `${c} 次提交`, `${r} 条工作台记录`].filter(Boolean).join("，");
  return (
    <figure className="year" aria-label={`最近一年：${counts(total, records)}`}>
      <div className="year-plot" onPointerLeave={() => setAt(null)}>
        {weeks.map((w, i) => {
          const month = w.monday.slice(5, 7);
          const first = i === 0 || weeks[i - 1]!.monday.slice(5, 7) !== month;
          // 第一个月往往只剩一两周，和下一个月的字会叠在一起
          const crowded = i === 0 && weeks[3]!.monday.slice(5, 7) !== month;
          return (
            <div key={w.monday} className="week" data-on={at === i} onPointerEnter={() => setAt(i)}>
              {commits && <Column n={Math.ceil(w.commits / scale)} rows={ROWS} up />}
              <Column n={w.records} rows={4} />
              <small>{first && !crowded ? `${Number(month)} 月` : ""}</small>
            </div>
          );
        })}
      </div>
      <figcaption>
        {/* 叠在一起，指到哪周都不会把下面推开 */}
        <p data-hidden={!!on || undefined}>
          {commits && <span data-key="core">{`近一年仓库提交 ${total} 次，截至 ${dayText(commits.until)}${scale > 1 ? `，每点 ${scale} 次` : ""}`}</span>}
          <span data-key="accent">{`工作台记录 ${records} 条`}</span>
        </p>
        {on && <p>{`${dayText(on.monday)}当周：${counts(on.commits, on.records)}${doneText(on)}`}</p>}
      </figcaption>
    </figure>
  );
}

function Column({ n, rows, up = false }: { n: number; rows: number; up?: boolean }) {
  const dots = Math.min(n, PER * rows);
  const h = rows * PITCH;
  const d = Array.from({ length: Math.max(1, dots) }, (_, i) => {
    const row = Math.floor(i / PER);
    return `M${(i % PER) * PITCH} ${up ? h - (row + 1) * PITCH : row * PITCH}h3v3h-3z`;
  }).join("");
  // 上面那排空的一周留一个浅点，看得出时间在走；下面那排空着就空着
  if (!dots && !up) return <svg viewBox={`0 0 15 ${h}`} aria-hidden="true" />;
  return (
    <svg viewBox={`0 0 15 ${h}`} aria-hidden="true">
      <path d={d} fill={dots ? (up ? "var(--dot-core)" : "var(--accent)") : "var(--dot-halo)"} />
    </svg>
  );
}
