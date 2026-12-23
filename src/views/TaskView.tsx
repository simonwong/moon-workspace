import { Ban, Ellipsis, FolderInput, FolderMinus, Hourglass } from "lucide-react";
import { type ReactNode, useState } from "react";
import { dayText, toDay } from "../domain/dates";
import { type Task, type Priority, type Workbench, isEnded, isLive, nextOf } from "../domain/model";
import { deadline, entriesOf, homeOf, spacesOf } from "../domain/view";
import { Button, IconButton, Menu, type MenuItem } from "../ui/controls";
import { DotField } from "../ui/DotField";
import { Editable } from "../ui/Editable";
import { Segmented } from "../ui/Segmented";
import { type Open, type Run, Entries, Orb } from "./shared";

const LEVELS: { id: Priority | "normal"; name: string }[] = [{ id: "high", name: "高" }, { id: "normal", name: "中" }, { id: "low", name: "低" }];
const STATE = { candidate: "候选任务", proposed: "提议", open: "进行中", waiting: "等待中", done: "已完成", declined: "未采纳", dropped: "已放弃" };

export function TaskView({ wb, t, now, notice, run, open }: { wb: Workbench; t: Task; now: Date; notice: ReactNode; run: Run; open: Open }) {
  const [said, setSaid] = useState(false);
  const p = t.projectId ? wb.projects[t.projectId] : undefined;
  const live = isLive(t);
  const due = live ? deadline(t, now) : "";
  const homes = Object.values(wb.projects).filter((x) => x.spaceId === t.spaceId && x.id !== t.projectId && !isEnded(x));
  const menu: MenuItem[] = [
    ...(t.state !== "waiting" ? [{ label: "转为等待，一周后回访", icon: Hourglass, onSelect: () => run({ do: "wait", id: t.id, on: "对方", days: 7 }) }] : []),
    ...homes.map((x) => ({ label: `归入 ${x.name}`, icon: FolderInput, onSelect: () => run({ do: "assign", id: t.id, projectId: x.id }) })),
    ...(p ? [{ label: "改为独立任务", icon: FolderMinus, onSelect: () => run({ do: "assign", id: t.id }) }] : []),
    ...(!p ? spacesOf(wb).filter((s) => s.id !== t.spaceId).map((s) => ({ label: `移到${s.name}空间`, icon: FolderInput, onSelect: () => run({ do: "move-space", id: t.id, spaceId: s.id }) })) : []),
    { label: "放弃", icon: Ban, risk: true, onSelect: () => run({ do: "drop-task", id: t.id }) },
  ];
  return (
    <section className="scene" data-layout="task">
      <DotField />
      <Orb id={t.id} density={live ? 0.3 : 0.06} current={t.state === "open" && (p ? nextOf(wb, p.id, toDay(now)) : homeOf(wb, wb.spaces[t.spaceId]!, now).hero?.task)?.id === t.id} className="sky" />
      <div className="task" data-clear="24" data-band>
        {notice}
        <p className="source">
          {p ? <button type="button" className="pick" onClick={() => open("project", p.id)}>{p.name}</button> : "独立任务"}
          {STATE[t.state] && <span>{STATE[t.state]}</span>}
        </p>
        <h1>{live ? <Editable label="任务" value={t.say} hint="写一句任务" onSave={(say) => say && run({ do: "edit-task", id: t.id, patch: { say } })} /> : t.say}</h1>
        <dl>
          <dt>完成标准</dt>
          <dd>{live ? <Editable label="完成标准" value={t.done} hint="写一句怎样算完成" onSave={(done) => run({ do: "edit-task", id: t.id, patch: { done: done || undefined } })} /> : (t.done ?? "没有写")}</dd>
          {live && (
            <>
              <dt>优先级</dt>
              <dd>
                <Segmented
                  label="优先级"
                  items={LEVELS}
                  value={t.priority ?? "normal"}
                  onPick={(v) => v !== (t.priority ?? "normal") && run({ do: "edit-task", id: t.id, patch: { priority: v === "normal" ? undefined : v } })}
                />
              </dd>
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
          {due && (<><dt>日期</dt><dd>{due}</dd></>)}
          {t.wait && (<><dt>等待</dt><dd>{`${t.wait.on}，${dayText(t.wait.until)}回访`}</dd></>)}
          {t.closedAt && (<><dt>{t.state === "done" ? "完成于" : "结束于"}</dt><dd>{dayText(toDay(new Date(t.closedAt)))}</dd></>)}
        </dl>
        <div className="answers">
          {t.state === "open" && (
            <>
              <Button tone="primary" onClick={() => run({ do: "finish", id: t.id })}>完成</Button>
              <Button onClick={() => run({ do: "defer", id: t.id })}>放回候选</Button>
            </>
          )}
          {t.state === "candidate" && (
            <>
              <Button tone="primary" onClick={() => run({ do: "accept", id: t.id })}>开始</Button>
              <Button onClick={() => run({ do: "finish", id: t.id })}>已完成</Button>
            </>
          )}
          {t.state === "proposed" && (
            <>
              <Button tone="primary" onClick={() => run({ do: "accept", id: t.id })}>采纳</Button>
              <Button onClick={() => run({ do: "decline", id: t.id })}>换一件</Button>
            </>
          )}
          {t.state === "waiting" && (
            <>
              <Button tone="primary" onClick={() => run({ do: "arrived", id: t.id })}>有结果，继续</Button>
              <Button onClick={() => run({ do: "finish", id: t.id })}>已完成</Button>
            </>
          )}
          {!live && !(p && isEnded(p)) && <Button onClick={() => run({ do: "reopen", id: t.id })}>恢复</Button>}
          {entriesOf(wb, t.id).length > 0 && <Button tone="ghost" widest="收起原话" aria-expanded={said} onClick={() => setSaid(!said)}>{said ? "收起原话" : "看原话"}</Button>}
          {live && (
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
