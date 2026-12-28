import { ChevronLeft } from "lucide-react";
import { isMyGo } from "mygo-runtime";
import { useEffect, useLayoutEffect, useRef, useState } from "react";
import { useAssistant } from "./ai/useAssistant";
import { toDay } from "./domain/dates";
import { listen } from "./domain/listen";
import { type Entry, type Op, type Workbench, answer as reply, apply, applyFor, ask, digest, memoriesOf, turnOf } from "./domain/model";
import { type Bench, type Trouble, isTest } from "./domain/store";
import { isFolded, spacesOf, threadOf, todayOf } from "./domain/view";
import { Desk, events } from "./mygo";
import { useOutside } from "./useOutside";
import { keptPlans, usePlan } from "./usePlan";
import { type Place, type Route, isStill, keepPlace } from "./place";
import { isStuck, useSync } from "./sync";
import { Background } from "./ui/Background";
import { type Side, Chat } from "./ui/Chat";
import { Context, Ring } from "./ui/Context";
import { Button, IconButton } from "./ui/controls";
import { pulse } from "./ui/DotField";
import { composing } from "./ui/keys";
import { Moon } from "./ui/Moon";
import { atOnce, useSlideIn } from "./ui/motion";
import { Seek } from "./ui/Seek";
import { Segmented } from "./ui/Segmented";
import { type Spot, Side as Sidebar, isSpot } from "./ui/Side";
import { AllView } from "./views/AllView";
import { HomeView } from "./views/HomeView";
import { ListView } from "./views/ListView";
import { MindsetView } from "./views/MindsetView";
import { ProjectView } from "./views/ProjectView";
import { type Notice, NoticeActions, Notices, SyncLine, TroubleLine } from "./views/Notices";
import type { Open } from "./views/shared";
import { SettingsView } from "./views/SettingsView";
import { SpacesView } from "./views/SpacesView";
import { TasksView } from "./views/TasksView";
import { TaskView } from "./views/TaskView";

/** 做完了几件，多一件就让点阵呼吸一次 */
const finished = (wb: Workbench) => Object.values(wb.tasks).filter((t) => t.state === "done").length;

const isField = (e: EventTarget | null): e is HTMLInputElement | HTMLTextAreaElement => e instanceof HTMLInputElement || e instanceof HTMLTextAreaElement;
/** 刚被人删空的输入框。发出去以后变空的不算：那时要撤的是那句话做的事 */
let emptied: EventTarget | null = null;
window.addEventListener("input", (e) => void (emptied = isField(e.target) && e.target.value === "" ? e.target : null), true);
/** 正在输入框里写字，⌘Z 归它 */
const writing = (e: EventTarget | null) => isField(e) && (e.value !== "" || e === emptied);

function useNow(): Date {
  const [now, setNow] = useState(() => new Date());
  useEffect(() => {
    const tick = () => setNow(new Date());
    const timer = setInterval(tick, 60_000);
    window.addEventListener("focus", tick);
    return () => {
      clearInterval(timer);
      window.removeEventListener("focus", tick);
    };
  }, []);
  return now;
}

