import { ArrowLeft, Ellipsis, Merge, Pencil, Trash2 } from "lucide-react";
import { useState } from "react";
import { MAX_BACKGROUND, type Workbench, isEnded, isLive } from "../domain/model";
import { spacesOf } from "../domain/view";
import { Button, IconButton, Menu, type MenuItem } from "../ui/controls";
import { Memo } from "../ui/Memo";
import { Rename } from "../ui/Rename";
import type { Run } from "./shared";

export function SpacesView({ wb, run }: { wb: Workbench; run: Run }) {
  const spaces = spacesOf(wb);
  const [name, setName] = useState("");
  const [renaming, setRenaming] = useState<string | null>(null);
  const taken = spaces.some((s) => s.name === name.trim());

  return (
    <section className="scene" data-layout="spaces">
      <header className="page-head"><h1>管理空间</h1></header>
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
                      <Rename className="rename" name={s.name} label="空间名称" max={12} onSave={(name) => run({ do: "rename-space", id: s.id, name })} onDone={() => setRenaming(null)} />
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
                <Memo label={`${s.name}的背景`} value={s.background} max={MAX_BACKGROUND} hint="写几句背景：现在是什么情况，什么最要紧，哪些可以放一放。AI 做决定前都会先看" onSave={(background) => run({ do: "set-background", id: s.id, background })} />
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
