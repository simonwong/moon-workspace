import { useEffect, useRef, useState } from "react";
import { Button } from "./controls";

const KEY_PAGE = "https://aistudio.google.com/apikey";

interface Props {
  connected: boolean;
  onConnect: (key: string) => Promise<void>;
  onDisconnect: () => Promise<void>;
  onClose: () => void;
}

/** 填密钥。密钥交给 Go 存进钥匙串，页面上不留 */
export function Connect({ connected, onConnect, onDisconnect, onClose }: Props) {
  const [key, setKey] = useState("");
  const [busy, setBusy] = useState(false);
  const [why, setWhy] = useState("");
  const input = useRef<HTMLInputElement>(null);
  useEffect(() => input.current?.focus(), []);

  const go = async (doing: Promise<void>) => {
    setBusy(true);
    setWhy("");
    try {
      await doing;
      onClose();
    } catch (e) {
      setWhy(e instanceof Error ? e.message : String(e));
      setBusy(false);
    }
  };

  return (
    <form
      className="connect"
      onSubmit={(e) => {
        e.preventDefault();
        if (key.trim() && !busy) void go(onConnect(key));
      }}
    >
      <h2>{connected ? "Gemini 已接入" : "接入 Gemini"}</h2>
      <p>对话时，会把当前空间的项目、任务和原话发给 Google。免费额度下，Google 会用这些内容改进产品；付费额度不会。</p>
      <input
        ref={input}
        type="password"
        value={key}
        placeholder={connected ? "粘贴新的 API 密钥" : "粘贴 API 密钥"}
        aria-label="Gemini API 密钥"
        aria-invalid={!!why}
        autoComplete="off"
        spellCheck={false}
        onChange={(e) => {
          setKey(e.target.value);
          setWhy("");
        }}
      />
      {why && <p role="alert">{why}</p>}
      <div className="connect-foot">
        {connected ? (
          <Button tone="ghost" disabled={busy} onClick={() => void go(onDisconnect())}>移除密钥</Button>
        ) : (
          <a className="btn" data-tone="ghost" href={KEY_PAGE} target="_blank" rel="noreferrer">获取密钥</a>
        )}
        <span>
          <Button tone="ghost" onClick={onClose}>取消</Button>
          <Button type="submit" tone="primary" disabled={busy || !key.trim()}>{busy ? "正在核对" : connected ? "更换" : "接入"}</Button>
        </span>
      </div>
    </form>
  );
}
