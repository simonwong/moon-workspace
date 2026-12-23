import { isMyGo } from "mygo-runtime";
import { Component, type ErrorInfo, type ReactNode, useEffect, useState } from "react";
import { stamp } from "../domain/dates";
import { type Backup, Desk, Service } from "../mygo";
import { report } from "../report";
import { Button, Select } from "./controls";

const reason = (e: unknown) => (e instanceof Error ? e.message : String(e));

/** 这份备份是什么时候留的，接在日期后面 */
export const KEPT: Record<string, string> = { daily: "", before: "，替换前留的", synced: "，同步前留的" };

/** 打不开的时候：说清原因，能重试，能换回以前的备份。rescue 表示重试多半没用，先劝恢复 */
export function Failed({ title, why, again, rescue = false, onAgain, other }: { title: string; why: string; again: string; rescue?: boolean; onAgain: () => void; other?: { label: string; run: () => void } }) {
  const [all, setAll] = useState<Backup[]>([]);
  const [busy, setBusy] = useState(false);
  const [stuck, setStuck] = useState("");
  useEffect(() => {
    if (isMyGo()) Service.rescue().then(setAll, () => {});
  }, []);

  const restore = async (name: string) => {
    setBusy(true);
    setStuck("");
    try {
      await Service.restore(name);
      onAgain();
    } catch (e) {
      setStuck(reason(e));
    } finally {
      setBusy(false);
    }
  };

  const now = new Date();
  const name = (b: Backup) => stamp(b.at, now) + KEPT[b.kind];
  const last = rescue ? all[0] : undefined;
  const others = last ? all.slice(1) : all;
  return (
    <main className="failed" role="alert">
      <h1>{title}</h1>
      <p>{stuck || why}</p>
      <div className="answers">
        {last && <Button tone="primary" disabled={busy} onClick={() => void restore(last.name)}>{`恢复到${name(last)}`}</Button>}
        <Button tone={last ? "secondary" : "primary"} disabled={busy} onClick={onAgain}>{again}</Button>
        {other && <Button disabled={busy} onClick={other.run}>{other.label}</Button>}
        {others.length > 0 && (
          <Select label="备份" value="" placeholder={last ? "选别的备份" : "从备份恢复"} items={others.map((b) => [b.name, name(b)] as const)} onPick={(n) => void restore(n)} />
        )}
        {all.length > 0 && <Button tone="ghost" onClick={() => void Desk.showBackups()}>在访达中显示</Button>}
      </div>
      {all.length > 0 && <p>恢复时，现在的数据会留在备份旁边，不会删。</p>}
    </main>
  );
}

/** 页面自己出错时，换成说明，不留一片白。改动都已经存过，重新载入就能接着用 */
export class Catch extends Component<{ children: ReactNode }, { why: string | null }> {
  override state = { why: null as string | null };
  static getDerivedStateFromError(e: unknown) {
    return { why: reason(e) };
  }
  override componentDidCatch(e: unknown, info: ErrorInfo) {
    report(e, info.componentStack ?? "");
  }
  override render() {
    const { why } = this.state;
    return why === null ? this.props.children : <Failed title="页面出错了" why={why} again="重新载入" onAgain={() => location.reload()} />;
  }
}
