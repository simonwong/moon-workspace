import { ArrowDownToLine, ArrowUpToLine, Ban, Check, CircleDot, CircleStop, Ellipsis, FolderInput, Pause, Pencil, Play } from "lucide-react";
import { useRef, useState } from "react";
import { dayText, toDay } from "../domain/dates";
import { type Kind, KINDS, stageOf } from "../domain/lifecycle";
import { type Project, type Task, type Workbench, activityOf, isEnded, tasksOf, underwayOf } from "../domain/model";
import { type Answer, areasOf, candidatesOf, entriesOf, lineOf, pathOf, reviewDay, spacesOf, yearOf } from "../domain/view";
import { Button, IconButton, Menu, type MenuItem, Select } from "../ui/controls";
import { DotField } from "../ui/DotField";
import { Editable } from "../ui/Editable";
import { useSlideIn } from "../ui/motion";
import { Rename } from "../ui/Rename";
import { Segmented } from "../ui/Segmented";
import { YearDots } from "../ui/YearDots";
import { type Open, type Run, Answers, Entries, Level, Orb } from "./shared";

type View = "path" | "year";
const VIEWS: { id: View; name: string }[] = [{ id: "path", name: "生命周期" }, { id: "year", name: "近一年" }];
/** 记住上次看的那个，换项目、重开都沿用 */
const VIEW_KEY = "workbench-project-view";

