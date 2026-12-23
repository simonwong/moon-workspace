import { ChevronRight } from "lucide-react";
import type { ReactNode } from "react";
import { type Space, type Workbench, activityOf } from "../domain/model";
import { type Line, DENSITY, deadline, heroLine, homeOf } from "../domain/view";
import { Button } from "../ui/controls";
import { DotField } from "../ui/DotField";
import { type Open, type Run, Answers, Orb } from "./shared";

export function HomeView({ wb, space, now, notice, run, open, onAll, onSay }: { wb: Workbench; space: Space; now: Date; notice: ReactNode; run: Run; open: Open; onAll: () => void; onSay: () => void }) {
  const { hero, rest, hidden } = homeOf(wb, space, now);
  const go = (l: Line) => (l.task && !l.ask ? open("task", l.task.id) : l.project ? open("project", l.project.id) : open("task", l.id));
  const density = (l: Line) => (l.ask ? 0.5 : l.project ? DENSITY[activityOf(wb, l.project)] : 0.12);

  if (!hero)
    return (
      <section className="scene" data-layout="home">
        <DotField />
        <Orb id="empty" density={0.06} className="sky" />
        <div className="words" data-clear="80" data-up>
          {notice}
          <h1>现在没有要做的。</h1>
          <div className="answers">
            <Button tone="primary" onClick={onSay}>说一件</Button>
            <Button onClick={onAll}>全部项目</Button>
          </div>
        </div>
      </section>
    );

  const note = hero.ask ? hero.ask.note : hero.task && ([deadline(hero.task, now), hero.task.why].filter(Boolean).join("。"));
  return (
    <section className="scene" data-layout="home">
      <DotField />
      <Orb id={hero.id} density={1} current className="sky" />
      <div className="words" data-clear="80" data-up>
        {notice}
        <Source line={hero} open={open} />
        <h1 key={`${hero.id} ${heroLine(hero, now)}`}>
          <button type="button" className="pick" onClick={() => go(hero)}>{heroLine(hero, now)}</button>
        </h1>
        {note && <p key={note} className="hero-note">{note}</p>}
        {hero.ask && <div className="answers"><Answers answers={hero.ask.answers} run={run} primary /></div>}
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
                    <button type="button" className="pick" onClick={() => go(l)}>{l.ask?.say ?? l.task!.say}</button>
                  </h2>
                  {sub && <p>{sub}</p>}
                  {l.ask && <div className="answers"><Answers answers={l.ask.answers} run={run} /></div>}
                </div>
              </section>
            );
          })}
        </div>
      )}
      <div className="plan-foot" data-clear="80" data-band data-down>
        <Button tone="ghost" onClick={onAll}>{hidden ? `还有 ${hidden} 件` : "全部项目"}<ChevronRight size={16} /></Button>
      </div>
    </section>
  );
}

/** 这件事来自哪个项目 */
function Source({ line, open }: { line: Line; open: Open }) {
  const { project, task } = line;
  if (!project) return <p className="source">独立任务</p>;
  return (
    <p className="source">
      <button type="button" className="pick" onClick={() => open("project", project.id)}>{project.name}</button>
      {task?.state === "proposed" && <span>提议</span>}
    </p>
  );
}
