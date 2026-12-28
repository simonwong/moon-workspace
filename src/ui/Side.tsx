import { Archive, House, Layers, LayoutGrid, ListTree, type LucideIcon, Settings, Waypoints } from "lucide-react";
import { isMyGo } from "mygo-runtime";
import type { Route } from "../place";

export type Spot = Exclude<Route["page"], "project" | "task">;
type Row = [Spot, string, LucideIcon];
const TOP: Row[] = [["home", "首页", House], ["tasks", "全部任务", ListTree], ["all", "全部项目", LayoutGrid], ["mindset", "Mindset", Waypoints], ["ended", "已结束", Archive]];
const LOW: Row[] = [["spaces", "管理空间", Layers], ...(isMyGo() ? [["settings", "设置", Settings] as Row] : [])];

/** 侧边栏里列着的页，首页除外：首页没有侧边栏 */
export const isSpot = (r: Route) => r.page !== "home" && r.page !== "project" && r.page !== "task";

/** 只有几个去处的侧边栏。at 是正在看的那页，或者打开眼前这个项目、任务的那页；在首页就没有 */
export function Side({ at, here, onGo }: { at?: Spot; /** 正看着的就是 at 那页，不是从它打开的 */ here: boolean; onGo: (to: Spot) => void }) {
  return (
    <nav className="side" aria-label="去处" data-open={!!at} inert={!at}>
      {[TOP, LOW].map((rows, i) => (
        <ul key={i}>
          {rows.map(([id, name, Icon]) => (
            <li key={id}>
              <button type="button" title={name} aria-current={id !== at ? undefined : here ? "page" : "true"} onClick={() => onGo(id)}><Icon size={16} strokeWidth={1.75} /><span>{name}</span></button>
            </li>
          ))}
        </ul>
      ))}
    </nav>
  );
}
