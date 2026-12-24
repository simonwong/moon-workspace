/** 从 src/domain/lifecycle.ts 打印各类型在每个状态提议什么：bun scripts/print-lifecycle.ts */
import { type Draft, type Kind, AWAITS, KINDS, STATES, stateOf } from "../src/domain/lifecycle";

const line = (d: Draft) => `${d.say.replace(/ ?\{name\} ?/g, "项目")}${d.awaits ? `（做完等${AWAITS[d.awaits].on}，${AWAITS[d.awaits].days} 天后问）` : ""}`;
const cell = (list: Draft[]) => list.map(line).join("；");
console.log("| 类型 | 开发时提议 | 迭代时提议，轮着来 |\n| --- | --- | --- |");
for (const kind of Object.keys(STATES) as Kind[])
  console.log(`| ${KINDS[kind]} | ${cell(stateOf(kind, "build").propose)} | ${cell(stateOf(kind, "iterate").propose)} |`);
