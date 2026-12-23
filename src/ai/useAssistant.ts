import { isMyGo } from "mygo-runtime";
import { type RefObject, useEffect, useRef, useState } from "react";
import { type Space, type Workbench, answer, digest } from "../domain/model";
import { Gemini, Service } from "../mygo";
import type { Change } from "./changes";
import type { Load } from "./context";
import type { Conversation, Talk } from "./talk";

/** 再低就是估计本身错了 */
const MIN_SCALE = 0.4;
/** 改动一瞬间就完成，留够时间让人看见 */
const ACT_MS = 900;

export interface Live { id: string; spaceId: string; talk: Talk }
/** 说下一句会带上多少，和现在能压几句 */
export interface Meter { load: Load; limit: number; foldable: number }

/** 没接 AI 的人用不到，接了才载入 */
const load = async () => {
  const [talk, gemini, changes, context, compress] = await Promise.all([import("./talk"), import("./gemini"), import("./changes"), import("./context"), import("./compress")]);
  return { ...talk, ...gemini, ...changes, ...context, ...compress };
};

/** 对话里的 AI：接上没有、正在答哪一句。答案和改动都写回工作台，这里只留正在进行的 */
export function useAssistant(box: RefObject<Workbench>, commit: (wb: Workbench) => void, onSettle: (live: Live) => void) {
  /** null 表示还不知道，或者这里接不了（浏览器里预览） */
  const [connected, setConnected] = useState<boolean | null>(null);
  /** 密钥会不会同步到其他 Mac */
  const [shared, setShared] = useState(false);
  const [live, setLive] = useState<Live | null>(null);
  const [kit, setKit] = useState<Awaited<ReturnType<typeof load>> | null>(null);
  /** 实际的 token 数是估计的几倍 */
  const [scale, setScale] = useState(1);
  const [squeezing, setSqueezing] = useState(false);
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

  /** 把更早的对话压成摘要。没压成就返回原因，对话原样留着 */
  const squeeze = async (spaceId: string): Promise<string | undefined> => {
    if (pressing.current) return;
    pressing.current = true;
    setSqueezing(true);
    const { compress, adapter, plain } = await load();
    try {
      const d = await compress(box.current, spaceId, adapter(using.current || undefined));
      if (d && box.current.spaces[spaceId]) commit(digest(box.current, spaceId, d));
    } catch (e) {
      return plain(e instanceof Error ? e : new Error(String(e)));
    } finally {
      pressing.current = false;
      setSqueezing(false);
    }
  };

  /** 回答已经记下的一句原话 */
  const start = async (id: string, spaceId: string, about?: string) => {
    talking.current?.stop();
    const at = box.current;
    const text = at.entries.find((e) => e.id === id)!.text;
    setLive({ id, spaceId, talk: { state: "running", text: "" } });
    const { Conversation, adapter, plan, brief, historyOf, tokens, TOOLS, isFull } = await load();
    const system = brief(at, at.spaces[spaceId]!, about, new Date());
    const history = historyOf(at, spaceId, id);
    const tryOut = (changes: Change[]) => plan(box.current, spaceId, id, changes, new Date().toISOString());
    /** 满了就在答完以后压，不让你等 */
    const tidy = () => {
      const space = box.current.spaces[spaceId];
      if (space && isFull(box.current, space, new Date(), ratio.current)) void squeeze(spaceId);
    };
    const conv: Conversation = new Conversation(
      {
        adapter: adapter(using.current || undefined),
        threadId: id,
        text,
        system,
        history,
        change(changes) {
          const r = tryOut(changes);
          if (!r.ok) return r;
          commit(r.wb);
          setActing(true);
          clearTimeout(acted.current);
          acted.current = window.setTimeout(() => setActing(false), ACT_MS);
          return { ok: true, tell: r.tell };
        },
        preview(changes) {
          const r = tryOut(changes);
          return r.ok ? r.says : null;
        },
        counted(n) {
          const guess = TOOLS + tokens(system) + tokens(history.map((m) => m.text).join("")) + tokens(text);
          ratio.current = Math.min(2.5, Math.max(MIN_SCALE, n / guess));
          setScale(ratio.current);
        },
      },
      (talk) => {
        if (talking.current !== conv && talk.state !== "done") return;
        if (talk.text && (talk.state === "done" || talk.state === "failed")) commit(answer(box.current, id, talk.text));
        const next = { id, spaceId, talk };
        setLive((l) => (l && l.id !== id ? l : talk.state === "done" ? null : next));
        if (talk.state !== "running") onSettle(next);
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
    decide: (yes: boolean) => talking.current?.decide(yes),
    stop: () => talking.current?.stop(),
    /** 放下没答上的那句 */
    forget: () => setLive(null),
    squeeze,
    squeezing,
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
