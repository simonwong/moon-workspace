import { Check, Info, TriangleAlert } from "lucide-react";
import { toDay } from "../domain/dates";
import { type Op, type Task, type Workbench, PRIORITIES } from "../domain/model";
import type { Trouble } from "../domain/store";
import { type Answer, entriesOf } from "../domain/view";
import type { Sync } from "../mygo";
import { Button, Menu } from "../ui/controls";
import { LEVEL_MARKS } from "../ui/marks";

/** 做不成就返回原因 */
export type Run = (op: Op) => string | undefined;
export type Open = (page: "project" | "task", id: string) => void;

export interface Notice {
  tell: string;
  /** 没做成的，没有可撤销的 */
  refused?: boolean;
  undo?: boolean;
  asTask?: Op;
  /** 标了高，前面还有别的：可以直接说先做它 */
  lead?: string;
  /** 在对话里说的，就在对话里回，页面上不再提示 */
  spoken?: boolean;
}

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

interface NoticeRun { onUndo: () => void; onAsTask: (op: Op) => void; onLead: (id: string) => void }

export function NoticeActions({ notice, onUndo, onAsTask, onLead }: { notice: Notice } & NoticeRun) {
  const { asTask } = notice;
  return (
    <>
      {notice.undo && <Button tone="ghost" onClick={onUndo}>撤销</Button>}
      {asTask && <Button tone="ghost" onClick={() => onAsTask(asTask)}>改为任务</Button>}
      {notice.lead && <Button tone="ghost" onClick={() => onLead(notice.lead!)}>先做这件</Button>}
    </>
  );
}

/** 刚做的事的回应，在顶栏下面，滚到哪都看得到。外框一直在，读屏才念得出后来写进去的字 */
export function NoticeLine({ notice, ...actions }: { notice?: Notice } & NoticeRun) {
  return (
    <div className="notice-place" role="status">
      {notice && (
        <div key={notice.tell} className="notice">
          {notice.refused ? <Info size={16} /> : <Check size={16} />}
          <span title={notice.tell}>{notice.tell}</span>
          <NoticeActions notice={notice} {...actions} />
        </div>
      )}
    </div>
  );
}

/** 没存上。一直留着，直到存上或重新载入。onLeave 表示人要退出，被这个拦下了 */
export function TroubleLine({ trouble, onRetry, onLeave }: { trouble: Trouble; onRetry: () => void; onLeave?: () => void }) {
  const stale = trouble === "conflict";
  return (
    <div className="trouble" role="alert">
      <TriangleAlert size={16} />
      <span>{stale ? "数据在别处改过，刚才的改动没有保存" : onLeave ? `退出会丢掉刚才的改动：${trouble.why}` : `没有保存：${trouble.why}`}</span>
      <Button onClick={stale ? () => location.reload() : onRetry}>{stale ? "重新载入" : "重试"}</Button>
      {onLeave && !stale && <Button tone="ghost" onClick={onLeave}>仍要退出</Button>}
    </div>
  );
}

/** 同步停了：两台都改过，或者好一阵没同步成。不处理就一直不同步，所以一直留着 */
export function SyncLine({ sync, onOpen }: { sync: Sync; onOpen: () => void }) {
  return (
    <div className="trouble" role="alert">
      <TriangleAlert size={16} />
      <span>{sync.state === "split" ? `同步停了：这台和 ${sync.from} 都改过` : `一直没同步成：${sync.why}`}</span>
      <Button onClick={onOpen}>{sync.state === "split" ? "选一份" : "去看看"}</Button>
    </div>
  );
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
