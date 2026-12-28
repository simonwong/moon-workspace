import { AppWindow, Globe, type LucideIcon, Repeat, Shapes, Wrench } from "lucide-react";
import type { ReactNode } from "react";
import { type Kind, KINDS, type State } from "../domain/lifecycle";
import type { Priority, Project, TaskState } from "../domain/model";

/** 优先级和状态的小图形，样子照 Linear。只用深浅，不用颜色：蓝色留给最前面那件 */
interface MarkProps { size?: number }
const draw = (inside: ReactNode) => function Mark({ size = 16 }: MarkProps) {
  return <svg className="mark" width={size} height={size} viewBox="0 0 16 16" fill="none" aria-hidden="true">{inside}</svg>;
};

/** 三根柱子，亮几根就是几档 */
const bars = (lit: number) => draw([[2, 9, 5], [6.5, 6, 8], [11, 3, 11]].map(([x, y, h], i) => (
  <rect key={x} x={x} y={y} width={3} height={h} rx={1} fill="currentColor" opacity={i < lit ? 1 : 0.3} />
)));

export const LEVEL_MARKS: Record<Priority | "none", (p: MarkProps) => ReactNode> = {
  none: draw([2, 6.5, 11].map((x) => <rect key={x} x={x} y={7.25} width={3} height={1.5} rx={0.75} fill="currentColor" />)),
  urgent: draw(<path fillRule="evenodd" clipRule="evenodd" fill="currentColor" d="M4 1h8a3 3 0 0 1 3 3v8a3 3 0 0 1-3 3H4a3 3 0 0 1-3-3V4a3 3 0 0 1 3-3Zm3 3v5h2V4H7Zm0 6.5v2h2v-2H7Z" />),
  high: bars(3),
  medium: bars(2),
  low: bars(1),
};

const ring = <circle cx={8} cy={8} r={6} stroke="currentColor" strokeWidth={1.5} />;
const disc = (cut: string) => draw(<><circle cx={8} cy={8} r={6.75} fill="currentColor" /><path d={cut} stroke="var(--bg-canvas)" strokeWidth={1.5} strokeLinecap="round" strokeLinejoin="round" /></>);
const dashed = draw(<circle cx={8} cy={8} r={6} stroke="currentColor" strokeWidth={1.5} strokeDasharray="2 1.77" />);
const no = disc("M6 6l4 4M10 6l-4 4");

export const STATE_MARKS: Record<TaskState, (p: MarkProps) => ReactNode> = {
  candidate: dashed,
  proposed: dashed,
  open: draw(<>{ring}<path d="M8 4.5a3.5 3.5 0 0 1 0 7Z" fill="currentColor" /></>),
  waiting: draw(<>{ring}<path d="M8 5v3l2 1.5" stroke="currentColor" strokeWidth={1.5} strokeLinecap="round" strokeLinejoin="round" /></>),
  done: disc("M5.25 8.25l2 2 3.5-4"),
  declined: no,
  dropped: no,
};
/** 项目的状态借任务的图形：在做、等着、停着、完了 */
export const PROJECT_MARKS: Record<State, (p: MarkProps) => ReactNode> = { build: STATE_MARKS.open, iterate: STATE_MARKS.open, care: STATE_MARKS.waiting, paused: STATE_MARKS.candidate, completed: STATE_MARKS.done, dropped: STATE_MARKS.dropped };

const KIND_MARKS: Record<Kind, LucideIcon> = { app: AppWindow, site: Globe, tool: Wrench, ongoing: Repeat, other: Shapes };
/** 是哪类项目。名字就写在旁边，读屏不用再念 */
export function KindMark({ of }: { of: Pick<Project, "kind"> }) {
  const Mark = KIND_MARKS[of.kind];
  return <span className="kind" title={KINDS[of.kind]} aria-hidden="true"><Mark strokeWidth={1.75} /></span>;
}
