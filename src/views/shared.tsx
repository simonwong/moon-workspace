import { toDay } from "../domain/dates";
import { type Op, type Task, type Workbench, PRIORITIES } from "../domain/model";
import { type Answer, entriesOf } from "../domain/view";
import { Button, Menu } from "../ui/controls";
import { LEVEL_MARKS } from "../ui/marks";

/** 做不成就返回原因 */
export type Run = (op: Op) => string | undefined;
export type Open = (page: "project" | "task", id: string) => void;

export function Orb({ id, density, phase, says, current = false, linked = false, className }: { id: string; density: number; /** 像月亮那样亮了几成，不写就是全亮 */ phase?: number; /** 它的样子说的是什么：指着看得到，读屏念得出 */ says?: string; current?: boolean; linked?: boolean; className?: string }) {
  return (
    <span className={`orb ${className ?? ""}`} data-orb={id} data-density={current ? 1 : density} data-phase={phase} data-current={current} data-linked={linked} {...(says ? { role: "img", "aria-label": says, title: says } : { "aria-hidden": true })} />
  );
}

export const LEVELS = [["none", "没定", LEVEL_MARKS.none] as const, ...(["urgent", "high", "medium", "low"] as const).map((id) => [id, PRIORITIES[id], LEVEL_MARKS[id]] as const)];
/** 定了才标，没定的不画 */
export function Level({ task }: { task: Pick<Task, "priority"> }) {
  if (!task.priority) return null;
  const Mark = LEVEL_MARKS[task.priority];
  return <small className="level" data-level={task.priority} title={`优先级${PRIORITIES[task.priority]}`}><Mark size={14} /><span className="sr">优先级{PRIORITIES[task.priority]}</span></small>;
}

/** 可以直接点的回答，按数字也行。primary 时第一个是倾向的；没有能选的，就让你说 */
export function Answers({ answers, run, primary = false, digits = primary, onSay }: { answers: Answer[]; run: Run; primary?: boolean; digits?: boolean; onSay?: () => void }) {
  return (
    <>
      {onSay && answers.every((a) => a.quiet) && <Button tone={primary ? "primary" : "secondary"} digit={digits ? 1 : undefined} onClick={onSay}>说下一步</Button>}
      {answers.map((a, i) => {
        const look = { tone: a.quiet ? "ghost" : primary && i === 0 ? "primary" : "secondary", digit: digits && !a.quiet ? i + 1 : undefined, title: a.label.length > 12 ? a.label : undefined } as const;
        const key = `${i} ${a.label}`;
        if (a.op) return <Button key={key} {...look} onClick={() => run(a.op)}>{a.label}</Button>;
        return (
          <Menu key={key} items={a.choices.map((c) => ({ label: c.label, onSelect: () => run(c.op) }))}>
            {(toggle, on) => <Button {...look} aria-haspopup="menu" aria-expanded={on} onClick={toggle}>{a.label}</Button>}
          </Menu>
        );
      })}
    </>
  );
}

export function Entries({ wb, id }: { wb: Workbench; id: string }) {
  // 从旧到新排着，跨了年才写一次年份
  const all = entriesOf(wb, id);
  const thisYear = String(new Date().getFullYear());
  let last = "";
  return (
    <ul className="entries" aria-label="原话">
      {all.map((e) => {
        const day = toDay(new Date(e.at));
        const year = day.slice(0, 4);
        const turned = year !== last;
        last = year;
        return (
          <li key={e.id}>
            <time dateTime={e.at}>{turned && year !== thisYear && <b>{`${year} 年`}</b>}{`${Number(day.slice(5, 7))} 月 ${Number(day.slice(8))} 日`}</time>
            <span>{e.text}</span>
          </li>
        );
      })}
    </ul>
  );
}
