import { Ellipsis, FolderMinus, Pencil, Plus } from "lucide-react";
import { type ReactNode, useEffect, useRef, useState } from "react";
import { toDay } from "../domain/dates";
import { type Kind, KINDS, stageOf } from "../domain/lifecycle";
import { type Space, type Task, type Workbench, activityOf, underwayOf } from "../domain/model";
import { ACTIVITY, DENSITY, allOf, areasOf, lineOf } from "../domain/view";
import { Button, IconButton, Menu, Select } from "../ui/controls";
import { DotField } from "../ui/DotField";
import { composing } from "../ui/keys";
import { type Open, type Run, Level, Orb } from "./shared";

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
                onKeyDown={(e) => e.key === "Enter" && !composing(e.nativeEvent) && e.currentTarget.blur()}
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
                const underway = underwayOf(wb, p.id, toDay(now));
                const now_ = underway[0]?.say ?? ask?.say;
                const state = ask ? "deciding" : activityOf(wb, p);
                return (
                  <button key={p.id} type="button" className="cell" onClick={() => open("project", p.id)}>
                    <Orb id={p.id} density={DENSITY[state]} />
                    <span data-clear="16" data-band>
                      <strong>{p.name}</strong>
                      <small>{[stageOf(p.kind, p.stage).name, state !== "doing" && ACTIVITY[state], underway.length > 1 && `${underway.length} 件进行中`].filter(Boolean).join(" · ")}</small>
                      {now_ && <span>{now_}{underway[0] && <Level task={underway[0]} />}</span>}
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
        <Create wb={wb} space={space} run={run} />
      </div>
    </section>
  );
}

function Row({ title, tasks, open }: { title: string; tasks: Task[]; open: Open }) {
  if (!tasks.length) return null;
  return (
    <div className="row">
      <h3>{title}</h3>
      <ul>{tasks.map((t) => <li key={t.id}><button type="button" className="pick" onClick={() => open("task", t.id)}>{t.say}</button><Level task={t} /></li>)}</ul>
    </div>
  );
}

/** 建项目和建领域是两件事，各有各的按钮和表单。类型是项目才有的 */
function Create({ wb, space, run }: { wb: Workbench; space: Space; run: Run }) {
  const [making, setMaking] = useState<"project" | "area" | null>(null);
  const root = useRef<HTMLDivElement>(null);
  const last = useRef(making);
  useEffect(() => {
    // 表单收起后，焦点回到打开它的按钮
    if (!making && last.current) root.current?.querySelectorAll("button")[last.current === "project" ? 0 : 1]?.focus();
    last.current = making;
  }, [making]);
  const close = () => setMaking(null);
  return (
    <div className="create" ref={root}>
      {making === "project" ? (
        <NewProject wb={wb} space={space} run={run} close={close} />
      ) : making === "area" ? (
        <NewForm what="领域" max={12} close={close} onMake={(name) => run({ do: "area", spaceId: space.id, name })} />
      ) : (
        <>
          <Button onClick={() => setMaking("project")}><Plus size={16} />新建项目</Button>
          <Button onClick={() => setMaking("area")}><Plus size={16} />新建领域</Button>
        </>
      )}
    </div>
  );
}

function NewProject({ wb, space, run, close }: { wb: Workbench; space: Space; run: Run; close: () => void }) {
  const [kind, setKind] = useState<Kind>("app");
  const [areaId, setAreaId] = useState("");
  const areas = areasOf(wb, space.id);
  return (
    <NewForm what="项目" max={24} close={close} onMake={(name) => run({ do: "project", spaceId: space.id, name, kind, areaId: areaId || undefined })}>
      <Select up named label="类型" value={kind} items={Object.entries(KINDS) as [Kind, string][]} onPick={setKind} />
      {areas.length > 0 && <Select up named label="领域" value={areaId} items={[["", "无"], ...areas.map((a) => [a.id, a.name] as const)]} onPick={setAreaId} />}
    </NewForm>
  );
}

function NewForm({ what, max, close, onMake, children }: { what: string; max: number; close: () => void; onMake: (name: string) => void; children?: ReactNode }) {
  const [name, setName] = useState("");
  const ready = name.trim();
  return (
    <form
      className="new-form"
      aria-label={`新建${what}`}
      onSubmit={(e) => {
        e.preventDefault();
        if (!ready) return;
        onMake(ready);
        close();
      }}
      onKeyDown={(e) => {
        if (e.key !== "Escape" || composing(e.nativeEvent)) return;
        e.stopPropagation();
        close();
      }}
    >
      <input autoFocus value={name} maxLength={max} placeholder={`${what}名称`} aria-label={`${what}名称`} onChange={(e) => setName(e.target.value)} />
      {children}
      <Button tone="ghost" onClick={close}>取消</Button>
      <Button type="submit" tone="primary" disabled={!ready}>新建</Button>
    </form>
  );
}
