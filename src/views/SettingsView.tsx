import { Ellipsis, KeyRound, Trash2 } from "lucide-react";
import { type ReactNode, useEffect, useState } from "react";
import type { Place } from "../App";
import type { useAssistant } from "../ai/useAssistant";
import { MODEL } from "../ai/model";
import { addDays, stamp, toDay } from "../domain/dates";
import { type Backup, Gemini, type Model, Service, type Sync } from "../mygo";
import type { useSync } from "../sync";
import { Button, IconButton, Menu, Select } from "../ui/controls";
import { DotField } from "../ui/DotField";

const KEY_PAGE = "https://aistudio.google.com/apikey";
const reason = (e: unknown) => (e instanceof Error ? e.message : String(e));

/** 做一件要等的事：等的时候不能再点，没做成就写原因 */
function useDoing() {
  const [busy, setBusy] = useState(false);
  const [why, setWhy] = useState("");
  const go = async (doing: () => Promise<unknown>) => {
    setBusy(true);
    setWhy("");
    try {
      await doing();
      return true;
    } catch (e) {
      setWhy(reason(e));
      return false;
    } finally {
      setBusy(false);
    }
  };
  return { busy, why, setWhy, go };
}

interface Props {
  ai: ReturnType<typeof useAssistant>;
  sync: ReturnType<typeof useSync>;
  now: Date;
  place: Place;
}

/** 接哪个 AI、要不要同步、恢复到哪天。每项画成自己的样子，看形状就知道现在怎样 */
export function SettingsView({ ai, sync, now, place }: Props) {
  return (
    <section className="scene" data-layout="spaces">
      <DotField />
      <ul className="spaces settings">
        <GeminiPart ai={ai} />
        <SyncPart sync={sync} now={now} shared={ai.shared} />
        <BackupPart sync={sync} now={now} place={place} />
      </ul>
    </section>
  );
}

/** 点阵里的一个形状，位置相对图的左上角 */
function Orb({ id, x, y, size, density = 1, cloud }: { id: string; x: number; y: number; size: number; density?: number; cloud?: boolean }) {
  return (
    <span
      data-orb={id}
      data-density={density}
      data-form={cloud ? "cloud" : undefined}
      style={{ left: x, top: y, width: size, height: cloud ? size * 0.7 : size }}
    />
  );
}

function Part({ figure, name, state, menu, children }: { figure: ReactNode; name: string; state: string; menu?: ReactNode; children: ReactNode }) {
  return (
    <li>
      <div className="figure" aria-hidden="true">{figure}</div>
      <div data-clear="20" data-band>
        <header>
          <div>
            <h2>{name}</h2>
            <p role="status">{state}</p>
          </div>
          {menu}
        </header>
        {children}
      </div>
    </li>
  );
}

function GeminiPart({ ai }: { ai: Props["ai"] }) {
  const [key, setKey] = useState("");
  /** 已经接上，正在换密钥 */
  const [changing, setChanging] = useState(false);
  const [models, setModels] = useState<Model[] | null>(null);
  const connect = useDoing();
  const list = useDoing();
  const { connected } = ai;
  const look = () => void list.go(async () => setModels(await Gemini.models()));
  useEffect(() => {
    if (connected) look();
    else setModels(null);
  }, [connected]);

  const using = ai.model || MODEL;
  const known = models?.some((m) => m.id === using);
  // 列表里没有的也写出来，不然看不出现在用的是哪个
  const items = [...(known ? [] : [[using, using] as const]), ...(models ?? []).map((m) => [m.id, m.name] as const)];
  const form = !connected || changing;

  return (
    <Part
      // 双子座：你和它。没接上时，第二颗只有个影子
      figure={
        <>
          <Orb id="gemini-1" x={0} y={40} size={72} />
          <Orb id="gemini-2" x={104} y={0} size={48} density={connected ? 1 : 0.06} />
        </>
      }
      name="Gemini"
      state={connected ? "已接入" : connected === null ? "" : "没有接入"}
      menu={connected && (
        <Menu items={[
          { label: "更换密钥", icon: KeyRound, onSelect: () => setChanging(true) },
          { label: ai.shared ? "从所有 Mac 移除密钥" : "移除密钥", icon: Trash2, risk: true, onSelect: () => void connect.go(ai.disconnect).then(() => setChanging(false)) },
        ]}>
          {(toggle, open) => <IconButton label="Gemini 的更多操作" icon={Ellipsis} aria-haspopup="menu" aria-expanded={open} onClick={toggle} />}
        </Menu>
      )}
    >
      {form ? (
        <form
          onSubmit={(e) => {
            e.preventDefault();
            if (!key.trim() || connect.busy) return;
            void connect.go(() => ai.connect(key)).then((ok) => {
              if (!ok) return;
              setKey("");
              setChanging(false);
              if (connected) look();
            });
          }}
        >
          <div className="new-space">
            <input
              type="password"
              autoFocus={changing}
              value={key}
              placeholder={connected ? "粘贴新的 API 密钥" : "粘贴 API 密钥"}
              aria-label="Gemini API 密钥"
              aria-invalid={!!connect.why}
              autoComplete="off"
              spellCheck={false}
              onChange={(e) => {
                setKey(e.target.value);
                connect.setWhy("");
              }}
            />
            <Button type="submit" tone="primary" disabled={connect.busy || !key.trim()}>{connect.busy ? "正在核对" : connected ? "更换" : "接入"}</Button>
          </div>
          {connect.why && <p className="aside" role="alert">{connect.why}</p>}
          <div className="answers">
            <a className="btn" data-tone="ghost" href={KEY_PAGE} target="_blank" rel="noreferrer">获取密钥</a>
            {changing && <Button tone="ghost" onClick={() => { setChanging(false); setKey(""); connect.setWhy(""); }}>取消</Button>}
          </div>
        </form>
      ) : (
        <div className="setting">
          <span>模型</span>
          <Select label="模型" value={using} items={items} onPick={(id) => void list.go(() => ai.pickModel(id))} />
        </div>
      )}
      {!form && list.why && (
        <>
          <p className="aside" role="alert">{list.why}</p>
          <div className="answers"><Button tone="ghost" onClick={look}>重试</Button></div>
        </>
      )}
      {!form && models && !known && <p className="aside" role="alert">{`这个密钥用不了 ${using}，换一个型号。`}</p>}
      <p className="aside">对话时，当前空间的项目、任务和原话会发给 Google。免费额度下，Google 会用这些内容改进产品。</p>
    </Part>
  );
}

