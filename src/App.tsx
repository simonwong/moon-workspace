import { Archive, ChevronLeft, Ellipsis, Layers, LayoutGrid, Settings } from "lucide-react";
import { isMyGo } from "mygo-runtime";
import { useEffect, useRef, useState } from "react";
import { useAssistant } from "./ai/useAssistant";
import { listen } from "./domain/listen";
import { type Entry, type Op, type Workbench, answer as reply, apply, applyFor, ask, digest, memoriesOf } from "./domain/model";
import { type Bench, type Trouble, isTest } from "./domain/store";
import { spacesOf, threadOf } from "./domain/view";
import { Desk, events } from "./mygo";
import { type Place, type Route, isStill, keepPlace } from "./place";
import { isStuck, useSync } from "./sync";
import { Chat } from "./ui/Chat";
import { Context, Ring } from "./ui/Context";
import { Button, IconButton, Menu, type MenuItem } from "./ui/controls";
import { pulse } from "./ui/DotField";
import { composing } from "./ui/keys";
import { atOnce, useSlideIn } from "./ui/motion";
import { Seek } from "./ui/Seek";
import { Segmented } from "./ui/Segmented";
import { AllView } from "./views/AllView";
import { HomeView } from "./views/HomeView";
import { ListView } from "./views/ListView";
import { ProjectView } from "./views/ProjectView";
import { type Notice, type Open, NoticeActions, NoticeLine, SyncLine, TroubleLine } from "./views/shared";
import { SettingsView } from "./views/SettingsView";
import { SpacesView } from "./views/SpacesView";
import { TaskView } from "./views/TaskView";

/** 做完了几件，多一件就让点阵呼吸一次 */
const finished = (wb: Workbench) => Object.values(wb.tasks).filter((t) => t.state === "done").length;

/** 正在输入框里写字 */
const writing = (e: EventTarget | null) => (e instanceof HTMLInputElement || e instanceof HTMLTextAreaElement) && e.value !== "";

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

