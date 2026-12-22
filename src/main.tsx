import React, { useEffect, useRef, useState } from "react";
import { createRoot } from "react-dom/client";
import "./styles/tokens.css";
import "./styles/app.css";
import { App } from "./App";
import { isMyGo, onPreferences, preferences, type ThemePreferences } from "mygo-runtime";
import { type Bench, type Trouble, open } from "./domain/store";
import { Button } from "./ui/controls";

/** 数据读到了才进工作台。读不到就说明原因，绝不拿空白数据顶上 */
function Root() {
  const [bench, setBench] = useState<Bench | null>(null);
  const [failed, setFailed] = useState<string | null>(null);
  const [trouble, setTrouble] = useState<Trouble | null>(null);
  const start = () => open(setTrouble).then(setBench, (e) => setFailed(e instanceof Error ? e.message : String(e)));
  // StrictMode 会把 effect 跑两遍，数据库只开一次
  const begun = useRef(false);
  useEffect(() => {
    if (begun.current) return;
    begun.current = true;
    void start();
  }, []);

  if (bench) return <App bench={bench} trouble={trouble} />;
  if (failed === null) return null;
  return (
    <main className="failed" role="alert">
      <h1>数据没有打开</h1>
      <p>{failed}</p>
      <Button tone="primary" onClick={() => void start()}>重试</Button>
    </main>
  );
}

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
      <Root />
    </React.StrictMode>
  );
}