function syncText(s: Sync | null, now: Date): string {
  switch (s?.state) {
    case "ok": {
      if (!s.at || s.at.startsWith("0001")) return "开着";
      return now.getTime() - new Date(s.at).getTime() < 120_000 ? "刚刚同步" : `${stamp(s.at, now)} 同步`;
    }
    case "off": return "没有开";
    case "none": return s.why ? "没有开" : "这台 Mac 没有开 iCloud 云盘";
    case "newer": return `${s.from} 有更新`;
    case "split": return `这台和 ${s.from} 都改过`;
    case "failed": return "没有同步成";
    default: return "";
  }
}

function SyncPart({ sync, now, shared }: { sync: Props["sync"]; now: Date; shared: boolean }) {
  const { state: s } = sync;
  const act = useDoing();
  // 两边都改过，云就成了两朵
  const figure = s?.state === "split" ? (
    <>
      <Orb id="icloud" x={0} y={40} size={104} cloud />
      <Orb id="icloud-2" x={120} y={4} size={88} density={0.5} cloud />
    </>
  ) : <Orb id="icloud" x={0} y={8} size={144} density={s?.state === "ok" || s?.state === "newer" ? 1 : s?.state === "failed" ? 0.5 : 0.06} cloud />;
  return (
    <Part figure={figure} name="iCloud 同步" state={syncText(s, now)}>
      {s && s.state !== "none" && (
        <div className="setting">
          <span>同步</span>
          <Select label="同步" value={s.state === "off" ? 0 : 1} items={[[1, "开"], [0, "关"]]} onPick={(v) => void act.go(() => sync.turn(v === 1))} />
        </div>
      )}
      {s?.state === "split" && (
        <>
          <p className="aside">{`${s.from} 那份是${stamp(s.at, now)} 改的。留哪一份？另一份会存进备份。`}</p>
          <div className="answers">
            <Button disabled={act.busy} onClick={() => void act.go(() => sync.keep("mine"))}>留这台的</Button>
            <Button disabled={act.busy} onClick={() => void act.go(() => sync.keep("theirs"))}>{`用 ${s.from} 的`}</Button>
          </div>
        </>
      )}
      {(act.why || s?.state === "failed") && (
        <>
          <p className="aside" role="alert">{act.why || s?.why}</p>
          <div className="answers"><Button tone="ghost" disabled={act.busy} onClick={() => void act.go(sync.look)}>重试</Button></div>
        </>
      )}
      {s?.state !== "split" && <p className="aside">{s?.state === "none" ? s.why || "在“系统设置”里登录 iCloud 并打开云盘后，会自动开始。" : `存在 iCloud 云盘的 Moon Workspace 文件夹。密钥${shared ? "由 iCloud 钥匙串同步" : "不同步"}。`}</p>}
    </Part>
  );
}

function BackupPart({ sync, now, place }: { sync: Props["sync"]; now: Date; place: Place }) {
  const [all, setAll] = useState<Backup[] | null>(null);
  const act = useDoing();
  useEffect(() => void act.go(async () => setAll(await Service.backups())), []);
  const restore = (b: Backup, tell?: string) => void act.go(async () => {
    const was = place.restored;
    place.restored = tell;
    try {
      await sync.restore(b.name);
    } catch (e) {
      place.restored = was;
      throw e;
    }
  });
  const name = (b: Backup) => stamp(b.at, now) + (b.daily ? "" : "，换掉前");
  const last = all?.find((b) => !b.daily);
  // 最近 30 天，右下角是今天。留了备份的是一颗小月亮，没留的只有一个点
  const kept = new Set(all?.filter((b) => b.daily).map((b) => toDay(new Date(b.at))));
  const month = Array.from({ length: 30 }, (_, i) => {
    const size = kept.has(addDays(toDay(now), i - 29)) ? 16 : 4;
    return <Orb key={i} id={`day-${i}`} x={(i % 6) * 24 + 8 - size / 2} y={Math.floor(i / 6) * 24 + 8 - size / 2} size={size} />;
  });
  return (
    <Part figure={month} name="备份" state="每天一份，留 30 份">
      <div className="setting">
        <span>恢复到</span>
        {all?.length ? (
          <Select label="恢复到" value="" placeholder="选一份" items={all.map((b) => [b.name, name(b)] as const)} onPick={(n) => {
            const b = all.find((x) => x.name === n)!;
            restore(b, stamp(b.at, now));
          }} />
        ) : <span>还没有</span>}
      </div>
      {act.why && <p className="aside" role="alert">{act.why}</p>}
      {place.restored && last ? (
        <>
          <p className="aside" role="status">{`已恢复到${place.restored}。`}</p>
          <div className="answers"><Button tone="ghost" disabled={act.busy} onClick={() => restore(last)}>撤销</Button></div>
        </>
      ) : <p className="aside">恢复前，现在的数据也会留一份。</p>}
    </Part>
  );
}
