import { ArrowLeft, Ellipsis, Merge, Pencil, Trash2 } from "lucide-react";
import { useState } from "react";
import { type Space, type Workbench, isEnded, isLive } from "../domain/model";
import { spacesOf } from "../domain/view";
import { Button, IconButton, Menu, type MenuItem, Select } from "../ui/controls";
import { Rename } from "../ui/Rename";
import type { Run } from "./shared";

export function SpacesView({ wb, run }: { wb: Workbench; run: Run }) {
  const spaces = spacesOf(wb);
  const [name, setName] = useState("");
  const [renaming, setRenaming] = useState<string | null>(null);
  const taken = spaces.some((s) => s.name === name.trim());
  const edit = (id: string, patch: Partial<Pick<Space, "name" | "max" | "foldAfterDays" | "advice">>) => run({ do: "edit-space", id, patch });

  return (
    <section className="scene" data-layout="spaces">
      <h1 className="sr">管理空间</h1>
      <ul className="spaces">
        {spaces.map((s, i) => {
          const others = spaces.filter((x) => x.id !== s.id);
          const menu: MenuItem[] = [
            { label: "改名", icon: Pencil, onSelect: () => setRenaming(s.id) },
            ...(i > 0
              ? [{ label: "往前移", icon: ArrowLeft, onSelect: () => run({ do: "space-up", id: s.id }) }]
              : []),
            ...others.map((o) => ({
              label: `合并到${o.name}`,
              icon: Merge,
              onSelect: () => run({ do: "merge-space", id: s.id, into: o.id }),
            })),
            ...(others.length
              ? [{ label: "删除", icon: Trash2, risk: true, onSelect: () => run({ do: "remove-space", id: s.id }) }]
              : []),
          ];
          const projects = Object.values(wb.projects).filter((p) => p.spaceId === s.id && !isEnded(p)).length;
          const loose = Object.values(wb.tasks).filter((t) => t.spaceId === s.id && !t.projectId && isLive(t)).length;
          return (
            <li key={s.id}>
              <div>
                <header>
                  <div>
                    {renaming === s.id ? (
                      <Rename className="rename" name={s.name} label="空间名称" max={12} onSave={(v) => edit(s.id, { name: v })} onDone={() => setRenaming(null)} />
                    ) : (
                      <h2>{s.name}</h2>
                    )}
                    <p>{`${projects} 个项目，${loose} 个独立任务`}</p>
                  </div>
                  <Menu items={menu}>
                    {(toggle, open) => (
                      <IconButton
                        label={`${s.name}的更多操作`}
                        icon={Ellipsis}
                        aria-haspopup="menu"
                        aria-expanded={open}
                        onClick={toggle}
                      />
                    )}
                  </Menu>
                </header>
                <Setting
                  label="首页除最前一件，再列"
                  value={s.max}
                  options={[3, 5, 8, 10].map((n) => [n, `最多 ${n} 件`])}
                  onChange={(max) => edit(s.id, { max })}
                />
                <Setting
                  label="独立任务没动静多久收起"
                  value={s.foldAfterDays ?? 0}
                  options={[[0, "从不"], ...[14, 30, 60, 90].map((n): [number, string] => [n, `${n} 天`])]}
                  onChange={(n) => edit(s.id, { foldAfterDays: n || null })}
                />
                <Setting
                  label="提议下一步"
                  value={Number(s.advice)}
                  options={[[1, "开"], [0, "关"]]}
                  onChange={(n) => edit(s.id, { advice: n === 1 })}
                />
              </div>
            </li>
          );
        })}
        <li>
          <form
            onSubmit={(e) => {
              e.preventDefault();
              if (name.trim() && !taken && run({ do: "space", name: name.trim() }) === undefined) setName("");
            }}
          >
            <div className="new-space">
              <input
                value={name}
                maxLength={12}
                placeholder="新空间的名字"
                aria-label="新空间的名字"
                onChange={(e) => setName(e.target.value)}
              />
              <Button type="submit" tone="primary" disabled={!name.trim() || taken}>
                新建
              </Button>
            </div>
            <p className="aside">{taken ? "已经有这个空间了。" : "各空间的先后互不影响。"}</p>
          </form>
        </li>
      </ul>
    </section>
  );
}

function Setting({ label, value, options, onChange }: { label: string; value: number; options: [number, string][]; onChange: (n: number) => void }) {
  return (
    <div className="setting">
      <span>{label}</span>
      <Select label={label} value={value} items={options} onPick={onChange} />
    </div>
  );
}
