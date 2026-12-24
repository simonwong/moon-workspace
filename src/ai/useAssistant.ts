import { isMyGo } from "mygo-runtime";
import { dependencies } from "../../package.json";
import { type RefObject, useEffect, useRef, useState } from "react";
import { type Plan, type Space, type Workbench, answer, digest } from "../domain/model";
import { Gemini, Service } from "../mygo";
import type { Change, Seen } from "./changes";
import type { Load, Said } from "./context";
import type { Conversation, Paused, Talk } from "./talk";

/** 再低就是估计本身错了 */
const MIN_SCALE = 0.4;
/** 改动一瞬间就完成，留够时间让人看见 */
const ACT_MS = 900;

export interface Live { id: string; spaceId: string; talk: Talk }
/** 说下一句会带上多少，和现在能压几句 */
export interface Meter { load: Load; limit: number; foldable: number }

/** 没答完的那句，存在本机，重开后接着 */
interface Kept {
  id: string; spaceId: string; about?: string; at: number;
  /** 那句话是什么时候说的。换过数据以后，同一个编号可能是另一句 */
  asked: string;
  /** 存的时候这句话已经改了什么。和工作台里的对不上，就是存过以后又改了：改动做没做，只看工作台 */
  tell?: string;
  reply?: string;
  said: string;
  paused?: Paused;
  /** 列清单时 AI 看到的背景和说明。重开后点头，还照这个比 */
  seen?: Seen;
  /** 清单是哪一版存的，换了版本格式可能不同，不敢接 */
  by?: string;
}
/** 问了这么久还没答完的，重开后不自己接着问，等人点重试 */
const FRESH_MS = 30 * 60_000;
/** 边说边存，隔多久存一次 */
const KEEP_MS = 2000;
/** 后面的数字：AI 改东西的写法变了就加一，旧写法的清单接不上 */
const BY = `${dependencies["@tanstack/ai-client"]} 2`;
const GO_ON = "（刚才断了。上面说「已改」的都已经生效，不要再做一遍。把没说完的说完；没有要说的就回一个句号。）";

const NONE = "没有改动。";

/** 没接 AI 的人用不到，接了才载入 */
const load = async () => {
  const [talk, gemini, changes, context, compress, arrange] = await Promise.all([import("./talk"), import("./gemini"), import("./changes"), import("./context"), import("./compress"), import("./arrange")]);
  return { ...talk, ...gemini, ...changes, ...context, ...compress, ...arrange };
};

