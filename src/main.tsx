import React, { useEffect, useRef, useState } from "react";
import { createRoot } from "react-dom/client";
import "./styles/tokens.css";
import "./styles/app.css";
import { z } from "zod";
import { App, type Place } from "./App";
import { isMyGo, onPreferences, preferences, type ThemePreferences } from "mygo-runtime";
import { type Bench, type Trouble, held, open } from "./domain/store";
import { report, watchErrors } from "./report";
import { Catch, Failed } from "./ui/Failed";

/** 打包时整段去掉 */
const dev = import.meta.env.DEV && !isMyGo() ? await import("./dev/cases") : null;
const load = async (report: (t: Trouble | null) => void) => {
  const data = dev?.caseData();
  return data ? held(data) : open(report);
};

/** 数据读到了才进工作台。读不到就说明原因，绝不拿空白数据顶上 */
function Root() {
  const [bench, setBench] = useState<Bench | null>(null);
  const [failed, setFailed] = useState<string | null>(null);
  const [trouble, setTrouble] = useState<Trouble | null>(null);
  /** 换了一份数据，工作台从头来过，人还留在原来那页 */
  const [round, setRound] = useState(0);
  const place = useRef<Place>({ stack: [{ page: "home" }] });
  const start = () => load(setTrouble).then((b) => {
    setTrouble(null);
    setBench(b);
    setRound((n) => n + 1);
  }, (e) => {
    report(e, "打开数据");
    setBench(null);
    setFailed(e instanceof Error ? e.message : String(e));
  });
  // StrictMode 会把 effect 跑两遍，数据库只开一次
  const begun = useRef(false);
  useEffect(() => {
    if (begun.current) return;
    begun.current = true;
    void start();
  }, []);

  if (bench) return <App key={round} bench={bench} trouble={trouble} place={place.current} reopen={start} />;
  if (failed === null) return <Opening />;
  return <Failed title="数据没有打开" why={failed} again="重试" rescue onAgain={() => void start()} />;
}

/** 平时一闪就开，不必说；慢了才说在等什么。新 Mac 会先等 iCloud 里的那份 */
function Opening() {
  const [slow, setSlow] = useState(0);
  useEffect(() => {
    const timers = [600, 3000].map((ms, i) => setTimeout(() => setSlow(i + 1), ms));
    return () => timers.forEach(clearTimeout);
  }, []);
  return <main className="failed" role="status">{slow > 0 && <p>{slow > 1 ? "正在从 iCloud 读取…" : "正在打开…"}</p>}</main>;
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