export function ProjectView({ wb, p, now, run, open, onSay }: { wb: Workbench; p: Project; now: Date; run: Run; open: Open; onSay: () => void }) {
  const [said, setSaid] = useState(false);
  const [stopping, setStopping] = useState(false);
  const [renaming, setRenaming] = useState(false);
  const [view, setView] = useState<View>(() => (localStorage.getItem(VIEW_KEY) === "year" ? "year" : "path"));
  const stageRef = useRef<HTMLDivElement>(null);
  useSlideIn(stageRef, VIEWS.findIndex((v) => v.id === view));
  const pickView = (v: View) => {
    setView(v);
    localStorage.setItem(VIEW_KEY, v);
  };
  const stage = stageOf(p.kind, p.stage);
  const activity = activityOf(wb, p);
  /** 暂停时下一步也停着：先问要不要恢复，它列在下面 */
  const held = activity === "paused";
  const underway = underwayOf(wb, p.id, toDay(now));
  const next = held ? undefined : underway[0];
  const line = lineOf(wb, p, now);
  const ask = line?.ask;
  /** 标题已经写着的那件不再列一遍 */
  const rest = ask || held ? underway : underway.slice(1);
  const area = p.areaId && wb.areas[p.areaId]?.name;
  const entries = entriesOf(wb, p.id).length;
  const waiting = tasksOf(wb, p.id).filter((t) => t.state === "waiting");
  const candidates = candidatesOf(wb, p.id);
  const done = tasksOf(wb, p.id).filter((t) => t.state === "done").sort((a, b) => b.closedAt!.localeCompare(a.closedAt!));
  const events: Answer[] = stage.moves.map((m) => ({ label: m.label, op: { do: "happen", id: p.id, on: m.on } }));
  const review = reviewDay(p);
  const areas = areasOf(wb, p.spaceId);

  const title = ask
    ? ask.say
    : next
      ? `先${next.say.replace(/^先/, "")}。`
      : activity === "paused"
        ? "已暂停。"
        : activity === "ended"
          ? `项目已${stage.name}。`
          : stage.id === "care"
            ? `维护中，${dayText(review!)}回访。`
            : `等待${stage.waits ? stage.waits.on : waiting[0]!.wait!.on}，${dayText(stage.waits ? review! : waiting[0]!.wait!.until)}回访。`;

  /** 只是在等，那些结果直接做成按钮 */
  const eventful = !ask && !next && !held && !isEnded(p) && !!stage.waits;

  const menu: MenuItem[] = isEnded(p)
    ? []
    : [
        // 已经是按钮的不再列一遍
        ...(ask?.answers.some((a) => a.op.do === "happen") || eventful ? [] : events.filter((e) => e.op.do === "happen" && e.op.on !== "drop").map((e) => ({ label: e.label, icon: CircleDot, onSelect: () => run(e.op) }))),
        { label: "改名", icon: Pencil, onSelect: () => setRenaming(true) },
        { label: "排到最前", icon: ArrowUpToLine, onSelect: () => run({ do: "rank", id: p.id, where: "first" }) },
        { label: "排到最后", icon: ArrowDownToLine, onSelect: () => run({ do: "rank", id: p.id, where: "last" }) },
        ...spacesOf(wb).filter((s) => s.id !== p.spaceId).map((s) => ({ label: `移到${s.name}空间`, icon: FolderInput, onSelect: () => run({ do: "move-space", id: p.id, spaceId: s.id }) })),
        ...(p.stop ? [] : [{ label: "设定停止条件", icon: CircleStop, onSelect: () => setStopping(true) }]),
        p.paused
          ? { label: "恢复", icon: Play, onSelect: () => run({ do: "resume", id: p.id }) }
          : { label: "暂停", icon: Pause, onSelect: () => run({ do: "pause", id: p.id }) },
        { label: "完结", icon: Check, onSelect: () => run({ do: "end", id: p.id, how: "completed" }) },
        { label: "终止", icon: Ban, risk: true, onSelect: () => run({ do: "end", id: p.id, how: "dropped" }) },
      ];

  return (
    <section className="scene" data-layout="project">
      <DotField />
      <div className="project-head" data-clear="40" data-band data-up>
        {renaming ? (
          <Rename className="source rename-project" name={p.name} label="项目名称" max={24} onSave={(name) => run({ do: "edit-project", id: p.id, patch: { name } })} onDone={() => setRenaming(false)} />
        ) : (
          <p className="source">{area ? `${area} · ${p.name}` : p.name}{next && !ask && <Level task={next} />}</p>
        )}
        <h1 key={title}>{next && !ask ? <button type="button" className="pick" onClick={() => open("task", next.id)}>{title}</button> : title}</h1>
        {ask?.note && <p key={ask.note} className="hero-note">{ask.note}</p>}
        <div className="project-bar">
          <div className="answers">
            {ask ? (
              <Answers answers={ask.answers} run={run} primary onSay={onSay} />
            ) : next ? (
              <>
                <Button tone="primary" digit={1} onClick={() => run({ do: "finish", id: next.id })}>完成</Button>
                <Button digit={2} onClick={() => run({ do: "defer", id: next.id })}>放回候选</Button>
              </>
            ) : activity === "paused" ? (
              <Button tone="primary" digit={1} onClick={() => run({ do: "resume", id: p.id })}>恢复</Button>
            ) : activity === "ended" ? (
              <Button digit={1} onClick={() => run({ do: "reopen", id: p.id })}>重新开始</Button>
            ) : eventful ? (
              <Answers answers={events} run={run} digits />
            ) : null}
            {entries > 0 && <Button tone="ghost" widest="收起原话" aria-expanded={said} onClick={() => setSaid(!said)}>{said ? "收起原话" : "看原话"}</Button>}
            {menu.length > 0 && (
              <Menu items={menu}>
                {(toggle, on) => <IconButton label="更多操作" icon={Ellipsis} aria-haspopup="menu" aria-expanded={on} onClick={toggle} />}
              </Menu>
            )}
          </div>
          <Segmented label="视图" items={VIEWS} value={view} onPick={pickView} />
        </div>
        {said && <Entries wb={wb} id={p.id} />}
      </div>

      <div className="view" ref={stageRef}>
        {view === "path" ? (
          <ol className="path" aria-label="生命周期">
            {pathOf(p).map((m) => (
              <li key={m.stage.id} aria-current={m.state === "now" ? "step" : undefined}>
                <span className="path-orb">
                  <Orb id={m.stage.id} density={m.state === "past" ? 1 : m.state === "now" ? 1 : 0.2} current={m.state === "now" && !m.stage.end && !held} linked={m.state !== "ahead"} />
                </span>
                <div data-clear="20" data-band data-down>
                  {m.state === "now" || m.stage.end || isEnded(p) ? (
                    <strong>{m.stage.name}</strong>
                  ) : (
                    <button type="button" className="pick" title="更正为这个阶段" onClick={() => run({ do: "set-stage", id: p.id, stage: m.stage.id })}>{m.stage.name}</button>
                  )}
                  {/* 放不下时只在逗号后面换行 */}
                  <small>{m.note.split(/(?<=，)/).map((part) => <span key={part}>{part}</span>)}</small>
                </div>
              </li>
            ))}
          </ol>
        ) : (
          <div data-clear="20" data-band>
            <YearDots weeks={yearOf(wb, p, now)} commits={p.commits} />
          </div>
        )}
      </div>

      <div className="below" data-clear="20" data-band>
        <div className="facts">
          <section>
            <h2>目标</h2>
            <Editable label="目标" value={p.goal} hint="写一句目标" onSave={(goal) => run({ do: "edit-project", id: p.id, patch: { goal: goal || undefined } })} />
            {(p.stop || stopping) && (
              <>
                <h2>停止条件</h2>
                <Editable label="停止条件" value={p.stop} hint="到什么程度就停" start={!p.stop} onSave={(stop) => run({ do: "edit-project", id: p.id, patch: { stop: stop || undefined } })} />
              </>
            )}
            <div className="traits">
              <Select up named label="类型" value={p.kind} items={Object.entries(KINDS) as [Kind, string][]} onPick={(kind) => run({ do: "edit-project", id: p.id, patch: { kind } })} />
              {areas.length > 0 && (
                <Select up named label="领域" value={p.areaId ?? ""} items={[["", "无"], ...areas.map((a) => [a.id, a.name] as const)]} onPick={(id) => run({ do: "edit-project", id: p.id, patch: { areaId: id || undefined } })} />
              )}
            </div>
          </section>
          <section>
            {rest.length > 0 && <TaskList title={rest.length < underway.length ? "同时进行" : "进行中"} tasks={rest} open={open} />}
            {waiting.length > 0 && <TaskList title="等待中" tasks={waiting} open={open} />}
            <TaskList title="候选任务" tasks={candidates} open={open} />
          </section>
          <section>
            <TaskList title="最近完成" tasks={done.slice(0, 4)} open={open} />
          </section>
        </div>
      </div>
    </section>
  );
}

function TaskList({ title, tasks, open }: { title: string; tasks: Task[]; open: Open }) {
  return (
    <>
      <h2>{title}</h2>
      {tasks.length ? (
        <ul>
          {tasks.map((t) => (
            <li key={t.id}><button type="button" className="pick" onClick={() => open("task", t.id)}>{t.say}</button><Level task={t} /></li>
          ))}
        </ul>
      ) : (
        <p className="aside">没有</p>
      )}
    </>
  );
}
