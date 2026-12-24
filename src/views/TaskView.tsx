import { ArrowUpToLine, Ellipsis, FolderInput, FolderMinus } from "lucide-react";
import { useState } from "react";
import { dayText, daysBetween, parseWhen, toDay } from "../domain/dates";
import { KINDS } from "../domain/lifecycle";
import { type Op, type Priority, type Project, type Task, type TaskState, type Workbench, isEnded, isLive, nextOf } from "../domain/model";
import { deadline, entriesOf, homeOf, isFolded, isFront, quietDays, skipLabel, spacesOf } from "../domain/view";
import { Button, IconButton, Menu, type MenuItem, Select } from "../ui/controls";
import { DotField } from "../ui/DotField";
import { Editable } from "../ui/Editable";
import { STATE_MARKS } from "../ui/marks";
import { Segmented } from "../ui/Segmented";
import { type Open, type Run, Entries, LEVELS, Orb } from "./shared";

const STATE: Record<TaskState, string> = { candidate: "候选", proposed: "提议", open: "进行中", waiting: "等待中", done: "已完成", declined: "已跳过", dropped: "已放弃" };
const state = (id: TaskState) => [id, STATE[id], STATE_MARKS[id]] as const;
/** 选了另一个状态，等于做哪件事。等待先写“对方”、一周后回访，下面都能改 */
const toState = (t: Task, to: TaskState): Op =>
  !isLive(t) ? { do: "reopen", id: t.id, to: to === "open" ? "open" : "candidate" }
  : to === "candidate" ? { do: "defer", id: t.id }
  : to === "open" ? { do: t.state === "waiting" ? "arrived" : "accept", id: t.id }
  : to === "waiting" ? { do: "wait", id: t.id, on: "对方", days: 7 }
  : { do: to === "done" ? "finish" : "drop-task", id: t.id };

const DAY_HINT = "可以写“周五前”“8 月 3 日”“3 天后”";

