import { useState } from "react";
import { type Kind, type Stage, KINDS, LIFECYCLES } from "../domain/lifecycle";
import { MAX_NOTE, type Space, type Workbench, isEnded } from "../domain/model";
import { meansOf } from "../domain/view";
import { Button } from "../ui/controls";
import { DotField } from "../ui/DotField";
import { Editable } from "../ui/Editable";
import { Segmented } from "../ui/Segmented";
import { type Run, Orb } from "./shared";

/** 每个阶段都能终止，不用每次都说 */
const onward = (m: Stage["moves"][number]) => m.on !== "drop";

/** 每种类型的项目怎么往前走，每一步是什么样子。说明可以改写，AI 看的也是这一份 */
export function MindsetView({ wb, space, kind: first, run }: { wb: Workbench; space: Space; kind?: Kind; run: Run }) {
  const mine = Object.values(wb.projects).filter((p) => p.spaceId === space.id && !isEnded(p));
  const [kind, setKind] = useState<Kind>(first ?? mine[0]?.kind ?? "app");
  const stages = LIFECYCLES[kind];
  const name = (id: string) => stages.find((s) => s.id === id)!.name;
  return (
    <section className="scene" data-layout="mindset">
      <DotField />
      <header data-clear="24" data-band data-up>
        <h1>Mindset</h1>
        <p>每种项目怎么往前走，每一步是什么样子。你改写的说明，AI 也照着理解。</p>
        <Segmented label="类型" items={(Object.entries(KINDS) as [Kind, string][]).map(([id, name]) => ({ id, name }))} value={kind} onPick={(id) => setKind(id as Kind)} />
      </header>
      <ol className="nodes" key={kind}>
        {stages.map((s, i) => (
          <li key={s.id} data-end={s.end}>
            <span className="node-orb"><Orb id={s.id} density={DENSE(s, i)} linked={!s.end} /></span>
            <div data-clear="20">
              <h2>{s.name}</h2>
              <Here names={mine.filter((p) => p.kind === kind && p.stage === s.id).map((p) => p.name)} />
              <Editable label={`${s.name}的说明`} value={meansOf(wb, kind, s)} hint={s.means} max={MAX_NOTE} onSave={(text) => run({ do: "note-stage", kind, stage: s.id, text })} />
              {wb.notes[`${kind}.${s.id}`] && <Button tone="ghost" onClick={() => run({ do: "note-stage", kind, stage: s.id, text: "" })}>换回原来的</Button>}
            </div>
            <dl data-clear="20">
              {s.waits && <><dt>来问你</dt><dd>{s.waits.days} 天后：{s.waits.ask}</dd></>}
              {s.quiet && <><dt>来问你</dt><dd>{s.quiet} 天没有进展：还继续吗？</dd></>}
              {s.propose && <><dt>会提议</dt><dd>{s.propose.say.replace(/ ?\{name\} ?/g, "")}</dd></>}
              {s.moves.some(onward) && <><dt>往下走</dt><dd>{s.moves.filter(onward).map((m) => <span key={m.on}>{m.label}<i>→</i>{m.to === s.id ? "留在这里" : name(m.to)}</span>)}</dd></>}
            </dl>
          </li>
        ))}
      </ol>
    </section>
  );
}
/** 越往后越稳，点越疏 */
const DENSE = (s: Stage, i: number) => (s.end ? 0.06 : s.id === "care" ? 0.2 : s.waits ? 0.5 : i ? 0.8 : 1);
/** 手上哪些项目正走到这一步 */
const Here = ({ names }: { names: string[] }) => (names.length ? <small className="here">{names.slice(0, 3).join("、")}{names.length > 3 && ` 等 ${names.length} 个`}</small> : null);
