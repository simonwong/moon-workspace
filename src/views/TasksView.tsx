import { ChevronDown, CircleMinus, CirclePause } from "lucide-react";
import { type CSSProperties, type ReactNode, useState } from "react";
import { dayText } from "../domain/dates";
import type { Space, Workbench } from "../domain/model";
import { type TaskGroup, deadline, taskGroups, todayOf } from "../domain/view";
import { KindMark, STATE_MARKS } from "../ui/marks";
import { type Open, Level } from "./shared";

const MARK: Record<TaskGroup["id"], ReactNode> = {
  open: <STATE_MARKS.open />,
  proposed: <STATE_MARKS.proposed />,
  waiting: <STATE_MARKS.waiting />,
  candidate: <STATE_MARKS.candidate />,
  folded: <CircleMinus size={16} strokeWidth={1.75} />,
  paused: <CirclePause size={16} strokeWidth={1.75} />,
};
/** 折起来的组，来回切还记得，退出应用就不留了 */
const shut = new Set<string>();

/** 没结束的任务，一件一行，按走到哪一步分组。不是待办清单：没有勾选框，做完要点进去 */
export function TasksView({ wb, space, now, open }: { wb: Workbench; space: Space; now: Date; open: Open }) {
  const [, redraw] = useState(0);
  const groups = taskGroups(wb, space, now);
  const [front] = todayOf(wb, space, now).first;
  return (
    <section className="scene" data-layout="tasks">
      <header className="page-head"><h1>全部任务</h1></header>
      {!groups.length && <p className="aside">没有要做的，也没有在等的。想到什么就跟右下角说。</p>}
      <div className="jobs">
        {groups.map((g, n) => {
          const key = `${space.id} ${g.id}`;
          const on = !shut.has(key);
          const flip = () => {
            if (on) shut.add(key);
            else shut.delete(key);
            redraw((x) => x + 1);
          };
          return (
            <section key={g.id} data-group={g.id} style={{ "--n": n } as CSSProperties}>
              <h2>
                <button type="button" className="band" aria-expanded={on} onClick={flip}>
                  <ChevronDown size={14} />{MARK[g.id]}<span>{g.name}</span><small>{g.tasks.length}</small>
                </button>
              </h2>
              {on && (
                <ul>
                  {g.tasks.map((t) => {
                    const p = t.projectId ? wb.projects[t.projectId] : undefined;
                    const facts = [t.state === "waiting" && `等${t.wait!.on}，${dayText(t.wait!.until, now)}回访`, deadline(t, now)].filter(Boolean).join(" · ");
                    return (
                      <li key={t.id}>
                        <button type="button" className="job" data-front={t === front || undefined} onClick={() => open("task", t.id)}>
                          <Level task={t} />
                          <span className="say" title={t.say}>{t.say}</span>
                          {facts && <small className="facts" title={facts}>{facts}</small>}
                          {p && <small className="tag" title={p.name}><KindMark of={p} /><span>{p.name}</span></small>}
                        </button>
                      </li>
                    );
                  })}
                </ul>
              )}
            </section>
          );
        })}
      </div>
    </section>
  );
}
