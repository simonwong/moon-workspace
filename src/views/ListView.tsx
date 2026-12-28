import { toDay } from "../domain/dates";
import type { Space, Workbench } from "../domain/model";
import { endedIn, findText } from "../domain/view";
import type { Open } from "./shared";

interface RowProps { name: string; note: string; day?: string; onOpen: () => void }

export function ListView({ kind, query = "", wb, space, now, open }: { kind: "search" | "ended"; query?: string; wb: Workbench; space: Space; now: Date; open: Open }) {
  const go = (id: string) => open(wb.projects[id] ? "project" : "task", id);
  const found = kind === "search" ? findText(wb, query) : [];
  const months = kind === "ended" ? byMonth(endedIn(wb, space.id)) : [];
  const empty = kind === "ended" ? !months.length : !found.length;
  return (
    <section className="scene" data-layout={kind}>
      {kind === "ended" ? <header className="page-head"><h1>已结束</h1></header> : <h1 className="sr">搜索结果</h1>}
      {kind === "search" && <p className="sr" role="status">{found.length ? `找到 ${found.length} 个` : "没有找到"}</p>}
      {found.length > 0 && <ul className="lines">{found.map((r) => <Row key={r.id} name={r.name} note={r.note} onOpen={() => go(r.id)} />)}</ul>}
      {months.map(([month, rows]) => (
        <section key={month} className="month">
          <h2>{monthText(month, now)}</h2>
          <ul className="lines">
            {rows.map((r) => <Row key={r.id} name={r.name} note={r.note} day={`${Number(r.day.slice(8))} 日`} onOpen={() => go(r.id)} />)}
          </ul>
        </section>
      ))}
      {empty && <p className="aside">{kind === "ended" ? "还没有结束的项目或任务。" : "没有找到。"}</p>}
    </section>
  );
}

function Row({ name, note, day, onOpen }: RowProps) {
  return (
    <li>
      <button type="button" className="line" onClick={onOpen}>
        <span title={name}>{name}</span>
        <small title={note}>{note}</small>
        {day && <time>{day}</time>}
      </button>
    </li>
  );
}

/** 已经从新到旧排好，挨着的同一个月放一起 */
function byMonth<T extends { at: string }>(rows: T[]): [string, (T & { day: string })[]][] {
  const out: [string, (T & { day: string })[]][] = [];
  for (const r of rows) {
    const day = toDay(new Date(r.at));
    const month = day.slice(0, 7);
    const last = out.at(-1);
    if (last?.[0] === month) last[1].push({ ...r, day });
    else out.push([month, [{ ...r, day }]]);
  }
  return out;
}

const monthText = (month: string, now: Date) => {
  const [y, m] = month.split("-").map(Number);
  return y === now.getFullYear() ? `${m} 月` : `${y} 年 ${m} 月`;
};
