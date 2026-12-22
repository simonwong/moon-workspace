/** 从 src/domain/lifecycle.ts 打印状态表：bun scripts/print-lifecycle.ts */
import { type Draft, type Kind, KINDS, LIFECYCLES } from "../src/domain/lifecycle";

const propose = (d?: Draft) => (d ? `提议：${d.say.replace(/ ?\{name\} ?/g, "项目")}` : "等你指定下一步");
for (const kind of Object.keys(LIFECYCLES) as Kind[]) {
  const stages = LIFECYCLES[kind];
  console.log(`\n### ${KINDS[kind]}\n\n| 当前阶段 | 事件 | 进入阶段 | 随后 |\n| --- | --- | --- | --- |`);
  for (const s of stages)
    for (const m of s.moves) {
      const to = stages.find((x) => x.id === m.to)!;
      const then = m.on === "broken" ? `直接成为下一步：${m.propose!.say.replace(/ ?\{name\} ?/g, "项目")}`
        : m.propose ? propose(m.propose)
        : to.waits ? `${to.waits.days} 天后回访`
        : to.end ? "不再提议" : propose(to.propose);
      console.log(`| ${s.name} | ${m.label} | ${to.name} | ${then} |`);
    }
}
