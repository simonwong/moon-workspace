import { Ellipsis, FolderMinus, Pencil } from "lucide-react";
import { type ReactNode, useState } from "react";
import { type Kind, KINDS, stageOf } from "../domain/lifecycle";
import { type Space, type Task, type Workbench, activityOf, nextOf } from "../domain/model";
import { ACTIVITY, DENSITY, allOf, areasOf, lineOf } from "../domain/view";
import { Button, IconButton, Menu, Select } from "../ui/controls";
import { DotField } from "../ui/DotField";
import { type Open, type Run, Orb } from "./shared";

export function AllView({ wb, space, now, notice, run, open }: { wb: Workbench; space: Space; now: Date; notice: ReactNode; run: Run; open: Open }) {
  const all = allOf(wb, space, now);
  const [renaming, setRenaming] = useState<string | null>(null);
  return (
    <section className="scene" data-layout="all">
      <DotField />
      {notice && <div className="floating">{notice}</div>}
      {all.groups.map((g) => (
        <section key={g.id ?? "none"} className="area">
          <header data-clear="24">
            {g.id && renaming === g.id ? (
              <input
                className="editable-input"
                autoFocus
                defaultValue={g.name}
                aria-label="领域名称"
                maxLength={12}
                onBlur={(e) => {
                  const name = e.target.value.trim();
                  if (name && name !== g.name) run({ do: "rename-area", id: g.id!, name });
                  setRenaming(null);
                }}
                onKeyDown={(e) => e.key === "Enter" && !e.nativeEvent.isComposing && e.currentTarget.blur()}
              />
            ) : (
              <h2>{g.name}</h2>
            )}
            {g.id && (
              <Menu
                items={[
                  { label: "改名", icon: Pencil, onSelect: () => setRenaming(g.id) },
                  { label: "解散领域", icon: FolderMinus, onSelect: () => run({ do: "drop-area", id: g.id! }) },
                ]}
              >
                {(toggle, on) => <IconButton label={`${g.name}的更多操作`} icon={Ellipsis} aria-haspopup="menu" aria-expanded={on} onClick={toggle} />}
              </Menu>
            )}
          </header>
          {g.projects.length ? (
            <div className="cells">
              {g.projects.map((p) => {
                const ask = lineOf(wb, p, now)?.ask;
                const now_ = nextOf(wb, p.id)?.say ?? ask?.say;
                const state = ask ? "deciding" : activityOf(wb, p);
                return (
                  <button key={p.id} type="button" className="cell" onClick={() => open("project", p.id)}>
                    <Orb id={p.id} density={DENSITY[state]} />
                    <span data-clear="16" data-band>
                      <strong>{p.name}</strong>
                      <small>{state === "doing" ? stageOf(p.kind, p.stage).name : `${stageOf(p.kind, p.stage).name} · ${ACTIVITY[state]}`}</small>
                      {now_ && <span>{now_}</span>}
                    </span>
                  </button>
                );
              })}
            </div>
          ) : (
            <p className="aside">还没有项目</p>
          )}
        </section>
      ))}
      <div className="rows" data-clear="24" data-band>
        <Row title="独立任务" tasks={all.tasks} open={open} />
        <Row title="候选" tasks={all.candidates} open={open} />
        <Row title="已收起" tasks={all.folded} open={open} />
        {all.paused.length > 0 && (
          <div className="row">
            <h3>已暂停</h3>
            <ul>{all.paused.map((p) => <li key={p.id}><button type="button" className="pick" onClick={() => open("project", p.id)}>{p.name}</button></li>)}</ul>
          </div>
        )}
        <NewProject wb={wb} space={space} run={run} />
      </div>
    </section>
  );
}

function Row({ title, tasks, open }: { title: string; tasks: Task[]; open: Open }) {
  if (!tasks.length) return null;
  return (
    <div className="row">
      <h3>{title}</h3>
      <ul>{tasks.map((t) => <li key={t.id}><button type="button" className="pick" onClick={() => open("task", t.id)}>{t.say}</button></li>)}</ul>
    </div>
  );
}

function NewProject({ wb, space, run }: { wb: Workbench; space: Space; run: Run }) {
  const [name, setName] = useState("");
  const [kind, setKind] = useState<Kind | "area">("app");
  const [areaId, setAreaId] = useState("");
  const areas = areasOf(wb, space.id);
  const ready = name.trim();
  return (
    <form
      className="new-project"
      onSubmit={(e) => {
        e.preventDefault();
        if (!ready) return;
        run(kind === "area" ? { do: "area", spaceId: space.id, name: ready } : { do: "project", spaceId: space.id, name: ready, kind, areaId: areaId || undefined });
        setName("");
      }}
    >
      <input value={name} maxLength={24} placeholder="新项目或新领域" aria-label="名称" onChange={(e) => setName(e.target.value)} />
      <Select up label="类型" value={kind} items={[...(Object.entries(KINDS) as [Kind, string][]), ["area", "领域"]]} onPick={setKind} />
      {kind !== "area" && areas.length > 0 && (
        <Select up label="归入领域" value={areaId} items={[["", "不分领域"], ...areas.map((a) => [a.id, a.name] as const)]} onPick={setAreaId} />
      )}
      <Button type="submit" tone="primary" disabled={!ready}>新建</Button>
    </form>
  );
}