export function TaskView({ wb, t, now, run, open }: { wb: Workbench; t: Task; now: Date; run: Run; open: Open }) {
  const [said, setSaid] = useState(false);
  const p = t.projectId ? wb.projects[t.projectId] : undefined;
  const live = isLive(t);
  const due = live ? deadline(t, now) : "";
  const homes = Object.values(wb.projects).filter((x) => x.spaceId === t.spaceId && x.id !== t.projectId && !isEnded(x));
  /** 同名的项目，带上领域或类型才分得清 */
  const nameOf = (x: Project) => (homes.some((y) => y !== x && y.name === x.name) ? `${x.name}（${wb.areas[x.areaId ?? ""]?.name ?? KINDS[x.kind]}）` : x.name);
  const folded = isFolded(wb, t, now);
  const readable = (v: string) => (v && !parseWhen(v, now) ? `没看懂这个日子，${DAY_HINT}` : undefined);
  const ahead = (v: string) => (!v ? "写一个回访的日子" : readable(v) ?? (parseWhen(v, now)!.when.to > toDay(now) ? undefined : "回访的日子要在今天以后"));
  const wait = (on: string, until: string) => run({ do: "wait", id: t.id, on, days: Math.max(0, daysBetween(toDay(now), until)) });
  /** 提议、已跳过不能选回去，只在正是它时列出来 */
  const states = live
    ? [...(t.state === "proposed" ? [state("proposed")] : []), ...(["candidate", "open", "waiting", "done", "dropped"] as const).map(state)]
    : [...(["candidate", "open"] as const).map(state), state(t.state)];
  const menu: MenuItem[] = [
    ...(t.state === "open" && !isFront(wb, t, now) ? [{ label: "先做这件", icon: ArrowUpToLine, onSelect: () => run({ do: "lead", id: t.id }) }] : []),
    ...homes.map((x) => ({ label: `归入 ${nameOf(x)}`, icon: FolderInput, onSelect: () => run({ do: "assign", id: t.id, projectId: x.id }) })),
    ...(p ? [{ label: "改为独立任务", icon: FolderMinus, onSelect: () => run({ do: "assign", id: t.id }) }] : []),
    ...(!p ? spacesOf(wb).filter((s) => s.id !== t.spaceId).map((s) => ({ label: `移到${s.name}空间`, icon: FolderInput, onSelect: () => run({ do: "move-space", id: t.id, spaceId: s.id }) })) : []),
  ];
  return (
    <section className="scene" data-layout="task">
      <DotField />
      <Orb id={t.id} density={live ? 0.3 : 0.06} current={t.state === "open" && (p ? nextOf(wb, p.id, toDay(now)) : homeOf(wb, wb.spaces[t.spaceId]!, now).hero?.task)?.id === t.id} className="sky" />
      <div className="task" data-clear="24" data-band>
        <p className="source">
          {p ? <button type="button" className="pick" onClick={() => open("project", p.id)}>{p.name}</button> : "独立任务"}
          {folded && <span>已收起，{quietDays(wb, t, now)} 天没动静</span>}
        </p>
        <h1>{live ? <Editable label="任务" value={t.say} hint="写一句任务" onSave={(say) => say && run({ do: "edit-task", id: t.id, patch: { say } })} /> : t.say}</h1>
        <dl>
          <dt>状态</dt>
          <dd>{p && isEnded(p) ? STATE[t.state] : <Select label="状态" hot="s" digits={t.state === "proposed" ? 0 : 1} items={states} value={t.state} onPick={(to) => run(toState(t, to))} />}</dd>
          {live && (
            <>
              <dt>优先级</dt>
              <dd><Select label="优先级" hot="p" digits={0} items={LEVELS} value={t.priority ?? "none"} onPick={(v: Priority | "none") => run({ do: "edit-task", id: t.id, patch: { priority: v === "none" ? undefined : v } })} /></dd>
            </>
          )}
          <dt>完成标准</dt>
          <dd>{live ? <Editable label="完成标准" value={t.done} hint="写一句怎样算完成" onSave={(done) => run({ do: "edit-task", id: t.id, patch: { done: done || undefined } })} /> : (t.done ?? "没有写")}</dd>
          {(live || t.then) && (
            <>
              <dt>做完以后</dt>
              <dd>{live ? <Editable label="做完以后" value={t.then} hint="接着做什么" max={200} onSave={(then) => run({ do: "edit-task", id: t.id, patch: { then: then || undefined } })} /> : t.then}</dd>
            </>
          )}
          <dt>执行者</dt>
          <dd>
            {live ? (
              <Segmented
                label="执行者"
                items={[{ id: "me", name: "我" }, { id: "ai", name: "AI" }]}
                value={t.owner}
                onPick={(owner) => t.owner !== owner && run({ do: "edit-task", id: t.id, patch: { owner } })}
              />
            ) : t.owner === "me" ? "我" : "AI"}
          </dd>
          {t.why && live && (<><dt>优先理由</dt><dd>{t.why}</dd></>)}
          {live && (
            <>
              <dt>日期</dt>
              <dd>
                <Editable
                  label="日期"
                  value={t.when && `${dayText(t.when.to, now)}${t.when.from === t.when.to ? "" : "前"}`}
                  shown={due}
                  hint="写一个日子"
                  check={readable}
                  onSave={(v) => run({ do: "edit-task", id: t.id, patch: { when: parseWhen(v, now)?.when } })}
                />
              </dd>
            </>
          )}
          {t.wait && (
            <>
              <dt>在等</dt>
              <dd><Editable label="在等" value={t.wait.on} hint="写一下在等谁" onSave={(on) => on && wait(on, t.wait!.until)} /></dd>
              <dt>回访</dt>
              <dd><Editable label="回访" value={dayText(t.wait.until, now)} hint="写一个日子" check={ahead} onSave={(v) => wait(t.wait!.on, parseWhen(v, now)!.when.to)} /></dd>
            </>
          )}
          {!live && t.closedAt && (<><dt>{t.state === "done" ? "完成于" : "结束于"}</dt><dd>{dayText(toDay(new Date(t.closedAt)))}</dd></>)}
        </dl>
        <div className="answers">
          {t.state === "open" && (
            <>
              {folded && <Button tone="primary" digit={1} onClick={() => run({ do: "keep", id: t.id })}>继续</Button>}
              <Button tone={folded ? "secondary" : "primary"} digit={folded ? 2 : 1} onClick={() => run({ do: "finish", id: t.id })}>完成</Button>
              <Button digit={folded ? 3 : 2} onClick={() => run({ do: "defer", id: t.id })}>放回候选</Button>
            </>
          )}
          {t.state === "candidate" && (
            <>
              <Button tone="primary" digit={1} onClick={() => run({ do: "accept", id: t.id })}>开始</Button>
              <Button digit={2} onClick={() => run({ do: "finish", id: t.id })}>已完成</Button>
            </>
          )}
          {t.state === "proposed" && (
            <>
              <Button tone="primary" digit={1} onClick={() => run({ do: "accept", id: t.id })}>采纳</Button>
              <Button digit={2} onClick={() => run({ do: "decline", id: t.id })}>{skipLabel(wb, t)}</Button>
            </>
          )}
          {t.state === "waiting" && (
            <>
              <Button tone="primary" digit={1} onClick={() => run({ do: "arrived", id: t.id })}>有结果，继续</Button>
              <Button digit={2} onClick={() => run({ do: "finish", id: t.id })}>已完成</Button>
            </>
          )}
          {!live && !(p && isEnded(p)) && <Button digit={1} onClick={() => run({ do: "reopen", id: t.id })}>恢复</Button>}
          {entriesOf(wb, t.id).length > 0 && <Button tone="ghost" widest="收起原话" aria-expanded={said} onClick={() => setSaid(!said)}>{said ? "收起原话" : "看原话"}</Button>}
          {live && menu.length > 0 && (
            <Menu items={menu} up>
              {(toggle, on) => <IconButton label="更多操作" icon={Ellipsis} aria-haspopup="menu" aria-expanded={on} onClick={toggle} />}
            </Menu>
          )}
        </div>
        {said && <Entries wb={wb} id={t.id} />}
      </div>
    </section>
  );
}