export function App({ bench, name, trouble, place, reopen }: { bench: Bench; /** 怎么称呼你 */ name: string; trouble: Trouble | null; place: Place; reopen: () => Promise<void> }) {
  const now = useNow();
  const [wb, show] = useState(() => ({ ...bench.initial, plans: keptPlans() }) as Workbench);
  // AI 答到一半，工作台可能已经变了；改动总是落在最新的上面
  const box = useRef(wb);
  const setWb = (w: Workbench) => {
    if (finished(w) > finished(box.current)) pulse();
    box.current = w;
    show(w);
  };
  const [stack, setStack] = useState<Route[]>(place.stack);
  const [last, setLast] = useState<Notice | null>(null);
  /** 顶栏的搜索，null 是收着。写了字，页面就换成结果；清空或收起，回到原来那页 */
  const [query, setQuery] = useState<string | null>(null);
  const [chat, setChat] = useState(!!place.chat);
  const [side, setSide] = useState<Side>("talk");
  useEffect(() => keepPlace(Object.assign(place, { stack, chat })), [place, stack, chat]);
  /** 要退出，可是还有改动没存上 */
  const [leaving, setLeaving] = useState(false);
  useEffect(() => { if (!trouble) setLeaving(false); }, [trouble]);
  /** 对话面板里换成了什么 */
  const [sheet, setSheet] = useState<"context" | null>(null);
  /** 这次打开以后问过的最后一句 */
  const [asked, setAsked] = useState("");
  /** 哪个空间里有还没看到的回答 */
  const [news, setNews] = useState<string | null>(null);
  /** 对话面板开着的时候，里面是哪个空间 */
  const watching = useRef<string | null>(null);
  const ai = useAssistant(box, (w) => {
    // AI 刚改了一处，页面上那条“撤销”说的已经不是最后一步了
    if (w.changes !== box.current.changes) setLast(null);
    setWb(w);
  }, (l) => {
    setAsked(l.id);
    if (l.spaceId !== watching.current) setNews(l.spaceId);
    // 窗口收着的时候，用系统通知说一声；等确认的，窗口开着但人不在也说
    const { talk } = l;
    if (!isMyGo() || !(document.hidden || (talk.state === "asking" && !document.hasFocus()))) return;
    if (talk.state === "asking") void Desk.tell(`${talk.changes.length} 处改动等你确认`, talk.changes.join("\n"));
    else if (talk.state === "failed") void Desk.tell("没有答完", talk.why);
    else {
      const did = box.current.entries.find((e) => e.id === l.id);
      const body = talk.text || (did?.undone ? "" : did?.tell);
      if (body) void Desk.tell(talk.text ? "答完了" : "改好了", [...body].slice(0, 80).join(""));
    }
  }, () => {
    bench.save(box.current);
    return bench.settled();
  });
  // 一发消息就让系统问要不要允许通知，这时人还在窗口前；问过的，系统不会再问
  useEffect(() => {
    if (ai.busy && isMyGo()) void Desk.ask();
  }, [ai.busy]);
  const { waiting } = ai;
  useEffect(() => (isMyGo() ? void Desk.wait(waiting) : undefined), [waiting]);
  const sync = useSync(bench, reopen, ai.busy || !!ai.squeezing || waiting);
  useOutside(box);
  const openChat = (on: boolean) => {
    setChat(on);
    setSide("talk");
    if (!on) return setSheet(null);
    // 等着的事在另一个空间，就到那边去
    const from = waiting ? ai.live!.spaceId : news;
    setNews(null);
    if (from && from !== space.id) visit(from);
  };
  const visit = (id: string, page: Spot = "home") => {
    if (!wb.spaces[id]) return;
    enter(id);
    go({ page });
  };

  const closeSheet = () => {
    if (sheet === "context") setLast(null);
    setSheet(null);
  };

  useEffect(() => bench.save(wb), [bench, wb]);

  // 撤销可能让正在看的项目或任务消失，退到还在的那一页
  const exists = (r: Route) => !r.id || !!(r.page === "project" ? wb.projects[r.id] : wb.tasks[r.id]);
  const route: Route = stack.filter(exists).at(-1) ?? { page: "home" };
  /** 侧边栏跟着的那页：正在看的，或者打开眼前这个项目、任务的。从首页打开的就没有 */
  const spot = stack.filter(exists).filter(isSpot).at(-1)?.page as Spot | undefined;
  const project = route.page === "project" ? wb.projects[route.id!] : undefined;
  const task = route.page === "task" ? wb.tasks[route.id!] : undefined;
  const spaces = spacesOf(wb);
  const space = wb.spaces[project?.spaceId ?? task?.spaceId ?? wb.activeSpaceId] ?? spaces[0]!;
  watching.current = chat ? space.id : null;
  const planner = usePlan(ai, box, space, now, { home: route.page === "home" && query === null, looking: route.page === "home" && query === null && !chat }, setWb);

  const main = useRef<HTMLElement>(null);
  useSlideIn(main, spaces.indexOf(space));

  const enter = (id: string) => id !== box.current.activeSpaceId && setWb({ ...box.current, activeSpaceId: id });
  /** 画好以后滚到哪 */
  const landing = useRef<number | null>(null);
  /** 搜索结果底下那页滚到多高 */
  const under = useRef(0);
  const searching = !!query?.trim();
  /** 侧边栏里的各页上次滚到多高，再进来还在那里 */
  const heights = useRef<Record<string, number>>({});
  useLayoutEffect(() => {
    if (landing.current !== null) window.scrollTo(0, landing.current);
    landing.current = null;
  });
  // 刚才点的、写的那个东西没了，焦点别掉到页面外面，再按 Tab 从这页的开头走
  useEffect(() => {
    if (document.activeElement === document.body) main.current?.focus({ preventScroll: true });
  });

  /** 对话里的回应跟着对话走，换页不清 */
  const turn = (to: Route[], left?: Route["left"]) => {
    if (isSpot(route)) heights.current[`${space.id} ${route.page}`] = searching ? under.current : window.scrollY;
    setStack(to.length ? to : [{ page: "home" }]);
    setLast((n) => (n?.spoken ? n : null));
    setQuery(left?.query ?? null);
    under.current = left?.under ?? 0;
    const next = to.at(-1);
    landing.current = left?.y ?? (next && isSpot(next) ? heights.current[`${box.current.activeSpaceId} ${next.page}`] : 0) ?? 0;
  };
  const go = (r: Route) => {
    const home = r.id && (wb.projects[r.id] ?? wb.tasks[r.id])?.spaceId;
    if (r.page === "home") turn([r]);
    // 侧边栏里的几页是并排的，在它们之间换，返回都是首页
    else if (isSpot(r)) turn([{ page: "home" }, r]);
    else {
      const left = { y: window.scrollY, space: wb.activeSpaceId, ...(searching && { query: query!, under: under.current }) };
      const past = stack.filter(exists);
      turn([...past.map((x, i) => (i === past.length - 1 ? { ...x, left } : x)).filter((x) => !(x.page === r.page && x.id === r.id)), r]);
    }
    // 从别的空间搜到的，打开就换到它的空间；返回时再换回来
    if (home) enter(home);
  };
  /** 收起搜索，底下那页还在原来的地方 */
  const unseek = () => {
    if (searching) landing.current = under.current;
    setQuery(null);
  };
  const seek = (q: string) => {
    if (!!q.trim() !== searching) {
      if (q.trim()) under.current = window.scrollY;
      landing.current = q.trim() ? 0 : under.current;
    }
    setQuery(q);
  };
  const back = () => {
    if (searching) return unseek();
    const kept = stack.filter(exists).slice(0, -1);
    const left = kept.at(-1)?.left;
    turn(kept, left);
    if (route.id && left && wb.spaces[left.space]) enter(left.space);
  };
  const open: Open = (page, id) => go({ page, id });

  /** 做不成就返回原因 */
  const runOn = (from: Workbench, op: Op, { asTask, spoken }: Pick<Notice, "asTask" | "spoken"> = {}): string | undefined => {
    const r = apply(from, op, new Date().toISOString());
    if (r.refused) {
      if (!spoken) setLast({ tell: r.tell, refused: true });
      return r.tell;
    }
    const raised = op.do === "edit-task" && op.patch.priority === "high" ? r.wb.tasks[op.id] : undefined;
    const behind = raised?.state === "open" && turnOf(r.wb, raised.spaceId, toDay(new Date()))[0]?.id !== raised.id;
    setLast({ tell: r.tell, undo: op.do !== "undo", asTask, lead: behind ? raised.id : undefined, spoken });
    setWb(r.wb);
    // 眼前的任务结束了，回到它的项目
    const here = task && r.wb.tasks[task.id];
    if (here && op.do !== "undo" && "id" in op && op.id === here.id && ["done", "dropped", "declined"].includes(here.state)) {
      const kept = stack.filter((x) => x.id !== here.id);
      const to: Route[] = here.projectId && !kept.some((x) => x.id === here.projectId) ? [...kept, { page: "project", id: here.projectId }] : kept;
      setStack(to);
      landing.current = to.at(-1)?.left?.y ?? 0;
    }
  };
  const run = (op: Op) => runOn(wb, op);
  /** 对话收着时，结果写在页面上，不然撤销了也看不出来 */
  const undo = () => void runOn(wb, { do: "undo" }, { spoken: chat && last?.spoken });

  const submit = (text: string) => {
    const heard = listen(wb, text, new Date(), route.id);
    // 新建空间本机就听得懂，其余的接了 AI 就交给它
    if (ai.connected && heard.op.do !== "space") {
      const q = ask(wb, space.id, text.trim(), new Date().toISOString(), route.id);
      setWb(q.wb);
      setLast(null);
      setAsked(q.id);
      void ai.start(q.id, space.id, route.id);
      if (query !== null || route.page === "ended") go({ page: "home" });
      return;
    }
    const why = runOn(wb, heard.op, { asTask: heard.asTask, spoken: true });
    if (why !== undefined) return why;
    if (heard.op.do === "space" || query !== null || route.page === "ended") go({ page: "home" });
  };

  /** 没答上的那句，照本机的固定说法处理。“明天”从说的那天算，“它”是说的时候看着的那个 */
  const takeDown = (e: Entry) => {
    const { op } = listen(wb, e.text, new Date(e.at), e.about);
    const r = applyFor(wb, e.id, ["text" in op ? { ...op, text: undefined } as Op : op], new Date().toISOString());
    if (r.refused) return setLast({ tell: r.tell, refused: true, spoken: true });
    ai.forget();
    setLast(null);
    setAsked(e.id);
    setWb(reply(r.wb, e.id, e.reply));
  };

  /** 菜单栏和快捷键走同一条路 */
  const command = (name: string) => {
    if (isStill()) return;
    if (name === "unsaved") {
      // 先再存一次，存上了就走
      void bench.settled().then(() => Desk.leave(), () => setLeaving(true));
    } else if (name === "undo") {
      // 正在打字就撤销打字；打字没有可撤的了，再撤销上一处改动
      const el = document.activeElement;
      if (writing(el) && isField(el)) {
        const was = el.value;
        document.execCommand("undo");
        if (el.value !== was) return;
      }
      undo();
    } else if (name === "chat") {
      openChat(true);
      document.getElementById("composer")?.focus();
    } else if (name === "settings") {
      openChat(false);
      go({ page: "settings" });
    } else if (name === "search") {
      openChat(false);
      setQuery((q) => q ?? "");
    } else {
      openChat(false);
      go({ page: name as Route["page"] });
    }
  };
  // 只订阅一次：每画一次就重新订阅，做到一半又会收到同一条
  const heard = useRef(command);
  heard.current = command;
  useEffect(() => (isMyGo() ? events.command.on((name) => atOnce(() => heard.current(name))) : undefined), []);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (isStill()) return;
      const mod = e.metaKey || e.ctrlKey;
      const key = e.key.toLowerCase();
      if (mod && (key === "f" || key === "k")) {
        e.preventDefault();
        command("search");
      } else if (mod && key === "n") {
        e.preventDefault();
        command("chat");
      } else if (!isMyGo() && mod && !e.shiftKey && key === "z" && !writing(e.target)) {
        // 窗口里归菜单的“撤销”管，两边都管会撤两次
        e.preventDefault();
        undo();
      } else if (/^[1-9]$/.test(e.key) && !mod && !e.altKey && !chat && query === null && !(e.target instanceof HTMLElement && e.target.closest("input, textarea, .menu, .segmented"))) {
        // 不用鼠标也能回答：数字对应第几个按钮
        document.querySelector<HTMLButtonElement>(`main [data-digit="${e.key}"]`)?.click();
      } else if (/^[ps]$/.test(key) && !mod && !e.altKey && !chat && query === null && !(e.target instanceof HTMLElement && e.target.closest("input, textarea, .menu"))) {
        // 和 Linear 一样：P 改优先级，S 改状态
        document.querySelector<HTMLButtonElement>(`main [data-key="${key}"]`)?.click();
      } else if (e.key === "Escape" && !composing(e)) {
        if (sheet) closeSheet();
        else if (chat) {
          openChat(false);
          document.getElementById("chat-button")?.focus();
        } else if (searching) unseek();
        // 正写着字，先只放下笔，写的还在；再按才离开
        else if (isField(e.target)) e.target.blur();
        else if (route.page !== "home") back();
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  });

  const answer = { onUndo: undo, onLead: (id: string) => void runOn(wb, { do: "lead", id }, { spoken: last?.spoken }), onAsTask: (op: Op) => void runOn(apply(wb, { do: "undo" }, new Date().toISOString()).wb, op, { spoken: last?.spoken }) };
  const thread = threadOf(wb, space.id);
  const latest = thread.at(-1);
  const talk = ai.live?.id === latest?.id ? ai.live?.talk : undefined;
  const undoIt = latest?.tell && wb.changes.at(-1)?.entries.includes(latest.id) ? <NoticeActions notice={{ tell: "", undo: true }} {...answer} onUndo={() => void runOn(wb, { do: "undo" }, { spoken: true })} /> : undefined;
  // 没答上或没答完，都可以重来。已经改了的不会再改一遍，也还能撤销
  const why = talk?.state === "failed" ? talk.why : talk ? undefined : latest?.cut;
  const stuck = latest && !latest.undone && (why !== undefined || (!talk && !latest.tell && !latest.reply));
  const chatActions = stuck ? (
    <>
      {ai.connected && !ai.busy && <Button tone="ghost" onClick={() => { setAsked(latest.id); setLast(null); void ai.start(latest.id, space.id, latest.about); }}>重试</Button>}
      {!latest.tell && <Button tone="ghost" onClick={() => takeDown(latest)}>直接记下</Button>}
      {/* 再试也一样，得先换密钥或型号 */}
      {why && /密钥|型号/.test(why) && <Button tone="ghost" onClick={() => command("settings")}>去设置</Button>}
      {undoIt}
    </>
  ) : last?.spoken && (last.undo || last.asTask) ? <NoticeActions notice={last} {...answer} />
    : latest?.id === asked && !talk ? undoIt
    : undefined;
  /** AI 正忙着另一个空间的事。一次只答一句，在这里先别说，免得把那边的打断 */
  const away = ai.live && ai.live.spaceId !== space.id && (ai.busy || waiting) ? wb.spaces[ai.live.spaceId] : undefined;
  const state = ai.live?.talk.state;
  /** 没人问，自己在忙：排今天的先后，整理对话 */
  const dreaming = planner.running || !!ai.squeezing;
  const mood = state === "asking" ? "ask"
    : ai.acting ? "work"
    : state === "running" ? (ai.live!.talk.text ? "write" : "think")
    : news ? (state === "failed" ? "failed" : "news")
    : dreaming ? "dream"
    : ai.connected === false ? "off"
    : "rest";
  const meter = chat ? ai.meter(wb, space, route.id, now) : null;
  /** 看上下文时做的事，回应也留在那里 */
  const keep = (op: Op) => runOn(wb, op, { spoken: true });
  /** 说某个项目的下一步，就先到它那页，说的才算它的 */
  const speak = (projectId?: string) => {
    if (projectId && projectId !== project?.id) go({ page: "project", id: projectId });
    command("chat");
  };
  const shared = { wb, now, run, open };
  const today = todayOf(wb, space, now);

  return (
    <div className="app" data-side={!!spot}>
      <header className="bar">
        {((route.page !== "home" && !isSpot(route)) || searching) && <div className="back"><IconButton label="返回" icon={ChevronLeft} onClick={back} /></div>}
        <Segmented
          nav
          label="空间"
          items={spaces}
          value={space.id}
          onPick={(id) => visit(id, spot)}
        />
        {isTest && <span className="edition">测试</span>}
        <div className="tools">
          <Seek
            open={query !== null}
            query={query ?? ""}
            onOpen={() => command("search")}
            onQuery={seek}
            onClose={unseek}
          />
        </div>
      </header>
      <Moon mood={today.mood} line={today.line} at={route.page} docked={route.page !== "home" && !isSpot(route)} onFlip={() => { pulse(); go({ page: route.page === "home" ? "tasks" : "home" }); }} />
      <Sidebar at={spot} here={isSpot(route)} onGo={(page) => page !== route.page && go({ page })} />

      <main ref={main} tabIndex={-1}>
        {searching ? <ListView key="search" kind="search" query={query!} wb={wb} space={space} now={now} open={open} />
          : project ? <ProjectView key={project.id} p={project} {...shared} onSay={() => speak()} onMindset={() => go({ page: "mindset", kind: project.kind })} />
          : task ? <TaskView key={task.id} t={task} {...shared} />
          : route.page === "tasks" ? <TasksView wb={wb} space={space} now={now} open={open} />
          : route.page === "all" ? <AllView space={space} {...shared} />
          : route.page === "mindset" ? <MindsetView key={`${space.id} ${route.kind}`} wb={wb} space={space} kind={route.kind} run={run} />
          : route.page === "spaces" ? <SpacesView wb={wb} run={run} />
          : route.page === "settings" ? <SettingsView ai={ai} sync={sync} now={now} place={place} />
          : route.page === "ended" ? <ListView key="ended" kind="ended" wb={wb} space={space} now={now} open={open} />
          : <HomeView space={space} {...shared} name={name} onSay={speak} />}
      </main>

      <Chat
        open={chat}
        space={space.id}
        drafts={place.drafts}
        onDrafts={(drafts) => keepPlace(Object.assign(place, { drafts }))}
        onOpen={(on) => {
          openChat(on);
          // 它闭着眼在忙，点开就看它在忙什么
          if (on && mood === "dream") setSide("back");
        }}
        side={side}
        onSide={setSide}
        dreaming={dreaming}
        background={ai.connected ? (
          <Background
            planner={planner}
            find={(p) => { const t = wb.tasks[p.id]; return t?.at === p.born ? t : undefined; }}
            isTucked={(t) => isFolded(wb, t, now)}
            now={now}
            tidying={ai.squeezing === space.id}
            folded={wb.digests[space.id]?.count ?? 0}
            stuck={ai.stuck[space.id]}
            onOpen={(id) => { openChat(false); open("task", id); }}
            onContext={() => { setLast(null); setSheet("context"); }}
          />
        ) : undefined}
        thread={thread}
        now={now}
        placeholder={project ? `说说 ${project.name} 的进展` : task ? "说说这个任务的进展" : ai.connected ? "问先做什么，或者说说进展" : "说说进展，或者刚想到的事"}
        actions={chatActions}
        live={ai.live ?? undefined}
        busy={ai.busy && !away}
        held={!!away}
        mood={mood}
        telling={!!last && !last.spoken}
        hint={away ? (
          <div className="chat-hint">
            <span>「{away.name}」{waiting ? "有改动等你确认" : "还在回答"}</span>
            {waiting ? <Button tone="ghost" onClick={() => visit(away.id)}>去看看</Button> : <Button tone="ghost" onClick={ai.stop}>停止</Button>}
          </div>
        ) : ai.connected === false && (
          <div className="chat-hint">
            <span>没接 AI，一次说一件，如“买牛奶”“首页写完了”</span>
            <Button tone="ghost" onClick={() => command("settings")}>接入 Gemini</Button>
          </div>
        )}
        sheet={sheet === "context" && meter ? (
            <Context
              key={space.id}
              meter={meter}
              memories={memoriesOf(wb, space.id)}
              digest={wb.digests[space.id]}
              squeezing={ai.squeezing === space.id}
              undo={last?.spoken && last.undo ? { tell: last.tell, run: undo } : undefined}
              onBack={closeSheet}
              onSqueeze={() => ai.squeeze(space.id)}
              onRestore={() => setWb(digest(wb, space.id, null))}
              onRemember={(text) => keep({ do: "remember", spaceId: space.id, text })}
              onEdit={(id, text) => keep({ do: "edit-memory", id, text })}
              onForget={(id) => keep({ do: "forget", id })}
            />
          ) : undefined}
        meter={meter && <Ring meter={meter} onOpen={() => { setLast(null); setSheet("context"); }} />}
        onDecide={ai.decide}
        onStop={ai.stop}
        onSubmit={submit}
      />
      <Notices notice={last && !last.spoken ? last : undefined} onDone={() => setLast((n) => (n === last ? null : n))} {...answer}>
        {trouble ? <TroubleLine trouble={trouble} onRetry={bench.retry} onLeave={leaving ? () => void Desk.leave() : undefined} />
          : sync.state && isStuck(sync.state, now) && route.page !== "settings" && <SyncLine sync={sync.state} onOpen={() => command("settings")} />}
      </Notices>
    </div>
  );
}
