import { Ellipsis, FolderOpen, KeyRound, Trash2 } from "lucide-react";
import { type ReactNode, useEffect, useMemo, useState } from "react";
import type { useAssistant } from "../ai/useAssistant";
import { MODEL } from "../ai/model";
import { CLIENTS, type Client } from "../clients";
import { isTest } from "../domain/store";
import { addDays, stamp, toDay } from "../domain/dates";
import { type Backup, Desk, Door, Gemini, type Model, Service, type Sync } from "../mygo";
import type { Place } from "../place";
import type { useSync } from "../sync";
import { KEPT } from "../ui/Failed";
import { Button, IconButton, Menu, Select } from "../ui/controls";
import { Segmented } from "../ui/Segmented";
import { type Shape, Icon, calendar, cloud, gemini, plug } from "../ui/icons";

const KEY_PAGE = "https://aistudio.google.com/apikey";
const reason = (e: unknown) => (e instanceof Error ? e.message : String(e));

/** 做一件要等的事：等的时候不能再点，没做成就写原因 */
function useDoing() {
  const [busy, setBusy] = useState(false);
  const [why, setWhy] = useState("");
  const go = async (doing: () => Promise<unknown>) => {
    setBusy(true);
    // 上次的原因留到有结果再换，不先收起来
    try {
      await doing();
      setWhy("");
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

/** 接哪个 AI、要不要同步、恢复到哪天、外面的 AI 怎么接。每项的图标说明现在怎样：实心是在用，空心是没在用 */
export function SettingsView({ ai, sync, now, place }: Props) {
  return (
    <section className="scene" data-layout="spaces">
      <header className="page-head"><h1>设置</h1></header>
      <ul className="spaces settings">
        <GeminiPart ai={ai} />
        <SyncPart sync={sync} now={now} shared={ai.shared} />
        <BackupPart sync={sync} now={now} place={place} />
        <McpPart />
      </ul>
    </section>
  );
}

/** as 是图标的状态，变了就淡入新的；null 是还没问到 */
function Part({ as, shape, name, state, menu, beside, children }: { as: string | null; shape: () => Shape; name: string; state: string; menu?: ReactNode; /** 放在旁边的，这一项就独占一行 */ beside?: ReactNode; children: ReactNode }) {
  const icon = useMemo(() => (as === null ? null : shape()), [as]);
  return (
    <li data-wide={!!beside || undefined}>
      <div>
        <Icon key={as} shape={icon} />
        <header>
          <div>
            <h2>{name}</h2>
            <p role="status">{state}</p>
          </div>
          {menu}
        </header>
        {children}
      </div>
      {beside}
    </li>
  );
}

/** 说明和出错的原因占同一块地方，出了错不把别的推开 */
function Note({ why, children }: { why?: string; children: ReactNode }) {
  return (
    <div className="stack">
      <p className="aside" data-hidden={!!why || undefined}>{children}</p>
      {why && <p className="aside" role="alert">{why}</p>}
    </div>
  );
}

function GeminiPart({ ai }: { ai: Props["ai"] }) {
  const [key, setKey] = useState("");
  /** 已经接上，正在换密钥 */
  const [changing, setChanging] = useState(false);
  /** 移除不能撤销，还会带上别的 Mac，先问一句 */
  const [removing, setRemoving] = useState(false);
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
      as={connected === null ? null : connected ? "on" : "off"}
      shape={() => gemini(!!connected)}
      name="Gemini"
      state={connect.busy ? "正在核对…" : connected ? "已接入" : connected === null ? "" : "没有接入"}
      // 主体不管接没接都是一行高，换状态时下面不动
      menu={connected === null ? null : changing ? (
        <Button tone="ghost" onClick={() => { setChanging(false); setKey(""); connect.setWhy(""); }}>取消</Button>
      ) : !connected ? (
        <a className="btn" data-tone="ghost" href={KEY_PAGE} target="_blank" rel="noreferrer">获取密钥</a>
      ) : (
        <Menu items={[
          { label: "更换密钥", icon: KeyRound, onSelect: () => setChanging(true) },
          { label: ai.shared ? "从所有 Mac 移除密钥" : "移除密钥", icon: Trash2, risk: true, onSelect: () => setRemoving(true) },
        ]}>
          {(toggle, open) => <IconButton label="Gemini 的更多操作" icon={Ellipsis} aria-haspopup="menu" aria-expanded={open} onClick={toggle} />}
        </Menu>
      )}
    >
      {connected === null ? <div className="setting" /> : form ? (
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
            <Button type="submit" tone="primary" disabled={connect.busy || !key.trim()}>{connected ? "更换" : "接入"}</Button>
          </div>
        </form>
      ) : (
        <div className="setting">
          <span>模型</span>
          <Select label="模型" value={using} items={items} onPick={(id) => void list.go(() => ai.pickModel(id))} />
        </div>
      )}
      <Note why={connect.why || (form ? "" : list.why || (models && !known ? `这个密钥用不了 ${using}，换一个型号。` : ""))}>对话时，当前空间的项目、任务、说明、链接和原话会发给 Google。免费额度下，Google 会用这些内容改进产品。</Note>
      {!form && removing && (
        <>
          <p className="aside">{ai.shared ? "移除后，每台 Mac 都要重新粘贴密钥才能对话。" : "移除后，要重新粘贴密钥才能对话。"}</p>
          <div className="answers">
            <Button disabled={connect.busy} onClick={() => void connect.go(ai.disconnect).then(() => { setRemoving(false); setChanging(false); })}>移除</Button>
            <Button tone="ghost" onClick={() => setRemoving(false)}>取消</Button>
          </div>
        </>
      )}
      {!form && !removing && list.why && <div className="answers"><Button tone="ghost" disabled={list.busy} onClick={look}>重试</Button></div>}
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
  const look = !s ? null : s.state === "split" || s.state === "failed" ? s.state : s.state === "ok" || s.state === "newer" ? "on" : "off";
  return (
    <Part as={look} shape={() => cloud(look!)} name="iCloud 同步" state={syncText(s, now)}>
      {s?.state !== "none" && (
        <div className="setting">
          <span>同步</span>
          {s && <Select label="同步" value={s.state === "off" ? 0 : 1} items={[[1, "开"], [0, "关"]]} onPick={(v) => void act.go(() => sync.turn(v === 1))} />}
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
      {s && (
        <Note why={act.why || (s.state === "failed" ? s.why : "")}>
          {s.state === "split" ? null : s.state === "none" ? s.why || "在“系统设置”里登录 iCloud 并打开云盘后，会自动开始。" : `存在 iCloud 云盘的 Moon Workspace 文件夹。密钥${shared ? "由 iCloud 钥匙串同步" : "不同步"}。`}
        </Note>
      )}
      {(act.why || s?.state === "failed") && (
        <div className="answers">
          <Button tone="ghost" disabled={act.busy} onClick={() => void act.go(sync.look)}>重试</Button>
          {s?.bad && <Button tone="ghost" disabled={act.busy} title="把它那份移到“不再同步”，不删" onClick={() => void act.go(() => sync.forget(s.bad))}>{"不再等那台"}</Button>}
        </div>
      )}
    </Part>
  );
}

function BackupPart({ sync, now, place }: { sync: Props["sync"]; now: Date; place: Place }) {
  const [all, setAll] = useState<Backup[] | null>(null);
  /** 今天为什么没备份成 */
  const [unkept, setUnkept] = useState("");
  const act = useDoing();
  useEffect(() => {
    void act.go(async () => setAll(await Service.backups()));
    void Service.backupTrouble().then(setUnkept, () => {});
  }, []);
  /** 撤销一次恢复，就是恢复到换掉以前留的那份，不再接着说能撤销 */
  const restore = (name: string, tell?: string) => void act.go(() => sync.restore(name, (undo) => void (place.restored = tell ? { tell, undo } : undefined)));
  const name = (b: Backup) => stamp(b.at, now) + KEPT[b.kind];
  // 最近 30 天，右下角是今天
  const kept = new Set(all?.filter((b) => b.kind === "daily").map((b) => toDay(new Date(b.at))));
  const month = Array.from({ length: 30 }, (_, i) => kept.has(addDays(toDay(now), i - 29)));
  return (
    <Part as={all && month.map(Number).join("")} shape={() => calendar(month)} name="备份" state="每天一份，留 30 份" menu={
      <Menu items={[{ label: "在访达中显示", icon: FolderOpen, onSelect: () => void act.go(Desk.showBackups) }]}>
        {(toggle, open) => <IconButton label="备份的更多操作" icon={Ellipsis} aria-haspopup="menu" aria-expanded={open} onClick={toggle} />}
      </Menu>
    }>
      <div className="setting">
        <span>恢复到</span>
        {all?.length ? (
          <Select label="恢复到" value="" placeholder="选一份" items={all.map((b) => [b.name, name(b)] as const)} onPick={(n) => {
            restore(n, stamp(all.find((x) => x.name === n)!.at, now));
          }} />
        ) : all && <span>还没有</span>}
      </div>
      {place.restored ? (
        <>
          <Note why={act.why}>{`已恢复到${place.restored.tell}。`}</Note>
          {place.restored.undo && <div className="answers"><Button tone="ghost" disabled={act.busy} onClick={() => restore(place.restored!.undo)}>撤销</Button></div>}
        </>
      ) : <Note why={act.why || (unkept && `今天还没有备份成：${unkept}`)}>恢复前，现在的数据也会留一份。</Note>}
    </Part>
  );
}

/** 让 Claude Code 这些看工作台。配置照抄就能用 */
function McpPart() {
  const act = useDoing();
  const [client, setClient] = useState<Client>("claude");
  const [command, setCommand] = useState("");
  const [copied, setCopied] = useState(false);
  useEffect(() => void act.go(async () => setCommand(await Door.command())), []);
  useEffect(() => {
    if (!copied) return;
    const timer = setTimeout(() => setCopied(false), 1600);
    return () => clearTimeout(timer);
  }, [copied]);
  const at = CLIENTS.find((c) => c.id === client)!;
  const name = isTest ? "moon-workspace-test" : "moon-workspace";
  const code = command && at.code(name, command);
  return (
    <Part
      as="on"
      shape={plug}
      name="MCP"
      state="只能看，不能改"
      beside={
        <div className="mcp">
          <header>
            <Segmented label="接到哪个 AI" items={CLIENTS} value={client} onPick={(id) => { setClient(id); setCopied(false); }} />
            {/* 还没问到程序在哪时不变灰：一打开就从灰变黑，会闪一下 */}
            <Button tone="ghost" widest="已复制" onClick={() => code && void act.go(async () => { await Door.copy(code); setCopied(true); })}>{copied ? "已复制" : "复制"}</Button>
          </header>
          <pre tabIndex={0} aria-label={`${at.name} 的配置`}>{code}</pre>
          <dl>
            <dt>全局，所有项目都能用</dt><dd>{at.user}</dd>
            <dt>项目，只有它自己能用</dt><dd>{`项目文件夹/${at.project}`}</dd>
          </dl>
          <p className="aside">{`文件里原来的内容留着。已经有别的 MCP，就只加 ${name} 这一段。加完重开 ${at.name}。`}</p>
        </div>
      }
    >
      <Note why={act.why}>让 Claude Code 这类 AI 看所有空间的项目、任务和记忆。内容会发给它背后的公司。用的时候工作台要开着。</Note>
    </Part>
  );
}