export function App({ bench, trouble, place, reopen }: { bench: Bench; trouble: Trouble | null; place: Place; reopen: () => Promise<void> }) {
  const now = useNow();
  const [wb, show] = useState(bench.initial);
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
  const sync = useSync(bench, reopen, ai.busy || ai.squeezing || waiting);
  const openChat = (on: boolean) => {
    setChat(on);
    if (!on) return setSheet(null);
    // 等着的事在另一个空间，就到那边去
    const from = waiting ? ai.live!.spaceId : news;
    setNews(null);
    if (from && from !== space.id) visit(from);
  };
  const visit = (id: string) => {
    if (!wb.spaces[id]) return;
    setWb({ ...wb, activeSpaceId: id });
    go({ page: "home" });
  };

  const closeSheet = () => {
    if (sheet === "context") setLast(null);
    setSheet(null);
  };

  useEffect(() => bench.save(wb), [bench, wb]);

  // 撤销可能让正在看的项目或任务消失，退到还在的那一页
  const exists = (r: Route) => !r.id || !!(r.page === "project" ? wb.projects[r.id] : wb.tasks[r.id]);
  const route = stack.filter(exists).at(-1) ?? { page: "home" as const };
  const project = route.page === "project" ? wb.projects[route.id!] : undefined;
  const task = route.page === "task" ? wb.tasks[route.id!] : undefined;
  const spaces = spacesOf(wb);
  const space = wb.spaces[project?.spaceId ?? task?.spaceId ?? wb.activeSpaceId] ?? spaces[0]!;
  watching.current = chat ? space.id : null;

  const main = useRef<HTMLElement>(null);
  useSlideIn(main, spaces.indexOf(space));

  // 对话里的回应跟着对话走，换页不清
  const turn = () => {
    setLast((n) => (n?.spoken ? n : null));
    setQuery(null);
    window.scrollTo(0, 0);
  };
  const go = (r: Route) => {
    setStack(r.page === "home" ? [r] : [...stack.filter((x) => exists(x) && !(x.page === r.page && x.id === r.id)), r]);
    turn();
  };
  const back = () => {
    const kept = stack.filter(exists).slice(0, -1);
    setStack(kept.length ? kept : [{ page: "home" }]);
    turn();
  };
  const open: Open = (page, id) => go({ page, id });

  /** 做不成就返回原因 */
  const runOn = (from: Workbench, op: Op, { asTask, spoken }: Pick<Notice, "asTask" | "spoken"> = {}): string | undefined => {
    const r = apply(from, op, new Date().toISOString());
    if (r.refused) {
      if (!spoken) setLast({ tell: r.tell, refused: true });
      return r.tell;
    }
    setLast({ tell: r.tell, undo: op.do !== "undo", asTask, spoken });
    setWb(r.wb);
    // 眼前的任务结束了，回到它的项目
    const here = task && r.wb.tasks[task.id];
    if (here && op.do !== "undo" && "id" in op && op.id === here.id && ["done", "dropped", "declined"].includes(here.state)) {
      const kept = stack.filter((x) => x.id !== here.id);
      setStack(here.projectId && !kept.some((x) => x.id === here.projectId) ? [...kept, { page: "project", id: here.projectId }] : kept);
      window.scrollTo(0, 0);
    }
  };
  const run = (op: Op) => void runOn(wb, op);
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
      // 正在打字就撤销打字，不然撤销上一处改动
      if (writing(document.activeElement)) document.execCommand("undo");
      else undo();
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
      } else if (/^[1-9]$/.test(e.key) && !mod && !e.altKey && !(e.target instanceof HTMLElement && e.target.matches("input, textarea, [role^=menuitem]"))) {
        // 不用鼠标也能回答：数字对应第几个按钮
        const answers = document.querySelectorAll<HTMLButtonElement>(":is(.words, .project-head, .task) > .answers > .btn:not([data-tone=ghost]), .project-bar > .answers > .btn:not([data-tone=ghost])");
        answers[Number(e.key) - 1]?.click();
      } else if (e.key === "Escape" && !composing(e)) {
        if (sheet) closeSheet();
        else if (chat) {
          openChat(false);
          document.getElementById("chat-button")?.focus();
        } else if (route.page !== "home") back();
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  });

  const answer = { onUndo: undo, onAsTask: (op: Op) => void runOn(apply(wb, { do: "undo" }, new Date().toISOString()).wb, op, { spoken: last?.spoken }) };
  const notice = last && !last.spoken && <NoticeLine notice={last} {...answer} />;
  const menu: MenuItem[] = [
    { label: "全部项目", icon: LayoutGrid, onSelect: () => go({ page: "all" }) },
    { label: "已结束", icon: Archive, onSelect: () => go({ page: "ended" }) },
    { label: "管理空间", icon: Layers, onSelect: () => go({ page: "spaces" }) },
    ...(isMyGo() ? [{ label: "设置", icon: Settings, onSelect: () => command("settings") }] : []),
  ];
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
  const mood = state === "asking" ? "ask"
    : ai.acting ? "work"
    : state === "running" ? (ai.live!.talk.text ? "write" : "think")
    : news ? (state === "failed" ? "failed" : "news")
    : ai.connected === false ? "off"
    : "rest";
  const meter = chat ? ai.meter(wb, space, route.id, now) : null;
  /** 看上下文时做的事，回应也留在那里 */
  const keep = (op: Op) => runOn(wb, op, { spoken: true });
  const shared = { wb, now, notice, run, open };

  return (
    <div className="app">
      <header className="bar">
        {route.page !== "home" && <div className="back"><IconButton label="返回" icon={ChevronLeft} onClick={back} /></div>}
        <Segmented
          nav
          label="空间"
          items={spaces}
          value={space.id}
          onPick={(id) => {
            setWb({ ...wb, activeSpaceId: id });
            go({ page: route.page === "all" ? "all" : "home" });
          }}
        />
        {isTest && <span className="edition">测试</span>}
        <div className="tools">
          <Seek
            open={query !== null}
            query={query ?? ""}
            onOpen={() => command("search")}
            onQuery={(q) => {
              if (q.trim() && !query?.trim()) window.scrollTo(0, 0);
              setQuery(q);
            }}
            onClose={() => setQuery(null)}
          />
          <Menu items={menu}>
            {(toggle, on) => <IconButton label="更多" icon={Ellipsis} aria-haspopup="menu" aria-expanded={on} onClick={toggle} />}
          </Menu>
        </div>
      </header>

      <main ref={main}>
        {query?.trim() ? <ListView key="search" kind="search" query={query} wb={wb} space={space} now={now} notice={notice} open={open} />
          : project ? <ProjectView key={project.id} p={project} {...shared} />
          : task ? <TaskView key={task.id} t={task} {...shared} />
          : route.page === "all" ? <AllView space={space} {...shared} />
          : route.page === "spaces" ? <SpacesView wb={wb} notice={notice} run={run} />
          : route.page === "settings" ? <SettingsView ai={ai} sync={sync} now={now} place={place} />
          : route.page === "ended" ? <ListView key="ended" kind="ended" wb={wb} space={space} now={now} notice={notice} open={open} />
          : <HomeView space={space} {...shared} onAll={() => go({ page: "all" })} onSay={() => command("chat")} />}
      </main>

      <Chat
        open={chat}
        draft={place.draft}
        onDraft={(draft) => keepPlace(Object.assign(place, { draft }))}
        onOpen={openChat}
        thread={thread}
        now={now}
        placeholder={project ? `说说 ${project.name} 的进展` : task ? "说说这个任务的进展" : ai.connected ? "问先做什么，或者说说进展" : "说说进展，或者刚想到的事"}
        actions={chatActions}
        live={ai.live ?? undefined}
        busy={ai.busy && !away}
        held={!!away}
        mood={mood}
        hint={away ? (
          <div className="chat-hint">
            <span>「{away.name}」{waiting ? "有改动等你确认" : "还在回答"}</span>
            {waiting ? <Button tone="ghost" onClick={() => visit(away.id)}>去看看</Button> : <Button tone="ghost" onClick={ai.stop}>停止</Button>}
          </div>
        ) : ai.connected === false && (
          <div className="chat-hint">
            <span>没接 AI，只听得懂固定说法</span>
            <Button tone="ghost" onClick={() => command("settings")}>接入 Gemini</Button>
          </div>
        )}
        sheet={sheet === "context" && meter ? (
            <Context
              key={space.id}
              meter={meter}
              memories={memoriesOf(wb, space.id)}
              digest={wb.digests[space.id]}
              squeezing={ai.squeezing}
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
      {trouble ? <TroubleLine trouble={trouble} onRetry={bench.retry} onLeave={leaving ? () => void Desk.leave() : undefined} />
        : sync.state && isStuck(sync.state, now) && route.page !== "settings" && <SyncLine sync={sync.state} onOpen={() => command("settings")} />}
    </div>
  );
}
