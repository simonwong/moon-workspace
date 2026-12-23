import { type Saved, Service, type Snapshot } from "../mygo";
import { type OldBench, migrate } from "./legacy";
import { type Workbench, empty } from "./model";
import { type Diff, diff, fromRows } from "./rows";
import { sample } from "./sample";
import { seed } from "./seed";

/** 存取只经过这里。窗口里存进本机的 SQLite；浏览器里预览时没有 Go，存在 localStorage */
export interface Bench {
  initial: Workbench;
  save(wb: Workbench): void;
  /** 没存上时再试一次 */
  retry(): void;
  /** 等改动都存完。存不上就报错。换数据以前先等它，免得丢掉刚改的 */
  settled(): Promise<void>;
}
/** conflict：别处改过数据，不会再写，只能重新载入 */
export type Trouble = { why: string } | "conflict";
export interface Backend {
  load(): Promise<Snapshot>;
  save(rev: number, put: Diff["put"], del: Diff["del"]): Promise<Saved>;
}

const reason = (e: unknown) => (e instanceof Error ? e.message : String(e));

/** 不是生产版：窗口由 Go 说明（见 internal/edition），浏览器里预览的也算 */
export const isTest = !("mygo" in globalThis) || new URLSearchParams(location.search).get("edition") === "test";

export function open(report: (t: Trouble | null) => void): Promise<Bench> {
  if (!("mygo" in globalThis)) return Promise.resolve(inBrowser(report));
  return openWith(Service, isTest ? sample : () => local(seed), report);
}

/** first 只在数据库还是空的时候用 */
export async function openWith(db: Backend, first: () => Workbench, report: (t: Trouble | null) => void): Promise<Bench> {
  let { rev, rows } = await db.load();
  let initial: Workbench;
  if (rev > 0) initial = fromRows(rows);
  else {
    initial = first();
    const d = diff(null, initial);
    const r = await db.save(0, d.put, d.del);
    // 另一个窗口抢先建好了，用它的
    if (r.conflict) return openWith(db, first, report);
    rev = r.rev;
  }

  let saved = initial;
  let want = initial;
  let busy = false;
  let stale = false;
  let doing: Promise<void> = Promise.resolve();
  const push = () => (busy || stale ? doing : (doing = write()));
  const write = async () => {
    busy = true;
    try {
      // 存的时候又改了，存完接着存最新的
      while (want !== saved) {
        const to = want;
        const d = diff(saved, to);
        const r = await db.save(rev, d.put, d.del);
        if (r.conflict) {
          stale = true;
          return report("conflict");
        }
        rev = r.rev;
        saved = to;
        report(null);
      }
    } catch (e) {
      report({ why: reason(e) });
    } finally {
      busy = false;
    }
  };
  return {
    initial,
    save: (wb) => { want = wb; void push(); },
    retry: () => void push(),
    settled: async () => {
      await push();
      if (want !== saved) throw new Error("有改动还没存上");
    },
  };
}

/** 只在内存里，改了不存 */
export const held = (initial: Workbench): Bench => ({ initial, save: () => {}, retry: () => {}, settled: async () => {} });

function inBrowser(report: (t: Trouble | null) => void): Bench {
  let want = local(sample);
  const push = () => {
    try {
      localStorage.setItem(KEY, JSON.stringify(want));
      report(null);
    } catch (e) {
      report({ why: reason(e) });
    }
  };
  return { initial: want, save: (wb) => { want = wb; push(); }, retry: push, settled: async () => {} };
}

const KEY = "workbench.v4";
/** 第 1 到 3 版都存在这里 */
const OLD_KEY = "workbench.v1";

/** 用 SQLite 以前的数据。读走以后不删，留作底稿 */
function local(first: () => Workbench): Workbench {
  const now = read<Workbench>(KEY, (x) => x.version === 4 && Object.keys(x.spaces).length > 0);
  // 记忆是后来加的，早先存的没有
  if (now) return { ...empty(), ...now };
  const old = read<OldBench>(OLD_KEY, (x) => [1, 2, 3].includes(x.version) && x.spaces.length > 0);
  return old ? migrate(old) : first();
}

/** 读不出来的，另存一份再说，不直接覆盖 */
function read<T>(key: string, valid: (x: T) => boolean): T | null {
  const raw = localStorage.getItem(key);
  if (!raw) return null;
  try {
    const x = JSON.parse(raw) as T;
    if (valid(x)) return x;
  } catch {
    // 落到下面
  }
  localStorage.setItem(`${key}.broken`, raw);
  return null;
}
