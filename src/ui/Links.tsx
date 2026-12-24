import { ArrowUpRight, Pencil, Plus, X } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import { type Link, linkName, webUrl } from "../domain/memo";
import { Button, IconButton } from "./controls";
import { composing } from "./keys";

/** “网址 名字”或“名字 网址”，哪边是网址就认哪边 */
export function readLink(text: string): Link | undefined {
  const words = text.trim().split(/\s+/);
  const at = words.findIndex((w) => webUrl(w));
  if (at < 0) return undefined;
  const name = [...words.slice(0, at), ...words.slice(at + 1)].join(" ");
  return { url: webUrl(words[at]!)!, ...(name && { name }) };
}

/** 仓库、网站这些地址，点了在浏览器里打开。加和删在同一处 */
export function Links({ links, onSave }: { links: Link[]; onSave: (links: Link[]) => string | undefined }) {
  const [editing, setEditing] = useState(false);
  const [why, setWhy] = useState<string>();
  const input = useRef<HTMLInputElement>(null);
  const root = useRef<HTMLDivElement>(null);
  const was = useRef(false);
  useEffect(() => {
    if (!editing && was.current) root.current?.querySelector<HTMLElement>("button")?.focus();
    was.current = editing;
  }, [editing]);
  if (!editing)
    return (
      <div className="links" ref={root}>
        {links.map((l) => <a key={l.url} className="link" href={l.url} target="_blank" rel="noreferrer" title={l.url}><span>{linkName(l)}</span><ArrowUpRight size={14} /></a>)}
        {links.length ? <IconButton label="改链接" icon={Pencil} onClick={() => setEditing(true)} /> : <button type="button" className="link add" onClick={() => setEditing(true)}><Plus size={14} />加链接</button>}
      </div>
    );
  const add = (): boolean => {
    const text = input.current!.value.trim();
    if (!text) return true;
    const l = readLink(text);
    if (!l) { setWhy("没认出网址，写成 github.com/… 这样"); return false; }
    const no = onSave([...links, l]);
    setWhy(no);
    if (no === undefined) input.current!.value = "";
    return no === undefined;
  };
  return (
    <div className="links links-edit" ref={root}>
      {links.map((l) => (
        <span key={l.url} className="link" title={l.url}>
          <span>{linkName(l)}</span>
          <IconButton label={`删掉${linkName(l)}`} icon={X} onClick={() => { setWhy(undefined); onSave(links.filter((x) => x.url !== l.url)); input.current?.focus(); }} />
        </span>
      ))}
      <form
        className="new-form"
        aria-label="加链接"
        onSubmit={(e) => { e.preventDefault(); if (!input.current!.value.trim()) setEditing(false); else add(); }}
        onKeyDown={(e) => {
          if (e.key !== "Escape" || composing(e.nativeEvent)) return;
          e.stopPropagation();
          setEditing(false);
        }}
      >
        <input ref={input} autoFocus placeholder="贴网址，后面空一格可以写名字" aria-label="网址和名字" aria-invalid={!!why} onInput={() => setWhy(undefined)} />
        <Button type="submit">加上</Button>
        <Button tone="ghost" onClick={() => add() && setEditing(false)}>好了</Button>
      </form>
      {why && <span className="why" role="alert">{why}</span>}
    </div>
  );
}
