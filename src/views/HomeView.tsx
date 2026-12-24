import { ChevronRight } from "lucide-react";
import { Fragment, useLayoutEffect, useState } from "react";
import type { Project, Space, Task, Workbench } from "../domain/model";
import { daysBetween, greet, toDay } from "../domain/dates";
import { type Line, type Mood, deadline, tipOf, todayOf } from "../domain/view";
import type { Planner } from "../usePlan";
import { Button } from "../ui/controls";
import { DotField } from "../ui/DotField";
import { type Open, type Run, Answers, Orb } from "./shared";

/** 月亮亮几成：没事是新月，越忙越圆 */
const PHASE: Record<Mood, number> = { 0: 0, 1: 0.22, 2: 0.5, 3: 0.78, 4: 1 };

export function HomeView({ wb, space, now, name, run, open, planner, onFail, onAll, onSay }: { wb: Workbench; space: Space; now: Date; /** 怎么称呼你，不知道就是空的 */ name: string; run: Run; open: Open; planner: Planner; onFail: (why: string) => void; onAll: () => void; onSay: (projectId?: string) => void }) {
  const { mood, line, ask, first, forced, why, then, spare, asks, more: left } = todayOf(wb, space, now);
  const [cells, setCells] = useState(Infinity);
  const [cut, setCut] = useState(0);
  const more = left + Math.max(0, asks.length - cells) + cut;
  const today = toDay(now);
  const [head] = first;
  const go = (l: Line) => (l.project ? open("project", l.project.id) : open("task", l.id));
  /** 一句话里同一个项目只提一次名字 */
  const told = new Set<string>();
  const thing = (t: Task) => {
    const p = t.projectId && !told.has(t.projectId) ? wb.projects[t.projectId] : undefined;
    if (p) told.add(p.id);
    const tip = [tipOf(wb, t, today), deadline(t, now)].filter(Boolean).join("。");
    // 第一件的日子写在它后面那句里；今天到期的，话里已经说了今天得做
    const day = t !== head && t.when && daysBetween(today, t.when.to) === 1 ? deadline(t, now) : "";
    return <Thing key={t.id} task={t} tip={t === head ? "" : tip} day={day} from={p} open={open} />;
  };
  return (
    <section className="scene" data-layout="home">
      <Fit onFit={(n, out) => { setCells(n); setCut(out); }} />
      <DotField />
      <Orb id="today" density={1} phase={PHASE[mood]} current className="sky" />
      <div className="words" data-clear="80" data-up>
        <h1>{greet(now)}，{name && `${name}，`}</h1>
        <p className="mood">{line}</p>
        {ask && (
          <p className="advice">先定一件事：<Word className="thing" title={ask.ask!.say} onPick={() => go(ask)}>{clip(ask.ask!.say, LONGEST.why)}</Word></p>
        )}
        {head && (
          <p className="advice">
            建议{/^(先|今天|继续)/.test(head.say) ? "" : "先"}{thing(head)}{why && `，${clip(why, LONGEST.why)}`}{/[。！？!?…]$/.test(why) ? "" : "。"}
            {first.length > 1 && <>{first.slice(1).map((t, i) => <Fragment key={t.id}>{i > 0 && "、"}{thing(t)}</Fragment>)}{forced ? "今天也得做" : "可以一起做"}。</>}
          </p>
        )}
        {ask?.ask!.note && <p key={ask.ask!.note} className="hero-note clamp" title={ask.ask!.note}>{ask.ask!.note}</p>}
        {ask && <div className="answers"><Answers answers={ask.ask!.answers} run={run} primary onSay={() => onSay(ask.project?.id)} /></div>}
        {then.length > 0 && <p className="advice">做完再接着{then.map((t, i) => <span key={t.id} data-more>{i > 0 && "、"}{thing(t)}</span>)}。</p>}
        {spare.length > 0 && <p className="advice">有时间还可以{spare.map((t, i) => <span key={t.id} data-more>{i > 0 && (spare.length > 2 ? "、" : "，或者")}{thing(t)}</span>)}。</p>}
        {!ask && !head && !asks.length && (
          <div className="answers">
            <Button tone="primary" digit={1} onClick={() => onSay()}>说一件</Button>
          </div>
        )}
      </div>

      {asks.length > 0 && (
        <div className="plan">
          {asks.map((l) => (
            <section key={l.id}>
              <Orb id={l.id} density={0.5} />
              <div data-clear="20" data-band>
                <Source line={l} open={open} />
                <h2>
                  <button type="button" className="pick" onClick={() => go(l)}><span className="clamp" title={l.ask!.say}>{l.ask!.say}</span></button>
                </h2>
                {l.ask!.note && <p className="clamp" title={l.ask!.note}>{l.ask!.note}</p>}
                <div className="answers"><Answers answers={l.ask!.answers} run={run} onSay={() => onSay(l.project?.id)} /></div>
              </div>
            </section>
          ))}
        </div>
      )}
      <div className="plan-foot" data-clear="80" data-band data-down>
        <Button tone="ghost" onClick={onAll}>{more ? `还有 ${more} 件` : "全部项目"}<ChevronRight size={16} /></Button>
        {planner.ready ? <Button tone="ghost" onClick={planner.ready}>AI 排好了，换上</Button>
          : planner.can && <Button tone="ghost" widest="正在排今天的…" disabled={planner.busy} onClick={() => void planner.again().then((no) => no && onFail(no))}>{planner.busy ? "正在排今天的…" : planner.made ? "重新排" : "让 AI 排一下"}</Button>}
      </div>
    </section>
  );
}

