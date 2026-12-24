/** 项目资料：链接和备注。备注存的是原样的字，认得链接、列表、加粗，别的照写照显示 */

export interface Link { url: string; name?: string }
export const MAX_LINKS = 12;
export const MAX_MEMO = 5000;

/** 只认网页地址。省了 https:// 的补上，认不出就没有 */
export function webUrl(text: string): string | undefined {
  const t = text.trim();
  if (!t || /\s/.test(t)) return undefined;
  const full = /^[a-z][a-z\d+.-]*:/i.test(t) && !/^[^:/]+\.[^:/]+:\d+(\/|$)/.test(t) ? t : `https://${t}`;
  try {
    const u = new URL(full);
    if ((u.protocol !== "https:" && u.protocol !== "http:") || u.username || u.password) return undefined;
    // “随便写的”也能凑成一个地址，没有点又不是本机的不算
    return u.hostname.includes(".") || u.hostname === "localhost" ? u.href : undefined;
  } catch {
    return undefined;
  }
}
/** 是代码仓库就返回 owner/repo */
export function repoOf(l: Link): string | undefined {
  const u = new URL(l.url);
  const path = u.pathname.split("/").filter(Boolean);
  return /^(www\.)?(github|gitlab)\.com$/.test(u.hostname) && path.length >= 2 ? path.slice(0, 2).join("/") : undefined;
}
/** 没起名字的，从地址里看得出是哪儿。仓库要写明是仓库：只写 owner/repo，三个没见过的人里有两个拿不准 */
export function linkName(l: Link): string {
  const repo = repoOf(l);
  return l.name ?? (repo ? `仓库 ${repo}` : new URL(l.url).hostname.replace(/^www\./, ""));
}

export interface Span { text: string; bold?: true; url?: string }
export type Block = { list?: undefined; line: Span[] } | { list: "•" | "1."; items: Span[][] };

const INLINE = /\*\*([^*\n]+)\*\*|\[([^\]\n]+)\]\((https?:\/\/[^\s)]+)\)|(https?:\/\/[^\s<>"'，。；、！？）】」』]+)/g;
function spans(text: string): Span[] {
  const out: Span[] = [];
  let at = 0;
  for (const m of text.matchAll(INLINE)) {
    const [all, bold, name, to, bare] = m;
    // 句子末尾的标点不算在网址里
    const url = to ? webUrl(to) : bare && webUrl(bare.replace(/[.,;:!?)]+$/, ""));
    if (!bold && !url) continue;
    if (m.index > at) out.push({ text: text.slice(at, m.index) });
    const shown = bold ?? name ?? bare!.replace(/[.,;:!?)]+$/, "");
    out.push(bold ? { text: shown, bold: true } : { text: shown, url });
    at = m.index + (bare ? shown.length : all.length);
  }
  if (at < text.length) out.push({ text: text.slice(at) });
  return out;
}
/** 连着的“- ”是一个列表，“1. ”也是；空行只用来分开 */
export function parseMemo(text: string): Block[] {
  const out: Block[] = [];
  let open: Extract<Block, { list: string }> | undefined;
  for (const raw of text.split("\n")) {
    const line = raw.trim();
    if (!line) { open = undefined; continue; }
    const m = /^(?:([-*•])|\d{1,3}[.、])\s+(.+)$/.exec(line);
    if (!m) { open = undefined; out.push({ line: spans(line) }); continue; }
    const list = m[1] ? "•" : "1.";
    if (open?.list !== list) out.push((open = { list, items: [] }));
    open.items.push(spans(m[2]!));
  }
  return out;
}
