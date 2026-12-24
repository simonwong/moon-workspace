import { useState } from "react";
import { type Kind, type StateInfo, AWAITS, CARE_DAYS, KINDS, QUIET_DAYS, STATES, isEnd } from "../domain/lifecycle";
import { MAX_NOTE, type Space, type Workbench, isEnded } from "../domain/model";
import { meansOf } from "../domain/view";
import { Button } from "../ui/controls";
import { DotField } from "../ui/DotField";
import { Editable } from "../ui/Editable";
import { Segmented } from "../ui/Segmented";
import { type Run, Orb } from "./shared";

/** 每种类型的项目，各状态是什么样子。说明可以改写，AI 看的也是这一份 */
export function MindsetView({ wb, space, kind: first, run }: { wb: Workbench; space: Space; kind?: Kind; run: Run }) {
  const mine = Object.values(wb.projects).filter((p) => p.spaceId === space.id && !isEnded(p));
  const [kind, setKind] = useState<Kind>(first ?? mine[0]?.kind ?? "app");
  const states = STATES[kind];
  return (
    <section className="scene" data-layout="mindset">
      <DotField />
      <header data-clear="24" data-band data-up>
        <h1>Mindset</h1>
        <p>项目现在是什么样子，工作台会怎么帮。你改写的说明，AI 也照着理解。</p>
        <Segmented label="类型" items={(Object.entries(KINDS) as [Kind, string][]).map(([id, name]) => ({ id, name }))} value={kind} onPick={(id) => setKind(id as Kind)} />
      </header>
      <ol className="nodes" key={kind}>
        {states.map((s) => (
          <li key={s.id} data-end={isEnd(s.id) || undefined}>
            <span className="node-orb"><Orb id={s.id} density={DENSE[s.id]} linked={s.id === "build" || s.id === "iterate"} /></span>
            <div data-clear="20">
              <h2>{s.name}</h2>
              <Here names={mine.filter((p) => p.kind === kind && p.state === s.id).map((p) => p.name)} />
              <Editable label={`${s.name}的说明`} value={meansOf(wb, kind, s)} hint={s.means} max={MAX_NOTE} onSave={(text) => run({ do: "note-state", kind, state: s.id, text })} />
              {wb.notes[`${kind}.${s.id}`] && <Button tone="ghost" onClick={() => run({ do: "note-state", kind, state: s.id, text: "" })}>换回原来的</Button>}
            </div>
            <dl data-clear="20">
              {s.id === "care" && <><dt>来问你</dt><dd>每 {CARE_DAYS} 天：需要再迭代一轮吗？</dd></>}
              {s.id === "build" && <><dt>来问你</dt><dd>{QUIET_DAYS} 天没有进展：还继续吗？</dd></>}
              {s.propose.length > 0 && <><dt>会提议</dt><dd>{s.propose.map((d) => <span key={d.say}>{plain(d)}</span>)}</dd></>}
            </dl>
          </li>
        ))}
      </ol>
    </section>
  );
}
/** 做完还要等结果的，说清几天后来问 */
const plain = (d: StateInfo["propose"][number]) => {
  const wait = d.awaits && AWAITS[d.awaits];
  return `${d.say.replace(/ ?\{name\} ?/g, "项目")}${wait ? `，${wait.days} 天后问${wait.on}` : ""}`;
};
/** 越往后越稳，点越疏 */
const DENSE: Record<StateInfo["id"], number> = { build: 1, iterate: 0.8, care: 0.2, paused: 0.06, completed: 0.06, dropped: 0.06 };
/** 手上哪些项目是这个状态 */
const Here = ({ names }: { names: string[] }) => (names.length ? <small className="here">{names.slice(0, 3).join("、")}{names.length > 3 && ` 等 ${names.length} 个`}</small> : null);
