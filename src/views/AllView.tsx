import { Ellipsis, FolderMinus, Pencil, Plus } from "lucide-react";
import { type ReactNode, useEffect, useRef, useState } from "react";
import { toDay } from "../domain/dates";
import { type Kind, KINDS, stateOf } from "../domain/lifecycle";
import { type Space, type Workbench, activityOf, underwayOf } from "../domain/model";
import { ACTIVITY, allOf, areasOf, lineOf } from "../domain/view";
import { Button, IconButton, Menu, Select } from "../ui/controls";
import { composing } from "../ui/keys";
import { KindMark } from "../ui/marks";
import { Rename } from "../ui/Rename";
import { type Open, type Run, Level } from "./shared";

export function AllView({ wb, space, now, run, open }: { wb: Workbench; space: Space; now: Date; run: Run; open: Open }) {
  const all = allOf(wb, space);
  const [renaming, setRenaming] = useState<string | null>(null);
  return (
    <section className="scene" data-layout="all">
      <header className="page-head">
        <h1>全部项目</h1>
        <Create wb={wb} space={space} run={run} />
      </header>
      {all.groups.map((g) => (
        <section key={g.id ?? "none"} className="area">
          <header>
            {g.id && renaming === g.id ? (
              <Rename className="editable-input" name={g.name} label="领域名称" max={12} onSave={(name) => run({ do: "rename-area", id: g.id!, name })} onDone={() => setRenaming(null)} />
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
                    <KindMark of={p} />
                    <span>
                      <strong>{p.name}<Level task={p} /></strong>
                      <small>{[stateOf(p.kind, p.state).name, state !== "doing" && !(state === "waiting" && p.state === "care") && ACTIVITY[state], underway.length > 1 && `${underway.length} 件进行中`].filter(Boolean).join(" · ")}</small>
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
      {all.paused.length > 0 && (
        <section className="area">
          <h2>已暂停</h2>
          <ul className="paused">{all.paused.map((p) => <li key={p.id}><button type="button" className="pick" onClick={() => open("project", p.id)}>{p.name}</button></li>)}</ul>
        </section>
      )}
    </section>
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
      <Select named label="类型" value={kind} items={Object.entries(KINDS) as [Kind, string][]} onPick={setKind} />
      {areas.length > 0 && <Select named label="领域" value={areaId} items={[["", "无"], ...areas.map((a) => [a.id, a.name] as const)]} onPick={setAreaId} />}
    </NewForm>
  );
}

function NewForm({ what, max, close, onMake, children }: { what: string; max: number; close: () => void; onMake: (name: string) => string | undefined; children?: ReactNode }) {
  const [name, setName] = useState("");
  const ready = name.trim();
  return (
    <form
      className="new-form"
      aria-label={`新建${what}`}
      onSubmit={(e) => {
        e.preventDefault();
        if (!ready) return;
        // 没建成（比如重名），写的留着改
        if (onMake(ready) === undefined) close();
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
