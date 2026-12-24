import { ArrowUpToLine, BookOpen, CircleStop, Ellipsis, FolderInput, Plus } from "lucide-react";
import { type ReactNode, useEffect, useRef, useState } from "react";
import { dayText, toDay } from "../domain/dates";
import { type Kind, KINDS, STATES, type State, stateOf } from "../domain/lifecycle";
import { type Op, type Priority, type Project, type Task, type Workbench, activityOf, isEnded, tasksOf, underwayOf } from "../domain/model";
import { areasOf, backAnswers, candidatesOf, deadline, entriesOf, isFront, lineOf, reasonOf, reasons, reviewDay, sinceOf, spacesOf, waitAsk } from "../domain/view";
import { Button, IconButton, Menu, type MenuItem, Select } from "../ui/controls";
import { DotField } from "../ui/DotField";
import { Editable } from "../ui/Editable";
import { composing } from "../ui/keys";
import { Links } from "../ui/Links";
import { STATE_MARKS } from "../ui/marks";
import { MAX_MEMO } from "../domain/memo";
import { Memo } from "../ui/Memo";
import { type Open, type Run, Answers, Entries, LEVELS, Level, Orb } from "./shared";

const MARK: Record<State, (typeof STATE_MARKS)["open"]> = { build: STATE_MARKS.open, iterate: STATE_MARKS.open, care: STATE_MARKS.waiting, paused: STATE_MARKS.candidate, completed: STATE_MARKS.done, dropped: STATE_MARKS.dropped };

