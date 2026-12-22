import { createModel, extendAdapter } from "@tanstack/ai";
import { createGeminiChat } from "@tanstack/ai-gemini";
import { MODEL } from "./model";

/**
 * 换一家只改这个文件、./model 和 Go 那边的 internal/gemini。
 * 请求交给 Go 转发（main.go 的 ai 协议）。真正的密钥在钥匙串里，由 Go 加上，这里放的只是占位
 */
export function adapter(model = MODEL, baseURL = "ai://localhost") {
  // 适配器的名单收得慢，新型号要自己补上
  const gemini = extendAdapter(createGeminiChat, [createModel(model, ["text"])] as const);
  return gemini(model, "kept-in-keychain", { baseURL });
}