/** 句子里最多写这么长，全文停在上面看，或者点进去 */
const LONGEST = { task: 40, project: 16, why: 60 };
const clip = (s: string, n: number) => ([...s].length > n ? `${[...s].slice(0, n).join("").trimEnd()}…` : s);

/** 句子里能点的几个字。button 不能跟着句子折行，所以用 span */
function Word({ className, title, onPick, children }: { className?: string; title?: string; onPick: () => void; children: string }) {
  return (
    <span role="button" tabIndex={0} className={`word ${className ?? ""}`} title={title} onClick={onPick}
      onKeyDown={(e) => {
        if (e.key !== "Enter" && e.key !== " ") return;
        e.preventDefault();
        onPick();
      }}>{children}</span>
  );
}

/** 句子里的一件事，点了就打开。后面小字写着是哪个项目的 */
function Thing({ task, tip, day, from, open }: { task: Task; tip: string; day: string; from?: Project; open: Open }) {
  const say = task.say.replace(/[。！!；;，,\s]+$/, "");
  const short = clip(say, LONGEST.task);
  return (
    <>
      <Word className="thing" title={[short === say ? "" : say, tip].filter(Boolean).join("\n") || undefined} onPick={() => open("task", task.id)}>{short}</Word>
      {from && <small><Word title={from.name} onPick={() => open("project", from.id)}>{clip(from.name, LONGEST.project)}</Word></small>}
      {day && <small>{day}</small>}
    </>
  );
}

/** 量一屏放得下多少。放不下的格整行收起来；连一格都放不下，或者话太长压到底边，就从最后说的那件收起，要你定的更要紧。
 *  要排在 DotField 前面：它量圆点时，收起来的已经收好了 */
function Fit({ onFit }: { onFit: (cells: number, cut: number) => void }) {
  const measure = () => {
    const plan = document.querySelector<HTMLElement>(".plan");
    const foot = document.querySelector<HTMLElement>(".plan-foot")!;
    const scene = foot.parentElement!;
    const things = [...document.querySelectorAll<HTMLElement>(".advice [data-more]")];
    const show = (el: Element, on: boolean) => el.toggleAttribute("data-out", !on);
    for (const t of things) { show(t, true); show(t.parentElement!, true); }
    const cells = [...(plan?.children ?? [])] as HTMLElement[];
    const count = () => {
      const out = cells.findIndex((c) => c.offsetTop + c.offsetHeight > plan!.clientHeight + 1);
      return out < 0 ? cells.length : out;
    };
    const low = scene.clientHeight - parseFloat(getComputedStyle(scene).paddingBottom) + 1;
    const fits = () => foot.offsetTop + foot.offsetHeight <= low && (!cells.length || count() > 0);
    let cut = 0;
    while (cut < things.length && !fits()) {
      const t = things[things.length - ++cut]!;
      show(t, false);
      // 一句里都收了，这句就不说
      if (!t.parentElement!.querySelector("[data-more]:not([data-out])")) show(t.parentElement!, false);
    }
    const n = plan ? count() : Infinity;
    cells.forEach((c, i) => show(c, i < n));
    onFit(n, cut);
  };
  useLayoutEffect(measure);
  useLayoutEffect(() => {
    addEventListener("resize", measure);
    return () => removeEventListener("resize", measure);
  }, []);
  return null;
}

/** 这件事来自哪个项目 */
function Source({ line, open }: { line: Line; open: Open }) {
  const { project, task, others } = line;
  if (!project) return <p className="source">独立任务</p>;
  return (
    <p className="source">
      <button type="button" className="pick" title={project.name} onClick={() => open("project", project.id)}>{project.name}</button>
      {task?.state === "proposed" && <span>提议</span>}
      {!!others && <span>{`另有 ${others} 件进行中`}</span>}
    </p>
  );
}
