import { useEffect, useLayoutEffect, useRef } from "react";
import type { Mood } from "../domain/view";
import { DotField } from "./DotField";
import { EASE, isInstant } from "./motion";

/** 月亮亮几成：没事是新月，越忙越圆 */
const PHASE: Record<Mood, number> = { 0: 0, 1: 0.22, 2: 0.5, 3: 0.78, 4: 1 };
/** 停进顶栏以后多大，与 app.css 的 .moon 同一套尺寸 */
const SMALL = 32;
const BAR = 56;
const MOVE = 220;

interface Props {
  mood: Mood;
  /** 今天忙不忙，凭什么 */
  line: string;
  /** 在哪一页，换了页要重新找位置 */
  at: string;
  /** 这页没有给它留地方，就停在顶栏里 */
  docked: boolean;
  onFlip: () => void;
}

/**
 * 右上角的月亮：圆缺说今天忙不忙，点一下在首页和全部任务之间来回，两边都在原地。
 * 浮在页面上，往下滚时跟着页名往上走，停进顶栏，不挡下面的字。
 */
export function Moon({ mood, line, at, docked, onFlip }: Props) {
  const el = useRef<HTMLButtonElement>(null);
  const home = at === "home";
  const lay = () => {
    const moon = el.current!;
    const far = moon.offsetTop + moon.offsetHeight / 2 - BAR / 2;
    const p = docked ? 1 : Math.min(1, Math.max(0, scrollY / far));
    moon.style.setProperty("--p", `${p}`);
    moon.style.setProperty("--far", `${-far}px`);
    moon.style.setProperty("--small", `${SMALL / moon.offsetWidth}`);
    moon.toggleAttribute("data-docked", p === 1);
  };
  useLayoutEffect(() => {
    lay();
    addEventListener("scroll", lay, { passive: true });
    addEventListener("resize", lay);
    return () => {
      removeEventListener("scroll", lay);
      removeEventListener("resize", lay);
    };
  }, [at, docked]);
  // 换到的那页它在别处，就走过去。等那页滚回原来的高度以后再量
  const last = useRef("");
  useEffect(() => {
    lay();
    const to = getComputedStyle(el.current!).transform;
    if (last.current && last.current !== to && !isInstant()) el.current!.animate([{ transform: last.current }, { transform: to }], { duration: MOVE, easing: EASE });
    return () => void (last.current = el.current ? getComputedStyle(el.current).transform : "");
  }, [at, docked]);
  const to = home ? "全部任务" : "回首页";
  return (
    <button ref={el} type="button" className="moon" aria-label={`${to}。${line}`} title={`${to}\n${line}`} onClick={onFlip}>
      <span>
        <DotField />
        <span className="orb" data-orb="moon" data-density={1} data-phase={PHASE[mood]} />
      </span>
    </button>
  );
}