export function ProjectView({ wb, p, now, run, open, onSay, onMindset }: { wb: Workbench; p: Project; now: Date; run: Run; open: Open; onSay: () => void; onMindset: () => void }) {
  const [said, setSaid] = useState(false);
  const [stopping, setStopping] = useState(false);
  const today = toDay(now);
  const state = stateOf(p.kind, p.state);
  const activity = activityOf(wb, p);
  const ended = isEnded(p);
  /** 暂停时下一步也停着：先问恢复到哪个，它列在下面 */
  const held = activity === "paused";
  const underway = underwayOf(wb, p.id, today);
  const next = held ? undefined : underway[0];
  const ask = lineOf(wb, p, now)?.ask;
  const waiting = tasksOf(wb, p.id).filter((t) => t.state === "waiting").sort((a, b) => a.wait!.until.localeCompare(b.wait!.until));
  const candidates = candidatesOf(wb, p.id);
  const done = tasksOf(wb, p.id).filter((t) => t.state === "done").sort((a, b) => b.closedAt!.localeCompare(a.closedAt!));
  const areas = areasOf(wb, p.spaceId);
  const edit = (patch: Extract<Op, { do: "edit-project" }>["patch"]) => run({ do: "edit-project", id: p.id, patch });

  const title = ask ? ask.say
    : next ? `先${next.say.replace(/^先/, "")}。`
    : held ? "已暂停。"
    : ended ? `项目已${state.name}。`
    : waiting[0] ? `等待${waiting[0].wait!.on}，${dayText(waiting[0].wait!.until, now)}回访。`
    : `维护中，${dayText(reviewDay(p)!, now)}回访。`;
  // 手上不止一件时，说清这件凭什么在前
  const note = ask ? ask.note : held || ended ? "接着做的话，换到哪个？" : next && reasons(reasonOf(wb, next, underway, today), next, now);
  /** 上面已经写着的那件不再列一遍 */
  const also = ask || held ? underway : underway.slice(1);

  const menu: MenuItem[] = ended ? [] : [
    ...(next && !ask && !isFront(wb, next, now) ? [{ label: "先做这件", icon: ArrowUpToLine, onSelect: () => run({ do: "lead", id: next.id }) }] : []),
    ...spacesOf(wb).filter((s) => s.id !== p.spaceId).map((s) => ({ label: `移到${s.name}空间`, icon: FolderInput, onSelect: () => run({ do: "move-space", id: p.id, spaceId: s.id }) })),
    ...(p.stop ? [] : [{ label: "设定停止条件", icon: CircleStop, onSelect: () => setStopping(true) }]),
  ];

  const cols: [id: string, name: string, density: number, body: ReactNode][] = [
    ["done", done.length ? `做完了 ${done.length} 件` : "做完了", 1, <Tasks tasks={done} most={3} none="还没有" now={now} open={open} />],
    ["doing", "现在", held || ended ? 0.12 : 1, (
      <>
        <h3 key={title}>{next && !ask ? <button type="button" className="pick" onClick={() => open("task", next.id)}>{title}</button> : title}</h3>
        {note && <p key={note} className="hero-note">{note}</p>}
        <div className="answers">
          {ask ? <Answers answers={ask.answers} run={run} primary onSay={onSay} />
            : next ? (
              <>
                <Button tone="primary" digit={1} onClick={() => run({ do: "finish", id: next.id })}>完成</Button>
                <Button digit={2} onClick={() => run({ do: "defer", id: next.id })}>放回候选</Button>
              </>
            )
            : held || ended ? <Answers answers={backAnswers(p)} run={run} digits />
            : waiting[0] && <Answers answers={waitAsk(waiting[0]).answers} run={run} digits />}
        </div>
        {also.length > 0 && <div className="also"><h2>{ask || held ? "手上的" : "同时在做"}</h2><Tasks tasks={also} most={3} now={now} open={open} /></div>}
      </>
    )],
    ["waiting", "在等", 0.5, <Tasks tasks={waiting} most={4} none="没有在等的" now={now} open={open} />],
    ["later", "接下来", 0.2, (
      <>
        <Tasks tasks={candidates} most={5} none={ended ? "没有" : undefined} now={now} open={open} />
        {!ended && <AddTask onAdd={(say) => run({ do: "task", spaceId: p.spaceId, projectId: p.id, draft: { say }, later: true })} />}
      </>
    )],
  ];

  return (
    <section className="scene" data-layout="project">
      <DotField />
      <div className="project-head" data-clear="40" data-band data-up>
        <div className="project-name">
          <h1><Editable label="项目名称" value={p.name} hint="写个名字" max={24} onSave={(name) => name && edit({ name })} /></h1>
          {menu.length > 0 && (
            <Menu items={menu}>
              {(toggle, on) => <IconButton label="更多操作" icon={Ellipsis} aria-haspopup="menu" aria-expanded={on} onClick={toggle} />}
            </Menu>
          )}
        </div>
        <Editable label="目标" value={p.goal} hint="写一句目标" onSave={(goal) => edit({ goal: goal || undefined })} />
        <div className="chips">
          <Select label="状态" hot="s" digits={1} value={p.state} items={STATES[p.kind].map((s) => [s.id, s.name, MARK[s.id]] as const)} onPick={(to: State) => run({ do: "set-state", id: p.id, state: to })} />
          <Select label="优先级" hot="p" digits={0} value={p.priority ?? "none"} shown={p.priority ? undefined : "优先级"} items={LEVELS} onPick={(v: Priority | "none") => edit({ priority: v === "none" ? undefined : v })} />
          {areas.length > 0 && <Select label="领域" value={p.areaId ?? ""} shown={p.areaId ? undefined : "领域"} items={[["", "无"], ...areas.map((a) => [a.id, a.name] as const)]} onPick={(id) => edit({ areaId: id || undefined })} />}
          <Select label="类型" value={p.kind} items={Object.entries(KINDS) as [Kind, string][]} onPick={(kind) => edit({ kind })} />
          <small className="since">{sinceOf(p, now)}</small>
          <IconButton label="Mindset：各状态是什么样子" icon={BookOpen} onClick={onMindset} />
        </div>
        <Links links={p.links ?? []} onSave={(links) => edit({ links })} />
      </div>

      <div className="cols">
        {cols.map(([id, name, density, body]) => (
          <section key={id} data-col={id}>
            <span className="col-orb"><Orb id={id} density={density} current={id === "doing" && !held && !ended} linked /></span>
            <div data-clear="16"><h2>{name}</h2>{body}</div>
          </section>
        ))}
      </div>

      <div className="project-foot" data-clear="20" data-band>
        <section>
          <h2>说明</h2>
          <Memo label="说明" max={MAX_MEMO} value={p.memo} hint="写点背景、约定、别忘了的事" onSave={(memo) => edit({ memo })} />
        </section>
        {(p.stop || stopping) && (
          <section>
            <h2>停止条件</h2>
            <Editable label="停止条件" value={p.stop} hint="到什么程度就停" start={!p.stop} onSave={(stop) => edit({ stop: stop || undefined })} />
          </section>
        )}
        {entriesOf(wb, p.id).length > 0 && (
          <div className="said">
            <Button tone="ghost" widest="收起原话" aria-expanded={said} onClick={() => setSaid(!said)}>{said ? "收起原话" : "看原话"}</Button>
            {said && <Entries wb={wb} id={p.id} />}
          </div>
        )}
      </div>
    </section>
  );
}

