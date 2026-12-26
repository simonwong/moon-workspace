import React, { useEffect, useRef, useState } from "react";
import { createRoot } from "react-dom/client";
import "./styles/tokens.css";
import "./styles/app.css";
import { z } from "zod";
import { App } from "./App";
import { isMyGo, onPreferences, preferences, type ThemePreferences } from "mygo-runtime";
import { type Bench, type Trouble, Waiting, held, open } from "./domain/store";
import { Desk } from "./mygo";
import { hold, lastPlace } from "./place";
import { report, watchErrors } from "./report";
import { Catch, Failed } from "./ui/Failed";
import { Hole } from "./ui/Hole";

/** 打包时整段去掉 */
const dev = import.meta.env.DEV && !isMyGo() ? await import("./dev/cases") : null;
const load = async (report: (t: Trouble | null) => void, anyway: boolean) => {
  const data = dev?.caseData();
  return data ? held(data) : open(report, anyway);
};
/** 首页怎么称呼你，用这台 Mac 的账户名。和数据一起问，问不到就不称呼 */
let name = "";
const askName = async () => void (name = isMyGo() ? ((await Desk.who().catch(() => "")) ?? "") : "");

/** 数据读到了才进工作台。读不到就说明原因，绝不拿空白数据顶上 */
function Root() {
  const [bench, setBench] = useState<Bench | null>(null);
  const [failed, setFailed] = useState<{ why: string; waiting: boolean } | null>(null);
  const [trouble, setTrouble] = useState<Trouble | null>(null);
  /** 换了一份数据，工作台从头来过，人还留在原来那页 */
  const [round, setRound] = useState(0);
  const [place] = useState(lastPlace);
  const turn = useRef(0);
  const start = (anyway = false) => {
    const mine = ++turn.current;
    // 换掉的那份再说什么都不作数
    const hear = (t: Trouble | null) => {
      if (mine !== turn.current) return;
      setTrouble(t);
      // 没存上的，退出时要拦一下。别处改过的再等也存不上，不拦
      if (isMyGo()) void Desk.unsaved(!!t && t !== "conflict");
    };
    return Promise.all([load(hear, anyway), askName()]).then(([b]) => {
      hear(null);
      setBench(b);
      setRound((n) => n + 1);
    }, (e) => {
      if (!(e instanceof Waiting)) report(e, "打开数据");
      hold(false);
      setBench(null);
      setFailed({ why: e instanceof Error ? e.message : String(e), waiting: e instanceof Waiting });
    });
  };
  // StrictMode 会把 effect 跑两遍，数据库只开一次
  const begun = useRef(false);
  useEffect(() => {
    if (begun.current) return;
    begun.current = true;
    void start();
  }, []);

  if (bench) return <App key={round} bench={bench} name={name} trouble={trouble} place={place} reopen={() => start()} />;
  if (failed === null) return <Opening />;
  if (failed.waiting) return <Failed title="iCloud 里的数据还没读到" why={failed.why} again="重试" onAgain={() => void start()} other={{ label: "不等了，直接开始", run: () => void start(true) }} />;
  return <Failed title="数据没有打开" why={failed.why} again="重试" rescue onAgain={() => void start()} />;
}

/** 平时一闪就开，不必说；慢了才说在等什么。新 Mac 会先等 iCloud 里的那份 */
function Opening() {
  const [slow, setSlow] = useState(0);
  useEffect(() => {
    const timers = [600, 3000].map((ms, i) => setTimeout(() => setSlow(i + 1), ms));
    return () => timers.forEach(clearTimeout);
  }, []);
  return (
    <main className="failed opening" role="status">
      {slow > 1 && <Hole />}
      {slow > 0 && <p>{slow > 1 ? "正在从 iCloud 读取…" : "正在打开…"}</p>}
    </main>
  );
}

watchErrors();

// zod 会临时生成代码来加速，内容安全策略不许，也用不着
z.config({ jitless: true });

// CSS 自己问不到“减弱透明度”，由窗口告诉它
if (isMyGo()) {
  const apply = (p: ThemePreferences) => document.documentElement.toggleAttribute("data-opaque", p.reduceTransparency);
  apply(preferences());
  onPreferences(apply);
}

const rootEl = document.getElementById("root");
if (rootEl) {
  createRoot(rootEl).render(
    <React.StrictMode>
      <Catch>
        <Root />
        {dev && <dev.CaseBar />}
      </Catch>
    </React.StrictMode>
  );
}
