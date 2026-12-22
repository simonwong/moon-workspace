import { ArrowLeft, Ellipsis, Merge, Pencil, Trash2 } from "lucide-react";
import { useState, type ReactNode } from "react";
import { type Space, type Workbench, isEnded, isLive } from "../domain/model";
import { spacesOf } from "../domain/view";
import { Button, IconButton, Menu, type MenuItem, Select } from "../ui/controls";
import { DotField } from "../ui/DotField";
import type { Run } from "./shared";

export function SpacesView({ wb, notice, run }: { wb: Workbench; notice: ReactNode; run: Run }) {
  const spaces = spacesOf(wb);
  const [name, setName] = useState("");
  const [renaming, setRenaming] = useState<string | null>(null);
  const taken = spaces.some((s) => s.name === name.trim());
  const edit = (id: string, patch: Partial<Pick<Space, "name" | "max" | "foldAfterDays" | "advice">>) => run({ do: "edit-space", id, patch });

  return (
    <section className="scene" data-layout="spaces">
      <DotField />
      {notice && <div className="floating">{notice}</div>}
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
          const count = projects + loose;
          return (
            <li key={s.id}>
              <span
                className="orb"
                data-orb={s.id}
                data-density={count ? 1 : 0.06}
                data-current={s.id === wb.activeSpaceId}
                aria-hidden="true"
              />
              <div data-clear="20" data-band>
                <header>
                  <div>
                    {renaming === s.id ? (
                      <input
                        className="rename"
                        autoFocus
                        defaultValue={s.name}
                        aria-label="空间名称"
                        maxLength={12}
                        onFocus={(e) => e.target.select()}
                        onBlur={(e) => {
                          const v = e.target.value.trim();
                          if (v && !others.some((o) => o.name === v)) edit(s.id, { name: v });
                          setRenaming(null);
                        }}
                        onKeyDown={(e) => {
                          if (e.nativeEvent.isComposing) return;
                          if (e.key === "Enter") e.currentTarget.blur();
                          if (e.key === "Escape") {
                            e.stopPropagation();
                            e.currentTarget.value = s.name;
                            e.currentTarget.blur();
                          }
                        }}
                      />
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
                  label="首页另外最多"
                  value={s.max}
                  options={[3, 5, 8, 10].map((n) => [n, `${n} 件`])}
                  onChange={(max) => edit(s.id, { max })}
                />
                <Setting
                  label="独立任务收起"
                  value={s.foldAfterDays ?? 0}
                  options={[[0, "从不"], ...[14, 30, 60, 90].map((n): [number, string] => [n, `${n} 天后`])]}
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
          <span className="orb" data-orb="new" data-density="0.06" aria-hidden="true" />
          <form
            data-clear="20"
            data-band
            onSubmit={(e) => {
              e.preventDefault();
              if (name.trim() && !taken) run({ do: "space", name: name.trim() });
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