/** 对话里的 AI：接上没有、正在答哪一句。答案和改动都写回工作台，这里只留正在进行的 */
export function useAssistant(box: RefObject<Workbench>, commit: (wb: Workbench) => void, onSettle: (live: Live) => void, settled: () => Promise<void>) {
  /** null 表示还不知道，或者这里接不了（浏览器里预览） */
  const [connected, setConnected] = useState<boolean | null>(null);
  /** 密钥会不会同步到其他 Mac */
  const [shared, setShared] = useState(false);
  const [live, setLive] = useState<Live | null>(null);
  const [kit, setKit] = useState<Awaited<ReturnType<typeof load>> | null>(null);
  /** 实际的 token 数是估计的几倍 */
  const [scale, setScale] = useState(1);
  /** 正在压哪个空间的对话 */
  const [squeezing, setSqueezing] = useState<string | null>(null);
  /** 各空间上一次为什么没压成 */
  const [stuck, setStuck] = useState<Record<string, string>>({});
  /** 选了哪个型号，空的就用默认的 */
  const [model, setModel] = useState("");
  const using = useRef(model);
  using.current = model;
  /** 刚动手改了工作台 */
  const [acting, setActing] = useState(false);
  const acted = useRef(0);
  const talking = useRef<Conversation | null>(null);
  const pressing = useRef(false);
  const ratio = useRef(1);
  const kept = useRef<Kept | null>(null);
  const queue = useRef(Promise.resolve());
  const resumed = useRef(false);

  useEffect(() => {
    if (!isMyGo()) return;
    void Gemini.connected().then(setConnected, () => setConnected(false));
    void Service.model().then(setModel, () => {});
    void Gemini.shared().then(setShared, () => {});
  }, []);
  useEffect(() => {
    if (!shared) return;
    // 密钥可能是别的 Mac 刚填的，或者刚移除的
    const look = () => void Gemini.connected().then(setConnected, () => {});
    window.addEventListener("focus", look);
    return () => window.removeEventListener("focus", look);
  }, [shared]);
  useEffect(() => {
    if (connected) void load().then(setKit);
  }, [connected]);

  const entry = (id: string) => box.current.entries.find((e) => e.id === id);
  /** 一次一次存，先后不乱。答完要等改动和答案都存进去了才清掉 */
  const keep = (k: Kept | null) => {
    kept.current = k;
    if (isMyGo()) queue.current = queue.current.then(async () => { if (!k) await settled(); await Service.keepTalk(k ? JSON.stringify(k) : ""); }).catch(() => {});
  };

  // 重开以后接着上次没答完的
  useEffect(() => {
    if (!isMyGo() || !connected || resumed.current) return;
    resumed.current = true;
    void Service.talk().then((body) => {
      if (!body || talking.current) return;
      const k = JSON.parse(body) as Kept;
      if (k.by !== BY) delete k.paused;
      const e = entry(k.id);
      const changed = !!e && e.tell !== k.tell;
      // 那句话没了、撤销了、已经答完了，就没有可接的
      if (!e || e.at !== k.asked || e.undone || e.reply !== k.reply || !box.current.spaces[k.spaceId]) return keep(null);
      if ((!k.paused || changed) && Date.now() - k.at > FRESH_MS) {
        if (k.said) commit(answer(box.current, k.id, k.said, "应用退出时还没答完"));
        return keep(null);
      }
      void start(k.id, k.spaceId, k.about, k);
    }).catch(() => {});
  }, [connected]);
  // 换了一份数据，这一轮放手，由新的来接
  useEffect(() => () => talking.current?.leave(), []);

  /** 把更早的对话压成摘要。没压成就返回原因，对话原样留着 */
  const squeeze = async (spaceId: string): Promise<string | undefined> => {
    if (pressing.current) return;
    pressing.current = true;
    setSqueezing(spaceId);
    setStuck(({ [spaceId]: _, ...rest }) => rest);
    const { compress, adapter, plain } = await load();
    try {
      const d = await compress(box.current, spaceId, adapter(using.current || undefined));
      if (d && box.current.spaces[spaceId]) commit(digest(box.current, spaceId, d));
    } catch (e) {
      const why = plain(e instanceof Error ? e : new Error(String(e)));
      setStuck((s) => ({ ...s, [spaceId]: why }));
      return why;
    } finally {
      pressing.current = false;
      setSqueezing(null);
    }
  };

  /** 排今天的先后。没排成就抛出能给人看的原因 */
  const arrange = async (spaceId: string, fresh = false): Promise<Plan | undefined> => {
    const { arrange, adapter, plain } = await load();
    const at = box.current;
    const space = at.spaces[spaceId];
    if (!space) return;
    try {
      return await arrange(at, space, new Date(), adapter(using.current || undefined), fresh);
    } catch (e) {
      throw new Error(plain(e instanceof Error ? e : new Error(String(e))));
    }
  };

  /** 回答已经记下的一句原话。没答完的再来一次也走这里：改过的不重做，只把话说完 */
  const start = async (id: string, spaceId: string, about?: string, from?: Kept) => {
    talking.current?.stop();
    const at = box.current;
    const asked = entry(id)!;
    const changed = !!asked.tell && !asked.undone;
    /** 断开以前改动已经做了，只差把话说完 */
    const goOn = changed && (!from || asked.tell !== from.tell);
    const said = from ? from.said : goOn ? asked.reply ?? "" : "";
    const paused = goOn ? undefined : from?.paused;
    
    if (!from) keep({ id, spaceId, about, at: Date.now(), asked: asked.at, reply: asked.reply, said });
    else kept.current = from;
    setLive({ id, spaceId, talk: { state: "running", text: goOn ? said : "" } });
    const { Conversation, adapter, plan, brief, historyOf, saidOn, tokens, TOOLS, isFull, isBig, seenOf } = await load();
    const text = goOn ? GO_ON : saidOn(asked, new Date()) + asked.text;
    const system = brief(at, at.spaces[spaceId]!, about, new Date());
    const before: Said[] = goOn ? [{ role: "user", text: saidOn(asked, new Date()) + asked.text }, { role: "assistant", text: [said, `（已改：${asked.tell}）`].filter(Boolean).join("\n") }] : [];
    const history = [...historyOf(at, spaceId, new Date(), id), ...before];
    let wrote = Date.now();
    let seen = (paused && from?.seen) || seenOf(at, spaceId, about);
    const tryOut = (changes: Change[]) => plan(box.current, spaceId, id, changes, new Date().toISOString(), seen);
    /** 满了就在答完以后压，不让你等 */
    const tidy = () => {
      const space = box.current.spaces[spaceId];
      if (space && isFull(box.current, space, new Date(), ratio.current)) void squeeze(spaceId);
    };
    let conv: Conversation | undefined;
    conv = new Conversation(
      {
        adapter: adapter(using.current || undefined),
        threadId: id,
        text,
        system,
        history,
        paused,
        changed,
        said: goOn ? said : undefined,
        change(changes) {
          const r = tryOut(changes);
          if (!r.ok) return r;
          seen = r.seen;
          // 说过不用，后来又改成了
          const reply = r.wb.entries.find((e) => e.id === id)?.reply;
          commit(reply?.endsWith(NONE) ? answer(r.wb, id, reply.slice(0, -NONE.length).trim() || undefined) : r.wb);
          setActing(true);
          clearTimeout(acted.current);
          acted.current = window.setTimeout(() => setActing(false), ACT_MS);
          return { ok: true, tell: r.tell };
        },
        preview: tryOut,
        isBig: (c) => isBig(box.current, spaceId, c),
        counted(n) {
          const guess = TOOLS + tokens(system) + tokens(history.map((m) => m.text).join("")) + tokens(text);
          ratio.current = Math.min(2.5, Math.max(MIN_SCALE, n / guess));
          setScale(ratio.current);
        },
      },
      (talk) => {
        if (talking.current !== conv && talk.state !== "done") return;
        const k = kept.current?.id === id ? kept.current : null;
        if (k) {
          // 点了头但还没改成的，清单先留着
          const moved = entry(id)?.tell !== k.tell;
          if (talk.state === "asking") keep({ ...k, tell: entry(id)?.tell, said: talk.text, paused: conv?.pause(), seen, by: BY });
          else if (talk.state === "running" && (!k.paused || moved) && Date.now() - wrote > KEEP_MS) {
            wrote = Date.now();
            keep({ ...k, said: talk.text });
          }
        }
        const e = entry(id);
        if (e && talk.state === "failed") commit(answer(box.current, id, talk.text || e.reply, talk.why));
        else if (e && talk.state === "done" && (talk.text || e.tell !== asked.tell)) commit(answer(box.current, id, talk.text || e.reply));
        // 说话的空间被删了、并走了，话已经跟到别处
        const next = { id, spaceId: box.current.spaces[spaceId] ? spaceId : e?.spaceId ?? spaceId, talk };
        setLive((l) => (l && l.id !== id ? l : talk.state === "done" ? null : next));
        if (talk.state !== "running") onSettle(next);
        if (k && (talk.state === "done" || talk.state === "failed")) keep(null);
        if (talk.state === "done") tidy();
      }
    );
    talking.current = conv;
  };

  return {
    connected,
    live,
    acting,
    busy: live?.talk.state === "running",
    start,
    decide: (yes: boolean) => {
      const l = live;
      talking.current?.decide(yes);
      // 不用的清单不留，重开后不会再问一遍
      if (!yes && l?.talk.state === "asking") {
        commit(answer(box.current, l.id, [l.talk.text, NONE].filter(Boolean).join("\n")));
        keep(null);
      }
    },
    stop: () => talking.current?.stop(),
    waiting: live?.talk.state === "asking",
    /** 放下没答上的那句 */
    forget: () => setLive(null),
    arrange,
    squeeze,
    squeezing,
    stuck,
    meter(wb: Workbench, space: Space, about: string | undefined, now: Date): Meter | null {
      if (!connected || !kit) return null;
      const l = kit.weigh(wb, space, about, now);
      return {
        load: { guide: l.guide * scale, bench: l.bench * scale, memory: l.memory * scale, chat: l.chat * scale },
        limit: kit.LIMIT,
        foldable: kit.foldable(wb, space.id).length,
      };
    },
    model,
    shared,
    pickModel: async (id: string) => {
      await Service.setModel(id);
      setModel(id);
    },
    connect: async (key: string) => {
      await Gemini.connect(key);
      setConnected(true);
    },
    disconnect: async () => {
      talking.current?.stop();
      await Gemini.disconnect();
      setConnected(false);
    },
  };
}
