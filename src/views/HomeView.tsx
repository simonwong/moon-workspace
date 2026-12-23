import { ChevronRight } from "lucide-react";
import { useLayoutEffect, useState } from "react";
import { type Space, type Workbench, activityOf } from "../domain/model";
import { type Line, DENSITY, deadline, heroLine, homeOf } from "../domain/view";
import { Button } from "../ui/controls";
import { DotField } from "../ui/DotField";
import { type Open, type Run, Answers, Level, Orb } from "./shared";

export function HomeView({ wb, space, now, run, open, onAll, onSay }: { wb: Workbench; space: Space; now: Date; run: Run; open: Open; onAll: () => void; onSay: (projectId?: string) => void }) {
  const { hero, rest, hidden } = homeOf(wb, space, now);
  const [fit, setFit] = useState(Infinity);
  const more = hidden + Math.max(0, rest.length - fit);
  const go = (l: Line) => (l.task && !l.ask ? open("task", l.task.id) : l.project ? open("project", l.project.id) : open("task", l.id));
  const density = (l: Line) => (l.ask ? 0.5 : l.project ? DENSITY[activityOf(wb, l.project)] : 0.12);

  if (!hero)
    return (
      <section className="scene" data-layout="home">
        <DotField />
        <Orb id="empty" density={0.06} className="sky" />
        <div className="words" data-clear="80" data-up>
          <h1>现在没有要做的。</h1>
          <div className="answers">
            <Button tone="primary" digit={1} onClick={() => onSay()}>说一件</Button>
            <Button digit={2} onClick={onAll}>全部项目</Button>
          </div>
        </div>
      </section>
    );

  const note = hero.ask ? hero.ask.note : hero.task && ([deadline(hero.task, now), hero.task.why].filter(Boolean).join("。"));
  return (
    <section className="scene" data-layout="home">
      <Fit onFit={setFit} />
      <DotField />
      <Orb id={hero.id} density={1} current className="sky" />
      <div className="words" data-clear="80" data-up>
        <Source line={hero} open={open} />
        <h1 key={`${hero.id} ${heroLine(hero, now)}`}>
          <button type="button" className="pick" onClick={() => go(hero)}><span className="clamp" title={heroLine(hero, now)}>{heroLine(hero, now)}</span></button>
        </h1>
        {note && <p key={note} className="hero-note clamp" title={note}>{note}</p>}
        {hero.ask && <div className="answers"><Answers answers={hero.ask.answers} run={run} primary onSay={() => onSay(hero.project?.id)} /></div>}
      </div>

      {rest.length > 0 && (
        <div className="plan">
          {rest.map((l) => {
            const sub = l.ask ? l.ask.note : l.task && deadline(l.task, now);
            return (
              <section key={l.id}>
                <Orb id={l.id} density={density(l)} />
                <div data-clear="20" data-band>
                  <Source line={l} open={open} />
                  <h2>
                    <button type="button" className="pick" onClick={() => go(l)}><span className="clamp" title={l.ask?.say ?? l.task!.say}>{l.ask?.say ?? l.task!.say}</span></button>
                  </h2>
                  {sub && <p className="clamp" title={sub}>{sub}</p>}
                  {l.ask && <div className="answers"><Answers answers={l.ask.answers} run={run} onSay={() => onSay(l.project?.id)} /></div>}
                </div>
              </section>
            );
          })}
        </div>
      )}
      <div className="plan-foot" data-clear="80" data-band data-down>
        <Button tone="ghost" onClick={onAll}>{more ? `还有 ${more} 件` : "全部项目"}<ChevronRight size={16} /></Button>
      </div>
    </section>
  );
}

/** 量一屏放得下几格，放不下的整行收起来。要排在 DotField 前面：它量圆点时，收起来的已经收好了 */
function Fit({ onFit }: { onFit: (n: number) => void }) {
  const measure = () => {
    const plan = document.querySelector<HTMLElement>(".plan");
    if (!plan) return;
    const cells = [...plan.children] as HTMLElement[];
    const out = cells.findIndex((c) => c.offsetTop + c.offsetHeight > plan.clientHeight + 1);
    const n = out < 0 ? cells.length : out;
    cells.forEach((c, i) => c.toggleAttribute("data-out", i >= n));
    onFit(n);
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
  if (!project) return <p className="source">独立任务{task && <Level task={task} />}</p>;
  return (
    <p className="source">
      <button type="button" className="pick" title={project.name} onClick={() => open("project", project.id)}>{project.name}</button>
      {task?.state === "proposed" && <span>提议</span>}
      {task && <Level task={task} />}
      {!!others && <span>{`另有 ${others} 件进行中`}</span>}
    </p>
  );
}
