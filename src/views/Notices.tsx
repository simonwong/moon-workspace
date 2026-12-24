import { Check, Info, TriangleAlert, Undo2 } from "lucide-react";
import { type ReactNode, useEffect, useRef, useState } from "react";
import type { Op } from "../domain/model";
import type { Trouble } from "../domain/store";
import type { Sync } from "../mygo";
import { Button } from "../ui/controls";

export interface Notice {
  tell: string;
  /** 没做成的，没有可撤销的 */
  refused?: boolean;
  undo?: boolean;
  /** 刚撤销的，不打勾，免得看成做完了 */
  undone?: boolean;
  asTask?: Op;
  /** 标了高，前面还有别的：可以直接说先做它 */
  lead?: string;
  /** 在对话里说的，就在对话里回，页面上不再提示 */
  spoken?: boolean;
}

interface NoticeRun { onUndo: () => void; onAsTask: (op: Op) => void; onLead: (id: string) => void }

export function NoticeActions({ notice, onUndo, onAsTask, onLead }: { notice: Notice } & NoticeRun) {
  const { asTask } = notice;
  return (
    <>
      {notice.undo && <Button tone="ghost" onClick={onUndo}>撤销</Button>}
      {asTask && <Button tone="ghost" onClick={() => onAsTask(asTask)}>改为任务</Button>}
      {notice.lead && <Button tone="ghost" onClick={() => onLead(notice.lead!)}>先做这件</Button>}
    </>
  );
}

/** 停多久。没做成的要看清原因，长一点；收回以后 ⌘Z 照样能撤销 */
const STAY_MS = 6000;
const STAY_REFUSED_MS = 10_000;
/** 到点时指着它、或者焦点在里面，就再等等 */
const LINGER_MS = 2000;

/**
 * 工作台在页面上说的话都从这里出来：眼睛旁边，每页同一个位置。
 * 刚做的事，说完自己收回眼睛里；要人处理的（children）一直留着，两样都有就叠起来。
 */
export function Notices({ notice, onDone, children, ...actions }: { notice?: Notice; /** 说完了 */ onDone: () => void; children?: ReactNode } & NoticeRun) {
  const root = useRef<HTMLDivElement>(null);
  /** 正在说的，或者正在收回去的那句。同样的话再说一次也算新的一句 */
  const said = useRef<{ n: number; notice?: Notice }>({ n: 0 });
  if (notice && notice !== said.current.notice) said.current = { n: said.current.n + 1, notice };
  /** 收完了第几句 */
  const [gone, setGone] = useState(0);
  const done = useRef(onDone);
  done.current = onDone;
  useEffect(() => {
    if (!notice) return;
    const leave = () => {
      if (root.current?.querySelector(".notice:is(:hover, :focus-within)")) timer = setTimeout(leave, LINGER_MS);
      else done.current();
    };
    let timer = setTimeout(leave, notice.refused ? STAY_REFUSED_MS : STAY_MS);
    return () => clearTimeout(timer);
  }, [notice]);

  const { n, notice: line } = said.current;
  return (
    <div className="notices" ref={root}>
      {/* 外框一直在，读屏才念得出后来写进去的字 */}
      <div role="status">
        {line && (notice || gone !== n) && (
          <div key={n} className="notice" data-leaving={!notice || undefined} inert={!notice} onAnimationEnd={() => !notice && setGone(n)}>
            {line.refused ? <Info size={16} /> : line.undone ? <Undo2 size={16} /> : <Check size={16} />}
            <span className="clamp" title={line.tell}>{line.tell}</span>
            <NoticeActions notice={line} {...actions} />
          </div>
        )}
      </div>
      {children}
    </div>
  );
}

/** 没存上。一直留着，直到存上或重新载入。onLeave 表示人要退出，被这个拦下了 */
export function TroubleLine({ trouble, onRetry, onLeave }: { trouble: Trouble; onRetry: () => void; onLeave?: () => void }) {
  const stale = trouble === "conflict";
  return (
    <div className="notice trouble" role="alert">
      <TriangleAlert size={16} />
      <span>{stale ? "数据在别处改过，刚才的改动没有保存" : onLeave ? `退出会丢掉刚才的改动：${trouble.why}` : `没有保存：${trouble.why}`}</span>
      <Button onClick={stale ? () => location.reload() : onRetry}>{stale ? "重新载入" : "重试"}</Button>
      {onLeave && !stale && <Button tone="ghost" onClick={onLeave}>仍要退出</Button>}
    </div>
  );
}

/** 同步停了：两台都改过，或者好一阵没同步成。不处理就一直不同步，所以一直留着 */
export function SyncLine({ sync, onOpen }: { sync: Sync; onOpen: () => void }) {
  return (
    <div className="notice trouble" role="alert">
      <TriangleAlert size={16} />
      <span>{sync.state === "split" ? `同步停了：这台和 ${sync.from} 都改过` : `一直没同步成：${sync.why}`}</span>
      <Button onClick={onOpen}>{sync.state === "split" ? "选一份" : "去看看"}</Button>
    </div>
  );
}