function Tasks({ tasks, most, none, now, open }: { tasks: Task[]; most: number; /** 一件也没有时写什么 */ none?: string; now: Date; open: Open }) {
  const [all, setAll] = useState(false);
  const list = useRef<HTMLUListElement>(null);
  if (!tasks.length) return none ? <p className="aside">{none}</p> : null;
  // 只多出一件，就不用点开
  const shown = all || tasks.length <= most + 1 ? tasks : tasks.slice(0, most);
  return (
    <ul className="tasks" ref={list}>
      {shown.map((t) => (
        <li key={t.id}>
          <button type="button" className="pick" onClick={() => open("task", t.id)}>{t.say}{t.state !== "done" && <Level task={t} />}</button>
          {t.state === "waiting" ? <small>{t.wait!.on}，{dayText(t.wait!.until, now)}回访</small> : t.state !== "done" && t.when && <small>{deadline(t, now)}</small>}
        </li>
      ))}
      {tasks.length > shown.length && (
        <li><button type="button" className="pick hint" onClick={() => { setAll(true); requestAnimationFrame(() => list.current?.children[most]?.querySelector("button")?.focus({ preventScroll: true })); }}>还有 {tasks.length - shown.length} 件</button></li>
      )}
    </ul>
  );
}

/** 想到一件就记一件，回车接着写下一件 */
function AddTask({ onAdd }: { onAdd: (say: string) => string | undefined }) {
  const [on, setOn] = useState(false);
  const button = useRef<HTMLButtonElement>(null);
  const back = useRef(false);
  useEffect(() => {
    if (!on && back.current) button.current?.focus();
    back.current = false;
  }, [on]);
  if (!on) return <button ref={button} type="button" className="pick hint add-task" onClick={() => setOn(true)}><Plus size={14} />加一件</button>;
  const add = (el: HTMLInputElement) => {
    const say = el.value.trim();
    if (say && onAdd(say) === undefined) el.value = "";
  };
  return (
    <input
      autoFocus
      className="add-task"
      aria-label="加一件接下来要做的"
      placeholder="写一件，回车加上"
      maxLength={200}
      onBlur={(e) => { add(e.currentTarget); setOn(false); }}
      onKeyDown={(e) => {
        if (composing(e.nativeEvent)) return;
        if (e.key === "Enter") {
          e.preventDefault();
          if (e.currentTarget.value.trim()) return add(e.currentTarget);
          back.current = true;
          setOn(false);
        }
        if (e.key === "Escape") {
          e.stopPropagation();
          e.currentTarget.value = "";
          back.current = true;
          setOn(false);
        }
      }}
    />
  );
}
