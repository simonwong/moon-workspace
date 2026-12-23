import { blank, heavy, one, worst } from "../../tests/ui/data";
import type { Workbench } from "../domain/model";
import { sample } from "../domain/sample";

/** 只在 `bun run dev:web` 的浏览器里有：换一份编的数据看界面。选了哪份写在网址里，改动不存 */
const CASES: Record<string, [name: string, make: () => Workbench]> = {
  sample: ["示例", sample],
  worst: ["最难摆的", worst],
  empty: ["空的", blank],
  one: ["只有一件", one],
  heavy: ["用了几年", heavy],
};
const picked = new URLSearchParams(location.search).get("data") ?? "";

export const caseData = () => CASES[picked]?.[1]();

export function CaseBar() {
  return (
    <nav aria-label="换数据" style={{ position: "fixed", bottom: 12, left: "50%", translate: "-50%", zIndex: 99, display: "flex", gap: 2, padding: 3, borderRadius: 8, background: "#8888", font: "12px system-ui" }}>
      {Object.entries({ "": ["自己的"], ...CASES }).map(([id, [name]]) => (
        <a key={id} href={id ? `?data=${id}` : "?"} aria-current={id === picked || undefined} style={{ padding: "3px 8px", borderRadius: 6, color: id === picked ? "#111" : "inherit", background: id === picked ? "#fff" : "none", textDecoration: "none" }}>{name as string}</a>
      ))}
    </nav>
  );
}
